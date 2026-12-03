package server

import (
	"main/src/nbt"
	"main/src/packet"
	"main/src/registry"
	"main/src/world"
)

var blockEntityTypes = registry.MustGet(registry.BlockEntityType)

// broadcastBlockEntityChange sends the changed data of a block entity, like
// the text of a sign, to every player whose view includes its chunk. It runs
// while the chunk is locked; see World.BlockEntityChanged.
func (s *Server) broadcastBlockEntityChange(x, y, z int, typ string, data nbt.Compound) {
	update := &packet.BlockEntityData{
		Pos:  packet.BlockPos{X: int32(x), Y: int32(y), Z: int32(z)},
		Type: blockEntityTypes.MustID(typ),
		Data: data,
	}

	for _, p := range s.viewers(world.ChunkPos{X: int32(x >> 4), Z: int32(z >> 4)}) {
		p.Send(update)
	}
}
