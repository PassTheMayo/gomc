package server

import (
	"slices"
	"time"

	"main/src/packet"
)

// registerDebugSamples lets operators watch the server's tick times in the
// chart of their debug screen, like vanilla's dedicated server tick time
// debug subscription: each tick, players who asked for it are sent how long
// the tick took.
func (s *Server) registerDebugSamples() {
	on(&s.router, func(p *Player, pk *packet.DebugSubscriptionRequest) {
		p.tickTimesWanted.Store(slices.Contains(pk.Subscriptions, packet.DebugSubscriptionTickTime))
	})
}

// sendTickSample sends the time the last tick took to the operators
// watching tick times: all of it, the part the game took and the part spent
// waiting for the next tick, in nanoseconds. Packets are handled as they
// arrive rather than between ticks, so no time goes to running them.
func (s *Server) sendTickSample(full, work, idle time.Duration) {
	var sample *packet.DebugSample

	for _, p := range s.joinedPlayers() {
		if !p.tickTimesWanted.Load() || !s.isOperator(p.Profile.Name) {
			continue
		}

		if sample == nil {
			sample = &packet.DebugSample{Sample: []int64{int64(full), int64(work), 0, int64(idle)}, Type: packet.DebugSampleTickTime}
		}

		p.Send(sample)
	}
}
