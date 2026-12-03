package server

import (
	"fmt"
	"math"

	"main/src/block"
	"main/src/packet"
	"main/src/text"
)

// underSpawnProtection reports whether a player may not change or use the
// block at a position because it is near the world spawn, like vanilla's
// isUnderSpawnProtection: blocks within spawn_protection blocks of it, along
// the farther horizontal axis, are protected from players who aren't
// operators, as long as the server has operators at all.
func (s *Server) underSpawnProtection(p *Player, pos block.Pos) bool {
	radius := s.conf.SpawnProtection

	if radius <= 0 || len(s.conf.Operators) == 0 || s.isOperator(p.Profile.Name) {
		return false
	}

	x, z := int(math.Floor(s.spawn.X)), int(math.Floor(s.spawn.Z))

	return max(abs(pos.X-x), abs(pos.Z-z)) <= radius
}

// refuseSpawnProtected tells a player that a block is under spawn
// protection, above its hotbar like vanilla, and shows it the block as it is
// again, undoing what its client predicted.
func (s *Server) refuseSpawnProtected(p *Player, pos block.Pos) {
	p.Send(&packet.SystemChat{
		Content: text.Translatable("build.spawn_protection", text.Text(fmt.Sprintf("%d, %d, %d", pos.X, pos.Y, pos.Z))).Colored(text.Red),
		Overlay: true,
	})

	s.resendBlock(p, pos)
}
