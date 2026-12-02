package server

import (
	"math"

	"main/src/packet"
	"main/src/registry"
)

// Particle types the server shows.
var (
	particleTypes           = registry.MustGet(registry.ParticleType)
	damageIndicatorParticle = particleTypes.MustID("minecraft:damage_indicator")
	sweepAttackParticle     = particleTypes.MustID("minecraft:sweep_attack")
)

// particleRange is how far away particles are seen.
const particleRange = 32

// sendParticles shows particles to the players within particleRange of them,
// like vanilla's ServerLevel.sendParticles, measuring from the middle of the
// block each player stands in.
func (s *Server) sendParticles(pk *packet.LevelParticles) {
	for _, p := range s.joinedPlayers() {
		snap := p.snapshot()
		dx := math.Floor(snap.X) + 0.5 - pk.X
		dy := math.Floor(snap.Y) + 0.5 - pk.Y
		dz := math.Floor(snap.Z) + 0.5 - pk.Z

		if dx*dx+dy*dy+dz*dz < particleRange*particleRange {
			p.Send(pk)
		}
	}
}
