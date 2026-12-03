package server

import (
	"main/src/block"
	"main/src/food"
	"main/src/item"
	"main/src/packet"
	"main/src/physics"
	"main/src/world"
)

const (
	// maxReach is the furthest block a player may change, from its eyes.
	// Vanilla allows 4.5 blocks in survival and 5 in creative; the rest is a
	// margin for latency.
	maxReach = 7.0

	eyeHeight          = 1.62
	crouchingEyeHeight = 1.27
	playerWidth        = 0.6
	playerHeight       = 1.8
	crouchingHeight    = 1.5
)

// canEditBlocks reports whether the player's game mode lets it change blocks.
func (p *Player) canEditBlocks() bool {
	mode := p.GameMode()

	return mode == packet.GameModeSurvival || mode == packet.GameModeCreative
}

// inReach reports whether the player can reach the center of a block.
func (s snapshot) inReach(pos packet.BlockPos) bool {
	dx := float64(pos.X) + 0.5 - s.X
	dy := float64(pos.Y) + 0.5 - (s.Y + eyeHeight)
	dz := float64(pos.Z) + 0.5 - s.Z

	return dx*dx+dy*dy+dz*dz <= maxReach*maxReach
}

// registerBuilding handles placing, using and breaking blocks.
func (s *Server) registerBuilding() {
	on(&s.router, s.handleDigging)
	on(&s.router, s.handleUseItemOn)
}

// handleDigging breaks blocks. Creative players break instantly; survival
// players report when they finish digging, except for blocks that break on
// the first hit. Survival players punch the block they start to dig, which
// some blocks, like dragon eggs, react to.
func (s *Server) handleDigging(p *Player, pk *packet.PlayerAction) {
	if !pk.IsDigging() {
		return
	}

	defer p.Send(&packet.BlockChangedAck{Sequence: pk.Sequence})

	pos := blockPos(pk.Pos)
	current, loaded := s.world.Block(pos.X, pos.Y, pos.Z)
	mode := p.GameMode()

	switch {
	case !loaded || !p.canEditBlocks() || !p.snapshot().inReach(pk.Pos):
		return
	case pk.Action == packet.ActionStopDestroyBlock && mode == packet.GameModeSurvival:
	case pk.Action == packet.ActionStartDestroyBlock && mode == packet.GameModeCreative:
	case pk.Action == packet.ActionStartDestroyBlock:
		s.changeBlocks(func(level block.Level) { block.Punched(level.Block(pos), level, pos) })

		if !breaksInstantly(current) {
			return
		}
	default:
		return
	}

	s.destroyBlock(p, pos)
}

// breaksInstantly reports whether survival players break a block with one
// hit: one that takes no time to break, like a flower or a torch.
func breaksInstantly(s block.StateID) bool {
	return !block.IsAir(s) && block.DestroyTime(s) == 0
}

// destroyBlock breaks a block a player broke, like vanilla's
// ServerPlayerGameMode.destroyBlock, leaving the fluid it held behind.
// Everyone else sees it break; the player's client shows that itself. Outside
// creative mode it drops its loot when broken with a tool that harvests it,
// rolled before it is removed so tall plants still see their other half, and
// wears out the tool, unless the block breaks at once. The blocks around it
// react to it going, which breaks the other half of doors, beds and tall
// plants, and whatever it held up.
func (s *Server) destroyBlock(p *Player, pos block.Pos) {
	creative := p.GameMode() == packet.GameModeCreative
	tool := p.heldStack(packet.HandMain)

	var broken block.StateID
	var destroyed, harvested bool

	s.changeBlocks(func(level block.Level) {
		broken = level.Block(pos)

		if block.IsAir(broken) {
			return
		}

		harvested = !creative && harvests(tool, broken)
		block.Breaking(broken, block.Level{Store: breakerStore{blockWorld: &s.blocks, p: p}}, pos, creative, !harvested)
		s.levelEvent(pos, packet.LevelEventDestroyBlock, int32(broken), p)

		if harvested {
			s.dropBlockLoot(packetPos(pos), broken, tool, true)
		}

		level.SetBlock(pos, block.FluidState(broken), block.UpdateAll)

		if harvested {
			block.Broken(broken, level, pos)
		}

		destroyed = true
	})

	if !destroyed || creative {
		return
	}

	if harvested {
		p.exhaust(food.ExhaustionMine)
	}

	if wear := minedWear(tool, broken); wear > 0 {
		s.wearOutEquipment(p, item.SlotMainHand, wear)
	}
}

