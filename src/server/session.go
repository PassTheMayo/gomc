package server

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"main/src/conn"
	"main/src/packet"
	"main/src/profile"
	"main/src/text"
)

// Connection states.
const (
	stateHandshake int32 = iota
	stateStatus
	stateLogin
	stateConfiguration
	statePlay
)

const (
	// handshakeTimeout bounds how long a connection may take to log in.
	handshakeTimeout = 30 * time.Second

	// readTimeout disconnects clients that stop sending packets in play,
	// which they never do while connected because of keep-alives.
	readTimeout = 60 * time.Second

	// sendQueueSize is how many packets may wait for a slow client before it
	// is disconnected.
	sendQueueSize = 4096

	// disconnectFlushTimeout bounds how long a session waits for the packets
	// before its disconnect message to be written once it ended.
	disconnectFlushTimeout = 5 * time.Second
)

// frame is an encoded packet waiting to be written.
type frame struct {
	id      int32
	payload []byte
}

// outgoing is what the send queue writes next: packets, written together,
// or the order to close the connection once everything before it is written.
type outgoing struct {
	frames []frame
	close  bool
}

// session is one client connection, from handshake to disconnect.
type session struct {
	srv  *Server
	conn *conn.Conn
	log  *slog.Logger

	// addr is the client's IP address, or the one a proxy forwarded.
	addr string

	state    atomic.Int32
	tableMu  sync.RWMutex
	inbound  *packet.Table
	outbound *packet.Table

	queue         chan outgoing
	queued        atomic.Bool
	disconnecting atomic.Bool
	closed        chan struct{}
	closeOnce     sync.Once

	// received counts the packets read since the rate limit last looked,
	// and receiveRate is their average per second, which the rate limit
	// alone uses.
	received    atomic.Int32
	receiveRate float32

	// reconfiguring is set while the client goes back to the configuration
	// phase, from the moment it is told to until it is back in play, and
	// finishing once the server let it return to play.
	reconfiguring atomic.Bool
	finishing     atomic.Bool

	profile    profile.GameProfile
	clientInfo packet.ClientInformation

	// player is the session's player while it is in the world.
	player atomic.Pointer[Player]
}

func newSession(srv *Server, raw net.Conn) *session {
	s := &session{
		srv:     srv,
		conn:    conn.New(raw),
		log:     srv.log.With("remote", raw.RemoteAddr().String()),
		addr:    hostOf(raw.RemoteAddr()),
		inbound: packet.HandshakeServerbound,
		closed:  make(chan struct{}),
	}

	return s
}

// hostOf returns the IP address of a network address.
func hostOf(addr net.Addr) string {
	host, _, err := net.SplitHostPort(addr.String())

	if err != nil {
		return addr.String()
	}

	return host
}

// setState switches the packet tables used for reading and writing.
func (s *session) setState(state int32, inbound, outbound *packet.Table) {
	s.tableMu.Lock()
	s.inbound, s.outbound = inbound, outbound
	s.tableMu.Unlock()

	s.state.Store(state)
}

func (s *session) run() {
	defer s.finish()

	_ = s.conn.SetReadDeadline(time.Now().Add(handshakeTimeout))

	if s.legacyPing() {
		return
	}

	intent, err := s.handshake()

	if err != nil {
		s.log.Debug("Handshake failed", "error", err)
		return
	}

	switch intent {
	case packet.IntentStatus:
		s.status()
	case packet.IntentLogin, packet.IntentTransfer:
		if !s.login() {
			return
		}

		// A client returns to the configuration phase when the server sends
		// it back, then plays again.
		for s.configure() {
			if !s.play() {
				return
			}
		}
	}
}

// read returns the next packet known to the current state. Unknown packets
// are skipped when skipUnknown is set, which lets the server ignore the many
// play packets it does not implement.
func (s *session) read(skipUnknown bool) (packet.Packet, error) {
	for {
		id, payload, err := s.conn.ReadPacket()

		if err != nil {
			return nil, err
		}

		s.received.Add(1)

		s.tableMu.RLock()
		inbound := s.inbound
		s.tableMu.RUnlock()

		p, err := inbound.Decode(id, payload)

		if errors.Is(err, packet.ErrUnknownPacket) && skipUnknown {
			continue
		}

		return p, err
	}
}

