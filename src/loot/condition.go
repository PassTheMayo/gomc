package loot

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"main/src/block"
	"main/src/item"
	"main/src/registry"
)

// condition decides whether a pool, entry or modifier applies.
type condition interface {
	test(ctx *Context) bool
}

var conditionTypes = decoders[condition]{}

// decodeCondition decodes a condition, where an array means all of them.
func decodeCondition(raw json.RawMessage) (condition, error) {
	if bytes.HasPrefix(bytes.TrimSpace(raw), []byte("[")) {
		terms, err := decodeList(raw, decodeCondition)

		return allOf(terms), err
	}

	return conditionTypes.decode("condition", raw)
}

// passes reports whether an optional condition holds.
func passes(c condition, ctx *Context) bool {
	return c == nil || c.test(ctx)
}

// Predicate is a condition used outside loot tables, like an enchantment
// effect's requirements.
type Predicate struct {
	c condition
}

// DecodePredicate decodes a condition. An absent one always passes.
func DecodePredicate(raw json.RawMessage) (Predicate, error) {
	if len(raw) == 0 {
		return Predicate{}, nil
	}

	c, err := decodeCondition(raw)

	return Predicate{c}, err
}

// Test reports whether the condition holds.
func (p Predicate) Test(ctx *Context) bool {
	return passes(p.c, ctx)
}

func init() {
	conditionTypes["minecraft:all_of"] = func(raw json.RawMessage) (condition, error) {
		terms, err := decodeTerms(raw)

		return allOf(terms), err
	}

	conditionTypes["minecraft:any_of"] = func(raw json.RawMessage) (condition, error) {
		terms, err := decodeTerms(raw)

		return anyOf(terms), err
	}

	conditionTypes["minecraft:inverted"] = func(raw json.RawMessage) (condition, error) {
		var v struct {
			Type string          `json:"type"`
			Term json.RawMessage `json:"term"`
		}

		if err := decodeStrict(raw, &v); err != nil {
			return nil, err
		}

		term, err := decodeCondition(v.Term)

		return inverted{term}, err
	}

	conditionTypes["minecraft:survives_explosion"] = func(raw json.RawMessage) (condition, error) {
		var v struct {
			Type string `json:"type"`
		}

		return survivesExplosion{}, decodeStrict(raw, &v)
	}

	conditionTypes["minecraft:random_chance"] = func(raw json.RawMessage) (condition, error) {
		var v struct {
			Type   string          `json:"type"`
			Chance json.RawMessage `json:"chance"`
		}

		if err := decodeStrict(raw, &v); err != nil {
			return nil, err
		}

		chance, err := decodeNumber(v.Chance)

		return randomChance{chance}, err
	}

	conditionTypes["minecraft:table_bonus"] = func(raw json.RawMessage) (condition, error) {
		var v struct {
			Type        string    `json:"type"`
			Enchantment string    `json:"enchantment"`
			Chances     []float32 `json:"chances"`
		}

		if err := decodeStrict(raw, &v); err != nil {
			return nil, err
		}

		if len(v.Chances) == 0 {
			return nil, fmt.Errorf("table_bonus without chances")
		}

		return tableBonus{enchantment: item.Enchantment(v.Enchantment), chances: v.Chances}, nil
	}

	conditionTypes["minecraft:match_block"] = func(raw json.RawMessage) (condition, error) {
		var v struct {
			Type string `json:"type"`
			blockPredicateJSON
		}

		if err := decodeStrict(raw, &v); err != nil {
			return nil, err
		}

		pred, err := v.decode()

		return matchBlock{pred}, err
	}

	conditionTypes["minecraft:location_check"] = func(raw json.RawMessage) (condition, error) {
		var v struct {
			Type      string `json:"type"`
			OffsetX   int    `json:"offsetX"`
			OffsetY   int    `json:"offsetY"`
			OffsetZ   int    `json:"offsetZ"`
			Predicate struct {
				Block blockPredicateJSON `json:"block"`
			} `json:"predicate"`
		}

		if err := decodeStrict(raw, &v); err != nil {
			return nil, err
		}

		pred, err := v.Predicate.Block.decode()

		return locationCheck{dx: v.OffsetX, dy: v.OffsetY, dz: v.OffsetZ, block: pred}, err
	}

	conditionTypes["minecraft:entity_properties"] = func(raw json.RawMessage) (condition, error) {
		var v struct {
			Type      string `json:"type"`
			Entity    string `json:"entity"`
			Predicate struct {
				EntityType json.RawMessage `json:"minecraft:entity_type"`
			} `json:"predicate"`
		}

		if err := decodeStrict(raw, &v); err != nil {
			return nil, err
		}

		target, ok := entityTargets[v.Entity]

		if !ok {
			return nil, fmt.Errorf("entity_properties of %q is not supported", v.Entity)
		}

		c := entityProperties{target: target}

		if v.Predicate.EntityType != nil {
			var err error

			if c.types, err = decodeSet(v.Predicate.EntityType, registry.EntityType); err != nil {
				return nil, err
			}
		}

		return c, nil
	}

	conditionTypes["minecraft:damage_source_properties"] = func(raw json.RawMessage) (condition, error) {
		var v struct {
			Type      string `json:"type"`
			Predicate struct {
				Tags []struct {
					ID       string `json:"id"`
					Expected bool   `json:"expected"`
				} `json:"tags"`
				IsDirect *bool `json:"is_direct"`
			} `json:"predicate"`
		}

		if err := decodeStrict(raw, &v); err != nil {
			return nil, err
		}

		c := damageSourceProperties{isDirect: v.Predicate.IsDirect}

		for _, t := range v.Predicate.Tags {
			tag, isTag := strings.CutPrefix(t.ID, "#")

			if _, known := registry.TagEntries(registry.DamageType, tag); !isTag || !known {
				return nil, fmt.Errorf("unknown damage type tag %s", t.ID)
			}

			c.tags = append(c.tags, expectedTag{tag: tag, expected: t.Expected})
		}

		return c, nil
	}

	conditionTypes["minecraft:match_tool"] = func(raw json.RawMessage) (condition, error) {
		var v struct {
			Type      string `json:"type"`
			Predicate struct {
				Items      json.RawMessage `json:"items"`
				Predicates struct {
					Enchantments []struct {
						Enchantments json.RawMessage `json:"enchantments"`
						Levels       levelRange      `json:"levels"`
					} `json:"minecraft:enchantments"`
				} `json:"predicates"`
			} `json:"predicate"`
		}

		if err := decodeStrict(raw, &v); err != nil {
			return nil, err
		}

		var m matchTool
		var err error

		if v.Predicate.Items != nil {
			if m.items, err = decodeSet(v.Predicate.Items, registry.Item); err != nil {
				return nil, err
			}
		}

		for _, e := range v.Predicate.Predicates.Enchantments {
			set, err := decodeSet(e.Enchantments, registry.Enchantment)

			if err != nil {
				return nil, err
			}

			m.enchantments = append(m.enchantments, enchantmentPredicate{enchantments: set, levels: e.Levels})
		}

		return m, nil
	}
}

