package server

import (
	"main/src/item"
	"main/src/packet"
)

// registerItemCooldowns takes items off cooldown when their time is up.
func (s *Server) registerItemCooldowns() {
	s.ticks.every(1, func(t *tick) {
		now := s.tickCount.Load()

		for _, p := range t.players {
			p.expireCooldowns(now)
		}
	})
}

// startCooldown puts a cooldown group on cooldown for ticks game ticks from
// now. The client shows it as a sweep over the group's items.
func (p *Player) startCooldown(group string, ticks int32, now int64) {
	p.mu.Lock()

	if p.cooldowns == nil {
		p.cooldowns = make(map[string]int64)
	}

	p.cooldowns[group] = now + int64(ticks)
	p.mu.Unlock()

	p.Send(&packet.Cooldown{Group: group, Ticks: ticks})
}

// onCooldown reports whether a stack's cooldown group is on cooldown. Items
// without a use cooldown form a group of their own.
func (p *Player) onCooldown(stack item.Stack, now int64) bool {
	group := itemRegistry.Entries[stack.Item]

	if cooldown, ok := stack.UseCooldown(); ok {
		group = cooldown.Group
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	end, ok := p.cooldowns[group]

	return ok && end > now
}

// expireCooldowns ends the cooldowns that are over and tells the client.
func (p *Player) expireCooldowns(now int64) {
	p.mu.Lock()
	var ended []string

	for group, end := range p.cooldowns {
		if end <= now {
			delete(p.cooldowns, group)
			ended = append(ended, group)
		}
	}

	p.mu.Unlock()

	for _, group := range ended {
		p.Send(&packet.Cooldown{Group: group})
	}
}