// send writes a packet using the table of the current state. Once the session
// is in the play state packets are queued and written by a separate goroutine,
// so game logic never blocks on a slow client.
func (s *session) send(p packet.Packet) {
	s.sendFrames([]packet.Packet{p})
}

// sendBundle sends packets the client applies together, between bundle
// delimiters, which only exist in play. They are written in one go, so
// nothing sent at the same time gets between them.
func (s *session) sendBundle(pks []packet.Packet) {
	for len(pks) > 0 {
		n := min(len(pks), packet.MaxBundleSize)
		bundle := make([]packet.Packet, 0, n+2)
		bundle = append(bundle, &packet.BundleDelimiter{})
		bundle = append(bundle, pks[:n]...)
		bundle = append(bundle, &packet.BundleDelimiter{})

		s.sendFrames(bundle)
		pks = pks[n:]
	}
}

// sendFrames encodes packets with the current state's table and writes or
// queues them together. The table can't change while they are encoded and
// queued, so a packet never reaches the client after it switched states.
func (s *session) sendFrames(pks []packet.Packet) {
	s.tableMu.RLock()
	defer s.tableMu.RUnlock()

	frames := make([]frame, 0, len(pks))

	for _, p := range pks {
		id, ok := s.outbound.Lookup(p)

		if !ok {
			// The game may still send to a player whose client is going
			// back to the configuration phase. Those packets are stale.
			if s.reconfiguring.Load() && packet.PlayClientbound.Has(p) {
				return
			}

			panic(fmt.Sprintf("packet: %T is not part of the current state", p))
		}

		frames = append(frames, frame{id: id, payload: packet.Encode(p)})
	}

	if s.queued.Load() {
		s.enqueue(outgoing{frames: frames})
		return
	}

	for _, f := range frames {
		if err := s.conn.WritePacket(f.id, f.payload); err != nil {
			s.close()
			return
		}
	}
}

func (s *session) enqueue(o outgoing) {
	select {
	case <-s.closed:
	case s.queue <- o:
	default:
		s.log.Warn("Disconnecting client that cannot keep up with outgoing packets")
		s.close()
	}
}

// startQueue switches the session to asynchronous writes, which it keeps
// from its first play state on.
func (s *session) startQueue() {
	if s.queued.Load() {
		return
	}

	s.queue = make(chan outgoing, sendQueueSize)
	s.queued.Store(true)

	go func() {
		for {
			select {
			case <-s.closed:
				return
			case o := <-s.queue:
				if o.close {
					s.close()
					return
				}

				for _, f := range o.frames {
					if err := s.conn.WritePacket(f.id, f.payload); err != nil {
						s.close()
						return
					}
				}
			}
		}
	}()
}

// disconnect tells the client why it is being disconnected, then closes the
// connection once the message has been written.
func (s *session) disconnect(reason text.Component) {
	s.log.Info("Disconnecting client", "reason", reason.PlainText())

	switch s.state.Load() {
	case stateLogin:
		s.send(&packet.LoginDisconnect{Reason: reason})
	case stateConfiguration, statePlay:
		s.send(&packet.Disconnect{Reason: reason})
	}

	if s.queued.Load() {
		s.disconnecting.Store(true)
		s.enqueue(outgoing{close: true})
	} else {
		s.close()
	}
}

// finish closes the connection once the session ended. A disconnect message
// still waiting in the send queue is written first, as the queue closes the
// connection after it.
func (s *session) finish() {
	if s.queued.Load() && s.disconnecting.Load() {
		select {
		case <-s.closed:
		case <-time.After(disconnectFlushTimeout):
		}
	}

	s.close()
}

func (s *session) close() {
	s.closeOnce.Do(func() {
		close(s.closed)
		s.conn.Close()
	})
}
