package item

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"

	"main/src/attribute"
	"main/src/protocol"
	"main/src/registry"
)

// properties.json holds the default components of every item that isn't a
// plain stack of 64, from vanilla's item components report: its stack size,
// how players wear it, the tool rules that decide how fast it mines blocks
// and which drop their loot when it breaks them, how much mining wears it
// out and whether it breaks blocks in creative mode, what eating or
// drinking it does, the attributes holding or wearing it changes, its
// durability, how much attacking wears it out and its rarity.
//
//go:embed properties.json
var propertiesJSON []byte

// defaultMaxStackSize is the stack size of items without a max_stack_size
// default.
const defaultMaxStackSize = 64

// defaultMiningSpeed is how fast hands and items that aren't tools mine,
// and tools mine blocks their rules don't speed up, unless they say
// otherwise.
const defaultMiningSpeed = 1

// Defaults of the consumable component's optional fields, and of the
// teleport_randomly effect's diameter.
const (
	defaultConsumeSeconds   = 1.6
	defaultConsumeSound     = "minecraft:entity.generic.eat"
	defaultTeleportDiameter = 16
)

// ToolRule is how a tool treats a set of blocks: how fast it mines them and
// whether it is the correct one for harvesting them. A rule may leave either
// unset, as nil.
type ToolRule struct {
	Blocks          map[int32]bool
	Speed           *float32
	CorrectForDrops *bool
}

// Tool is an item's tool component: the rules that decide how fast it mines
// blocks and which it harvests, how fast it mines blocks no rule speeds up,
// how much durability each mined block costs, and whether it breaks blocks
// in creative mode, which weapons don't.
type Tool struct {
	Rules                      []ToolRule
	DefaultMiningSpeed         float32
	DamagePerBlock             int32
	CanDestroyBlocksInCreative bool
}

// Properties are an item's default components that the server acts on.
// UseRemainder is the ID of the item a used up stack turns into, or 0.
// MaxDamage is 0 for items without durability. WeaponDamage is how much
// durability each hit costs a weapon, or 0 if the item isn't one, and
// PiercingWeapon marks spears, which attack by stabbing rather than hitting.
type Properties struct {
	MaxStackSize       int32
	Equippable         *Equippable
	Tool               *Tool
	Food               *Food
	Consumable         *Consumable
	UseRemainder       int32
	UseCooldown        *UseCooldown
	AttributeModifiers []AttributeModifier
	MaxDamage          int32
	WeaponDamage       int32
	Rarity             Rarity
	PiercingWeapon     bool
}

// CorrectForDrops reports whether the item harvests a block, by its block
// registry ID: the first tool rule that lists the block and says decides,
// and items without one harvest nothing that needs a tool.
func (p Properties) CorrectForDrops(block int32) bool {
	if p.Tool == nil {
		return false
	}

	for _, r := range p.Tool.Rules {
		if r.CorrectForDrops != nil && r.Blocks[block] {
			return *r.CorrectForDrops
		}
	}

	return false
}

// MiningSpeed returns how fast the item mines a block, by its block registry
// ID, like vanilla's Tool.getMiningSpeed: the first tool rule that lists the
// block and gives a speed decides. Other blocks, and every block for items
// that aren't tools, are mined at the default speed.
func (p Properties) MiningSpeed(block int32) float32 {
	if p.Tool == nil {
		return defaultMiningSpeed
	}

	for _, r := range p.Tool.Rules {
		if r.Speed != nil && r.Blocks[block] {
			return *r.Speed
		}
	}

	return p.Tool.DefaultMiningSpeed
}

// CanDestroyBlocksInCreative reports whether a player in creative mode can
// break blocks with the item, which weapons like swords can't.
func (p Properties) CanDestroyBlocksInCreative() bool {
	return p.Tool == nil || p.Tool.CanDestroyBlocksInCreative
}

var (
	itemRegistry = registry.MustGet(registry.Item)

	// properties holds every item's properties, indexed by item ID.
	properties = loadProperties()

	maxStackSize        = registry.MustGet(registry.DataComponentType).MustID("minecraft:max_stack_size")
	enchantmentRegistry = registry.MustGet(registry.Enchantment)
)

// rawConsumable is the consumable component as properties.json lists it,
// with absent optional fields left nil.
type rawConsumable struct {
	ConsumeSeconds      *float32 `json:"consume_seconds"`
	Animation           string   `json:"animation"`
	Sound               string   `json:"sound"`
	HasConsumeParticles *bool    `json:"has_consume_particles"`
	Effects             []struct {
		Type     string   `json:"type"`
		Diameter *float32 `json:"diameter"`
		Sound    string   `json:"sound"`
	} `json:"on_consume_effects"`
}

