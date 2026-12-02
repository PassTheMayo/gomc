package server

import (
	"math"

	"main/src/attribute"
	"main/src/damage"
	"main/src/enchantment"
	"main/src/item"
	"main/src/packet"
	"main/src/physics"
	"main/src/registry"
	"main/src/text"
)

const (
	// attackTolerance is how much further than its reach a player may hit,
	// for latency, like vanilla's.
	attackTolerance = 3

	// sweepReach is how close to the attacker a sweep hurts others.
	sweepReach = 3
)

var (
	itemEntityType = registry.MustGet(registry.EntityType).MustID("minecraft:item")
	swords         = itemTag("minecraft:swords")

	errInvalidAttack = &kickError{reason: text.Translatable("multiplayer.disconnect.invalid_entity_attacked")}
)

// registerAttack lets players hit each other, like vanilla's handleAttack
// and Player.attack.
func (s *Server) registerAttack() {
	onChecked(&s.router, s.handleAttack)
}

// handleAttack attacks the player another hit if it is in reach. Spectators
// and players still loading the world can't attack, and spears, which stab
// instead, don't attack this way. Attacking yourself or a dropped item gets
// a client kicked.
func (s *Server) handleAttack(p *Player, pk *packet.Attack) error {
	if p.GameMode() == packet.GameModeSpectator {
		return nil
	}

	p.mu.Lock()
	ready := p.loaded() && !p.health.Dead()
	held := p.inventory.MainHand()
	p.mu.Unlock()

	if !ready {
		return nil
	}

	if t, ok := s.entities.TypeOf(pk.EntityID); pk.EntityID == p.EntityID || ok && t == itemEntityType {
		return errInvalidAttack
	}

	if target := s.playerByEntityID(pk.EntityID); target != nil && s.inAttackRange(p, target) && !item.PropertiesOf(held.Item).PiercingWeapon {
		s.attack(p, target)
	}

	return nil
}

// inAttackRange reports whether a player can hit another, like vanilla's
// isWithinAttackRange: the target's box must be within the player's entity
// interaction range of its eyes, with a margin for latency. Spears, the only
// items with a reach of their own, stab instead.
func (s *Server) inAttackRange(p, target *Player) bool {
	snap := p.snapshot()

	p.mu.Lock()
	reach := p.attributes.Value(attribute.EntityInteractionRange)
	p.mu.Unlock()

	eyes := physics.Vec3{X: snap.X, Y: snap.Y + snap.eyeHeight(), Z: snap.Z}

	return math.Sqrt(target.snapshot().box().DistanceSqr(eyes)) <= reach+attackTolerance
}

// attack hits a player with the attacker's main hand, like vanilla's
// Player.attack. The attack charge scales the damage; a fully charged hit
// while falling is critical, one while sprinting knocks harder, and one with
// a sword while walking sweeps through those near the target. Enchantments
// like sharpness add damage. A hit that hurts knocks the target back and
// wears out the weapon.
func (s *Server) attack(p, target *Player) {
	snap := p.snapshot()
	pos := physics.Vec3{X: snap.X, Y: snap.Y, Z: snap.Z}
	_, climbing := s.climbing(snap)
	inWater := s.touchingFluid(snap.box(), false)

	p.mu.Lock()
	weapon := p.inventory.MainHand()
	baseDamage := float32(p.attributes.Value(attribute.AttackDamage))
	strength := p.attackStrengthScale(0.5)
	attackKnockback := float32(p.attributes.Value(attribute.AttackKnockback))
	sweepRatio := float32(p.attributes.Value(attribute.SweepingDamageRatio))
	speed := p.attributes.Value(attribute.MovementSpeed)
	falling := p.fallDistance > 0
	moved := p.knownMovement
	p.attackStrength = 0
	p.mu.Unlock()

	source := damage.Attack(damage.PlayerAttack, &damage.Entity{
		ID: p.EntityID, Type: playerEntityType, Name: p.displayName(), Position: pos, Living: true, Player: true, Weapon: weapon,
	})
	hit := enchantment.Hit{Target: playerEntityType, Source: source, Rand: newRand()}
	enchantBonus := strength * (enchantment.ModifyDamage(weapon, hit, baseDamage) - baseDamage)
	baseDamage *= 0.2 + strength*strength*0.8

	if baseDamage <= 0 && enchantBonus <= 0 {
		return
	}

	fullStrength := strength > 0.9
	knockbackHit := snap.Sprinting && fullStrength

	if knockbackHit {
		s.playSound(pos, "minecraft:entity.player.attack.knockback", packet.SoundSourcePlayers, 1, 1, nil)
	}

	crit := fullStrength && falling && !snap.OnGround && !climbing && !inWater && !snap.Sprinting

	if crit {
		baseDamage *= 1.5
	}

	sweep := fullStrength && !crit && !knockbackHit && snap.OnGround && !weapon.IsEmpty() && swords[weapon.Item] &&
		moved.HorizontalLengthSqr() < math.Pow(speed*2.5, 2)

	healthBefore := target.snapshot().Health

	target.mu.Lock()
	velocityBefore := target.velocity
	target.mu.Unlock()

	if !s.hurt(target, source, baseDamage+enchantBonus) {
		s.playSound(pos, "minecraft:entity.player.attack.nodamage", packet.SoundSourcePlayers, 1, 1, nil)
		return
	}

	knockback := enchantment.ModifyKnockback(weapon, hit, attackKnockback) / 2

	if knockbackHit {
		knockback += 0.5
	}

	s.extraKnockback(p, target, float64(knockback), snap.Yaw, velocityBefore)

	if sweep {
		s.sweep(p, target, weapon, 1+sweepRatio*baseDamage, strength, source, snap)
	}

	s.attackEffects(p, target, pos, crit, sweep, fullStrength, enchantBonus)

	if wearPerHit := item.PropertiesOf(weapon.Item).WeaponDamage; wearPerHit > 0 {
		s.wearOutEquipment(p, item.SlotMainHand, wearPerHit)
	}

	s.showDamageDealt(target, healthBefore)
	p.exhaust(0.1)
}