func decodeTerms(raw json.RawMessage) ([]condition, error) {
	var v struct {
		Type  string          `json:"type"`
		Terms json.RawMessage `json:"terms"`
	}

	if err := decodeStrict(raw, &v); err != nil {
		return nil, err
	}

	return decodeList(v.Terms, decodeCondition)
}

type allOf []condition

func (a allOf) test(ctx *Context) bool {
	for _, c := range a {
		if !c.test(ctx) {
			return false
		}
	}

	return true
}

type anyOf []condition

func (a anyOf) test(ctx *Context) bool {
	for _, c := range a {
		if c.test(ctx) {
			return true
		}
	}

	return false
}

type inverted struct {
	term condition
}

func (i inverted) test(ctx *Context) bool { return !i.term.test(ctx) }

// survivesExplosion passes unless an explosion destroys the drop, which it
// does with a chance growing with the explosion's radius.
type survivesExplosion struct{}

func (survivesExplosion) test(ctx *Context) bool {
	return ctx.ExplosionRadius <= 0 || ctx.Rand.Float32() <= 1/ctx.ExplosionRadius
}

type randomChance struct {
	chance number
}

func (r randomChance) test(ctx *Context) bool { return ctx.Rand.Float32() < r.chance.float(ctx) }

// tableBonus passes with a chance picked by the tool's level of an
// enchantment, such as fortune for saplings from leaves.
type tableBonus struct {
	enchantment int32
	chances     []float32
}

func (t tableBonus) test(ctx *Context) bool {
	level := min(int(ctx.enchantmentLevel(t.enchantment)), len(t.chances)-1)

	return ctx.Rand.Float32() < t.chances[level]
}

// matchBlock passes for blocks of a type with given property values, like
// fully grown wheat.
type matchBlock struct {
	block blockPredicate
}

