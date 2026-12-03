package server

import (
	"main/src/gamerule"
	"main/src/packet"
	"main/src/physics"
	"main/src/world"
)

// simulationCenters returns the chunks the game is simulated around: those
// of the players, except spectators while spectators_generate_chunks is off,
// like vanilla's ChunkMap.skipPlayer.
func (s *Server) simulationCenters(players []*Player) []world.ChunkPos {
	spectatorsCount := s.rules.Bool(gamerule.SpectatorsGenerateChunks)
	centers := make([]world.ChunkPos, 0, len(players))

	for _, p := range players {
		if spectatorsCount || p.GameMode() != packet.GameModeSpectator {
			centers = append(centers, p.snapshot().chunkPos())
		}
	}

	return centers
}

// near reports whether a chunk is within distance chunks of a center,
// counted like vanilla's chunk levels, along the farther axis.
func (t *tick) near(pos world.ChunkPos, distance int) bool {
	for _, c := range t.centers {
		if max(abs(pos.X-c.X), abs(pos.Z-c.Z)) <= int32(distance) {
			return true
		}
	}

	return false
}

// simulatesEntitiesAt reports whether entities at a position move and act
// this tick: those within the simulation distance of a player, like
// vanilla's entity ticking chunks.
func (t *tick) simulatesEntitiesAt(pos physics.Vec3) bool {
	return t.near(world.ChunkPosAt(pos.X, pos.Z), t.distance)
}

// simulatesBlocksIn reports whether the blocks of a chunk take their
// scheduled and random ticks this tick: those one chunk further than
// entities, like vanilla's block ticking chunks.
func (t *tick) simulatesBlocksIn(pos world.ChunkPos) bool {
	return t.near(pos, t.distance+1)
}
