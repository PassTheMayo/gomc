package food

import (
	"testing"

	"main/src/difficulty"
)

// Exhaustion costs saturation first, then food, and food is never lost on
// peaceful.
func TestExhaustion(t *testing.T) {
	d := New()
	d.AddExhaustion(4.5)
	d.Tick(difficulty.Normal, false, 20, 20)

	if d.Saturation != 4 || d.Level != MaxLevel || d.Exhaustion != 0.5 {
		t.Fatalf("after spending exhaustion: %+v", d)
	}

	d.Saturation = 0
	d.AddExhaustion(4)
	d.Tick(difficulty.Normal, false, 20, 20)

	if d.Level != MaxLevel-1 {
		t.Fatalf("food level %d after exhausting without saturation", d.Level)
	}

	d.AddExhaustion(4)
	d.Tick(difficulty.Peaceful, false, 20, 20)

	if d.Level != MaxLevel-1 {
		t.Fatalf("food level %d after exhausting on peaceful", d.Level)
	}

	d.AddExhaustion(100)

	if d.Exhaustion != maxExhaustion {
		t.Fatalf("exhaustion %v, want it capped at %d", d.Exhaustion, maxExhaustion)
	}
}

// A full bar with saturation heals fast, spending the saturation; a bar of
// 18 or more heals a point every four seconds.
func TestRegeneration(t *testing.T) {
	d := New()
	var healed float32

	for range saturatedHealTicks {
		heal, _ := d.Tick(difficulty.Normal, true, 10, 20)
		healed += heal
	}

	if healed != 5.0/6 || d.Exhaustion != 5 {
		t.Fatalf("fast regeneration healed %v with %+v", healed, d)
	}

	d = Data{Level: healLevel}
	healed = 0

	for range healTicks {
		heal, _ := d.Tick(difficulty.Normal, true, 10, 20)
		healed += heal
	}

	if healed != 1 || d.Exhaustion != healExhaustion {
		t.Fatalf("slow regeneration healed %v with %+v", healed, d)
	}

	// Without the game rule, or at full health, nobody heals.
	for _, d := range []Data{New(), {Level: healLevel}} {
		for range healTicks {
			if heal, _ := d.Tick(difficulty.Normal, false, 10, 20); heal != 0 {
				t.Fatal("healed with natural regeneration off")
			}

			if heal, _ := d.Tick(difficulty.Normal, true, 20, 20); heal != 0 {
				t.Fatal("healed at full health")
			}
		}
	}
}

// An empty food bar hurts every four seconds, down to half health on easy, half
// a heart on normal and death on hard.
func TestStarvation(t *testing.T) {
	for _, c := range []struct {
		diff   difficulty.Difficulty
		health float32
		starve bool
	}{
		{difficulty.Easy, 11, true},
		{difficulty.Easy, 10, false},
		{difficulty.Normal, 2, true},
		{difficulty.Normal, 1, false},
		{difficulty.Hard, 1, true},
		{difficulty.Peaceful, 20, true},
	} {
		d := Data{}
		var starved bool

		for range starveTicks {
			_, starve := d.Tick(c.diff, true, c.health, 20)
			starved = starved || starve
		}

		if starved != c.starve || d.TickTimer != 0 {
			t.Errorf("difficulty %d at %v health: starved %v, want %v", c.diff, c.health, starved, c.starve)
		}
	}
}

// Eating fills the bar, and saturation never exceeds the food level.
func TestEat(t *testing.T) {
	d := Data{Level: 10, Saturation: 2}
	d.Eat(5, 6)

	if d.Level != 15 || d.Saturation != 8 {
		t.Fatalf("after eating: %+v", d)
	}

	d.Eat(8, 12.8)

	if d.Level != MaxLevel || d.Saturation != MaxLevel || d.NeedsFood() {
		t.Fatalf("after eating a steak: %+v", d)
	}
}
