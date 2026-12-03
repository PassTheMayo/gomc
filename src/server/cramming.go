package server

import (
	"math/rand/v2"

	"main/src/damage"
	"main/src/gamerule"
	"main/src/packet"
)

// crammingDamage is what being crammed in with too many others deals, and
// crammingOdds the one in how many ticks it does.
const (
	crammingDamage = 6
	crammingOdds   = 4
)

// registerCramming hurts players squeezed in with more others than the
// max_entity_cramming game rule allows, like vanilla's
// LivingEntity.pushEntities. Spectators neither count nor get hurt.
func (s *Server) registerCramming() {
	s.ticks.every(1, func(t *tick) {
		limit := s.rules.Get(gamerule.MaxEntityCramming)

		if limit <= 0 || len(t.players) <= int(limit) {
			return
		}

		for _, p := range t.players {
			if p.GameMode() == packet.GameModeSpectator {
				continue
			}

			box, crammed := p.snapshot().box(), int32(0)

			for _, other := range t.players {
				if other != p && other.GameMode() != packet.GameModeSpectator && box.Intersects(other.snapshot().box()) {
					crammed++
				}
			}

			if crammed > limit-1 && rand.IntN(crammingOdds) == 0 {
				s.hurt(p, damage.Of(damage.Cramming), crammingDamage)
			}
		}
	})
}
