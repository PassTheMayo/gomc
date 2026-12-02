package attribute

import (
	"math"
	"testing"
)

func TestRegistry(t *testing.T) {
	if Armor.Default != 0 || Armor.Max != 30 || !Armor.Syncable || AttackDamage.Syncable {
		t.Errorf("armor %+v, attack damage %+v", Armor, AttackDamage)
	}

	if a, ok := ByID(AttackSpeed.ID); !ok || a != AttackSpeed {
		t.Error("attack speed isn't found by its ID")
	}

	if _, ok := ByName("minecraft:mana"); ok {
		t.Error("an unknown attribute was found")
	}
}

// Modifiers apply like vanilla's: added values, then multiples of their sum,
// then multiples of the total, clamped to the attribute's bounds.
func TestValue(t *testing.T) {
	m := NewMap(PlayerAttributes)

	if m.Value(AttackDamage) != 1 || m.Value(AttackSpeed) != 4 || m.Value(MovementSpeed) != 0.1 {
		t.Fatalf("player defaults: attack damage %v, speed %v, movement %v", m.Value(AttackDamage), m.Value(AttackSpeed), m.Value(MovementSpeed))
	}

	m.AddModifier(Armor, Modifier{ID: "a", Amount: 4, Operation: AddValue})
	m.AddModifier(Armor, Modifier{ID: "b", Amount: 2, Operation: AddValue})
	m.AddModifier(Armor, Modifier{ID: "c", Amount: 0.5, Operation: AddMultipliedBase})
	m.AddModifier(Armor, Modifier{ID: "d", Amount: 1, Operation: AddMultipliedTotal})

	if got := m.Value(Armor); got != 18 {
		t.Errorf("armor (4 + 2) * 1.5 * 2 = %v, want 18", got)
	}

	// A modifier with an ID already present replaces it.
	m.AddModifier(Armor, Modifier{ID: "d", Amount: 9, Operation: AddMultipliedTotal})

	if got := m.Value(Armor); got != 30 {
		t.Errorf("armor beyond its maximum is %v, want 30", got)
	}

	m.RemoveModifier(Armor, "d")
	m.RemoveModifier(Armor, "c")

	if got := m.Value(Armor); got != 6 {
		t.Errorf("armor after removing the multipliers is %v, want 6", got)
	}

	if got := Armor.Sanitize(math.NaN()); got != 0 {
		t.Errorf("NaN sanitized to %v", got)
	}
}

// Changed attributes clients see are reported once, and those different
// from the start are reported to new viewers.
func TestChanges(t *testing.T) {
	m := NewMap(PlayerAttributes)
	m.AddModifier(AttackDamage, Modifier{ID: "sword", Amount: 6})
	m.AddModifier(AttackSpeed, Modifier{ID: "sword", Amount: -2.4})
	m.AddModifier(Armor, Modifier{ID: "boots", Amount: 3})
	m.AddModifier(AttackSpeed, Modifier{ID: "sword", Amount: -2.4})

	changed := m.TakeChanged()

	if len(changed) != 2 || changed[0].Attribute != AttackSpeed || changed[1].Attribute != Armor {
		t.Fatalf("changed %v", changed)
	}

	if len(m.TakeChanged()) != 0 {
		t.Error("changes were reported twice")
	}

	m.RemoveModifier(Armor, "boots")

	if modified := m.Modified(); len(modified) != 1 || modified[0].Attribute != AttackSpeed {
		t.Errorf("modified %v", modified)
	}

	// Attributes the entity hasn't got ignore modifiers.
	follow, _ := ByName("minecraft:follow_range")
	m.AddModifier(follow, Modifier{ID: "x", Amount: 5})

	if m.Instance(follow) != nil || m.Value(follow) != follow.Default {
		t.Error("players gained a follow range")
	}
}
