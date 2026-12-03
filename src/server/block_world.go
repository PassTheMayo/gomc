package server

import (
	"math/rand/v2"
	"sync"

	"main/src/block"
	"main/src/blockentity"
	"main/src/item"
	"main/src/packet"
	"main/src/physics"
)

// levelEventRange is how far away world events, like a block's break
// particles, are shown.
const levelEventRange = 64

// blockWorld is the world as block behaviour changes it: the block.Store the
// rules of the block package work on. Everything that changes blocks takes
// its lock for as long as one change and what follows from it lasts, so
// changes from players and from the game loop never interleave. No player
// lock may be held while taking it.
type blockWorld struct {
	s    *Server
	mu   sync.Mutex
	rand *rand.Rand
}

// changeBlocks runs fn with the world's blocks locked, on a level that
// applies vanilla's update rules to every change.
func (s *Server) changeBlocks(fn func(level block.Level)) {
	s.blocks.mu.Lock()
	defer s.blocks.mu.Unlock()

	fn(block.Level{Store: &s.blocks})
}

func blockPos(pos packet.BlockPos) block.Pos {
	return block.Pos{X: int(pos.X), Y: int(pos.Y), Z: int(pos.Z)}
}

func packetPos(pos block.Pos) packet.BlockPos {
	return packet.BlockPos{X: int32(pos.X), Y: int32(pos.Y), Z: int32(pos.Z)}
}

// center returns the middle of a block.
func center(pos block.Pos) physics.Vec3 {
	return physics.Vec3{X: float64(pos.X) + 0.5, Y: float64(pos.Y) + 0.5, Z: float64(pos.Z) + 0.5}
}

// Block implements block.Store. Like vanilla, reading a block loads its
// chunk, so that rules never mistake an unloaded neighbour for air.
func (w *blockWorld) Block(pos block.Pos) block.StateID {
	if !w.InBounds(pos) {
		return block.VoidAir
	}

	return w.s.world.LoadBlock(pos.X, pos.Y, pos.Z)
}

// InBounds implements block.Store.
func (w *blockWorld) InBounds(pos block.Pos) bool {
	return pos.Y >= w.s.world.Dim.MinY && pos.Y <= w.s.world.Dim.MaxY()
}

// Set implements block.Store.
func (w *blockWorld) Set(pos block.Pos, state block.StateID) bool {
	w.s.world.LoadBlock(pos.X, pos.Y, pos.Z)

	return w.s.world.SetBlock(pos.X, pos.Y, pos.Z, state)
}

// ScheduleTick implements block.Store.
func (w *blockWorld) ScheduleTick(pos block.Pos, b *block.Block, delay int) {
	w.s.world.ScheduleTick(pos.X, pos.Y, pos.Z, false, b.Name, int64(delay), 0)
}

// HasScheduledTick implements block.Store.
func (w *blockWorld) HasScheduledTick(pos block.Pos, b *block.Block) bool {
	return w.s.world.HasScheduledTick(pos.X, pos.Y, pos.Z, false, b.Name)
}

// PlaySound implements block.Store.
func (w *blockWorld) PlaySound(pos block.Pos, sound string, volume, pitch float32, except block.User) {
	var skip *Player

	if u, ok := except.(*blockUser); ok {
		skip = u.p
	}

	w.s.playSound(center(pos), sound, packet.SoundSourceBlocks, volume, pitch, skip)
}

// LevelEvent implements block.Store.
func (w *blockWorld) LevelEvent(pos block.Pos, event, data int32) {
	w.s.levelEvent(pos, event, data, nil)
}

// Pop implements block.Store.
func (w *blockWorld) Pop(pos block.Pos, name string, count int32) {
	if id, ok := itemRegistry.ID(name); ok {
		w.s.dropFromBlock(packetPos(pos), item.Of(id, count))
	}
}

// DropLoot implements block.Store.
func (w *blockWorld) DropLoot(pos block.Pos) {
	w.s.dropBlockLoot(packetPos(pos), w.Block(pos), item.Stack{}, false)
}

// Fall implements block.Store: the block turns into a falling block entity
// and leaves the fluid it held behind.
func (w *blockWorld) Fall(pos block.Pos, state block.StateID, options block.FallOptions) {
	if b := block.ByState(state); b.Value(state, "waterlogged") == "true" {
		state = b.With(state, "waterlogged", "false")
	}

	w.s.spawnFallingBlock(pos, state, options)
	block.Level{Store: w}.SetBlock(pos, block.FluidState(w.Block(pos)), block.UpdateAll)
}

// BlockEntity implements block.Store.
func (w *blockWorld) BlockEntity(pos block.Pos) blockentity.Entity {
	if !w.InBounds(pos) {
		return nil
	}

	w.s.world.LoadBlock(pos.X, pos.Y, pos.Z)

	return w.s.world.BlockEntity(pos.X, pos.Y, pos.Z)
}

// SetBlockEntity implements block.Store.
func (w *blockWorld) SetBlockEntity(pos block.Pos, e blockentity.Entity) {
	w.s.world.SetBlockEntity(pos.X, pos.Y, pos.Z, e)
}

// Random implements block.Store.
func (w *blockWorld) Random() *rand.Rand {
	return w.rand
}

// breakerStore is the world while a player breaks a block: what the block
// does as it is broken, like a door taking its lower half with it, is shown
// to everyone else, because the player's client shows it itself.
type breakerStore struct {
	*blockWorld

	p *Player
}

// LevelEvent implements block.Store.
func (b breakerStore) LevelEvent(pos block.Pos, event, data int32) {
	b.s.levelEvent(pos, event, data, b.p)
}

// levelEvent shows a world event at a block to the players near it, except
// one whose client shows it itself.
func (s *Server) levelEvent(pos block.Pos, event, data int32, except *Player) {
	pk := &packet.LevelEvent{Event: event, Pos: packetPos(pos), Data: data}
	at := center(pos)

	for _, p := range s.joinedPlayers() {
		if p == except {
			continue
		}

		snap := p.snapshot()
		dx, dy, dz := at.X-snap.X, at.Y-snap.Y, at.Z-snap.Z

		if dx*dx+dy*dy+dz*dz < levelEventRange*levelEventRange {
			p.Send(pk)
		}
	}
}

// registerBlockTicks runs the ticks blocks scheduled, like a button popping
// back out or sand starting to fall, once they are due, in the chunks near
// enough to players. It runs after the game time advances, like vanilla.
func (s *Server) registerBlockTicks() {
	s.ticks.simulate(func(t *tick) {
		due := s.world.DueTicks(t.simulatesBlocksIn)

		if len(due) == 0 {
			return
		}

		s.changeBlocks(func(level block.Level) {
			for _, t := range due {
				// Fluids don't flow yet, so their ticks have nothing to do.
				if t.Fluid {
					continue
				}

				pos := block.Pos{X: t.X, Y: t.Y, Z: t.Z}

				if state := level.Block(pos); block.ByState(state).Name == t.Type {
					block.Tick(state, level, pos)
				}
			}
		})
	})
}
