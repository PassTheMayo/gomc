package item

import "slices"

// EquipmentSlot is where an entity holds or wears an item, numbered like
// vanilla's EquipmentSlot.
type EquipmentSlot uint8

// Equipment slots. Players have the hands and the armor slots; the body and
// saddle slots belong to animals.
const (
	SlotMainHand EquipmentSlot = iota
	SlotOffHand
	SlotFeet
	SlotLegs
	SlotChest
	SlotHead
	SlotBody
	SlotSaddle
)

// PlayerSlots are the equipment slots of players.
var PlayerSlots = []EquipmentSlot{SlotMainHand, SlotOffHand, SlotFeet, SlotLegs, SlotChest, SlotHead}

var slotNames = [...]string{"mainhand", "offhand", "feet", "legs", "chest", "head", "body", "saddle"}

// Name returns the slot's vanilla name, such as mainhand.
func (s EquipmentSlot) Name() string {
	return slotNames[s]
}

// IsArmor reports whether the slot holds armor, which shields its wearer.
func (s EquipmentSlot) IsArmor() bool {
	return s >= SlotFeet && s <= SlotHead || s == SlotBody
}

// parseSlot returns the slot with a vanilla name.
func parseSlot(name string) (EquipmentSlot, bool) {
	i := slices.Index(slotNames[:], name)

	return EquipmentSlot(i), i >= 0
}

// SlotGroup is a set of equipment slots that attribute modifiers and
// enchantments apply in, numbered like vanilla's EquipmentSlotGroup.
type SlotGroup uint8

// Slot groups.
const (
	GroupAny SlotGroup = iota
	GroupMainHand
	GroupOffHand
	GroupHand
	GroupFeet
	GroupLegs
	GroupChest
	GroupHead
	GroupArmor
	GroupBody
	GroupSaddle
)

var groupNames = [...]string{"any", "mainhand", "offhand", "hand", "feet", "legs", "chest", "head", "armor", "body", "saddle"}

// ParseSlotGroup returns the slot group with a vanilla name, such as armor.
func ParseSlotGroup(name string) (SlotGroup, bool) {
	i := slices.Index(groupNames[:], name)

	return SlotGroup(i), i >= 0
}

// groupSlot holds the slot of each group of a single slot.
var groupSlot = [...]EquipmentSlot{
	GroupMainHand: SlotMainHand,
	GroupOffHand:  SlotOffHand,
	GroupFeet:     SlotFeet,
	GroupLegs:     SlotLegs,
	GroupChest:    SlotChest,
	GroupHead:     SlotHead,
	GroupBody:     SlotBody,
	GroupSaddle:   SlotSaddle,
}

// Contains reports whether a slot is in the group.
func (g SlotGroup) Contains(s EquipmentSlot) bool {
	switch g {
	case GroupAny:
		return true
	case GroupHand:
		return s == SlotMainHand || s == SlotOffHand
	case GroupArmor:
		return s.IsArmor()
	}

	return groupSlot[g] == s
}

// defaultEquipSound is the sound of putting on an item without its own.
const defaultEquipSound = "minecraft:item.armor.equip_generic"

// Equippable is an item's equippable component for an item players wear:
// the slot, the sound of putting it on, whether right-clicking with it puts
// it on and whether it wears out when its wearer is hurt.
type Equippable struct {
	Slot         EquipmentSlot
	Sound        string
	Swappable    bool
	DamageOnHurt bool
}

var equippableComponent = components.MustID("minecraft:equippable")

// Equippable returns how the stack is worn, if players can wear it. It
// honours a removed component but not a changed one, whose encoding the
// server doesn't decode.
func (s Stack) Equippable() (*Equippable, bool) {
	e := PropertiesOf(s.Item).Equippable

	return e, e != nil && !s.IsEmpty() && !slices.Contains(s.Removed, equippableComponent)
}
