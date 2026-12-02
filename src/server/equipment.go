package server

import (
	"main/src/attribute"
	"main/src/enchantment"
	"main/src/item"
	"main/src/packet"
)

// registerEquipment keeps players' attributes in step with what they hold
// and wear, like vanilla's detectEquipmentUpdates: an item's attribute
// modifiers, and those its enchantments give, apply while it is in a slot
// they work in. Others see the equipment through entity tracking.
func (s *Server) registerEquipment() {
	s.ticks.every(1, func(t *tick) {
		for _, p := range t.players {
			p.mu.Lock()
			p.updateEquipment()
			p.mu.Unlock()
		}
	})
}

// updateEquipment removes the modifiers of items that left the player's
// equipment slots and applies those of items that arrived, unless they are
// broken. The caller holds p.mu.
func (p *Player) updateEquipment() {
	for _, slot := range item.PlayerSlots {
		last, current := p.lastEquipment[slot], p.inventory.Equipment(slot)

		if item.Equal(last, current) {
			continue
		}

		if !last.IsEmpty() {
			forEachModifier(last, slot, func(a *attribute.Attribute, m attribute.Modifier) { p.attributes.RemoveModifier(a, m.ID) })
		}

		if !current.IsEmpty() && !current.IsBroken() {
			forEachModifier(current, slot, p.attributes.AddModifier)
		}

		p.lastEquipment[slot] = current
	}
}

// forEachModifier calls fn with each attribute modifier a stack applies in an
// equipment slot, like vanilla's ItemStack.forEachModifier: its own and its
// enchantments'.
func forEachModifier(stack item.Stack, slot item.EquipmentSlot, fn func(*attribute.Attribute, attribute.Modifier)) {
	for _, m := range stack.AttributeModifiers() {
		if m.Slot.Contains(slot) {
			fn(m.Attribute, m.Modifier)
		}
	}

	enchantment.ForEachModifier(stack, slot, fn)
}

// equipment returns what the player holds and wears in each of its slots.
// The caller holds p.mu.
func (p *Player) equipment() []packet.Equipment {
	out := make([]packet.Equipment, len(item.PlayerSlots))

	for i, slot := range item.PlayerSlots {
		out[i] = packet.Equipment{Slot: slot, Stack: p.inventory.Equipment(slot)}
	}

	return out
}
