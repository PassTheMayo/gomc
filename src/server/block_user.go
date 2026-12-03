package server

import (
	"main/src/block"
	"main/src/item"
	"main/src/packet"
	"main/src/uuid"
)

// blockUser is a player clicking a block with one of its hands, as block
// behaviour sees it.
type blockUser struct {
	s    *Server
	p    *Player
	hand int32
}

// ID implements block.User.
func (u *blockUser) ID() uuid.UUID {
	return u.p.Profile.ID
}

// Position implements block.User.
func (u *blockUser) Position() (x, y, z float64) {
	snap := u.p.snapshot()

	return snap.X, snap.Y, snap.Z
}

// OpenSignEditor implements block.User.
func (u *blockUser) OpenSignEditor(pos block.Pos, front bool) {
	u.s.openSignEditor(u.p, pos, front)
}

// Facing implements block.User.
func (u *blockUser) Facing() block.Direction {
	return block.HorizontalFacing(u.p.snapshot().Yaw)
}

// HeldItem implements block.User.
func (u *blockUser) HeldItem() string {
	held := u.p.heldStack(u.hand)

	if held.IsEmpty() || int(held.Item) >= len(itemRegistry.Entries) {
		return ""
	}

	return itemRegistry.Entries[held.Item]
}

// ConsumeHeld implements block.User.
func (u *blockUser) ConsumeHeld() {
	if u.p.GameMode() == packet.GameModeCreative {
		return
	}

	off := u.hand == packet.HandOff

	u.p.mu.Lock()
	held := u.p.handStack(u.hand)
	u.p.inventory.SetHand(off, held.WithCount(held.Count-1))
	slot := u.p.inventory.HandSlot(off)
	u.p.mu.Unlock()

	u.p.sendSlots([]int{slot})
}

// MayBuild implements block.User.
func (u *blockUser) MayBuild() bool {
	return u.p.canEditBlocks()
}

// CanEat implements block.User: the hungry may eat, and so may those who
// can't get hungry.
func (u *blockUser) CanEat() bool {
	if isInvulnerable(u.p.GameMode()) {
		return true
	}

	u.p.mu.Lock()
	defer u.p.mu.Unlock()

	return u.p.food.NeedsFood()
}

// Eat implements block.User.
func (u *blockUser) Eat(nutrition int32, saturationModifier float32) {
	u.p.mu.Lock()
	u.p.food.Eat(nutrition, float32(nutrition)*saturationModifier*2)
	u.p.mu.Unlock()
}

// Give implements block.User.
func (u *blockUser) Give(name string) {
	id, ok := itemRegistry.ID(name)

	if !ok {
		return
	}

	u.p.mu.Lock()
	rest, changed := u.p.inventory.Add(item.Of(id, 1), u.p.GameMode() == packet.GameModeCreative)
	u.p.mu.Unlock()

	u.p.sendSlots(changed)

	if !rest.IsEmpty() {
		u.s.dropFromPlayer(u.p, rest)
	}
}
