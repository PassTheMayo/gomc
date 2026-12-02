package server

import (
	"main/src/attribute"
	"main/src/item"
	"main/src/packet"
)

// registerAttackStrength charges players' attacks, like vanilla's attack
// strength ticker: it grows every tick, and starts over when the player
// punches, attacks or takes a different item in its main hand.
func (s *Server) registerAttackStrength() {
	on(&s.router, func(p *Player, _ *packet.Punch) {
		p.mu.Lock()
		p.attackStrength = 0
		p.mu.Unlock()
	})

	s.ticks.every(1, func(t *tick) {
		for _, p := range t.players {
			p.mu.Lock()
			p.attackStrength++

			if held := p.inventory.MainHand(); !item.Equal(p.lastMainHand, held) {
				if itemOf(p.lastMainHand) != itemOf(held) {
					p.attackStrength = 0
				}

				p.lastMainHand = held
			}

			p.mu.Unlock()
		}
	})
}

// attackStrengthScale returns how charged the player's attack is, from 0 to
// 1, adjust ticks from now, like vanilla's getAttackStrengthScale: a full
// charge takes 20 ticks over the attack speed. The caller holds p.mu.
func (p *Player) attackStrengthScale(adjust float32) float32 {
	delay := float32(1 / p.attributes.Value(attribute.AttackSpeed) * 20)

	return max(0, min((float32(p.attackStrength)+adjust)/delay, 1))
}

// itemOf returns a stack's item, with every empty stack holding air.
func itemOf(s item.Stack) int32 {
	if s.IsEmpty() {
		return 0
	}

	return s.Item
}
