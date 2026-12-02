package server

import "main/src/damage"

const (
	// voidDepth is how far below the bottom of the world the void hurts.
	voidDepth = 64

	// voidDamage is the damage the void deals every tick, even to creative
	// and spectator players.
	voidDamage = 4
)

// registerVoid hurts players who fall out of the world.
func (s *Server) registerVoid() {
	s.ticks.every(1, func(t *tick) {
		for _, p := range t.players {
			if p.snapshot().Y < float64(s.world.Dim.MinY-voidDepth) {
				s.hurt(p, damage.Of(damage.OutOfWorld), voidDamage)
			}
		}
	})
}
