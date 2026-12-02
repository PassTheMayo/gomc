package server

import (
	"math/rand/v2"

	"main/src/block"
	"main/src/enchantment"
	"main/src/item"
	"main/src/packet"
)

var (
	shears = itemRegistry.MustID("minecraft:shears")

	// fireBlocks don't wear out shears that break them.
	fireBlocks = blockTag("minecraft:fire")
)

// wear is an item that wore out while its player's lock was held, to
// announce once the lock is released.
type wear struct {
	slot     item.EquipmentSlot
	menuSlot int
	broke    bool
}

// wearOut damages the item in an equipment slot like vanilla's
// ItemStack.hurtAndBreak: creative players' items don't wear, enchantments
// like unbreaking may spare it some of the damage, and an item worn out
// completely breaks. It reports whether the item wore. The caller holds p.mu
// and passes the wear to announceWear once it releases it.
func (p *Player) wearOut(slot item.EquipmentSlot, amount int32, r *rand.Rand) (wear, bool) {
	stack := p.inventory.Equipment(slot)

	if !stack.IsDamageable() || p.GameMode() == packet.GameModeCreative {
		return wear{}, false
	}

	if amount > 0 {
		amount = enchantment.ProcessDurabilityChange(stack, amount, r)
	}

	if amount == 0 {
		return wear{}, false
	}

	stack = stack.WithDamage(stack.Damage() + amount)
	broke := stack.IsBroken()

	if broke {
		stack = stack.WithCount(stack.Count - 1)
	}

	return wear{slot: slot, menuSlot: p.inventory.SetEquipment(slot, stack), broke: broke}, true
}

// announceWear shows the player and everyone who sees it the items that
// broke breaking, with their sound and particles, then sends the player its
// worn items. Viewers still see the broken items until their equipment is
// next synced, so their clients know what broke.
func (s *Server) announceWear(p *Player, worn []wear) {
	if len(worn) == 0 {
		return
	}

	slots := make([]int, len(worn))

	for i, w := range worn {
		if w.broke {
			event := &packet.EntityEvent{EntityID: p.EntityID, Event: packet.EntityEventItemBroke[w.slot]}
			s.entities.SendToViewers(p.EntityID, event)
			p.Send(event)
		}

		slots[i] = w.menuSlot
	}

	p.sendSlots(slots)
}

// wearOutEquipment wears out one of a player's items, like a weapon that
// hit or a tool that mined.
func (s *Server) wearOutEquipment(p *Player, slot item.EquipmentSlot, amount int32) {
	p.mu.Lock()
	w, ok := p.wearOut(slot, amount, newRand())
	p.mu.Unlock()

	if ok {
		s.announceWear(p, []wear{w})
	}
}

// minedWear returns how much breaking a block wears out a tool, like
// vanilla's Item.mineBlock: a tool's damage per block, except for blocks
// that break at once. Shears wear on everything but fire, like vanilla's
// ShearsItem.
func minedWear(tool item.Stack, state block.StateID) int32 {
	t := item.PropertiesOf(tool.Item).Tool

	switch {
	case tool.IsEmpty() || t == nil || t.DamagePerBlock <= 0:
		return 0
	case tool.Item == shears && inTag(fireBlocks, state):
		return 0
	case tool.Item != shears && block.DestroyTime(state) == 0:
		return 0
	}

	return t.DamagePerBlock
}

// newRand returns a source of random rolls for one action.
func newRand() *rand.Rand {
	return rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64()))
}
