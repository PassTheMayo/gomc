// Package loot generates items from vanilla loot tables. Conditions,
// modifiers and number providers are looked up by their JSON type, so new
// types plug in by registering a decoder. Enchantment requirements use the
// same conditions.
package loot

import (
	"math/rand/v2"

	"main/src/block"
	"main/src/damage"
	"main/src/item"
)

// Context is what a loot table or an enchantment requirement can inspect.
type Context struct {
	// State is the block whose loot is generated.
	State block.StateID

	// Tool is the stack the block was broken with, or the enchanted item, empty
	// if none.
	Tool item.Stack

	// This is the entity the context is about: the player that broke a block,
	// or the entity an enchantment's effect applies to. Nil if there is none.
	This *Entity

	// Damage is the damage an enchantment's effect reacts to, nil if none.
	Damage *damage.Source

	// EnchantmentLevel is the level of the enchantment whose effect is being
	// worked out.
	EnchantmentLevel int32

	// ExplosionRadius is the radius of the explosion that broke the block, or
	// 0 if it wasn't an explosion.
	ExplosionRadius float32

	// BlockAt returns the block at an offset from the broken block.
	BlockAt func(dx, dy, dz int) block.StateID

	// Rand is the source of every random roll.
	Rand *rand.Rand
}

// Entity is what conditions can tell about an entity.
type Entity struct {
	// Type is the entity's entity_type registry ID.
	Type int32
}

// enchantmentLevel returns the level of an enchantment on the tool.
func (c *Context) enchantmentLevel(enchantment int32) int32 {
	if c.Tool.IsEmpty() {
		return 0
	}

	return c.Tool.EnchantmentLevel(enchantment)
}
