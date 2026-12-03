// Package attribute implements entity attributes like vanilla's AttributeMap:
// values such as armor and attack speed, which start at a base and change
// with the modifiers of worn items, enchantments and game modes.
package attribute

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math"

	"main/src/registry"
)

// attributes.json holds every vanilla attribute's default value, bounds and
// whether clients are told about it.
//
//go:embed attributes.json
var attributesJSON []byte

// Attribute is an entry of the minecraft:attribute registry.
type Attribute struct {
	Name     string
	ID       int32
	Default  float64
	Min, Max float64

	// Syncable reports whether clients are told the attribute's value, like
	// armor for the armor bar and attack speed for the attack indicator.
	// Others, like attack damage, only matter to the server.
	Syncable bool
}

var byID = load()

// Vanilla attributes the server uses.
var (
	Armor                  = mustByName("minecraft:armor")
	ArmorToughness         = mustByName("minecraft:armor_toughness")
	AttackDamage           = mustByName("minecraft:attack_damage")
	AttackKnockback        = mustByName("minecraft:attack_knockback")
	AttackSpeed            = mustByName("minecraft:attack_speed")
	BlockBreakSpeed        = mustByName("minecraft:block_break_speed")
	BlockInteractionRange  = mustByName("minecraft:block_interaction_range")
	EntityInteractionRange = mustByName("minecraft:entity_interaction_range")
	KnockbackResistance    = mustByName("minecraft:knockback_resistance")
	MaxHealth              = mustByName("minecraft:max_health")
	MiningEfficiency       = mustByName("minecraft:mining_efficiency")
	MovementSpeed          = mustByName("minecraft:movement_speed")
	SubmergedMiningSpeed   = mustByName("minecraft:submerged_mining_speed")
	SweepingDamageRatio    = mustByName("minecraft:sweeping_damage_ratio")
)

func load() []*Attribute {
	var raw map[string]struct {
		Default  float64 `json:"default"`
		Min      float64 `json:"min"`
		Max      float64 `json:"max"`
		Syncable bool    `json:"syncable"`
	}

	if err := json.Unmarshal(attributesJSON, &raw); err != nil {
		panic(fmt.Errorf("attribute: decoding attributes.json: %w", err))
	}

	reg := registry.MustGet(registry.Attribute)
	out := make([]*Attribute, len(reg.Entries))

	for id, name := range reg.Entries {
		r, ok := raw[name]

		if !ok {
			panic("attribute: attributes.json lacks " + name)
		}

		out[id] = &Attribute{Name: name, ID: int32(id), Default: r.Default, Min: r.Min, Max: r.Max, Syncable: r.Syncable}
	}

	return out
}

func mustByName(name string) *Attribute {
	a, ok := ByName(name)

	if !ok {
		panic("attribute: unknown attribute " + name)
	}

	return a
}

// ByName returns the attribute with a namespaced name, such as
// minecraft:armor.
func ByName(name string) (*Attribute, bool) {
	id, ok := registry.MustGet(registry.Attribute).ID(name)

	if !ok {
		return nil, false
	}

	return byID[id], true
}

// ByID returns the attribute with a registry ID.
func ByID(id int32) (*Attribute, bool) {
	if id < 0 || int(id) >= len(byID) {
		return nil, false
	}

	return byID[id], true
}

// Sanitize brings a value into the attribute's bounds, like vanilla's
// RangedAttribute.
func (a *Attribute) Sanitize(v float64) float64 {
	if math.IsNaN(v) {
		return a.Min
	}

	return max(a.Min, min(v, a.Max))
}
