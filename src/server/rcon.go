package server

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"

	"main/src/command"
	"main/src/text"
)

// RCON packet types, from the Source RCON protocol vanilla implements.
const (
	rconResponse     int32 = 0
	rconCommand      int32 = 2
	rconAuthResponse int32 = 2
	rconLogin        int32 = 3
)

const (
	// rconMaxPacket is the largest packet vanilla reads, with its length:
	// one read of a 1460 byte buffer.
	rconMaxPacket = 1460

	// rconMinPacket is the smallest valid packet with its length: an ID, a
	// type and two empty strings.
	rconMinPacket = 14

	// rconChunk is how many characters of a command's output go in one
	// response.
	rconChunk = 4096
)

// rconServer accepts remote console connections, like vanilla's RconThread.
type rconServer struct {
	mu       sync.Mutex
	listener net.Listener
	conns    map[net.Conn]struct{}
}

// startRcon starts the remote console if it is enabled. Like vanilla, a
// remote console without a password, or one that can't listen, is logged
// and left off.
func (s *Server) startRcon() {
	if !s.conf.Rcon.Enabled {
		return
	}

	if s.conf.Rcon.Password == "" {
		s.log.Warn("No RCON password set in the configuration, RCON disabled")
		return
	}

	ln, err := net.Listen("tcp", net.JoinHostPort(s.conf.Host, fmt.Sprint(s.conf.Rcon.Port)))

	if err != nil {
		s.log.Warn("Unable to start RCON", "error", err)
		return
	}

	s.rcon.mu.Lock()
	s.rcon.listener, s.rcon.conns = ln, make(map[net.Conn]struct{})
	s.rcon.mu.Unlock()

	s.log.Info("RCON running", "address", ln.Addr().String())

	s.wg.Go(func() {
		for {
			c, err := ln.Accept()

			if err != nil {
				return
			}

			if !s.rcon.track(c) {
				c.Close()
				return
			}

			s.wg.Go(func() {
				defer s.rcon.untrack(c)
				s.serveRcon(c)
			})
		}
	})
}

// track remembers a connection, so close can end it, and reports false once
// the remote console has closed.
func (r *rconServer) track(c net.Conn) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.conns == nil {
		return false
	}

	r.conns[c] = struct{}{}

	return true
}

func (r *rconServer) untrack(c net.Conn) {
	r.mu.Lock()
	delete(r.conns, c)
	r.mu.Unlock()

	c.Close()
}

// close stops accepting connections and ends those open.
func (r *rconServer) close() {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.listener != nil {
		r.listener.Close()
	}

	for c := range r.conns {
		c.Close()
	}

	r.conns = nil
}

// serveRcon answers one remote console connection, like vanilla's
// RconClient: after logging in with the password, each command packet runs
// a command as the remote console and is answered with what it replied.
func (s *Server) serveRcon(c net.Conn) {
	authed := false

	for {
		var length [4]byte

		if _, err := io.ReadFull(c, length[:]); err != nil {
			return
		}

		n := int(int32(binary.LittleEndian.Uint32(length[:])))

		if n < rconMinPacket-4 || n > rconMaxPacket-4 {
			return
		}

		payload := make([]byte, n)

		if _, err := io.ReadFull(c, payload); err != nil {
			return
		}

		id := int32(binary.LittleEndian.Uint32(payload))
		body, _, _ := strings.Cut(string(payload[8:]), "\x00")

		switch int32(binary.LittleEndian.Uint32(payload[4:])) {
		case rconLogin:
			authed = body == s.conf.Rcon.Password

			if !authed {
				id = -1
			}

			if !writeRcon(c, id, rconAuthResponse, "") {
				return
			}
		case rconCommand:
			if !authed {
				if !writeRcon(c, -1, rconAuthResponse, "") {
					return
				}

				continue
			}

			src := &rconSource{s: s}
			s.commands.Execute(src, strings.TrimPrefix(body, "/"))

			if !writeRconOutput(c, id, src.output.String()) {
				return
			}
		default:
			if !writeRconOutput(c, id, fmt.Sprintf("Unknown request %x", binary.LittleEndian.Uint32(payload[4:]))) {
				return
			}
		}
	}
}

// writeRconOutput sends a command's output in responses of at most
// rconChunk characters, at least one even for no output, like vanilla.
func writeRconOutput(c net.Conn, id int32, output string) bool {
	chars := []rune(output)

	for {
		n := min(len(chars), rconChunk)

		if !writeRcon(c, id, rconResponse, string(chars[:n])) {
			return false
		}

		if chars = chars[n:]; len(chars) == 0 {
			return true
		}
	}
}

// writeRcon sends one RCON packet: its length, ID and type as little-endian
// ints, then the body and two zero bytes.
func writeRcon(c net.Conn, id, typ int32, body string) bool {
	b := make([]byte, 12, 14+len(body))
	binary.LittleEndian.PutUint32(b, uint32(len(body)+10))
	binary.LittleEndian.PutUint32(b[4:], uint32(id))
	binary.LittleEndian.PutUint32(b[8:], uint32(typ))
	b = append(append(b, body...), 0, 0)

	_, err := c.Write(b)

	return err == nil
}

// rconSource is a remote console running a command, like vanilla's
// RconConsoleSource: it may use every command and collects the replies,
// joined without separators like vanilla, for the response.
type rconSource struct {
	s      *Server
	output strings.Builder
}

// Name implements command.Source.
func (r *rconSource) Name() text.Component {
	return text.Text("Rcon")
}

// PermissionLevel implements command.Source.
func (r *rconSource) PermissionLevel() int {
	return command.LevelOwners
}

// Reply implements command.Source.
func (r *rconSource) Reply(msg text.Component) {
	r.output.WriteString(msg.PlainText())
}

// AcceptsSuccess implements command.Source.
func (r *rconSource) AcceptsSuccess() bool {
	return true
}

// InformsAdmins implements command.Source: operators see what remote
// consoles did while rcon.broadcast_to_ops is on.
func (r *rconSource) InformsAdmins() bool {
	return r.s.conf.Rcon.BroadcastToOps
}
