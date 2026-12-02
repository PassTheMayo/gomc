package entity

import "testing"

// After a full hit, only damage beyond it gets through until the cooldown is
// half over.
func TestHitCooldown(t *testing.T) {
	h := NewHealth(20)

	if taken, full, ok := h.Strike(4, false); taken != 4 || !full || !ok {
		t.Fatalf("first hit took %v, full %v, ok %v", taken, full, ok)
	}

	if _, _, ok := h.Strike(3, false); ok {
		t.Fatal("a weaker hit got through the cooldown")
	}

	if taken, full, ok := h.Strike(6, false); taken != 2 || full || !ok {
		t.Fatalf("a harder hit during the cooldown took %v, full %v, ok %v", taken, full, ok)
	}

	if taken, full, ok := h.Strike(1, true); taken != 1 || !full || !ok {
		t.Fatalf("a hit bypassing the cooldown took %v, full %v, ok %v", taken, full, ok)
	}

	for range hitCooldown / 2 {
		h.Tick()
	}

	if taken, full, _ := h.Strike(3, false); taken != 3 || !full {
		t.Fatalf("a hit after half the cooldown took %v, full %v", taken, full)
	}
}

// The dead don't heal, and disappear once their death animation ends.
func TestDeath(t *testing.T) {
	h := NewHealth(20)
	h.Damage(5)
	h.Heal(10)

	if h.Current != 20 || h.Injured() {
		t.Fatalf("healed to %v", h.Current)
	}

	h.Damage(25)
	h.Heal(5)

	if !h.Dead() || h.Current != 0 {
		t.Fatalf("health %v after a deadly hit and healing", h.Current)
	}

	for i := 1; i <= DeathAnimationTicks; i++ {
		if ended := h.Tick(); ended != (i == DeathAnimationTicks) || h.Gone() != ended {
			t.Fatalf("tick %d of the death animation: ended %v, gone %v", i, ended, h.Gone())
		}
	}
}
