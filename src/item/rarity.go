package item

import (
	"slices"

	"main/src/nbt"
	"main/src/text"
)

// Rarity is how rare an item is, which colors its name, numbered like
// vanilla's Rarity.
type Rarity int32

// Rarities.
const (
	Common Rarity = iota
	Uncommon
	Rare
	Epic
)

var (
	rarityNames  = [...]string{"common", "uncommon", "rare", "epic"}
	rarityColors = [...]string{"white", "yellow", "aqua", "light_purple"}

	rarityComponent     = components.MustID("minecraft:rarity")
	customNameComponent = components.MustID("minecraft:custom_name")
)

// parseRarity returns the rarity with a vanilla name.
func parseRarity(name string) (Rarity, bool) {
	i := slices.Index(rarityNames[:], name)

	return Rarity(i), i >= 0
}

// Rarity returns the stack's rarity, honouring a changed or removed rarity
// component. Enchanting makes common and uncommon items rare and rare items
// epic.
func (s Stack) Rarity() Rarity {
	rarity := Rarity(s.intComponent(rarityComponent, int32(PropertiesOf(s.Item).Rarity)))

	if rarity < Common || rarity > Epic {
		rarity = Common
	}

	if !s.IsEnchanted() {
		return rarity
	}

	switch rarity {
	case Common, Uncommon:
		return Rare
	case Rare:
		return Epic
	}

	return rarity
}

// CustomName returns the name the stack was given, like in an anvil.
func (s Stack) CustomName() (text.Component, bool) {
	data, ok := s.component(customNameComponent)

	if !ok || slices.Contains(s.Removed, customNameComponent) {
		return text.Component{}, false
	}

	tag, _, err := nbt.Decode(data)

	if err != nil {
		return text.Component{}, false
	}

	return text.FromNBT(tag), true
}

// NamedDisplayName returns how a renamed stack is shown in chat, like
// vanilla's ItemStack.getDisplayName: its name in square brackets, in
// italics and colored by its rarity. Unlike vanilla, hovering over it shows
// nothing, since the server can't describe the stack's components.
func (s Stack) NamedDisplayName() (text.Component, bool) {
	name, ok := s.CustomName()

	if !ok {
		return text.Component{}, false
	}

	italic := text.Component{Italic: true, Extra: []text.Component{name}}

	return text.Translatable("chat.square_brackets", italic).Colored(rarityColors[s.Rarity()]), true
}
