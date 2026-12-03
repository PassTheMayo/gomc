package block

import "strconv"

// States and blocks that block behaviour refers to, set once the block table
// is loaded.
var (
	// Air is what a removed block leaves behind.
	Air StateID

	// VoidAir is what positions outside the world read as.
	VoidAir StateID

	waterSource   StateID
	cobweb        StateID
	bambooSapling *Block

	// randomTicking holds, by state, whether the state takes random ticks,
	// which the world asks of every random block it picks.
	randomTicking []bool
)

func initStates() {
	Air = MustParse("air")
	VoidAir = MustParse("void_air")
	waterSource = MustParse("water[level=0]")
	cobweb = MustParse("cobweb")
	bambooSapling = byName["minecraft:bamboo_sapling"]

	randomTicking = make([]bool, StateCount())

	for _, b := range blocks {
		for i := range b.StateCount {
			s := b.FirstState + StateID(i)
			randomTicking[s] = b.hooks.randomlyTicks(b, s)
		}
	}
}

// FluidState returns the fluid block a state holds, which is what it leaves
// behind when it is destroyed: water for waterlogged blocks and plants that
// only grow in water, the fluid itself for fluids, and air otherwise.
func FluidState(s StateID) StateID {
	switch {
	case !HasFluid(s):
		return Air
	case ByState(s).Is("LiquidBlock"):
		return s
	}

	return waterSource
}

func itoa(v int) string {
	return strconv.Itoa(v)
}

func atoi(s string) int {
	v, _ := strconv.Atoi(s)

	return v
}
