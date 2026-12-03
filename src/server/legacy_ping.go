package server

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"unicode/utf16"

	"main/src/version"
)

const (
	// legacyPingID starts a server list ping from a client older than 1.7,
	// and legacyPingHostID the details 1.6 clients send with it.
	legacyPingID     = 0xFE
	legacyPingHostID = 0xFA

	// legacyKickID is the disconnect packet legacy clients read the server
	// list entry from.
	legacyKickID = 0xFF

	// legacyProtocol is the protocol version the server reports to legacy
	// clients, which no legacy client has, so they show it as incompatible.
	legacyProtocol = 127

	// legacyPingHostProtocol is the oldest protocol that sends its host.
	legacyPingHostProtocol = 73
)

// legacyPing answers a server list ping from a client older than 1.7 and
// reports whether the connection was one, like vanilla's LegacyQueryHandler:
// it looks at the bytes that arrived first, and anything that isn't a legacy
// ping is handled as a normal connection.
func (s *session) legacyPing() bool {
	data, err := s.conn.Peek()

	if err != nil || len(data) == 0 || data[0] != legacyPingID {
		return false
	}

	online, maxPlayers := s.srv.playerCount(), s.srv.conf.MaxPlayers

	var entry string

	switch {
	case len(data) == 1:
		// Beta 1.8 to 1.3.
		entry = fmt.Sprintf("%s§%d§%d", s.srv.conf.Motd, online, maxPlayers)
	case data[1] != 0x01 || (len(data) > 2 && !isLegacyPingHost(data[2:])):
		return false
	default:
		// 1.4 to 1.6.
		entry = fmt.Sprintf("§1\x00%d\x00%s\x00%s\x00%d\x00%d", legacyProtocol, version.Name, s.srv.conf.Motd, online, maxPlayers)
	}

	s.log.Debug("Answering a legacy server list ping")

	_ = s.conn.WriteRaw(append([]byte{legacyKickID}, legacyString(entry)...))

	return true
}

// isLegacyPingHost reports whether data is the plugin message 1.6 clients
// send with their ping: MC|PingHost with its exact length, a protocol
// version, a host name and a port.
func isLegacyPingHost(data []byte) bool {
	r := bytes.NewReader(data)

	if id, err := r.ReadByte(); err != nil || id != legacyPingHostID {
		return false
	}

	if channel, ok := readLegacyString(r); !ok || channel != "MC|PingHost" {
		return false
	}

	var length uint16

	if binary.Read(r, binary.BigEndian, &length) != nil || int(length) != r.Len() {
		return false
	}

	if protocol, err := r.ReadByte(); err != nil || protocol < legacyPingHostProtocol {
		return false
	}

	if _, ok := readLegacyString(r); !ok {
		return false
	}

	var port int32

	return binary.Read(r, binary.BigEndian, &port) == nil && port <= 0xFFFF
}

// legacyString encodes a string like pre-1.7 protocols: its length in
// UTF-16 code units, then the code units, big-endian.
func legacyString(s string) []byte {
	units := utf16.Encode([]rune(s))
	out := binary.BigEndian.AppendUint16(nil, uint16(len(units)))

	for _, u := range units {
		out = binary.BigEndian.AppendUint16(out, u)
	}

	return out
}

// readLegacyString reads a string encoded like legacyString.
func readLegacyString(r *bytes.Reader) (string, bool) {
	var length uint16

	if binary.Read(r, binary.BigEndian, &length) != nil || int(length)*2 > r.Len() {
		return "", false
	}

	units := make([]uint16, length)

	if binary.Read(r, binary.BigEndian, units) != nil {
		return "", false
	}

	return string(utf16.Decode(units)), true
}
