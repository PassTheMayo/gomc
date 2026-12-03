// Package enchantment applies the effects of vanilla's data-driven
// enchantments, like sharpness's extra damage, protection's damage reduction
// and unbreaking's durability, from their definitions in the vanilla data
// pack.
package enchantment

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"sync"

	"main/src/attribute"
	"main/src/item"
	"main/src/loot"
	"main/src/registry"
)

// enchantments.json holds the slots and the effects the server applies of
// every vanilla enchantment.
//
//go:embed enchantments.json
var enchantmentsJSON []byte

// Effect components the server applies.
const (
	componentDamage             = "minecraft:damage"
	componentKnockback          = "minecraft:knockback"
	componentDamageProtection   = "minecraft:damage_protection"
	componentArmorEffectiveness = "minecraft:armor_effectiveness"
	componentItemDamage         = "minecraft:item_damage"
	componentAttributes         = "minecraft:attributes"
	componentBlockExperience    = "minecraft:block_experience"
	componentRepairWithXP       = "minecraft:repair_with_xp"
)

// Enchantment is an entry of the minecraft:enchantment registry: the slots
// its effects work in and the effects themselves, by effect component.
type Enchantment struct {
	Name string
	ID   int32

	slots      []item.SlotGroup
	values     map[string][]conditionalEffect
	attributes []attributeEffect
}

// conditionalEffect is a value effect that applies when its requirements
// pass.
type conditionalEffect struct {
	effect       valueEffect
	requirements loot.Predicate
}

// attributeEffect is an attribute modifier the enchantment gives the entity
// wearing or holding it.
type attributeEffect struct {
	id        string
	attribute *attribute.Attribute
	amount    loot.LevelBased
	operation attribute.Operation
}

// byID returns every enchantment, indexed by registry ID. It loads them on
// first use, once the value effect decoders are registered.
var byID = sync.OnceValue(func() []*Enchantment {
	var raw map[string]struct {
		Slots   []string                   `json:"slots"`
		Effects map[string]json.RawMessage `json:"effects"`
	}

	if err := json.Unmarshal(enchantmentsJSON, &raw); err != nil {
		panic(fmt.Errorf("enchantment: decoding enchantments.json: %w", err))
	}

	reg := registry.MustGet(registry.Enchantment)
	out := make([]*Enchantment, len(reg.Entries))

	for id, name := range reg.Entries {
		r, ok := raw[name]

		if !ok {
			panic("enchantment: enchantments.json lacks " + name)
		}

		e := &Enchantment{Name: name, ID: int32(id), values: make(map[string][]conditionalEffect)}

		for _, s := range r.Slots {
			group, ok := item.ParseSlotGroup(s)

			if !ok {
				panic(fmt.Errorf("enchantment: %s has unknown slot %q", name, s))
			}

			e.slots = append(e.slots, group)
		}

		for component, data := range r.Effects {
			if err := e.decodeEffects(component, data); err != nil {
				panic(fmt.Errorf("enchantment: %s %s: %w", name, component, err))
			}
		}

		out[id] = e
	}

	return out
})

// decodeEffects decodes the effects of one effect component.
func (e *Enchantment) decodeEffects(component string, data json.RawMessage) error {
	if component == componentAttributes {
		var raw []struct {
			Amount    json.RawMessage `json:"amount"`
			Attribute string          `json:"attribute"`
			ID        string          `json:"id"`
			Operation string          `json:"operation"`
		}

		if err := decodeStrict(data, &raw); err != nil {
			return err
		}

		for _, r := range raw {
			a, ok := attribute.ByName(r.Attribute)
			op, known := attribute.ParseOperation(r.Operation)

			if !ok || !known {
				return fmt.Errorf("unknown attribute %s or operation %s", r.Attribute, r.Operation)
			}

			amount, err := loot.DecodeLevelBased(r.Amount)

			if err != nil {
				return err
			}

			e.attributes = append(e.attributes, attributeEffect{id: r.ID, attribute: a, amount: amount, operation: op})
		}

		return nil
	}

	switch component {
	case componentDamage, componentKnockback, componentDamageProtection, componentArmorEffectiveness, componentItemDamage,
		componentBlockExperience, componentRepairWithXP:
	default:
		return fmt.Errorf("unsupported effect component")
	}

	var raw []struct {
		Effect       json.RawMessage `json:"effect"`
		Requirements json.RawMessage `json:"requirements"`
	}

	if err := decodeStrict(data, &raw); err != nil {
		return err
	}

	for _, r := range raw {
		effect, err := decodeValueEffect(r.Effect)

		if err != nil {
			return err
		}

		requirements, err := loot.DecodePredicate(r.Requirements)

		if err != nil {
			return err
		}

		e.values[component] = append(e.values[component], conditionalEffect{effect: effect, requirements: requirements})
	}

	return nil
}

// ByID returns the enchantment with a registry ID.
func ByID(id int32) (*Enchantment, bool) {
	all := byID()

	if id < 0 || int(id) >= len(all) {
		return nil, false
	}

	return all[id], true
}

// matchingSlot reports whether the enchantment's effects work in a slot,
// like protection on armor but not in a hand.
func (e *Enchantment) matchingSlot(slot item.EquipmentSlot) bool {
	for _, g := range e.slots {
		if g.Contains(slot) {
			return true
		}
	}

	return false
}

// decodeStrict decodes an object into v, failing on fields v doesn't have so
// that unsupported options are noticed instead of ignored.
func decodeStrict(raw json.RawMessage, v any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()

	return dec.Decode(v)
}
