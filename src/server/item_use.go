package server

import (
	"math"

	"main/src/item"
	"main/src/packet"
)

// itemUse is an item a player is using, like food it is eating: the hand
// it's in, the stack, how many more ticks using it takes and how it's used.
type itemUse struct {
	hand      int32
	stack     item.Stack
	remaining int32
	behavior  *itemUseBehavior
}

// active reports whether the player is using an item.
func (u itemUse) active() bool {
	return u.behavior != nil
}

// flags returns the living entity flags that show others the item in use.
func (u itemUse) flags() int8 {
	switch {
	case !u.active():
		return 0
	case u.hand == packet.HandOff:
		return packet.LivingUsingItem | packet.LivingOffHand
	}

	return packet.LivingUsingItem
}

// itemUseBehavior is how a kind of item is used by holding right-click, like
// eating food. Features add behaviors with addItemUse.
type itemUseBehavior struct {
	// match selects the stacks the behavior applies to.
	match func(stack item.Stack) bool

	// start returns how many ticks using a stack takes, or false if the
	// player can't use it now. Zero ticks finish the use at once.
	start func(p *Player, stack item.Stack) (int32, bool)

	// tick runs every tick of use, with the ticks that were left. It may be
	// nil.
	tick func(p *Player, stack item.Stack, remaining int32)

	// finish runs when the use time is up and returns the stack the hand
	// holds afterwards.
	finish func(p *Player, stack item.Stack) item.Stack
}

// addItemUse adds a way of using items. The first behavior matching a stack
// is used.
func (s *Server) addItemUse(b itemUseBehavior) {
	s.itemUses = append(s.itemUses, &b)
}

// registerItemUse handles right-clicks with items that don't target a block
// and the timers of items used by holding right-click, like vanilla's
// startUsingItem and updatingUsingItem. Letting go stops the use, and so does
// switching to another item.
func (s *Server) registerItemUse() {
	on(&s.router, s.handleUseItem)

	on(&s.router, func(p *Player, pk *packet.PlayerAction) {
		if pk.Action == packet.ActionReleaseUseItem {
			p.mu.Lock()
			p.using = itemUse{}
			p.mu.Unlock()
		}
	})

	s.ticks.every(1, func(t *tick) {
		for _, p := range t.players {
			s.tickItemUse(p)
		}
	})
}

// handleUseItem starts using the item in the hand the player right-clicked
// with, unless it is still loading, dead, a spectator, already using an item
// or the item is on cooldown.
func (s *Server) handleUseItem(p *Player, pk *packet.UseItem) {
	defer p.Send(&packet.BlockChangedAck{Sequence: pk.Sequence})

	if pk.Hand != packet.HandMain && pk.Hand != packet.HandOff || p.GameMode() == packet.GameModeSpectator {
		return
	}

	p.mu.Lock()

	if !p.loaded() || p.health.Dead() || p.using.active() {
		p.mu.Unlock()
		return
	}

	// The client sends where it looked when it right-clicked.
	p.yaw, p.pitch = wrapDegrees(pk.Yaw), max(-90, min(wrapDegrees(pk.Pitch), 90))
	stack := p.handStack(pk.Hand)
	p.mu.Unlock()

	if stack.IsEmpty() || p.onCooldown(stack, s.tickCount.Load()) {
		return
	}

	b := s.itemUseFor(stack)

	if b == nil {
		return
	}

	ticks, ok := b.start(p, stack)

	if !ok {
		return
	}

	u := itemUse{hand: pk.Hand, stack: stack, remaining: ticks, behavior: b}

	if ticks <= 0 {
		s.completeItemUse(p, u)
		return
	}

	p.mu.Lock()
	p.using = u
	p.mu.Unlock()
}

// itemUseFor returns the behavior of a stack, or nil if it can't be used.
func (s *Server) itemUseFor(stack item.Stack) *itemUseBehavior {
	for _, b := range s.itemUses {
		if b.match(stack) {
			return b
		}
	}

	return nil
}

// tickItemUse advances the item a player uses by a tick and finishes using
// it when its time is up. Using stops if the player no longer holds that
// item.
func (s *Server) tickItemUse(p *Player) {
	p.mu.Lock()
	u := p.using

	if !u.active() {
		p.mu.Unlock()
		return
	}

	held := p.handStack(u.hand)

	if held.IsEmpty() || held.Item != u.stack.Item {
		p.using = itemUse{}
		p.mu.Unlock()

		return
	}

	u.stack = held
	u.remaining--
	p.using = u
	p.mu.Unlock()

	if u.behavior.tick != nil {
		u.behavior.tick(p, u.stack, u.remaining+1)
	}

	if u.remaining <= 0 {
		s.finishItemUse(p, u)
	}
}

// finishItemUse completes using an item whose use time is up, like vanilla's
// completeUsingItem: the client stops its animation, and the item takes
// effect.
func (s *Server) finishItemUse(p *Player, u itemUse) {
	p.Send(&packet.EntityEvent{EntityID: p.EntityID, Event: packet.EntityEventUseItemComplete})
	s.completeItemUse(p, u)
}

// completeItemUse makes a used item take effect: the hand gets the stack the
// item turns into, unless the player swapped it for another stack meanwhile.
func (s *Server) completeItemUse(p *Player, u itemUse) {
	p.mu.Lock()
	same := item.Equal(p.handStack(u.hand), u.stack)
	p.using = itemUse{}
	p.mu.Unlock()

	if !same {
		return
	}

	result := u.behavior.finish(p, u.stack)

	p.mu.Lock()
	p.inventory.SetHand(u.hand == packet.HandOff, result)
	slot := p.inventory.HandSlot(u.hand == packet.HandOff)
	p.mu.Unlock()

	p.sendSlots([]int{slot})
}

// wrapDegrees wraps an angle into [-180, 180).
func wrapDegrees(deg float32) float32 {
	wrapped := float32(math.Mod(float64(deg), 360))

	switch {
	case wrapped >= 180:
		wrapped -= 360
	case wrapped < -180:
		wrapped += 360
	}

	return wrapped
}
