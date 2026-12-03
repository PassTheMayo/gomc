package server

import (
	"maps"
	"slices"

	"main/src/text"
)

// rateLimitInterval is how often, in ticks, the rate limit looks at how
// many packets each client sent.
const rateLimitInterval = 20

// registerRateLimit kicks clients that send more packets a second than
// rate_limit allows, averaged over the last seconds, like vanilla's
// RateKickingConnection. A rate_limit of 0 allows any number.
func (s *Server) registerRateLimit() {
	if s.conf.RateLimit <= 0 {
		return
	}

	limit := float32(s.conf.RateLimit)

	s.ticks.every(rateLimitInterval, func(*tick) {
		s.mu.RLock()
		sessions := slices.Collect(maps.Keys(s.conns))
		s.mu.RUnlock()

		for _, sess := range sessions {
			sess.limitRate(limit)
		}
	})
}

// limitRate adds the packets received since it last ran to the session's
// average, which weighs the earlier average three times as much, and kicks
// the client once that exceeds the limit.
func (s *session) limitRate(limit float32) {
	received := float32(s.received.Swap(0))
	exceeded := s.receiveRate > limit
	s.receiveRate = received + 0.75*(s.receiveRate-received)

	if !exceeded && s.receiveRate > limit {
		s.log.Warn("Player exceeded rate-limit", "packets_per_second", s.receiveRate)
		s.disconnect(text.Translatable("disconnect.exceeded_packet_rate"))
	}
}
