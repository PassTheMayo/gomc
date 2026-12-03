package server

import (
	"fmt"
	"sync/atomic"
	"time"

	"main/src/command"
	"main/src/packet"
	"main/src/text"
	"main/src/uuid"
)

// registerReconfiguration adds vanilla's /debugconfig, which sends a
// player's client back to the configuration phase and lets it return, as
// vanilla development builds do: /debugconfig config <target> sends it there,
// where it waits, out of the world, until /debugconfig unconfig <target>
// with its UUID.
func (s *Server) registerReconfiguration() {
	s.commands.Register(command.Literal("debugconfig",
		command.Literal("config", command.Player("target").Executes(func(ctx *command.Context) {
			target := s.playerByName(ctx.String("target"))

			if target == nil {
				ctx.Fail(text.Translatable("argument.entity.notfound.player"))
				return
			}

			if target.session.switchToConfig() {
				ctx.Success(text.Text(fmt.Sprintf("Switched player %s(%s) to config mode", target.Profile.Name, target.Profile.ID)), false)
			}
		})),
		command.Literal("unconfig", command.UUID("target").Executes(func(ctx *command.Context) {
			sess := s.waitingInConfiguration(ctx.UUID("target"))

			if sess == nil {
				ctx.Fail(text.Text("Can't find player to unconfig"))
				return
			}

			sess.returnToWorld()
		})),
	), command.LevelAdmins)
}

// switchToConfig sends the client back to the configuration phase, like
// vanilla's switchToConfig. Packets the game still sends the player are
// dropped from now on, and the player leaves the world once the client
// acknowledges. It reports false if the client wasn't in play.
func (s *session) switchToConfig() bool {
	s.tableMu.Lock()
	defer s.tableMu.Unlock()

	if s.state.Load() != statePlay || !s.reconfiguring.CompareAndSwap(false, true) {
		return false
	}

	start := &packet.StartConfiguration{}
	id, _ := s.outbound.Lookup(start)

	s.enqueue(outgoing{frames: []frame{{id: id, payload: packet.Encode(start)}}})
	s.outbound = packet.ConfigurationClientbound

	return true
}

// waitingInConfiguration returns the session of a player whose client the
// server sent back to the configuration phase, or nil.
func (s *Server) waitingInConfiguration(id uuid.UUID) *session {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for sess := range s.conns {
		// The state is read first: the profile is set before it changes.
		if sess.state.Load() == stateConfiguration && sess.reconfiguring.Load() && sess.profile.ID == id {
			return sess
		}
	}

	return nil
}

// returnToWorld lets a client waiting in the configuration phase return to
// play, like vanilla's returnToWorld: the server finishes configuring, and
// the player joins the world again once the client does too.
func (s *session) returnToWorld() {
	if s.finishing.CompareAndSwap(false, true) {
		s.send(&packet.FinishConfiguration{})
	}
}

// waitInConfiguration keeps a client the server sent back to the
// configuration phase there, with keep-alives, until it may return to play.
// It reports false if the connection ended first.
func (s *session) waitInConfiguration() bool {
	done := make(chan struct{})
	defer close(done)

	var pending atomic.Int64

	go s.keepAliveInConfiguration(done, &pending)

	for {
		_ = s.conn.SetReadDeadline(time.Now().Add(readTimeout))

		p, err := s.read(true)

		if err != nil {
			return false
		}

		switch p := p.(type) {
		case *packet.KeepAlive:
			pending.CompareAndSwap(p.ID, 0)
		case *packet.ClientInformation:
			s.clientInfo = *p
		case *packet.CookieResponse:
			s.disconnect(unexpectedQueryResponse)
			return false
		case *packet.FinishConfiguration:
			if !s.finishing.CompareAndSwap(true, false) {
				s.disconnect(text.Translatable("multiplayer.disconnect.configuration_error"))
				return false
			}

			return s.enterPlay()
		}
	}
}

// keepAliveInConfiguration pings a client waiting in the configuration
// phase and disconnects it if a ping goes unanswered until the next, like
// vanilla's keepConnectionAlive.
func (s *session) keepAliveInConfiguration(done <-chan struct{}, pending *atomic.Int64) {
	ticker := time.NewTicker(keepAliveInterval)
	defer ticker.Stop()

	for {
		select {
		case <-done:
			return
		case <-s.closed:
			return
		case now := <-ticker.C:
			if pending.Load() != 0 {
				s.disconnect(text.Translatable("disconnect.timeout"))
				return
			}

			id := now.UnixMilli()
			pending.Store(id)
			s.send(&packet.KeepAlive{ID: id})
		}
	}
}
