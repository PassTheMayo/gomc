package server

import (
	"math"
	"math/rand/v2"

	"main/src/block"
	"main/src/gamerule"
	"main/src/packet"
	"main/src/physics"
)

const (
	// maxSpawnCandidates bounds how many spots around the world spawn are
	// tried, like vanilla.
	maxSpawnCandidates = 1024

	// worldEdge is how far from the middle of the world the vanilla world
	// border keeps players.
	worldEdge = 29999984
)

// spawnPoint returns where a new or respawning player without a spawn point
// of its own appears, like vanilla's PlayerSpawnFinder: a spot within
// respawn_radius blocks of the world spawn, picked from the candidates in a
// scrambled order, where the player stands on solid ground clear of blocks
// and fluids. Worlds whose players start in adventure mode put everyone at
// the world spawn.
func (s *Server) spawnPoint() physics.Vec3 {
	spawn := block.Pos{X: int(math.Floor(s.spawn.X)), Y: int(math.Floor(s.spawn.Y)), Z: int(math.Floor(s.spawn.Z))}

	if s.gameMode == packet.GameModeAdventure {
		return s.fixSpawnHeight(spawn)
	}

	radius := max(0, int(s.rules.Get(gamerule.RespawnRadius)))
	radius = max(1, min(radius, worldEdge-max(abs(spawn.X), abs(spawn.Z))))

	side := 2*radius + 1
	count := min(maxSpawnCandidates, side*side)
	coprime := 17

	if count <= 16 {
		coprime = count - 1
	}

	offset := s.spawnOffset(count)

	for i := range count {
		n := (offset + coprime*i) % count
		x, z := spawn.X+n%side-radius, spawn.Z+n/side-radius

		if pos, ok := s.standingSpot(x, z); ok && s.clearForPlayer(pos) {
			return bottomCenter(pos)
		}
	}

	return s.fixSpawnHeight(spawn)
}

// randomSpawnOffset picks the spot around the world spawn the spawn finder
// tries first at random, like vanilla.
func randomSpawnOffset(count int) int {
	return rand.IntN(count)
}

// standingSpot returns the position above the topmost solid ground of a
// column, like vanilla's getLevelRespawnPos. Columns topped by water or
// with no ground have none.
func (s *Server) standingSpot(x, z int) (block.Pos, bool) {
	minY := s.world.Dim.MinY
	top, surface, floor := minY, minY, minY

	for y := s.world.Dim.MaxY(); y >= minY; y-- {
		state := s.world.LoadBlock(x, y, z)

		if surface == minY && !block.IsAir(state) {
			surface = y + 1
		}

		if top == minY && (block.BlocksMotion(state) || block.HasFluid(state)) {
			top = y + 1
		}

		if block.BlocksMotion(state) {
			floor = y + 1
			break
		}
	}

	if top == minY || surface <= top && surface > floor {
		return block.Pos{}, false
	}

	for y := top + 1; y >= minY; y-- {
		state := s.world.LoadBlock(x, y, z)

		if block.HasFluid(state) {
			break
		}

		if block.IsCollisionTopFull(state) {
			return block.Pos{X: x, Y: y + 1, Z: z}, true
		}
	}

	return block.Pos{}, false
}

// clearForPlayer reports whether a player standing at the bottom of a
// position would touch no block it collides with and no fluid, like
// vanilla's noCollisionNoLiquid.
func (s *Server) clearForPlayer(pos block.Pos) bool {
	at := bottomCenter(pos)
	box := physics.AABB{
		Min: physics.Vec3{X: at.X - playerWidth/2, Y: at.Y, Z: at.Z - playerWidth/2},
		Max: physics.Vec3{X: at.X + playerWidth/2, Y: at.Y + playerHeight, Z: at.Z + playerWidth/2},
	}
	clear := true

	eachBlockIn(box, func(x, y, z int) bool {
		state := s.world.LoadBlock(x, y, z)

		if block.HasFluid(state) {
			clear = false
			return false
		}

		origin := physics.Vec3{X: float64(x), Y: float64(y), Z: float64(z)}

		for _, b := range block.CollisionShape(state) {
			shape := physics.AABB{
				Min: origin.Add(physics.Vec3{X: b.MinX, Y: b.MinY, Z: b.MinZ}),
				Max: origin.Add(physics.Vec3{X: b.MaxX, Y: b.MaxY, Z: b.MaxZ}),
			}

			if box.Intersects(shape) {
				clear = false
				return false
			}
		}

		return true
	})

	return clear
}

// fixSpawnHeight moves a position up out of any blocks and fluids, then down
// until the player would stand on something, like vanilla's
// fixupSpawnHeight.
func (s *Server) fixSpawnHeight(pos block.Pos) physics.Vec3 {
	for !s.clearForPlayer(pos) && pos.Y < s.world.Dim.MaxY() {
		pos.Y++
	}

	pos.Y--

	for s.clearForPlayer(pos) && pos.Y > s.world.Dim.MinY {
		pos.Y--
	}

	pos.Y++

	return bottomCenter(pos)
}

// bottomCenter returns the middle of the bottom of a block.
func bottomCenter(pos block.Pos) physics.Vec3 {
	return physics.Vec3{X: float64(pos.X) + 0.5, Y: float64(pos.Y), Z: float64(pos.Z) + 0.5}
}

func abs[T int | int32](v T) T {
	if v < 0 {
		return -v
	}

	return v
}
