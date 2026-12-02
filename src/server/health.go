package server

import (
	"math"

	"main/src/damage"
	"main/src/difficulty"
	"main/src/packet"
	"main/src/physics"
	"main/src/text"
)

// maxHealth is a player's health without modifiers: ten hearts.
const maxHealth = 20

// hurtSounds holds the sound a hurt player makes, by the effects of the
// damage type.
var hurtSounds = map[string]string{
	"hurt":     "minecraft:entity.player.hurt",
	"thorns":   "minecraft:entity.player.hurt",
	"drowning": "minecraft:entity.player.hurt_drown",
	"burning":  "minecraft:entity.player.hurt_on_fire",
	"poking":   "minecraft:entity.player.hurt_sweet_berry_bush",
	"freezing": "minecraft:entity.player.hurt_freeze",
}

// vitals is what a client was last told about its health and hunger. Like
// vanilla, saturation is only resent when it runs out or comes back, since
// the client only shows whether there is any.
type vitals struct {
	health         float32
	food           int32
	saturationZero bool
	sent           bool
}

// registerHealth runs the cooldown after each hit and the death animation,
// and keeps players' health and hunger bars up to date.
func (s *Server) registerHealth() {
	s.ticks.every(1, func(t *tick) {
		for _, p := range t.players {
			s.tickHealth(p)
		}
	})
}

// tickHealth advances a player's health by a tick and sends its health and
// hunger if they changed. Others see a dead player vanish in a puff of smoke
// once its death animation ends.
func (s *Server) tickHealth(p *Player) {
	p.mu.Lock()
	animationEnded := p.health.Tick()
	p.combat.Recheck(s.gameTime.Load(), !p.health.Dead())
	current := vitals{health: p.health.Current, food: p.food.Level, saturationZero: p.food.Saturation == 0, sent: true}
	changed := current != p.sentVitals
	p.sentVitals = current
	saturation := p.food.Saturation
	p.mu.Unlock()

	if animationEnded {
		s.entities.SendToViewers(p.EntityID, &packet.EntityEvent{EntityID: p.EntityID, Event: packet.EntityEventPoof})
	}

	if changed {
		p.Send(&packet.SetHealth{Health: current.health, Food: current.food, Saturation: saturation})
	}
}

// hurt deals damage to a player like vanilla's Player.hurtServer and reports
// whether it took any. Players still loading the world, the dead, and
// creative and spectator players, unless the damage bypasses invulnerability,
// take none, and for a while after a hit only harder damage gets through.
// Everyone who sees the player sees it flinch; others hear it, as its own
// client plays the sound. Players whose health runs out die.
func (s *Server) hurt(p *Player, source damage.Source, amount float32) bool {
	snap := p.snapshot()
	inWater := s.touchingFluid(snap.box(), false)
	invulnerable := isInvulnerable(p.GameMode())

	if source.ScalesWithDifficulty() {
		amount = scaleByDifficulty(amount, s.difficulty)
	}

	if math.IsNaN(float64(amount)) || math.IsInf(float64(amount), 0) {
		amount = math.MaxFloat32
	}

	if amount <= 0 {
		return false
	}

	p.mu.Lock()

	if !p.loaded() || p.health.Dead() || invulnerable && !source.Is(damage.TagBypassesInvulnerability) {
		p.mu.Unlock()
		return false
	}

	taken, full, ok := p.health.Strike(amount, source.Is(damage.TagBypassesCooldown))

	if !ok {
		p.mu.Unlock()
		return false
	}

	// Armor and absorption, which would soften the damage here, don't
	// exist yet.
	if !invulnerable {
		p.food.AddExhaustion(source.Type.Exhaustion)
	}

	location := p.lastClimbable

	if location == "" && inWater {
		location = damage.FallWater
	}

	p.combat.Record(source, taken, location, p.fallDistance, s.gameTime.Load())
	p.health.Damage(taken)
	died := p.health.Dead()

	var message text.Component

	if died {
		message = p.combat.DeathMessage(p.displayName())
	}

	p.mu.Unlock()

	pos := physics.Vec3{X: snap.X, Y: snap.Y, Z: snap.Z}

	if full {
		event := &packet.DamageEvent{EntityID: p.EntityID, DamageType: source.Type.ID}
		s.entities.SendToViewers(p.EntityID, event)
		p.Send(event)
	}

	switch {
	case died:
		if full {
			s.playSound(pos, "minecraft:entity.player.death", packet.SoundSourcePlayers, 1, voicePitch(), p)
		}

		s.die(p, message)
	case full:
		s.playSound(pos, hurtSounds[source.Type.Effects], packet.SoundSourcePlayers, 1, voicePitch(), p)
	}

	return true
}

// scaleByDifficulty scales damage that grows with difficulty: none on
// peaceful, about half on easy and half again on hard.
func scaleByDifficulty(amount float32, d difficulty.Difficulty) float32 {
	switch d {
	case difficulty.Peaceful:
		return 0
	case difficulty.Easy:
		return min(amount/2+1, amount)
	case difficulty.Hard:
		return amount * 3 / 2
	}

	return amount
}
