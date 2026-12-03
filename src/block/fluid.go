package block

import (
	"fmt"
	"sync"

	"main/src/tag"
)

// Fluids, named like the fluid registry. Flowing fluids are every level of a
// fluid block but its source.
const (
	fluidWater        = "minecraft:water"
	fluidFlowingWater = "minecraft:flowing_water"
	fluidLava         = "minecraft:lava"
	fluidFlowingLava  = "minecraft:flowing_lava"
)

// falling is the lowest level of a fluid block that falls, which fills its
// block like a source does.
const falling = 8

// fluidOf returns the fluid in state s, "" for none, and whether it fills
// its block: sources, falling fluids and the water in waterlogged blocks do.
func fluidOf(s StateID) (name string, full bool) {
	if !HasFluid(s) {
		return "", false
	}

	b := ByState(s)

	if !b.Is("LiquidBlock") {
		return fluidWater, true
	}

	level := 0

	for _, c := range b.Value(s, "level") {
		level = level*10 + int(c-'0')
	}

	switch lava := IsLava(s); {
	case lava && level == 0:
		return fluidLava, true
	case lava:
		return fluidFlowingLava, level >= falling
	case level == 0:
		return fluidWater, true
	}

	return fluidFlowingWater, level >= falling
}

// isWaterSource reports whether s holds a still block of water.
func isWaterSource(s StateID) bool {
	name, _ := fluidOf(s)

	return name == fluidWater
}

// FluidTag is a vanilla fluid tag, such as the fluids lily pads float on.
type FluidTag struct {
	fluids func() map[string]bool
}

// newFluidTag returns the fluid tag with a name, without the namespace.
func newFluidTag(name string) *FluidTag {
	return &FluidTag{fluids: sync.OnceValue(func() map[string]bool {
		entries, ok := tag.Entries("minecraft:fluid", "minecraft:"+name)

		if !ok {
			panic(fmt.Errorf("block: unknown fluid tag %s", name))
		}

		set := make(map[string]bool, len(entries))

		for _, e := range entries {
			set[e] = true
		}

		return set
	})}
}

// Has reports whether the fluid in state s is in the tag.
func (t *FluidTag) Has(s StateID) bool {
	name, _ := fluidOf(s)

	return name != "" && t.fluids()[name]
}
