package item

import (
	"slices"

	"main/src/protocol"
)

var (
	damageComponent      = components.MustID("minecraft:damage")
	maxDamageComponent   = components.MustID("minecraft:max_damage")
	unbreakableComponent = components.MustID("minecraft:unbreakable")
)

// MaxDamage returns how much damage the stack takes before it breaks,
// honouring a changed or removed max_damage component, or 0 if it has no
// durability.
func (s Stack) MaxDamage() int32 {
	return s.intComponent(maxDamageComponent, PropertiesOf(s.Item).MaxDamage)
}

// Damage returns how worn out the stack is, from 0 up to its max damage.
func (s Stack) Damage() int32 {
	return max(0, min(s.intComponent(damageComponent, 0), s.MaxDamage()))
}

// IsDamageable reports whether the stack wears out, like vanilla's
// isDamageableItem: it has durability, a damage value and isn't unbreakable.
// Exactly the items with durability have a damage value by default.
func (s Stack) IsDamageable() bool {
	_, unbreakable := s.component(unbreakableComponent)
	_, changed := s.component(damageComponent)
	hasDamage := (PropertiesOf(s.Item).MaxDamage > 0 || changed) && !slices.Contains(s.Removed, damageComponent)

	return !s.IsEmpty() && s.MaxDamage() > 0 && hasDamage && !unbreakable
}

// IsBroken reports whether a damageable stack is worn out completely.
func (s Stack) IsBroken() bool {
	return s.IsDamageable() && s.Damage() >= s.MaxDamage()
}

// WithDamage returns the stack with a damage value, kept between 0 and its
// max damage. Like vanilla, no damage is stored as the item's default rather
// than as a changed component.
func (s Stack) WithDamage(damage int32) Stack {
	damage = max(0, min(damage, s.MaxDamage()))
	s.Components = slices.DeleteFunc(slices.Clone(s.Components), func(c Component) bool { return c.Type == damageComponent })

	if damage != 0 {
		w := protocol.NewWriter()
		w.VarInt(damage)
		s.Components = append(s.Components, Component{Type: damageComponent, Data: w.Bytes()})
	}

	return s
}

// intComponent returns the value of a VarInt component the stack changes, or
// fallback when it doesn't, or 0 when it removes it.
func (s Stack) intComponent(t, fallback int32) int32 {
	if slices.Contains(s.Removed, t) {
		return 0
	}

	if data, ok := s.component(t); ok {
		return protocol.NewReader(data).VarInt()
	}

	return fallback
}
