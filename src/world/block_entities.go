package world

import (
	"bytes"
	"cmp"
	"slices"

	"main/src/block"
	"main/src/blockentity"
	"main/src/nbt"
)

// blockEntityKey is the position of a block entity in its chunk: x and z are
// chunk-local, y is absolute.
type blockEntityKey struct {
	x, y, z int
}

// SavedBlockEntity is a block entity as it is stored with its chunk: its
// type, its absolute position and its data.
type SavedBlockEntity struct {
	X, Y, Z int
	Type    string
	Data    nbt.Compound
}

// replaceBlockEntity keeps the block entity of a block whose state changed,
// and replaces it with a new one when the block itself changed, like
// vanilla's LevelChunk.setBlockState. The chunk must be locked.
func (c *Chunk) replaceBlockEntity(x, y, z int, old, s block.StateID) {
	if block.ByState(old) == block.ByState(s) {
		return
	}

	key := blockEntityKey{x: x, y: y, z: z}
	delete(c.blockEntities, key)

	if typ, ok := block.EntityType(s); ok {
		c.putBlockEntity(key, blockentity.New(typ))
	}
}

// putBlockEntity stores a block entity, unless it keeps no data. The chunk
// must be locked.
func (c *Chunk) putBlockEntity(key blockEntityKey, e blockentity.Entity) {
	if e == nil {
		return
	}

	if c.blockEntities == nil {
		c.blockEntities = make(map[blockEntityKey]blockentity.Entity)
	}

	c.blockEntities[key] = e
}

// blockEntityLocked returns the block entity at chunk-local x and z and
// absolute y, with its type. Like vanilla, a block that should have a block
// entity but has none, as one placed before its type kept data, gets a new
// one. The chunk must be locked.
func (c *Chunk) blockEntityLocked(x, y, z int) (blockentity.Entity, string) {
	if y < c.dim.MinY || y > c.dim.MaxY() {
		return nil, ""
	}

	ly := y - c.dim.MinY
	typ, ok := block.EntityType(c.sections[ly>>4].Block(x, ly&15, z))

	if !ok {
		return nil, ""
	}

	key := blockEntityKey{x: x, y: y, z: z}

	if _, ok := c.blockEntities[key]; !ok {
		c.putBlockEntity(key, blockentity.New(typ))
	}

	return c.blockEntities[key], typ
}

// BlockEntity returns the data of the block entity at chunk-local x and z
// and absolute y, or nil if the block there keeps none.
func (c *Chunk) BlockEntity(x, y, z int) blockentity.Entity {
	c.mu.Lock()
	defer c.mu.Unlock()

	e, _ := c.blockEntityLocked(x, y, z)

	return e
}

// setBlockEntity replaces the data of the block entity at chunk-local x and
// z and absolute y, and reports whether the block there keeps data. A change
// to what is saved is saved with the chunk; a change to what clients see
// calls changed while still holding the lock, so that anything it sends is
// ordered with chunk packets.
func (c *Chunk) setBlockEntity(x, y, z int, e blockentity.Entity, changed func(typ string, data nbt.Compound)) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	old, typ := c.blockEntityLocked(x, y, z)

	if old == nil || e == nil {
		return false
	}

	c.blockEntities[blockEntityKey{x: x, y: y, z: z}] = e

	if !sameNBT(old.Save(), e.Save()) {
		c.version++
	}

	if update := e.UpdateTag(); !sameNBT(old.UpdateTag(), update) {
		c.packet = nil
		changed(typ, update)
	}

	return true
}

// sameNBT reports whether two compounds encode the same.
func sameNBT(a, b nbt.Compound) bool {
	return bytes.Equal(nbt.Append(nil, a), nbt.Append(nil, b))
}

// SavedBlockEntities returns the chunk's block entities for storing, ordered
// by position.
func (c *Chunk) SavedBlockEntities() []SavedBlockEntity {
	c.mu.Lock()
	defer c.mu.Unlock()

	out := make([]SavedBlockEntity, 0, len(c.blockEntities))

	for key, e := range c.blockEntities {
		ly := key.y - c.dim.MinY
		typ, _ := block.EntityType(c.sections[ly>>4].Block(key.x, ly&15, key.z))
		out = append(out, SavedBlockEntity{
			X: int(c.Pos.X)<<4 | key.x, Y: key.y, Z: int(c.Pos.Z)<<4 | key.z,
			Type: typ, Data: e.Save(),
		})
	}

	slices.SortFunc(out, func(a, b SavedBlockEntity) int {
		return cmp.Or(cmp.Compare(a.Y, b.Y), cmp.Compare(a.Z, b.Z), cmp.Compare(a.X, b.X))
	})

	return out
}

// RestoreBlockEntities gives a chunk read from storage its block entities.
// One whose block no longer has a block entity of its type is dropped.
func (c *Chunk) RestoreBlockEntities(saved []SavedBlockEntity) {
	c.mu.Lock()
	defer c.mu.Unlock()

	for _, s := range saved {
		if s.X>>4 != int(c.Pos.X) || s.Z>>4 != int(c.Pos.Z) || s.Y < c.dim.MinY || s.Y > c.dim.MaxY() {
			continue
		}

		key := blockEntityKey{x: s.X & 15, y: s.Y, z: s.Z & 15}
		ly := s.Y - c.dim.MinY

		if typ, ok := block.EntityType(c.sections[ly>>4].Block(key.x, ly&15, key.z)); ok && typ == s.Type {
			c.putBlockEntity(key, blockentity.Load(typ, s.Data))
		}
	}
}

// BlockEntity returns the data of the block entity at a position of a loaded
// chunk, or nil if the chunk isn't loaded or the block there keeps none.
func (w *World) BlockEntity(x, y, z int) blockentity.Entity {
	c := w.loaded(ChunkPos{X: int32(x >> 4), Z: int32(z >> 4)})

	if c == nil {
		return nil
	}

	return c.BlockEntity(x&15, y, z&15)
}

// SetBlockEntity replaces the data of the block entity at a position of a
// loaded chunk, and reports whether there was one to replace. Changes are
// saved with the chunk, and those clients see are passed to
// BlockEntityChanged.
func (w *World) SetBlockEntity(x, y, z int, e blockentity.Entity) bool {
	c := w.loaded(ChunkPos{X: int32(x >> 4), Z: int32(z >> 4)})

	if c == nil {
		return false
	}

	return c.setBlockEntity(x&15, y, z&15, e, func(typ string, data nbt.Compound) {
		if w.BlockEntityChanged != nil {
			w.BlockEntityChanged(x, y, z, typ, data)
		}
	})
}
