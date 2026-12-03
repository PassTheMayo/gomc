package server

import (
	"math"
	"math/rand/v2"
	"sync"

	"main/src/block"
	"main/src/damage"
	"main/src/entity"
	"main/src/gamerule"
	"main/src/item"
	"main/src/packet"
	"main/src/physics"
)

// chipChance and chipChancePerBlock are the odds that an anvil chips when it
// lands on someone: a base, plus more for every block it fell.
const (
	chipChance         = 0.05
	chipChancePerBlock = 0.05
)

// fallingBlocks holds the blocks falling through the world. Blocks may start
// to fall on any goroutine; the game loop moves them into blocks and
// simulates them.
type fallingBlocks struct {
	mu      sync.Mutex
	pending []*entity.FallingBlock

	blocks []*entity.FallingBlock
}

// registerFallingBlocks lets sand, gravel, anvils and other falling blocks
// fall every tick the game runs and settle where they land, like vanilla's
// FallingBlockEntity. Blocks only fall while they are loaded and near enough
// to a player.
func (s *Server) registerFallingBlocks() {
	s.ticks.simulate(func(t *tick) {
		s.falling.mu.Lock()
		s.falling.blocks = append(s.falling.blocks, s.falling.pending...)
		s.falling.pending = nil
		s.falling.mu.Unlock()

		if len(s.falling.blocks) == 0 {
			return
		}

		s.changeBlocks(func(level block.Level) {
			for _, f := range s.falling.blocks {
				if s.simulates(t, f.Position()) {
					s.tickFallingBlock(level, f)
				}
			}
		})

		live := s.falling.blocks[:0]

		for _, f := range s.falling.blocks {
			if !f.Removed {
				live = append(live, f)
			}
		}

		clear(s.falling.blocks[len(live):])
		s.falling.blocks = live
	})

	s.trackEntities(func() []entity.Entity {
		out := make([]entity.Entity, len(s.falling.blocks))

		for i, f := range s.falling.blocks {
			out[i] = f
		}

		return out
	})
}

// spawnFallingBlock starts a block falling from a position.
func (s *Server) spawnFallingBlock(pos block.Pos, state block.StateID, options block.FallOptions) {
	f := entity.NewFallingBlock(s.nextEntityID.Add(1), state, pos, options)

	s.falling.mu.Lock()
	s.falling.pending = append(s.falling.pending, f)
	s.falling.mu.Unlock()
}

// tickFallingBlock moves a falling block for one tick. Where it comes to
// rest it becomes a block again if what is there gives way and it can stay;
// otherwise it drops as an item, or shatters if it can't. Concrete powder
// also stops where it meets water.
func (s *Server) tickFallingBlock(level block.Level, f *entity.FallingBlock) {
	before := f.Position()
	landed, fell := f.Tick(s.world)
	pos := f.BlockPos()

	if landed {
		s.landOnPlayers(f, fell)
	}

	hardens := block.HardensInWater(f.Block)
	inWater := hardens && block.HasWater(level.Block(pos))

	// Powder falling faster than a block a tick may have passed water.
	if hardens && f.Speed() > 1 {
		if at, ok := waterBetween(level, before, f.Position()); ok {
			pos, inWater = at, true
		}
	}

	if !landed && !inWater {
		if f.Expired(s.world.Dim.MinY, s.world.Dim.MaxY()) {
			s.dropFallingBlock(f)
		}

		f.Slow()

		return
	}

	existing := level.Block(pos)
	f.Bounce()

	switch survives := block.CanSurvive(f.Block, level, pos) && !(block.GivesWayToFalling(level.Block(pos.Below())) && !inWater); {
	case block.ByState(existing).Name == "minecraft:moving_piston":
	case !f.Options.DropItem:
		f.Removed = true
		block.Shattered(f.Block, level, pos)
	case block.CanFallInto(existing, level, pos) && survives:
		state := f.Block

		if block.IsWaterSource(existing) {
			state = block.Waterlog(state)
		}

		if level.SetBlock(pos, state, block.UpdateAll) {
			f.Removed = true
			block.Landed(state, level, pos, existing)

			break
		}

		fallthrough
	default:
		block.Shattered(f.Block, level, pos)
		s.dropFallingBlock(f)
	}

	f.Slow()
}

// waterBetween returns the first still water a block passed on its way down
// from one position to another, if nothing solid was in the way first.
func waterBetween(level block.Level, from, to physics.Vec3) (block.Pos, bool) {
	x, z := int(math.Floor(to.X)), int(math.Floor(to.Z))

	for y := int(math.Floor(from.Y)); y >= int(math.Floor(to.Y)); y-- {
		pos := block.Pos{X: x, Y: y, Z: z}

		switch state := level.Block(pos); {
		case block.IsWaterSource(state):
			return pos, true
		case block.IsSolid(state):
			return pos, false
		}
	}

	return block.Pos{}, false
}

// dropFallingBlock removes a falling block, leaving its item behind if it
// drops one and the entity_drops game rule is on.
func (s *Server) dropFallingBlock(f *entity.FallingBlock) {
	f.Removed = true

	id, ok := itemRegistry.ID(block.ItemOf(f.Block))

	if !f.Options.DropItem || !ok || !s.rules.Bool(gamerule.EntityDrops) {
		return
	}

	vel := physics.Vec3{X: rand.Float64()*0.2 - 0.1, Y: 0.2, Z: rand.Float64()*0.2 - 0.1}
	s.spawnItem(item.Of(id, 1), f.Position(), vel, entity.BlockDropPickupDelay)
}

// landOnPlayers hurts the players a falling block lands on, if it is one
// that hurts, by how far it fell. An anvil that hurt someone may chip, and a
// damaged one breaks.
func (s *Server) landOnPlayers(f *entity.FallingBlock, fell float64) {
	distance := int(math.Ceil(fell - 1))

	if f.Options.Damage <= 0 || distance < 0 {
		return
	}

	amount := float32(min(int32(math.Floor(float64(float32(distance)*f.Options.Damage))), f.Options.MaxDamage))
	source, _ := damage.ByName(block.FallDamageType(f.Block))

	for _, p := range s.joinedPlayers() {
		if mode := p.GameMode(); mode == packet.GameModeCreative || mode == packet.GameModeSpectator {
			continue
		}

		if snap := p.snapshot(); snap.Health > 0 && snap.box().Intersects(f.Box()) {
			s.hurt(p, damage.Of(source), amount)
		}
	}

	if !block.IsAnvil(f.Block) || amount <= 0 || rand.Float32() >= chipChance+float32(distance)*chipChancePerBlock {
		return
	}

	if chipped, ok := block.ChippedAnvil(f.Block); ok {
		f.Block = chipped
	} else {
		f.Options.DropItem = false
	}
}
