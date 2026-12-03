package block

import "math/rand/v2"

// Blocks that drop experience when a player harvests them, like vanilla's
// spawnAfterBreak overrides: ores drop what their registration says, sculk
// blocks and redstone ore what their class does, and spawners a lot, which
// no enchantment changes.

var _ = register(
	behavior{class: "DropExperienceBlock", hooks: hooks{
		experience: func(b *Block, _ StateID, r *rand.Rand) (int32, bool) {
			return uniformInt(r, b.experience[0], b.experience[1]), true
		},
	}},
	behavior{class: "SculkBlock", hooks: hooks{experience: constantExperience(1)}},
	behavior{class: "RedStoneOreBlock", hooks: hooks{
		experience: func(_ *Block, _ StateID, r *rand.Rand) (int32, bool) { return uniformInt(r, 1, 5), true },
	}},
	behavior{class: "SculkSensorBlock", hooks: hooks{experience: constantExperience(5)}},
	behavior{class: "SculkShriekerBlock", hooks: hooks{experience: constantExperience(5)}},
	behavior{class: "SculkCatalystBlock", hooks: hooks{experience: constantExperience(5)}},
	behavior{class: "SpawnerBlock", hooks: hooks{
		experience: func(_ *Block, _ StateID, r *rand.Rand) (int32, bool) {
			return 15 + r.Int32N(15) + r.Int32N(15), false
		},
	}},
)

// constantExperience is an experience hook for blocks that always drop the
// same experience.
func constantExperience(xp int32) func(*Block, StateID, *rand.Rand) (int32, bool) {
	return func(*Block, StateID, *rand.Rand) (int32, bool) { return xp, true }
}

// uniformInt rolls a number from low to high inclusive, like vanilla's
// UniformInt.
func uniformInt(r *rand.Rand, low, high int32) int32 {
	return low + r.Int32N(high-low+1)
}

// Experience rolls the experience a player gets for harvesting state s, and
// reports whether enchantments like silk touch may change it.
func Experience(s StateID, r *rand.Rand) (xp int32, enchantable bool) {
	b := ByState(s)

	return b.hooks.experience(b, s, r)
}