func (m matchBlock) test(ctx *Context) bool { return m.block.matches(ctx.State) }

// locationCheck passes when the block at an offset matches, like the other
// half of tall grass.
type locationCheck struct {
	dx, dy, dz int
	block      blockPredicate
}

func (l locationCheck) test(ctx *Context) bool {
	return ctx.BlockAt != nil && l.block.matches(ctx.BlockAt(l.dx, l.dy, l.dz))
}

// entityTargets finds the entity an entity_properties condition tests,
// returning its entity type and whether there is one: the entity the
// context is about, or the attacker or direct attacker of its damage.
var entityTargets = map[string]func(ctx *Context) (int32, bool){
	"this": func(ctx *Context) (int32, bool) {
		if ctx.This == nil {
			return 0, false
		}

		return ctx.This.Type, true
	},
	"attacker":        func(ctx *Context) (int32, bool) { return damageEntityType(ctx, false) },
	"direct_attacker": func(ctx *Context) (int32, bool) { return damageEntityType(ctx, true) },
}

// damageEntityType returns the entity type of the context damage's attacker,
// or of what hit if direct.
func damageEntityType(ctx *Context, direct bool) (int32, bool) {
	if ctx.Damage == nil {
		return 0, false
	}

	e := ctx.Damage.Attacker

	if direct {
		e = ctx.Damage.Direct
	}

	if e == nil {
		return 0, false
	}

	return e.Type, true
}

// entityProperties passes when an entity is present and, if types is set,
// of one of its types, like a mob that smite hurts more.
type entityProperties struct {
	target func(ctx *Context) (int32, bool)
	types  map[int32]bool
}

func (e entityProperties) test(ctx *Context) bool {
	t, ok := e.target(ctx)

	return ok && (e.types == nil || e.types[t])
}

// damageSourceProperties passes for damage whose type is in or out of
// damage type tags as expected and, if isDirect is set, that is or isn't
// dealt by the attacker itself.
type damageSourceProperties struct {
	tags     []expectedTag
	isDirect *bool
}

// expectedTag is a damage type tag a damage type must or mustn't be in.
type expectedTag struct {
	tag      string
	expected bool
}

func (d damageSourceProperties) test(ctx *Context) bool {
	if ctx.Damage == nil {
		return false
	}

	for _, t := range d.tags {
		if ctx.Damage.Is(t.tag) != t.expected {
			return false
		}
	}

	return d.isDirect == nil || ctx.Damage.IsDirect() == *d.isDirect
}

// matchTool passes when the tool is one of a set of items and has every
// listed enchantment.
type matchTool struct {
	items        map[int32]bool
	enchantments []enchantmentPredicate
}

func (m matchTool) test(ctx *Context) bool {
	if ctx.Tool.IsEmpty() || m.items != nil && !m.items[ctx.Tool.Item] {
		return false
	}

	for _, e := range m.enchantments {
		if !e.matches(ctx.Tool) {
			return false
		}
	}

	return true
}

// enchantmentPredicate matches stacks with one of a set of enchantments at a
// level in range.
type enchantmentPredicate struct {
	enchantments map[int32]bool
	levels       levelRange
}

func (e enchantmentPredicate) matches(s item.Stack) bool {
	for id := range e.enchantments {
		if level := s.EnchantmentLevel(id); level > 0 && e.levels.contains(level) {
			return true
		}
	}

	return false
}

// levelRange is an inclusive range whose missing bounds are unbounded.
type levelRange struct {
	Min *int32 `json:"min"`
	Max *int32 `json:"max"`
}

func (r levelRange) contains(v int32) bool {
	return (r.Min == nil || v >= *r.Min) && (r.Max == nil || v <= *r.Max)
}

// blockPredicateJSON is a block type and the property values it must have.
type blockPredicateJSON struct {
	Blocks json.RawMessage   `json:"blocks"`
	State  map[string]string `json:"state"`
}

func (b blockPredicateJSON) decode() (blockPredicate, error) {
	blocks, err := decodeSet(b.Blocks, registry.Block)

	return blockPredicate{blocks: blocks, state: b.State}, err
}

type blockPredicate struct {
	blocks map[int32]bool
	state  map[string]string
}

func (b blockPredicate) matches(s block.StateID) bool {
	owner := block.ByState(s)

	if owner == nil || !b.blocks[owner.ID] {
		return false
	}

	values := owner.StateValues(s)

	for name, want := range b.state {
		if values[name] != want {
			return false
		}
	}

	return true
}
