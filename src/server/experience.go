package server

import (
	"main/src/enchantment"
	"main/src/item"
	"main/src/packet"
	"main/src/physics"
)

const (
	// levelUpSoundInterval is how many ticks must pass between two level up
	// sounds of a player.
	levelUpSoundInterval = 100

	soundLevelUp = "minecraft:entity.player.levelup"
)

// registerExperience shows players their experience whenever it changed,
// like vanilla's ServerPlayer.doTick.
func (s *Server) registerExperience() {
	s.ticks.every(1, func(t *tick) {
		for _, p := range t.players {
			p.mu.Lock()
			changed, xp := p.syncExperience, p.experience
			p.syncExperience = false
			p.mu.Unlock()

			if changed {
				p.Send(&packet.SetExperience{Progress: xp.Progress, Level: xp.Level, Total: xp.Total})
			}
		}
	})
}

// giveExperience gives a player experience points, like vanilla's
// giveExperiencePoints: they fill its bar, which wraps over into levels.
// Reaching every fifth level plays a sound, at most every five seconds.
func (s *Server) giveExperience(p *Player, points int32) {
	if points == 0 {
		return
	}

	now := s.tickCount.Load()

	p.mu.Lock()
	before := p.experience.Level
	p.experience.Give(points)
	p.syncExperience = true
	at := physics.Vec3{X: p.x, Y: p.y, Z: p.z}
	volume := float32(0)

	for level := before + 1; level <= p.experience.Level; level++ {
		if level%5 == 0 && p.levelUpTime < now-levelUpSoundInterval {
			volume, p.levelUpTime = min(float32(level)/30, 1), now
			break
		}
	}

	p.mu.Unlock()

	if volume > 0 {
		s.playSound(at, soundLevelUp, packet.SoundSourcePlayers, volume*0.75, 1, nil)
	}
}

// repairWithExperience spends experience points repairing worn items that
// mend with it, like those enchanted with mending, each time one picked at
// random among those the player wears and holds, and returns the points left,
// like vanilla's ExperienceOrb.repairPlayerItems. It runs on the game loop.
func (s *Server) repairWithExperience(p *Player, points int32) int32 {
	for points > 0 {
		p.mu.Lock()

		var worn []item.EquipmentSlot

		for _, slot := range item.PlayerSlots {
			if stack := p.inventory.Equipment(slot); stack.IsDamageable() && stack.Damage() > 0 && enchantment.RepairsWithExperience(stack, slot) {
				worn = append(worn, slot)
			}
		}

		if len(worn) == 0 {
			p.mu.Unlock()
			return points
		}

		slot := worn[s.orbs.rand.IntN(len(worn))]
		stack := p.inventory.Equipment(slot)
		repair := enchantment.RepairWithExperience(stack, points, s.orbs.rand)
		repaired := min(repair, stack.Damage())
		changed := p.inventory.SetEquipment(slot, stack.WithDamage(stack.Damage()-repaired))
		p.mu.Unlock()

		p.sendSlots([]int{changed})

		if repaired <= 0 {
			return 0
		}

		points -= repaired * points / repair
	}

	return 0
}