// extraKnockback knocks the target of an attack further the way the
// attacker faces, like vanilla's causeExtraKnockback, which slows the
// attacker and stops it sprinting. A target that the hit itself knocked
// back is told its velocity at once, and the server forgets the velocity
// again, since the target's client moves it.
func (s *Server) extraKnockback(p, target *Player, strength float64, yaw float32, velocityBefore physics.Vec3) {
	if strength > 0 {
		rad := float64(yaw) * math.Pi / 180

		target.mu.Lock()
		target.knockback(strength, math.Sin(rad), -math.Cos(rad))
		target.mu.Unlock()

		p.mu.Lock()
		p.velocity.X, p.velocity.Z = p.velocity.X*0.6, p.velocity.Z*0.6
		p.mu.Unlock()

		p.setSprinting(false)
	}

	target.mu.Lock()
	sync, v := target.syncVelocity, target.velocity

	if sync {
		target.syncVelocity = false
		target.velocity = velocityBefore
	}

	target.mu.Unlock()

	if sync {
		target.Send(&packet.SetEntityMotion{EntityID: target.EntityID, VX: v.X, VY: v.Y, VZ: v.Z})
	}
}

// sweep hurts the other players near the target of a sweeping attack and
// knocks them back, like vanilla's doSweepAttack, with sweepDamage raised by
// the weapon's enchantments and scaled by the attack's charge. Everyone near
// hears the sweep and sees it pass in front of the attacker.
func (s *Server) sweep(p, target *Player, weapon item.Stack, sweepDamage, strength float32, source damage.Source, snap snapshot) {
	pos := physics.Vec3{X: snap.X, Y: snap.Y, Z: snap.Z}
	rad := float64(snap.Yaw) * math.Pi / 180
	sin, cos := math.Sin(rad), math.Cos(rad)
	area := target.snapshot().box().Inflate(1, 0.25, 1)

	s.playSound(pos, "minecraft:entity.player.attack.sweep", packet.SoundSourcePlayers, 1, 1, nil)

	for _, other := range s.joinedPlayers() {
		o := other.snapshot()

		if other == p || other == target || other.GameMode() == packet.GameModeSpectator || !area.Intersects(o.box()) ||
			pos.Sub(physics.Vec3{X: o.X, Y: o.Y, Z: o.Z}).LengthSqr() >= sweepReach*sweepReach {
			continue
		}

		hit := enchantment.Hit{Target: playerEntityType, Source: source, Rand: newRand()}

		if s.hurt(other, source, enchantment.ModifyDamage(weapon, hit, sweepDamage)*strength) {
			other.mu.Lock()
			other.knockback(0.4, sin, -cos)
			other.mu.Unlock()
		}
	}

	s.sendParticles(&packet.LevelParticles{
		Particle: sweepAttackParticle,
		X:        snap.X - sin,
		Y:        snap.Y + snap.box().Height()/2,
		Z:        snap.Z + cos,
		Spread:   [3]float32{float32(-sin), 0, float32(cos)},
	})
}

// attackEffects plays the sounds of a hit that hurt, and shows critical hits
// and enchanted hits with particles on the target, like vanilla's
// attackVisualEffects.
func (s *Server) attackEffects(p, target *Player, pos physics.Vec3, crit, sweep, fullStrength bool, enchantBonus float32) {
	if crit {
		s.playSound(pos, "minecraft:entity.player.attack.crit", packet.SoundSourcePlayers, 1, 1, nil)
		s.animateFrom(p, target, packet.AnimateCriticalHit)
	}

	if !crit && !sweep {
		sound := "minecraft:entity.player.attack.weak"

		if fullStrength {
			sound = "minecraft:entity.player.attack.strong"
		}

		s.playSound(pos, sound, packet.SoundSourcePlayers, 1, 1, nil)
	}

	if enchantBonus > 0 {
		s.animateFrom(p, target, packet.AnimateMagicCriticalHit)
	}
}

// animateFrom plays an animation on an attack's target for the attacker and
// everyone who sees it.
func (s *Server) animateFrom(p, target *Player, animation uint8) {
	animate := &packet.Animate{EntityID: target.EntityID, Animation: animation}
	s.entities.SendToViewers(p.EntityID, animate)
	p.Send(animate)
}

// showDamageDealt shows dark hearts rising from a player that lost more than
// a heart to an attack, one for every two points lost, like vanilla's
// damageStatsAndHearts.
func (s *Server) showDamageDealt(target *Player, healthBefore float32) {
	snap := target.snapshot()
	dealt := healthBefore - snap.Health

	if dealt <= 2 {
		return
	}

	s.sendParticles(&packet.LevelParticles{
		Particle: damageIndicatorParticle,
		X:        snap.X,
		Y:        snap.Y + snap.box().Height()/2,
		Z:        snap.Z,
		Spread:   [3]float32{0.1, 0, 0.1},
		Speed:    0.2,
		Count:    int32(float64(dealt) * 0.5),
	})
}
