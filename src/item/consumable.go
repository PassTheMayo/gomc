package item

import (
	"slices"

	"main/src/protocol"
)

// Food is an item's food component: what eating it restores.
type Food struct {
	Nutrition    int32   `json:"nutrition"`
	Saturation   float32 `json:"saturation"`
	CanAlwaysEat bool    `json:"can_always_eat"`
}

// Animations of consumables.
const (
	AnimationEat   = "eat"
	AnimationDrink = "drink"
)

// Consume effect types the server acts on. The others give or take away
// status effects.
const (
	EffectTeleportRandomly = "minecraft:teleport_randomly"
	EffectPlaySound        = "minecraft:play_sound"
)

// Consumable is an item's consumable component: how long eating or drinking
// it takes and what happens when it's done.
type Consumable struct {
	ConsumeSeconds      float32
	Animation           string
	Sound               string
	HasConsumeParticles bool
	Effects             []ConsumeEffect
}

// ConsumeTicks returns how many ticks consuming takes.
func (c *Consumable) ConsumeTicks() int32 {
	return int32(c.ConsumeSeconds * 20)
}

// ConsumeEffect is something that happens when a consumable is consumed.
// Diameter applies to teleport_randomly and Sound to play_sound.
type ConsumeEffect struct {
	Type     string
	Diameter float32
	Sound    string
}

// UseCooldown is an item's use_cooldown component: how long using it puts
// it, and the other items of its group, on cooldown.
type UseCooldown struct {
	Seconds float32
	Group   string
}

// Ticks returns the cooldown's length in ticks.
func (c *UseCooldown) Ticks() int32 {
	return int32(c.Seconds * 20)
}

var (
	foodComponent         = components.MustID("minecraft:food")
	consumableComponent   = components.MustID("minecraft:consumable")
	useRemainderComponent = components.MustID("minecraft:use_remainder")
	useCooldownComponent  = components.MustID("minecraft:use_cooldown")
)

// Food returns the stack's food component, honouring a changed or removed
// one.
func (s Stack) Food() (Food, bool) {
	if slices.Contains(s.Removed, foodComponent) {
		return Food{}, false
	}

	if data, ok := s.component(foodComponent); ok {
		r := protocol.NewReader(data)
		f := Food{Nutrition: r.VarInt(), Saturation: r.Float(), CanAlwaysEat: r.Bool()}

		return f, r.Finish() == nil
	}

	if f := PropertiesOf(s.Item).Food; f != nil {
		return *f, true
	}

	return Food{}, false
}

// The consumable, use remainder and use cooldown accessors honour removed
// components but not changed ones, whose encodings the server doesn't decode:
// the item's defaults apply.

// Consumable returns the stack's consumable component, if it has one.
func (s Stack) Consumable() (*Consumable, bool) {
	c := PropertiesOf(s.Item).Consumable

	return c, c != nil && !slices.Contains(s.Removed, consumableComponent)
}

// UseRemainder returns the item a stack's used up item turns into, like the
// bowl of a stew.
func (s Stack) UseRemainder() (int32, bool) {
	id := PropertiesOf(s.Item).UseRemainder

	return id, id != 0 && !slices.Contains(s.Removed, useRemainderComponent)
}

// UseCooldown returns the cooldown using the stack starts, with its group
// defaulting to the item's name.
func (s Stack) UseCooldown() (UseCooldown, bool) {
	c := PropertiesOf(s.Item).UseCooldown

	if c == nil || slices.Contains(s.Removed, useCooldownComponent) {
		return UseCooldown{}, false
	}

	cooldown := *c

	if cooldown.Group == "" {
		cooldown.Group = itemRegistry.Entries[s.Item]
	}

	return cooldown, true
}
