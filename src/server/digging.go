package server

import (
	"main/src/attribute"
	"main/src/block"
	"main/src/food"
	"main/src/item"
	"main/src/packet"
)

// Digging, like vanilla's ServerPlayerGameMode: creative players break blocks
// at once, unless they hold a weapon. Survival players break a block once
// they have dug it long enough for their tool, and those around them see the
// cracks spread, the particles fly and hear the hits.

const (
	// stopDigTolerance is how much of a block a player must have dug, by the
	// server's count, for the block to break as soon as the client says it
	// is done. Latency makes the client a little ahead.
	stopDigTolerance = 0.7

	// crackRange is how far away players see the cracks of a block another
	// player digs.
	crackRange = 32
)

// digging is what a player digs: the block, the game time it started, the
// face it digs at and the crack stage others were last shown. A block the
// client finished digging before the server agreed it could have waits in
// delayed, from the time it was started, until the player dug long enough.
type digging struct {
	active bool
	pos    block.Pos
	start  int64
	face   block.Direction
	stage  int32

	delayed      bool
	delayedPos   block.Pos
	delayedStart int64
}

// registerDigging handles digging packets and digs on every tick.
func (s *Server) registerDigging() {
	on(&s.router, s.handleDigging)

	s.ticks.every(1, func(t *tick) {
		for _, p := range t.players {
			p.digMu.Lock()
			s.tickDigging(p)
			p.digMu.Unlock()
		}
	})
}

// handleDigging handles a player starting, turning, finishing or giving up
// digging a block, like vanilla's handleBlockBreakAction. Every action is
// acknowledged, so the client drops the changes it predicted for it.
func (s *Server) handleDigging(p *Player, pk *packet.PlayerAction) {
	if !pk.IsDigging() {
		return
	}

	defer p.Send(&packet.BlockChangedAck{Sequence: pk.Sequence})

	pos := blockPos(pk.Pos)
	face := block.Direction(pk.Face % 6)

	p.digMu.Lock()
	defer p.digMu.Unlock()

	switch {
	case !p.withinBlockInteractionRange(pos, 1):
		if pk.Action == packet.ActionAbortDestroyBlock && p.dig.active {
			s.abortDigging(p, pos)
		}
	case pos.Y > s.world.Dim.MaxY():
		s.resendBlock(p, pos)
	case pk.Action == packet.ActionStartDestroyBlock:
		s.startDigging(p, pos, face)
	case pk.Action == packet.ActionChangeDestroyDirection:
		p.dig.face = face
	case pk.Action == packet.ActionStopDestroyBlock:
		s.stopDigging(p, pos)
	case pk.Action == packet.ActionAbortDestroyBlock:
		s.abortDigging(p, pos)
	}
}

// startDigging starts digging a block. Creative players break it at once, and
// so do survival players who dig it fast enough; others punch it, which some
// blocks, like dragon eggs, react to, and start to crack it. Blocks under
// spawn protection can't be dug.
func (s *Server) startDigging(p *Player, pos block.Pos, face block.Direction) {
	if s.underSpawnProtection(p, pos) {
		s.refuseSpawnProtected(p, pos)
		return
	}

	if !p.canEditBlocks() {
		s.resendBlock(p, pos)
		return
	}

	if p.GameMode() == packet.GameModeCreative {
		s.destroyAndAck(p, pos)
		return
	}

	state, loaded := s.world.Block(pos.X, pos.Y, pos.Z)

	if !loaded {
		return
	}

	start := s.tickCount.Load()
	progress := float32(1)

	if !block.IsAir(state) {
		s.changeBlocks(func(level block.Level) { block.Punched(level.Block(pos), level, pos) })
		progress = s.destroyProgress(p, state)
	}

	if !block.IsAir(state) && progress >= 1 {
		s.destroyAndAck(p, pos)
		return
	}

	// The client broke the block it dug before at once, which the server
	// didn't agree to.
	if p.dig.active {
		s.resendBlock(p, p.dig.pos)
	}

	p.dig.active, p.dig.pos, p.dig.start, p.dig.face = true, pos, start, face
	p.dig.stage = crackStage(progress)
	s.showCracks(p, pos, p.dig.stage)
}

