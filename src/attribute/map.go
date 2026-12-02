package attribute

import "slices"

// Supplier is the attributes an entity type has, each with its base value.
// Modifiers to attributes an entity doesn't have are ignored.
type Supplier map[*Attribute]float64

// livingAttributes are the attributes of every living entity, at their
// defaults, like vanilla's LivingEntity.createLivingAttributes.
var livingAttributes = []string{
	"max_health", "knockback_resistance", "movement_speed", "armor", "armor_toughness", "max_absorption",
	"step_height", "scale", "gravity", "safe_fall_distance", "fall_damage_multiplier", "jump_strength",
	"entity_interaction_range", "oxygen_bonus", "burning_time", "explosion_knockback_resistance",
	"water_movement_efficiency", "movement_efficiency", "attack_knockback", "camera_distance",
	"waypoint_transmit_range", "bounciness", "air_drag_modifier", "friction_modifier", "name_tag_distance",
	"below_name_distance",
}

// PlayerAttributes are a player's attributes, like vanilla's
// Player.createAttributes: those of living entities and those of mining and
// fighting, with players hitting for 1 and walking at 0.1.
var PlayerAttributes = func() Supplier {
	s := make(Supplier)

	for _, name := range livingAttributes {
		a := mustByName("minecraft:" + name)
		s[a] = a.Default
	}

	for _, name := range []string{
		"attack_speed", "luck", "block_interaction_range", "block_break_speed", "submerged_mining_speed",
		"sneaking_speed", "mining_efficiency", "sweeping_damage_ratio",
	} {
		a := mustByName("minecraft:" + name)
		s[a] = a.Default
	}

	s[AttackDamage] = 1
	s[MovementSpeed] = 0.1
	s[mustByName("minecraft:waypoint_transmit_range")] = 6e7
	s[mustByName("minecraft:waypoint_receive_range")] = 6e7

	return s
}()

// Map is the attributes of one entity, like vanilla's AttributeMap. It
// remembers which attributes clients must be told about. It isn't safe for
// concurrent use.
type Map struct {
	supplier  Supplier
	instances map[*Attribute]*Instance
	changed   []*Instance
}

// NewMap returns the attributes of an entity with a supplier's attributes,
// all at their base values.
func NewMap(supplier Supplier) *Map {
	return &Map{supplier: supplier, instances: make(map[*Attribute]*Instance)}
}

// Instance returns an attribute of the entity, or nil if it hasn't got it.
func (m *Map) Instance(a *Attribute) *Instance {
	if i, ok := m.instances[a]; ok {
		return i
	}

	base, ok := m.supplier[a]

	if !ok {
		return nil
	}

	i := newInstance(a, base, m.onChange)
	m.instances[a] = i

	return i
}

// Value returns an attribute's value, or its default if the entity hasn't
// got it.
func (m *Map) Value(a *Attribute) float64 {
	if i := m.Instance(a); i != nil {
		return i.Value()
	}

	return a.Default
}

// AddModifier adds a modifier to an attribute, replacing one with the same
// ID, if the entity has the attribute.
func (m *Map) AddModifier(a *Attribute, mod Modifier) {
	if i := m.Instance(a); i != nil {
		i.AddModifier(mod)
	}
}

// RemoveModifier removes the modifier with an ID from an attribute.
func (m *Map) RemoveModifier(a *Attribute, id string) {
	if i := m.Instance(a); i != nil {
		i.RemoveModifier(id)
	}
}

// TakeChanged returns the attributes clients see that changed since the last
// call, in the order they first changed.
func (m *Map) TakeChanged() []*Instance {
	changed := m.changed
	m.changed = nil

	return changed
}

// Modified returns the attributes clients see that differ from what the
// entity type starts with, which clients that start seeing the entity must
// be told about.
func (m *Map) Modified() []*Instance {
	var out []*Instance

	for _, i := range m.instances {
		if i.Attribute.Syncable && !i.isInitial() {
			out = append(out, i)
		}
	}

	slices.SortFunc(out, func(a, b *Instance) int { return int(a.Attribute.ID - b.Attribute.ID) })

	return out
}

func (m *Map) onChange(i *Instance) {
	if i.Attribute.Syncable && !slices.Contains(m.changed, i) {
		m.changed = append(m.changed, i)
	}
}