// handleUseItemOn handles a right click on a block face, like vanilla's
// ServerPlayerGameMode.useItemOn: the clicked block reacts to it first, like a
// door opening, unless the player sneaks with something in either hand, and
// otherwise the held block item is placed. Everyone else sees the player's
// arm swing when something happens.
func (s *Server) handleUseItemOn(p *Player, pk *packet.UseItemOn) {
	defer p.Send(&packet.BlockChangedAck{Sequence: pk.Sequence})

	if pk.Face < int32(block.Down) || pk.Face > int32(block.East) || p.GameMode() == packet.GameModeSpectator {
		return
	}

	snap := p.snapshot()
	hit := block.Hit{
		Pos:    blockPos(pk.Pos),
		Face:   block.Direction(pk.Face),
		X:      float64(pk.Pos.X) + float64(pk.CursorX),
		Y:      float64(pk.Pos.Y) + float64(pk.CursorY),
		Z:      float64(pk.Pos.Z) + float64(pk.CursorZ),
		Inside: pk.Inside,
	}

	if snap.inReach(pk.Pos) && s.useBlock(p, pk.Hand, hit, snap) {
		return
	}

	s.placeHeldBlock(p, pk.Hand, hit, snap)
}

// useBlock lets the clicked block react to a click with a hand and reports
// whether it took the click. Sneaking with an item in either hand skips the
// block, so that the item can be placed against it.
func (s *Server) useBlock(p *Player, hand int32, hit block.Hit, snap snapshot) bool {
	if snap.Sneaking && (!p.heldStack(packet.HandMain).IsEmpty() || !p.heldStack(packet.HandOff).IsEmpty()) {
		return false
	}

	user := &blockUser{s: s, p: p, hand: hand}

	var result block.Result

	s.changeBlocks(func(level block.Level) {
		result = block.Use(level.Block(hit.Pos), level, hit.Pos, user, hit, hand == packet.HandMain)
	})

	if result == block.Success {
		s.swingArm(p, hand, p.heldStack(hand).InteractAnimation())
	}

	return result.Consumes()
}

// placeHeldBlock places the block item held in a hand against the clicked
// face, following the vanilla rules of the block it places. Placing uses the
// item up, except in creative mode; the client predicts that, so it is sent
// the held stack either way to undo a placement the server refused.
func (s *Server) placeHeldBlock(p *Player, hand int32, hit block.Hit, snap snapshot) {
	held := p.heldStack(hand)

	if held.IsEmpty() || int(held.Item) >= len(itemRegistry.Entries) {
		return
	}

	name := itemRegistry.Entries[held.Item]

	if _, isBlock := block.ForItem(name); !isBlock {
		return
	}

	creative := p.GameMode() == packet.GameModeCreative

	if !creative {
		defer p.sendHand(hand)
	}

	if !p.canEditBlocks() || p.onCooldown(held, s.gameTime.Load()) {
		return
	}

	placed := false

	s.changeBlocks(func(level block.Level) {
		ctx := &block.PlaceContext{World: level, Hit: hit, Yaw: snap.Yaw, Pitch: snap.Pitch, SecondaryUse: snap.Sneaking, Item: name}
		placements, ok := block.PlaceItem(ctx)

		if !ok || !snap.inReach(packetPos(placements[0].Pos)) || s.obstructed(placements[0]) {
			return
		}

		for _, pl := range placements {
			level.SetBlock(pl.Pos, pl.State, block.UpdateAll)
		}

		block.PlacedBy(placements[0].State, level, placements[0].Pos)
		placed = true
	})

	if !placed {
		return
	}

	s.swingArm(p, hand, held.InteractAnimation())

	if creative {
		return
	}

	off := hand == packet.HandOff

	p.mu.Lock()

	if current := p.handStack(hand); item.Equal(current, held) {
		p.inventory.SetHand(off, current.WithCount(current.Count-1))
	}

	p.mu.Unlock()
}

// sendHand sends the player the stack in one of its hands.
func (p *Player) sendHand(hand int32) {
	p.mu.Lock()
	slot := p.inventory.HandSlot(hand == packet.HandOff)
	p.mu.Unlock()

	p.sendSlots([]int{slot})
}

// obstructed reports whether a placement would put a block inside a player,
// like vanilla's Level.isUnobstructed: only the shape entities collide with
// counts, and spectators don't get in the way.
func (s *Server) obstructed(pl block.Placement) bool {
	shape := block.PlacementShape(pl.State)

	if len(shape) == 0 {
		return false
	}

	origin := physics.Vec3{X: float64(pl.Pos.X), Y: float64(pl.Pos.Y), Z: float64(pl.Pos.Z)}

	for _, other := range s.joinedPlayers() {
		if other.GameMode() == packet.GameModeSpectator {
			continue
		}

		body := other.snapshot().box()

		for _, b := range shape {
			box := physics.AABB{
				Min: origin.Add(physics.Vec3{X: b.MinX, Y: b.MinY, Z: b.MinZ}),
				Max: origin.Add(physics.Vec3{X: b.MaxX, Y: b.MaxY, Z: b.MaxZ}),
			}

			if body.Intersects(box) {
				return true
			}
		}
	}

	return false
}

// broadcastBlockChange sends a changed block to every player whose view
// includes its chunk. It runs while the chunk is locked; see World.BlockChanged.
func (s *Server) broadcastBlockChange(x, y, z int, state block.StateID) {
	update := &packet.BlockUpdate{Pos: packet.BlockPos{X: int32(x), Y: int32(y), Z: int32(z)}, State: int32(state)}

	for _, p := range s.viewers(world.ChunkPos{X: int32(x >> 4), Z: int32(z >> 4)}) {
		p.Send(update)
	}
}