// stopDigging handles the client finishing digging a block. It breaks if the
// player has dug it long enough, nearly; otherwise it breaks once the player
// has, unless another block is waiting for that already.
func (s *Server) stopDigging(p *Player, pos block.Pos) {
	// Like vanilla, the block last started counts even once its digging
	// ended.
	if pos != p.dig.pos {
		return
	}

	state, loaded := s.world.Block(pos.X, pos.Y, pos.Z)

	if !loaded || block.IsAir(state) {
		return
	}

	if s.destroyProgress(p, state)*float32(s.tickCount.Load()-p.dig.start+1) >= stopDigTolerance {
		p.dig.active = false
		s.showCracks(p, pos, -1)
		s.destroyAndAck(p, pos)

		return
	}

	if !p.dig.delayed {
		p.dig.active = false
		p.dig.delayed, p.dig.delayedPos, p.dig.delayedStart = true, pos, p.dig.start
	}
}

// abortDigging stops digging, and stops showing the cracks of the block given
// up on and, if that isn't it, of the block last started.
func (s *Server) abortDigging(p *Player, pos block.Pos) {
	p.dig.active = false

	if p.dig.pos != pos {
		s.showCracks(p, p.dig.pos, -1)
	}

	s.showCracks(p, pos, -1)
}

// tickDigging digs on for a game tick: a block waiting to break breaks once
// the player has dug it long enough, and the block being dug cracks further,
// with particles and, every fourth tick, the sound of a hit for those
// around it.
func (s *Server) tickDigging(p *Player) {
	now := s.tickCount.Load()

	switch {
	case p.dig.delayed:
		state, _ := s.world.Block(p.dig.delayedPos.X, p.dig.delayedPos.Y, p.dig.delayedPos.Z)

		if block.IsAir(state) {
			p.dig.delayed = false
			return
		}

		// Vanilla 26.3 passes the start time here where it now takes the
		// time spent digging, which breaks the block on the next tick; this
		// counts the time spent, as vanilla did before.
		if s.updateCracks(p, state, p.dig.delayedPos, now-p.dig.delayedStart) >= 1 {
			p.dig.delayed = false
			s.destroyBlock(p, p.dig.delayedPos)
		}
	case p.dig.active:
		state, _ := s.world.Block(p.dig.pos.X, p.dig.pos.Y, p.dig.pos.Z)

		if block.IsAir(state) {
			s.showCracks(p, p.dig.pos, -1)
			p.dig.stage, p.dig.active = -1, false

			return
		}

		event := packet.LevelEventDestroyProgress

		if (now-p.dig.start)%4 == 0 {
			event = packet.LevelEventDestroyProgressSound
		}

		s.updateCracks(p, state, p.dig.pos, now-p.dig.start)
		s.levelEvent(p.dig.pos, event, int32(p.dig.face), nil)
	}
}

// updateCracks shows how far a player has dug a block after ticks of
// digging, when that changed, and returns how far, like vanilla's
// incrementDestroyProgress.
func (s *Server) updateCracks(p *Player, state block.StateID, pos block.Pos, ticks int64) float32 {
	progress := s.destroyProgress(p, state) * float32(ticks+1)

	if stage := crackStage(progress); stage != p.dig.stage {
		p.dig.stage = stage
		s.showCracks(p, pos, stage)
	}

	return progress
}

// crackStage returns how cracked a block dug that far looks, from 0 to 9, or
// 10 for one dug through.
func crackStage(progress float32) int32 {
	return int32(min(progress, 1) * 10)
}

// showCracks shows the players near a block, except the player digging it,
// how far it has been dug: stage 0 to 9, or -1 to stop showing cracks, like
// vanilla's ServerLevel.destroyBlockProgress.
func (s *Server) showCracks(digger *Player, pos block.Pos, stage int32) {
	pk := &packet.BlockDestruction{EntityID: digger.EntityID, Pos: packetPos(pos), Stage: int8(stage)}

	for _, p := range s.joinedPlayers() {
		if p == digger {
			continue
		}

		snap := p.snapshot()
		dx, dy, dz := float64(pos.X)-snap.X, float64(pos.Y)-snap.Y, float64(pos.Z)-snap.Z

		if dx*dx+dy*dy+dz*dz < crackRange*crackRange {
			p.Send(pk)
		}
	}
}

