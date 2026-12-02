package server

import (
	"math"

	"main/src/block"
	"main/src/damage"
	"main/src/packet"
	"main/src/physics"
)

// safeFallDistance is how far players fall without getting hurt.
const safeFallDistance = 3

// Fences, walls and fence gates reach above their block, so players standing
// on them stand on them rather than on the block below their feet.
var (
	fences     = blockTag("minecraft:fences")
	walls      = blockTag("minecraft:walls")
	fenceGates = blockTag("minecraft:fence_gates")
)

// registerFallDamage hurts players who land after falling more than three
// blocks. Like the vanilla server, it works the fall out from their movement,
// and water, climbing, cobwebs and flying break it.
func (s *Server) registerFallDamage() {
	s.router.onMove(s.trackFall)

	s.ticks.every(1, func(t *tick) {
		for _, p := range t.players {
			s.breakFall(p)
		}
	})
}

// trackFall adds a move's descent to a player's fall, and lands the player
// when it reaches the ground, like vanilla's doCheckFallDamage. Touching
// water breaks a fall, as does water or a ladder or cobweb that a fast move
// passes through, and moving up ends it. The fall ends after the landing, so
// its damage is recorded with how far the player fell and where from.
func (s *Server) trackFall(p *Player, m playerMove) {
	snap := p.snapshot()
	inWater := s.touchingFluid(snap.box(), false)
	crossed := m.to.Sub(m.from).LengthSqr() >= 1 && s.crossesFallResetting(m.from, m.to)
	dy := m.to.Y - m.from.Y

	p.mu.Lock()

	if crossed || inWater {
		p.fallDistance = 0
	} else if dy < 0 {
		p.fallDistance -= dy
	}

	landed := p.fallDistance
	p.mu.Unlock()

	if m.onGround && landed > 0 {
		s.land(p, snap, landed)
	}

	if m.onGround || dy > 0 {
		p.mu.Lock()
		p.fallDistance = 0

		if m.onGround {
			p.lastClimbable = ""
		}

		p.mu.Unlock()
	}
}

// land hurts a player that landed after falling distance blocks, as the
// block it landed on decides: cushioning blocks like hay soften the fall.
// Players who can fly take no fall damage. Others hear the landing; the
// player's own client plays the sound.
func (s *Server) land(p *Player, snap snapshot, distance float64) {
	if canFly(p.GameMode()) {
		return
	}

	fall := block.FallOn(s.landingBlock(snap), distance, snap.Sneaking)
	amount := math.Floor((fall.Distance + 1e-6 - safeFallDistance) * float64(fall.Multiplier))

	if amount <= 0 {
		return
	}

	sound := "minecraft:entity.player.small_fall"

	if amount > 4 {
		sound = "minecraft:entity.player.big_fall"
	}

	s.playSound(physics.Vec3{X: snap.X, Y: snap.Y, Z: snap.Z}, sound, packet.SoundSourcePlayers, 1, 1, p)

	if t, ok := damage.ByName(fall.DamageType); ok {
		s.hurt(p, damage.Of(t), float32(amount))
	}
}

// landingBlock returns the block a player is standing on, like vanilla's
// getOnPosLegacy: the column of the solid block under its feet nearest to
// it, at 0.2 blocks below its feet, unless it stands on a fence, wall or
// fence gate, which reach above their block. Every solid block counts as a
// full cube.
func (s *Server) landingBlock(snap snapshot) block.StateID {
	box := snap.box()
	feet := physics.AABB{Min: physics.Vec3{X: box.Min.X, Y: box.Min.Y - 1e-6, Z: box.Min.Z}, Max: physics.Vec3{X: box.Max.X, Y: box.Min.Y, Z: box.Max.Z}}
	below := [3]int{floor(snap.X), floor(snap.Y - 0.2), floor(snap.Z)}
	support, closest := below, math.Inf(1)

	eachBlockIn(feet, func(x, y, z int) bool {
		st, _ := s.world.Block(x, y, z)
		dx, dy, dz := float64(x)+0.5-snap.X, float64(y)+0.5-snap.Y, float64(z)+0.5-snap.Z

		if d := dx*dx + dy*dy + dz*dz; block.IsSolid(st) && d < closest {
			support, closest = [3]int{x, y, z}, d
		}

		return true
	})

	st, _ := s.world.Block(support[0], support[1], support[2])

	if inTag(fences, st) || inTag(walls, st) || inTag(fenceGates, st) {
		return st
	}

	st, _ = s.world.Block(support[0], below[1], support[2])

	return st
}

// breakFall resets a player's fall where vanilla does every tick: while it
// flies, touches water, climbs or is caught in a cobweb or similar block. In
// lava the fall halves. Climbing also records where a later fall started.
func (s *Server) breakFall(p *Player) {
	snap := p.snapshot()
	location, climbing := "", false

	if p.GameMode() != packet.GameModeSpectator {
		location, climbing = s.climbing(snap)
	}

	reset := snap.Flying || climbing || s.touchingFluid(snap.box(), false) || s.stuck(snap)
	inLava := !reset && s.touchingFluid(snap.box(), true)

	p.mu.Lock()
	defer p.mu.Unlock()

	if climbing {
		p.lastClimbable = location
	}

	switch {
	case reset:
		p.fallDistance = 0
	case inLava:
		p.fallDistance *= 0.5
	}
}
