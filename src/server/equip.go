package server

import (
	"main/src/item"
	"main/src/packet"
	"main/src/physics"
)

// bindingCurse keeps armor on unless the player is in creative mode.
var bindingCurse = item.Enchantment("minecraft:binding_curse")

// registerEquipping lets players put on armor and other items they wear by
// right-clicking with them, like vanilla's Equippable.swapWithEquipmentSlot:
// the item swaps places with what the player wore. Items cursed with binding
// stay on outside creative mode.
func (s *Server) registerEquipping() {
	s.addItemUse(itemUseBehavior{
		match: func(stack item.Stack) bool {
			e, ok := stack.Equippable()
			return ok && e.Swappable
		},
		start:  s.startEquipping,
		finish: s.equip,
	})
}

// startEquipping reports whether the player can put on a stack, which it
// does at once: not when it already wears the same, or wears a cursed item.
func (s *Server) startEquipping(p *Player, stack item.Stack) (int32, bool) {
	e, _ := stack.Equippable()

	p.mu.Lock()
	worn := p.inventory.Equipment(e.Slot)
	p.mu.Unlock()

	cursed := worn.EnchantmentLevel(bindingCurse) > 0 && p.GameMode() != packet.GameModeCreative

	return 0, !cursed && !item.SameItemSameComponents(stack, worn)
}

// equip puts one of a stack on and returns what the hand holds afterwards:
// what the player wore, which goes into the inventory instead if more of the
// stack is left. Creative players keep what they put on.
func (s *Server) equip(p *Player, stack item.Stack) item.Stack {
	e, _ := stack.Equippable()
	creative := p.GameMode() == packet.GameModeCreative

	p.mu.Lock()
	worn := p.inventory.Equipment(e.Slot)
	slot := p.inventory.SetEquipment(e.Slot, stack.WithCount(1))
	p.mu.Unlock()

	p.sendSlots([]int{slot})
	s.onEquip(p, e.Slot, worn, stack)

	switch {
	case stack.Count > 1:
		s.giveOrDrop(p, worn)

		if creative {
			return stack
		}

		return stack.WithCount(stack.Count - 1)
	case creative && worn.IsEmpty():
		return stack
	}

	return worn
}

// onEquip plays the sound of putting on an item that a player moved into the
// slot it is worn in, like vanilla's onEquipItem, for everyone nearby.
func (s *Server) onEquip(p *Player, slot item.EquipmentSlot, old, new item.Stack) {
	if p.GameMode() == packet.GameModeSpectator || item.SameItemSameComponents(old, new) {
		return
	}

	if e, ok := new.Equippable(); ok && e.Slot == slot {
		snap := p.snapshot()
		s.playSound(physics.Vec3{X: snap.X, Y: snap.Y, Z: snap.Z}, e.Sound, packet.SoundSourcePlayers, 1, 1, nil)
	}
}

// equipSounds plays the sounds of putting on the items a player's own
// action, like a click in its inventory, moved into its equipment slots,
// given what the slots held before.
func (s *Server) equipSounds(p *Player, before []packet.Equipment) {
	p.mu.Lock()
	after := p.equipment()
	p.mu.Unlock()

	for i, e := range after {
		s.onEquip(p, e.Slot, before[i].Stack, e.Stack)
	}
}
