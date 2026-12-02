package server

import (
	"math/rand/v2"

	"main/src/packet"
	"main/src/physics"
)

// soundRange is how far away a sound at full volume or quieter is heard.
// Louder sounds carry further.
const soundRange = 16

// playSound plays a sound at a position to the players in hearing range,
// except one, like vanilla's ServerLevel.playSeededSound. The player a sound
// comes from is usually excluded because its client plays the sound itself.
func (s *Server) playSound(pos physics.Vec3, name string, source int32, volume, pitch float32, except *Player) {
	reach := float64(soundRange * max(1, volume))
	pk := &packet.Sound{Name: name, Source: source, X: pos.X, Y: pos.Y, Z: pos.Z, Volume: volume, Pitch: pitch, Seed: rand.Int64()}

	for _, p := range s.joinedPlayers() {
		if p == except {
			continue
		}

		snap := p.snapshot()
		dx, dy, dz := pos.X-snap.X, pos.Y-snap.Y, pos.Z-snap.Z

		if dx*dx+dy*dy+dz*dz < reach*reach {
			p.Send(pk)
		}
	}
}

// voicePitch returns the random pitch of a player's hurt and death sounds.
func voicePitch() float32 {
	return (rand.Float32()-rand.Float32())*0.2 + 1
}