// rawProperties is an item's entry in properties.json.
type rawProperties struct {
	MaxStackSize int32 `json:"max_stack_size"`
	Equippable   *struct {
		Slot         string `json:"slot"`
		EquipSound   string `json:"equip_sound"`
		Swappable    *bool  `json:"swappable"`
		DamageOnHurt *bool  `json:"damage_on_hurt"`
	} `json:"equippable"`
	Tool *struct {
		Rules []struct {
			Blocks          string   `json:"blocks"`
			CorrectForDrops *bool    `json:"correct_for_drops"`
			Speed           *float32 `json:"speed"`
		} `json:"rules"`
		DefaultMiningSpeed         *float32 `json:"default_mining_speed"`
		DamagePerBlock             *int32   `json:"damage_per_block"`
		CanDestroyBlocksInCreative *bool    `json:"can_destroy_blocks_in_creative"`
	} `json:"tool"`
	Food         *Food          `json:"food"`
	Consumable   *rawConsumable `json:"consumable"`
	UseRemainder string         `json:"use_remainder"`
	UseCooldown  *struct {
		Seconds float32 `json:"seconds"`
		Group   string  `json:"cooldown_group"`
	} `json:"use_cooldown"`
	AttributeModifiers []struct {
		Type      string  `json:"type"`
		ID        string  `json:"id"`
		Amount    float64 `json:"amount"`
		Operation string  `json:"operation"`
		Slot      string  `json:"slot"`
	} `json:"attribute_modifiers"`
	MaxDamage int32 `json:"max_damage"`
	Weapon    *struct {
		ItemDamagePerAttack *int32 `json:"item_damage_per_attack"`
	} `json:"weapon"`
	Rarity         string `json:"rarity"`
	PiercingWeapon bool   `json:"piercing_weapon"`
}

func loadProperties() []Properties {
	var raw map[string]rawProperties

	if err := json.Unmarshal(propertiesJSON, &raw); err != nil {
		panic(fmt.Errorf("item: decoding properties.json: %w", err))
	}

	out := make([]Properties, len(itemRegistry.Entries))

	for i := range out {
		out[i].MaxStackSize = defaultMaxStackSize
	}

	for name, r := range raw {
		p := &out[itemRegistry.MustID("minecraft:"+name)]

		if err := r.resolve(p); err != nil {
			panic(fmt.Errorf("item: properties of %s: %w", name, err))
		}
	}

	return out
}

// resolve fills in an item's properties, with the defaults of the
// components' absent fields.
func (r *rawProperties) resolve(p *Properties) error {
	if r.MaxStackSize > 0 {
		p.MaxStackSize = r.MaxStackSize
	}

	if e := r.Equippable; e != nil {
		slot, ok := parseSlot(e.Slot)

		if !ok {
			return fmt.Errorf("unknown equipment slot %q", e.Slot)
		}

		p.Equippable = &Equippable{Slot: slot, Sound: defaultEquipSound, Swappable: true, DamageOnHurt: true}

		if e.EquipSound != "" {
			p.Equippable.Sound = e.EquipSound
		}

		if e.Swappable != nil {
			p.Equippable.Swappable = *e.Swappable
		}

		if e.DamageOnHurt != nil {
			p.Equippable.DamageOnHurt = *e.DamageOnHurt
		}
	}

	if t := r.Tool; t != nil {
		p.Tool = &Tool{DefaultMiningSpeed: defaultMiningSpeed, DamagePerBlock: 1, CanDestroyBlocksInCreative: true}

		if t.DefaultMiningSpeed != nil {
			p.Tool.DefaultMiningSpeed = *t.DefaultMiningSpeed
		}

		if t.DamagePerBlock != nil {
			p.Tool.DamagePerBlock = *t.DamagePerBlock
		}

		if t.CanDestroyBlocksInCreative != nil {
			p.Tool.CanDestroyBlocksInCreative = *t.CanDestroyBlocksInCreative
		}

		for _, rule := range t.Rules {
			p.Tool.Rules = append(p.Tool.Rules, ToolRule{Blocks: blockSet(rule.Blocks), Speed: rule.Speed, CorrectForDrops: rule.CorrectForDrops})
		}
	}

	p.Food = r.Food

	if r.Consumable != nil {
		p.Consumable = r.Consumable.resolve()
	}

	if r.UseRemainder != "" {
		p.UseRemainder = itemRegistry.MustID(r.UseRemainder)
	}

	if r.UseCooldown != nil {
		p.UseCooldown = &UseCooldown{Seconds: r.UseCooldown.Seconds, Group: r.UseCooldown.Group}
	}

	for _, m := range r.AttributeModifiers {
		a, ok := attribute.ByName(m.Type)
		op, known := attribute.ParseOperation(m.Operation)
		slot, isSlot := ParseSlotGroup(m.Slot)

		if !ok || !known || !isSlot {
			return fmt.Errorf("unknown attribute modifier %+v", m)
		}

		p.AttributeModifiers = append(p.AttributeModifiers, AttributeModifier{
			Attribute: a,
			Modifier:  attribute.Modifier{ID: m.ID, Amount: m.Amount, Operation: op},
			Slot:      slot,
		})
	}

	p.MaxDamage = r.MaxDamage

	if r.Weapon != nil {
		p.WeaponDamage = 1

		if r.Weapon.ItemDamagePerAttack != nil {
			p.WeaponDamage = *r.Weapon.ItemDamagePerAttack
		}
	}

	if r.Rarity != "" {
		rarity, ok := parseRarity(r.Rarity)

		if !ok {
			return fmt.Errorf("unknown rarity %q", r.Rarity)
		}

		p.Rarity = rarity
	}

	p.PiercingWeapon = r.PiercingWeapon

	return nil
}

