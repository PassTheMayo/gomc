package block

import (
	"math/rand/v2"
	"testing"
)

func TestExperience(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))

	for _, c := range []struct {
		block       string
		low, high   int32
		enchantable bool
	}{
		{"stone", 0, 0, true},
		{"iron_ore", 0, 0, true},
		{"coal_ore", 0, 2, true},
		{"deepslate_diamond_ore", 3, 7, true},
		{"nether_gold_ore", 0, 1, true},
		{"redstone_ore", 1, 5, true},
		{"sculk", 1, 1, true},
		{"calibrated_sculk_sensor", 5, 5, true},
		{"sculk_catalyst", 5, 5, true},
		{"spawner", 15, 43, false},
	} {
		seen := make(map[int32]bool)

		for range 2000 {
			xp, enchantable := Experience(MustParse(c.block), r)

			if xp < c.low || xp > c.high || enchantable != c.enchantable {
				t.Fatalf("%s dropped %d experience, enchantable %v; want %d to %d, %v", c.block, xp, enchantable, c.low, c.high, c.enchantable)
			}

			seen[xp] = true
		}

		if !seen[c.low] || !seen[c.high] {
			t.Errorf("%s never dropped %d or %d experience: %v", c.block, c.low, c.high, seen)
		}
	}
}
