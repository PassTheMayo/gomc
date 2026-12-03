package server

import (
	"encoding/binary"
	"io"
	"net"
	"testing"
	"time"

	"main/src/packet"
)

// rconClient is a minimal remote console client.
type rconClient struct {
	t    *testing.T
	conn net.Conn
}

func dialRcon(t *testing.T, srv *Server) *rconClient {
	t.Helper()

	var addr string

	waitUntil(t, func() bool {
		srv.rcon.mu.Lock()
		defer srv.rcon.mu.Unlock()

		if srv.rcon.listener != nil {
			addr = srv.rcon.listener.Addr().String()
		}

		return addr != ""
	})

	conn, err := net.Dial("tcp", addr)

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { conn.Close() })

	return &rconClient{t: t, conn: conn}
}

// request sends a packet and returns the ID and body of the answer.
func (c *rconClient) request(id, typ int32, body string) (int32, string) {
	c.t.Helper()

	if !writeRcon(c.conn, id, typ, body) {
		c.t.Fatal("sending an RCON packet failed")
	}

	_ = c.conn.SetReadDeadline(time.Now().Add(5 * time.Second))

	var head [12]byte

	if _, err := io.ReadFull(c.conn, head[:]); err != nil {
		c.t.Fatal(err)
	}

	rest := make([]byte, binary.LittleEndian.Uint32(head[:])-8)

	if _, err := io.ReadFull(c.conn, rest); err != nil {
		c.t.Fatal(err)
	}

	return int32(binary.LittleEndian.Uint32(head[4:])), string(rest[:len(rest)-2])
}

func TestRcon(t *testing.T) {
	conf := testConfig(t.TempDir())
	conf.Operators = operators("alice")
	conf.Rcon.Enabled = true
	conf.Rcon.Port = 0
	conf.Rcon.Password = "secret"
	srv, addr := startServer(t, conf)

	a := dial(t, addr)
	a.login("Alice")

	waitJoined(t, srv, "Alice")

	c := dialRcon(t, srv)

	if id, _ := c.request(7, rconCommand, "list"); id != -1 {
		t.Fatalf("a command before logging in got ID %d", id)
	}

	if id, _ := c.request(8, rconLogin, "wrong"); id != -1 {
		t.Fatalf("a wrong password got ID %d", id)
	}

	if id, _ := c.request(9, rconLogin, "secret"); id != 9 {
		t.Fatalf("the right password got ID %d", id)
	}

	if id, body := c.request(10, rconCommand, "list"); id != 10 || body != "There are 1 of a max of 10 players online: Alice" {
		t.Fatalf("list answered %d %q", id, body)
	}

	if _, body := c.request(11, 5, ""); body != "Unknown request 5" {
		t.Fatalf("an unknown request answered %q", body)
	}

	// Operators see what the remote console did.
	c.request(12, rconCommand, "/difficulty hard")

	if informed := waitFor[*packet.SystemChat](a, isSystemChat("chat.type.admin")).Content; informed.With[0].Text != "Rcon" {
		t.Fatalf("Alice was told %+v", informed)
	}
}
