package server

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"
	"unicode/utf8"

	"main/src/version"
)

// GameSpy4 query packet types.
const (
	queryStat      = 0
	queryHandshake = 9
)

const (
	// queryBufferSize is the largest query packet read, like vanilla.
	queryBufferSize = 1460

	// queryFullStatSize is the length of a request for the full status.
	queryFullStatSize = 15

	// queryChallengeLifetime is how long a challenge token stays valid, and
	// how often expired ones are dropped.
	queryChallengeLifetime = 30 * time.Second

	// queryRulesLifetime is how long a full status is reused.
	queryRulesLifetime = 5 * time.Second
)

// queryServer answers GameSpy4 status queries over UDP, like vanilla's
// QueryThreadGs4: a client first asks for a challenge token, then sends it
// back with a request for the basic or the full status.
type queryServer struct {
	mu   sync.Mutex
	conn net.PacketConn

	// challenges holds the token handed to each address with the session ID
	// it asked with.
	challenges map[string]queryChallenge
	lastPrune  time.Time

	// rules is the last full status, reused for a while like vanilla.
	rules     []byte
	rulesTime time.Time
}

type queryChallenge struct {
	issued  time.Time
	session []byte
	token   int32
}

// startQuery starts answering queries if they are enabled. Like vanilla, a
// listener that can't start is logged and left off.
func (s *Server) startQuery() {
	if !s.conf.Query.Enabled {
		return
	}

	conn, err := net.ListenPacket("udp", net.JoinHostPort(s.conf.Host, fmt.Sprint(s.conf.Query.Port)))

	if err != nil {
		s.log.Warn("Unable to start the query listener", "error", err)
		return
	}

	s.query.mu.Lock()
	s.query.conn, s.query.challenges, s.query.lastPrune = conn, make(map[string]queryChallenge), time.Now()
	s.query.mu.Unlock()

	s.log.Info("Query running", "address", conn.LocalAddr().String())

	hostIP := s.queryHostIP()

	s.wg.Go(func() {
		buf := make([]byte, queryBufferSize)

		for {
			n, addr, err := conn.ReadFrom(buf)

			if err != nil {
				return
			}

			if reply := s.answerQuery(buf[:n], addr.String(), hostIP, time.Now()); reply != nil {
				_, _ = conn.WriteTo(reply, addr)
			}
		}
	})
}

// close stops answering queries.
func (q *queryServer) close() {
	q.mu.Lock()
	defer q.mu.Unlock()

	if q.conn != nil {
		q.conn.Close()
	}
}

// queryHostIP returns the address the full status reports: the configured
// host, or this machine's address when the server listens on every one, like
// vanilla.
func (s *Server) queryHostIP() string {
	if s.conf.Host != "" && s.conf.Host != "0.0.0.0" {
		return s.conf.Host
	}

	if name, err := os.Hostname(); err == nil {
		if addrs, err := net.LookupHost(name); err == nil && len(addrs) > 0 {
			return addrs[0]
		}
	}

	s.log.Warn("Unable to determine the local host IP, set host in the configuration")

	return "0.0.0.0"
}

// answerQuery returns the answer to a query packet from an address, or nil
// for packets that get none.
func (s *Server) answerQuery(data []byte, addr, hostIP string, now time.Time) []byte {
	q := &s.query
	q.mu.Lock()
	defer q.mu.Unlock()

	if now.Sub(q.lastPrune) >= queryChallengeLifetime {
		q.lastPrune = now

		for a, c := range q.challenges {
			if now.Sub(c.issued) >= queryChallengeLifetime {
				delete(q.challenges, a)
			}
		}
	}

	if len(data) < 3 || data[0] != 0xFE || data[1] != 0xFD {
		return nil
	}

	switch data[2] {
	case queryHandshake:
		if len(data) < 7 {
			return nil
		}

		c := queryChallenge{issued: now, session: bytes.Clone(data[3:7]), token: rand.Int32N(1 << 24)}
		q.challenges[addr] = c

		// Like vanilla, the session ID is echoed as text.
		return fmt.Appendf(nil, "\t%s%d\x00", javaString(c.session), c.token)
	case queryStat:
		c, ok := q.challenges[addr]

		if !ok || len(data) < 11 || int32(binary.BigEndian.Uint32(data[7:11])) != c.token {
			return nil
		}

		if len(data) == queryFullStatSize {
			return s.queryRules(c.session, hostIP, now)
		}

		return s.queryBasicStat(c.session, hostIP)
	}

	return nil
}

// queryBasicStat returns the basic status: the MOTD, game type, world name,
// player counts, port and address.
func (s *Server) queryBasicStat(session []byte, hostIP string) []byte {
	var b bytes.Buffer

	b.WriteByte(queryStat)
	b.Write(session)

	for _, v := range []string{s.conf.Motd, "SMP", s.worldName(), strconv.Itoa(s.playerCount()), strconv.Itoa(s.conf.MaxPlayers)} {
		writeQueryString(&b, v)
	}

	_ = binary.Write(&b, binary.LittleEndian, s.conf.Port)
	writeQueryString(&b, hostIP)

	return b.Bytes()
}

// queryRules returns the full status: the server's settings as key and
// value pairs, then every online player's name. It is reused for a few
// seconds, like vanilla, with only the session ID changed.
func (s *Server) queryRules(session []byte, hostIP string, now time.Time) []byte {
	q := &s.query

	if q.rules != nil && now.Sub(q.rulesTime) < queryRulesLifetime {
		out := bytes.Clone(q.rules)
		copy(out[1:5], session)

		return out
	}

	var b bytes.Buffer

	b.WriteByte(queryStat)
	b.Write(session)
	writeQueryString(&b, "splitnum")
	b.Write([]byte{0x80, 0})

	for _, kv := range [][2]string{
		{"hostname", s.conf.Motd},
		{"gametype", "SMP"},
		{"game_id", "MINECRAFT"},
		{"version", version.Name},
		{"plugins", ""},
		{"map", s.worldName()},
		{"numplayers", strconv.Itoa(s.playerCount())},
		{"maxplayers", strconv.Itoa(s.conf.MaxPlayers)},
		{"hostport", strconv.Itoa(int(s.conf.Port))},
		{"hostip", hostIP},
	} {
		writeQueryString(&b, kv[0])
		writeQueryString(&b, kv[1])
	}

	b.Write([]byte{0, 1})
	writeQueryString(&b, "player_")
	b.WriteByte(0)

	for _, p := range s.onlinePlayers() {
		writeQueryString(&b, p.Profile.Name)
	}

	b.WriteByte(0)

	q.rules, q.rulesTime = b.Bytes(), now

	return bytes.Clone(q.rules)
}

// worldName returns the name of the world's folder, which vanilla reports
// as its level name.
func (s *Server) worldName() string {
	return filepath.Base(s.conf.World.Directory)
}

// writeQueryString writes a string followed by a zero byte.
func writeQueryString(b *bytes.Buffer, v string) {
	b.WriteString(v)
	b.WriteByte(0)
}

// javaString decodes bytes as UTF-8 the way Java does, replacing each byte
// that isn't valid with U+FFFD.
func javaString(b []byte) string {
	var out []rune

	for len(b) > 0 {
		r, size := utf8.DecodeRune(b)
		out = append(out, r)
		b = b[size:]
	}

	return string(out)
}
