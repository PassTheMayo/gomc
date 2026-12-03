package server

import (
	"math"

	"main/src/damage"
	"main/src/difficulty"
	"main/src/gamerule"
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

// killCreditTicks is how long a player remembers the player that last hurt
// it, to credit its death to.
const killCreditTicks = 100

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
	p.combat.Recheck(s.tickCount.Load(), !p.health.Dead())

	if p.lastHurtByMemory > 0 {
		p.lastHurtByMemory--
	} else {
		p.lastHurtBy = 0
	}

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

// hurt deals damage to a player like vanilla's LivingEntity.hurtServer and
// reports whether it took any. Players still loading the world, the dead,
// and creative and spectator players, unless the damage bypasses
// invulnerability, take none, and for a while after a hit only harder damage
// gets through. Armor and protection enchantments soften the damage, wearing
// the armor out. Everyone who sees the player sees it flinch; others hear
// it, as its own client plays the sound. A hit from an attacker knocks the
// player back. Players whose health runs out die.
func (s *Server) hurt(p *Player, source damage.Source, amount float32) bool {
	snap := p.snapshot()
	inWater := s.touchingFluid(snap.box(), false)
	invulnerable := isInvulnerable(p.GameMode())

	if source.ScalesWithDifficulty() {
		amount = scaleByDifficulty(amount, s.currentDifficulty())
	}

	if math.IsNaN(float64(amount)) || math.IsInf(float64(amount), 0) {
		amount = math.MaxFloat32
	}

	if amount <= 0 {
		return false
	}

	p.mu.Lock()

	if !p.loaded() || p.health.Dead() || invulnerable && !source.Is(damage.TagBypassesInvulnerability) || !s.canHurt(source) {
		p.mu.Unlock()
		return false
	}

	taken, full, ok := p.health.Strike(amount, source.Is(damage.TagBypassesCooldown))

	if !ok {
		p.mu.Unlock()
		return false
	}

	// Absorption, which would soften the damage further, doesn't exist yet.
	taken, worn := p.absorbDamage(source, taken, newRand())

	if taken > 0 {
		if !invulnerable {
			p.food.AddExhaustion(source.Type.Exhaustion)
		}

		location := p.lastClimbable

		if location == "" && inWater {
			location = damage.FallWater
		}

		p.combat.Record(source, taken, location, p.fallDistance, s.tickCount.Load())
		p.health.Damage(taken)
	}

	if a := source.Attacker; a != nil && a.Player {
		p.lastHurtBy, p.lastHurtByMemory = a.ID, killCreditTicks
	}

	died := p.health.Dead()

	var message text.Component

	if died {
		message = p.combat.DeathMessage(p.displayName(), s.killCredit(p.lastHurtBy))
	}

	// Hits that land knock the player back from where they came from, and its
	// client is told the velocity this leaves it with.
	var x, z float64
	knocked := full && !source.Is(damage.TagNoKnockback)

	if from, ok := source.Position(); ok {
		x, z = from.X-snap.X, from.Z-snap.Z
	}

	if full && !source.Is(damage.TagNoImpact) {
		p.syncVelocity = true
	}

	if knocked {
		p.knockback(0.4, x, z)
	}

	p.mu.Unlock()

	s.announceWear(p, worn)
	pos := physics.Vec3{X: snap.X, Y: snap.Y, Z: snap.Z}

	if full {
		event := &packet.DamageEvent{EntityID: p.EntityID, DamageType: source.Type.ID}

		if source.Attacker != nil {
			event.CauseID = source.Attacker.ID
		}

		if source.Direct != nil {
			event.DirectID = source.Direct.ID
		}

		s.entities.SendToViewers(p.EntityID, event)
		p.Send(event)
	}

	// The camera of a knocked back player tilts away from the hit.
	if knocked {
		p.Send(&packet.HurtAnimation{EntityID: p.EntityID, Yaw: float32(math.Atan2(z, x)*57.2957763671875 - float64(snap.Yaw))})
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

// damageRules holds the game rules that spare players kinds of damage when
// they are off, by the damage type tag they cover.
var damageRules = []struct {
	tag  string
	rule *gamerule.Rule
}{
	{damage.TagIsDrowning, gamerule.DrowningDamage},
	{damage.TagIsFall, gamerule.FallDamage},
	{damage.TagIsFire, gamerule.FireDamage},
	{damage.TagIsFreezing, gamerule.FreezeDamage},
}

// canHurt reports whether the game rules let damage from a source hurt
// players, like vanilla's Player.isInvulnerableTo and canHarmPlayer: the
// damage rules spare players their kind of damage, and with pvp off other
// players can't hurt them.
func (s *Server) canHurt(source damage.Source) bool {
	for _, r := range damageRules {
		if source.Is(r.tag) && !s.rules.Bool(r.rule) {
			return false
		}
	}

	if a := source.Attacker; a != nil && a.Player && !s.rules.Bool(gamerule.PvP) {
		return false
	}

	return true
}

// killCredit describes the player with the entity ID that last hurt a dying
// one, if it is still online, like vanilla's getKillCredit.
func (s *Server) killCredit(id int32) *damage.Entity {
	if id == 0 {
		return nil
	}

	killer := s.playerByEntityID(id)

	if killer == nil {
		return nil
	}

	return &damage.Entity{ID: killer.EntityID, Type: playerEntityType, Name: killer.displayName(), Living: true, Player: true}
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
