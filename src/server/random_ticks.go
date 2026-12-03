package server

import (
	"main/src/block"
	"main/src/gamerule"
)

// registerRandomTicks gives random blocks near players random ticks while
// the game runs, random_tick_speed blocks a section each tick, like vanilla:
// leaves far from logs decay this way.
func (s *Server) registerRandomTicks() {
	s.ticks.simulate(func(t *tick) {
		s.changeBlocks(func(level block.Level) {
			picked := s.world.RandomTickBlocks(t.simulatesBlocksIn, int(s.rules.Get(gamerule.RandomTickSpeed)), level.Random())

			for _, b := range picked {
				pos := block.Pos{X: b.X, Y: b.Y, Z: b.Z}

				// An earlier tick may have changed the block meanwhile.
				if state := level.Block(pos); state == b.State {
					block.RandomTick(state, level, pos)
				}
			}
		})
	})
}
