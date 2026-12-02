package server

import (
	"math"
	"math/rand/v2"

	"main/src/attribute"
	"main/src/packet"
	"main/src/physics"
)

// registerVelocity keeps the velocity knockback gives players and how far
// their clients moved in their last tick. The velocity fades like vanilla's
// for entities their clients move, and clients are told the velocity of
// players that took a hit: the hit player is pushed by it, and everyone who
// sees it sees it pushed.
func (s *Server) registerVelocity() {
	s.router.onMove(func(p *Player, m playerMove) {
		p.mu.Lock()
		p.knownMovement = m.to.Sub(m.from)
		p.movedThisTick = true
		p.mu.Unlock()
	})

	// Clients that stood still all tick send no movement.
	on(&s.router, func(p *Player, _ *packet.ClientTickEnd) {
		p.mu.Lock()

		if !p.movedThisTick {
			p.knownMovement = physics.Vec3{}
		}

		p.movedThisTick = false
		p.mu.Unlock()
	})

	s.ticks.every(1, func(t *tick) {
		for _, p := range t.players {
			s.tickVelocity(p)
		}
	})
}

// tickVelocity fades the player's velocity like vanilla's LivingEntity.aiStep
// and sends it if a hit changed it this tick.
func (s *Server) tickVelocity(p *Player) {
	p.mu.Lock()
	v := physics.Vec3{X: p.velocity.X * 0.98, Y: p.velocity.Y * 0.98, Z: p.velocity.Z * 0.98}

	if v.HorizontalLengthSqr() < 9e-6 {
		v.X, v.Z = 0, 0
	}

	if math.Abs(v.Y) < 0.003 {
		v.Y = 0
	}

	p.velocity = v
	sync := p.syncVelocity
	p.syncVelocity = false
	p.mu.Unlock()

	if sync {
		motion := &packet.SetEntityMotion{EntityID: p.EntityID, VX: v.X, VY: v.Y, VZ: v.Z}
		p.Send(motion)
		s.entities.SendToViewers(p.EntityID, motion)
	}
}

// knockback pushes the player away from a horizontal direction, like
// vanilla's LivingEntity.knockback: knockback resistance weakens the push,
// half the player's velocity remains, and players on the ground are also
// thrown up. The caller holds p.mu.
func (p *Player) knockback(strength, x, z float64) {
	strength *= 1 - p.attributes.Value(attribute.KnockbackResistance)

	if strength <= 0 {
		return
	}

	for x*x+z*z < 1e-5 {
		x, z = (rand.Float64()-rand.Float64())*0.01, (rand.Float64()-rand.Float64())*0.01
	}

	length := math.Sqrt(x*x + z*z)
	old := p.velocity
	vy := old.Y

	if p.onGround {
		vy = min(0.4, old.Y/2+strength)
	}

	p.velocity = physics.Vec3{X: old.X/2 - x/length*strength, Y: vy, Z: old.Z/2 - z/length*strength}
}
