package server

import (
	"bytes"
	"encoding/binary"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"main/src/packet"
	"main/src/version"
)

// legacyPingTo sends a legacy ping and returns the server list entry the
// server answers with.
func legacyPingTo(t *testing.T, addr string, request []byte) string {
	t.Helper()

	c, err := net.Dial("tcp", addr)

	if err != nil {
		t.Fatal(err)
	}

	defer c.Close()

	if _, err = c.Write(request); err != nil {
		t.Fatal(err)
	}

	_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
	data, err := io.ReadAll(c)

	if err != nil || len(data) == 0 || data[0] != legacyKickID {
		t.Fatalf("answered %v, %v", data, err)
	}

	entry, ok := readLegacyString(bytes.NewReader(data[1:]))

	if !ok {
		t.Fatalf("answered %v", data)
	}

	return entry
}

func TestLegacyPing(t *testing.T) {
	_, addr := startServer(t, testConfig(t.TempDir()))

	a := dial(t, addr)
	a.login("Alice")

	if entry := legacyPingTo(t, addr, []byte{legacyPingID}); entry != "Test server§1§10" {
		t.Fatalf("a beta client got %q", entry)
	}

	want := "§1\x00127\x00" + version.Name + "\x00Test server\x001\x0010"

	if entry := legacyPingTo(t, addr, []byte{legacyPingID, 0x01}); entry != want {
		t.Fatalf("a 1.4 client got %q, want %q", entry, want)
	}

	// 1.6 clients name the server they ping.
	host := append(legacyString("localhost"), 0, 0, 0x63, 0xDD)
	details := append([]byte{78}, host...)
	ping := append([]byte{legacyPingID, 0x01, legacyPingHostID}, legacyString("MC|PingHost")...)
	ping = binary.BigEndian.AppendUint16(ping, uint16(len(details)))
	ping = append(ping, details...)

	if entry := legacyPingTo(t, addr, ping); entry != want {
		t.Fatalf("a 1.6 client got %q, want %q", entry, want)
	}

	// A modern handshake 254 bytes long starts with the byte legacy pings
	// do, and still works.
	c := dial(t, addr)
	c.out = packet.HandshakeServerbound
	c.send(&packet.Intention{ProtocolVersion: version.Protocol, ServerAddress: strings.Repeat("a", 246), ServerPort: 25565, Intent: packet.IntentStatus})
	c.in, c.out = packet.StatusClientbound, packet.StatusServerbound
	c.send(&packet.StatusRequest{})
	waitFor[*packet.StatusResponse](c, nil)
}
