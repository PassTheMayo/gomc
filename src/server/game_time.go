package server

import (
	"main/src/gamerule"
	"main/src/packet"
	"main/src/registry"
)

// timeSyncTicks is how often the game time is sent to clients.
const timeSyncTicks = 20

var overworldClock = registry.MustGet(registry.WorldClock).MustID("minecraft:overworld")

// registerGameTime advances the game time and the overworld clock while the
// game runs and keeps clients' day cycle in sync. The clock stands still
// while the advance_time game rule is off, like vanilla's
// ServerClockManager.
func (s *Server) registerGameTime() {
	s.router.onJoin(func(p *Player) { p.Send(s.timePacket()) })

	s.ticks.simulate(func(*tick) {
		s.gameTime.Add(1)

		if s.rules.Bool(gamerule.AdvanceTime) {
			s.clock.Add(1)
		}
	})

	s.ticks.every(timeSyncTicks, func(t *tick) {
		update := s.timePacket()

		for _, p := range t.players {
			p.Send(update)
		}
	})
}

// timePacket returns the current game time and overworld clock. A stopped
// clock has a rate of 0, so clients don't move it on between updates.
func (s *Server) timePacket() *packet.SetTime {
	var rate float32

	if s.rules.Bool(gamerule.AdvanceTime) {
		rate = 1
	}

	return &packet.SetTime{GameTime: s.gameTime.Load(), Clocks: []packet.ClockState{{Clock: overworldClock, TotalTicks: s.clock.Load(), Rate: rate}}}
}
