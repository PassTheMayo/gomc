package attribute

import "slices"

// Instance is an attribute of one entity: its base value and the modifiers on
// it, like vanilla's AttributeInstance.
type Instance struct {
	Attribute *Attribute

	base      float64
	initial   float64
	modifiers []Modifier
	value     float64
	changed   func(*Instance)
}

func newInstance(a *Attribute, base float64, changed func(*Instance)) *Instance {
	i := &Instance{Attribute: a, base: base, initial: base, changed: changed}
	i.value = i.calculate()

	return i
}

// Base returns the value the modifiers apply to.
func (i *Instance) Base() float64 {
	return i.base
}

// Modifiers returns the modifiers in the order they were added.
func (i *Instance) Modifiers() []Modifier {
	return slices.Clone(i.modifiers)
}

// Value returns the attribute's value with every modifier applied.
func (i *Instance) Value() float64 {
	return i.value
}

// AddModifier adds a modifier, replacing one with the same ID.
func (i *Instance) AddModifier(m Modifier) {
	if j := i.index(m.ID); j >= 0 {
		if i.modifiers[j] == m {
			return
		}

		i.modifiers[j] = m
	} else {
		i.modifiers = append(i.modifiers, m)
	}

	i.update()
}

// RemoveModifier removes the modifier with an ID and reports whether there
// was one.
func (i *Instance) RemoveModifier(id string) bool {
	j := i.index(id)

	if j < 0 {
		return false
	}

	i.modifiers = slices.Delete(i.modifiers, j, j+1)
	i.update()

	return true
}

// isInitial reports whether the instance has no modifiers and the base
// value its entity type starts with.
func (i *Instance) isInitial() bool {
	return len(i.modifiers) == 0 && i.base == i.initial
}

func (i *Instance) index(id string) int {
	return slices.IndexFunc(i.modifiers, func(m Modifier) bool { return m.ID == id })
}

func (i *Instance) update() {
	i.value = i.calculate()
	i.changed(i)
}

// calculate applies the modifiers to the base like vanilla's
// AttributeInstance.calculateValue: added values first, then multiples of
// that sum, then multiples of the running total, and keeps the result in
// the attribute's bounds.
func (i *Instance) calculate() float64 {
	sum := i.base

	for _, m := range i.modifiers {
		if m.Operation == AddValue {
			sum += m.Amount
		}
	}

	total := sum

	for _, m := range i.modifiers {
		if m.Operation == AddMultipliedBase {
			total += sum * m.Amount
		}
	}

	for _, m := range i.modifiers {
		if m.Operation == AddMultipliedTotal {
			total *= 1 + m.Amount
		}
	}

	return i.Attribute.Sanitize(total)
}