// destroyProgress returns how much of a block a player digs each tick, as a
// fraction of the block, like vanilla's getDestroyProgress: its digging speed
// divided by the block's hardness, and by 30 if the player harvests the block
// or 100 if not. Blocks that can't be broken never crack.
func (s *Server) destroyProgress(p *Player, state block.StateID) float32 {
	hardness := block.DestroyTime(state)

	if hardness == -1 {
		return 0
	}

	tool := p.heldStack(packet.HandMain)
	divisor := float32(100)

	if harvests(tool, state) {
		divisor = 30
	}

	return s.destroySpeed(p, tool, state) / hardness / divisor
}

// destroySpeed returns how fast a player digs a block with a tool, like
// vanilla's Player.getDestroySpeed: the tool's mining speed, plus the
// player's mining efficiency when the tool helps at all, times its block
// break speed, and its submerged mining speed while its eyes are underwater,
// and five times slower while it isn't on the ground.
func (s *Server) destroySpeed(p *Player, tool item.Stack, state block.StateID) float32 {
	speed := float32(1)

	if !tool.IsEmpty() {
		speed = item.PropertiesOf(tool.Item).MiningSpeed(block.ByState(state).ID)
	}

	snap := p.snapshot()

	p.mu.Lock()

	if speed > 1 {
		speed += float32(p.attributes.Value(attribute.MiningEfficiency))
	}

	speed *= float32(p.attributes.Value(attribute.BlockBreakSpeed))
	submerged := float32(p.attributes.Value(attribute.SubmergedMiningSpeed))
	p.mu.Unlock()

	if s.eyesInWater(snap) {
		speed *= submerged
	}

	if !snap.OnGround {
		speed /= 5
	}

	return speed
}

// destroyAndAck breaks a block a player broke, or shows the player the block
// again if it may not break it, like vanilla's destroyAndAck.
func (s *Server) destroyAndAck(p *Player, pos block.Pos) {
	if !s.destroyBlock(p, pos) {
		s.resendBlock(p, pos)
	}
}

// resendBlock shows a player the block at a position as it is, undoing a
// change its client predicted.
func (s *Server) resendBlock(p *Player, pos block.Pos) {
	if state, loaded := s.world.Block(pos.X, pos.Y, pos.Z); loaded {
		p.Send(&packet.BlockUpdate{Pos: packetPos(pos), State: int32(state)})
	}
}

// destroyBlock breaks a block a player broke, like vanilla's
// ServerPlayerGameMode.destroyBlock, leaving the fluid it held behind, and
// reports false if the player may not break it: in creative mode, weapons
// like swords break nothing. Everyone else sees it break; the player's
// client shows that itself. Outside creative mode it drops its loot and
// experience when broken with a tool that harvests it, rolled before it is
// removed so tall plants still see their other half, and wears out the tool,
// unless the block breaks at once. The blocks
// around it react to it going, which breaks the other half of doors, beds
// and tall plants, and whatever it held up.
func (s *Server) destroyBlock(p *Player, pos block.Pos) bool {
	creative := p.GameMode() == packet.GameModeCreative
	tool := p.heldStack(packet.HandMain)

	if creative && !tool.IsEmpty() && !item.PropertiesOf(tool.Item).CanDestroyBlocksInCreative() {
		return false
	}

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
			s.dropBlockExperience(pos, broken, tool)
		}

		level.SetBlock(pos, block.FluidState(broken), block.UpdateAll)

		if harvested {
			block.Broken(broken, level, pos)
		}

		destroyed = true
	})

	if !destroyed || creative {
		return true
	}

	if harvested {
		p.exhaust(food.ExhaustionMine)
	}

	if wear := minedWear(tool, broken); wear > 0 {
		s.wearOutEquipment(p, item.SlotMainHand, wear)
	}

	return true
}
