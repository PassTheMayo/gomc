package server

import (
	"bytes"
	"encoding/binary"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestQuery(t *testing.T) {
	conf := testConfig(t.TempDir())
	conf.Query.Enabled = true
	conf.Query.Port = 0
	conf.Port = 25570
	srv, addr := startServer(t, conf)

	a := dial(t, addr)
	a.login("Alice")
	waitUntil(t, func() bool { return srv.playerCount() == 1 })

	var queryAddr string

	waitUntil(t, func() bool {
		srv.query.mu.Lock()
		defer srv.query.mu.Unlock()

		if srv.query.conn != nil {
			queryAddr = srv.query.conn.LocalAddr().String()
		}

		return queryAddr != ""
	})

	conn, err := net.Dial("udp", queryAddr)

	if err != nil {
		t.Fatal(err)
	}

	defer conn.Close()

	session := []byte{0x01, 0x02, 0x03, 0x04}
	ask := func(req []byte) []byte {
		t.Helper()

		if _, err := conn.Write(req); err != nil {
			t.Fatal(err)
		}

		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		buf := make([]byte, queryBufferSize)
		n, err := conn.Read(buf)

		if err != nil {
			t.Fatal(err)
		}

		return buf[:n]
	}

	// The handshake hands out a challenge token.
	reply := ask(append([]byte{0xFE, 0xFD, queryHandshake}, session...))

	if reply[0] != queryHandshake || !bytes.Equal(reply[1:5], session) || reply[len(reply)-1] != 0 {
		t.Fatalf("handshake answered %q", reply)
	}

	token, err := strconv.ParseInt(string(reply[5:len(reply)-1]), 10, 32)

	if err != nil {
		t.Fatal(err)
	}

	stat := binary.BigEndian.AppendUint32(append([]byte{0xFE, 0xFD, queryStat}, session...), uint32(token))

	// The basic status.
	reply = ask(stat)
	fields := strings.Split(string(reply[5:]), "\x00")

	if reply[0] != queryStat || fields[0] != "Test server" || fields[1] != "SMP" || fields[3] != "1" || fields[4] != "10" {
		t.Fatalf("basic status %q", reply)
	}

	if port := binary.LittleEndian.Uint16([]byte(fields[5])); port != 25570 {
		t.Fatalf("basic status port %d", port)
	}

	// The full status, asked for with four more bytes.
	reply = ask(append(stat, 0, 0, 0, 0))
	text := string(reply[5:])

	for _, want := range []string{"splitnum\x00\x80\x00", "hostname\x00Test server\x00", "game_id\x00MINECRAFT\x00", "version\x0026.3\x00",
		"numplayers\x001\x00", "hostport\x0025570\x00", "\x00\x01player_\x00\x00Alice\x00\x00"} {
		if !strings.Contains(text, want) {
			t.Fatalf("full status %q lacks %q", text, want)
		}
	}

	// A wrong token gets no answer.
	if _, err := conn.Write(binary.BigEndian.AppendUint32(append([]byte{0xFE, 0xFD, queryStat}, session...), uint32(token+1))); err != nil {
		t.Fatal(err)
	}

	_ = conn.SetReadDeadline(time.Now().Add(200 * time.Millisecond))

	if _, err := conn.Read(make([]byte, 16)); err == nil {
		t.Fatal("a wrong token was answered")
	}
}