// resolve fills in the defaults of a consumable's absent fields.
func (r *rawConsumable) resolve() *Consumable {
	c := &Consumable{
		ConsumeSeconds:      defaultConsumeSeconds,
		Animation:           AnimationEat,
		Sound:               defaultConsumeSound,
		HasConsumeParticles: true,
	}

	if r.ConsumeSeconds != nil {
		c.ConsumeSeconds = *r.ConsumeSeconds
	}

	if r.Animation != "" {
		c.Animation = r.Animation
	}

	if r.Sound != "" {
		c.Sound = r.Sound
	}

	if r.HasConsumeParticles != nil {
		c.HasConsumeParticles = *r.HasConsumeParticles
	}

	for _, e := range r.Effects {
		effect := ConsumeEffect{Type: e.Type, Diameter: defaultTeleportDiameter, Sound: e.Sound}

		if e.Diameter != nil {
			effect.Diameter = *e.Diameter
		}

		c.Effects = append(c.Effects, effect)
	}

	return c
}

// blockSet resolves a block name or #tag to block registry IDs.
func blockSet(name string) map[int32]bool {
	set := make(map[int32]bool)

	tag, isTag := strings.CutPrefix(name, "#")

	if !isTag {
		set[registry.MustGet(registry.Block).MustID(name)] = true
		return set
	}

	entries, ok := registry.TagEntries(registry.Block, tag)

	if !ok {
		panic(fmt.Errorf("item: unknown block tag %s", tag))
	}

	for _, id := range entries {
		set[id] = true
	}

	return set
}

// PropertiesOf returns an item's properties. Unknown IDs get those of a plain
// item.
func PropertiesOf(item int32) Properties {
	if item < 0 || int(item) >= len(properties) {
		return Properties{MaxStackSize: defaultMaxStackSize}
	}

	return properties[item]
}

// MaxStackSize returns how many items fit in the stack, honouring a changed
// max_stack_size component.
func (s Stack) MaxStackSize() int32 {
	if data, ok := s.component(maxStackSize); ok {
		return protocol.NewReader(data).VarInt()
	}

	return PropertiesOf(s.Item).MaxStackSize
}

// IsStackable reports whether more than one of the item fits in a stack.
func (s Stack) IsStackable() bool {
	return s.MaxStackSize() > 1
}

// EnchantmentLevel returns the level of an enchantment on the stack, by its
// enchantment registry ID, or 0.
func (s Stack) EnchantmentLevel(enchantment int32) int32 {
	for _, e := range s.Enchantments() {
		if e.ID == enchantment {
			return e.Level
		}
	}

	return 0
}

// EnchantmentEntry is an enchantment on a stack and its level.
type EnchantmentEntry struct {
	ID, Level int32
}

// Enchantments returns the enchantments the stack's enchantments component
// lists, in order.
func (s Stack) Enchantments() []EnchantmentEntry {
	data, ok := s.component(enchantments)

	if !ok {
		return nil
	}

	r := protocol.NewReader(data)
	var out []EnchantmentEntry

	for range r.Length(len(data)) {
		e := EnchantmentEntry{ID: r.VarInt(), Level: r.VarInt()}

		if r.Err() == nil {
			out = append(out, e)
		}
	}

	return out
}

// Enchantment returns the registry ID of a vanilla enchantment, such as
// minecraft:fortune.
func Enchantment(name string) int32 {
	return enchantmentRegistry.MustID(name)
}

// component returns the value of a component the stack adds or changes.
func (s Stack) component(t int32) ([]byte, bool) {
	for _, c := range s.Components {
		if c.Type == t {
			return c.Data, true
		}
	}

	return nil, false
}

// WithCount returns the stack with a different count.
func (s Stack) WithCount(count int32) Stack {
	s.Count = count

	return s
}
