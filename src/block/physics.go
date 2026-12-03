package block

import "strings"

// State physics flags.
const (
	flagAir uint8 = 1 << iota
	flagSolid
	flagFluid
	flagReplaceable
)

// physics describes how a block interacts with light, movement and fluids.
type physics struct {
	opacity uint8
	flags   uint8
}

// Light opacity is approximated by block family: blocks without a rule are
// opaque, which is correct for the vast majority of blocks.
var (
	airBlocks   = []string{"air", "cave_air", "void_air"}
	fluidBlocks = []string{"water", "lava", "bubble_column", "kelp", "kelp_plant", "seagrass", "tall_seagrass"}

	// clearBlocks let all light through.
	clearBlocks = []string{
		"short_grass", "tall_grass", "fern", "large_fern", "dead_bush", "dandelion", "poppy", "blue_orchid",
		"allium", "azure_bluet", "red_tulip", "orange_tulip", "white_tulip", "pink_tulip", "oxeye_daisy",
		"cornflower", "lily_of_the_valley", "sunflower", "lilac", "rose_bush", "peony", "sugar_cane",
		"oak_sapling", "spruce_sapling", "birch_sapling", "snow", "torch", "wall_torch", "vine",
		"brown_mushroom", "red_mushroom", "glow_lichen", "seagrass", "tall_seagrass", "fire", "soul_fire",
		"structure_void", "light", "glass", "glass_pane", "cactus", "iron_bars", "iron_chain",
	}

	// dimBlocks take one level of light.
	dimBlocks = []string{"water", "lava", "bubble_column", "kelp", "kelp_plant", "ice", "frosted_ice", "slime_block", "honey_block"}
)

// defaultFriction is how slippery most blocks are; slipperyBlocks differ.
const defaultFriction float32 = 0.6

var slipperyBlocks = map[string]float32{
	"minecraft:ice":         0.98,
	"minecraft:packed_ice":  0.98,
	"minecraft:frosted_ice": 0.98,
	"minecraft:blue_ice":    0.989,
	"minecraft:slime_block": 0.8,
}

// statePhysics holds the physics of every block state.
var statePhysics []physics

// initPhysics classifies every state: what collides and what is replaced
// comes from vanilla's shapes and block properties, the rest from the block
// families above.
func initPhysics() {
	opacity := make([]uint8, len(blocks))
	flags := make([]uint8, len(blocks))

	for _, b := range blocks {
		switch {
		case strings.HasSuffix(b.Name, "_leaves"):
			opacity[b.ID] = 1
		case strings.HasSuffix(b.Name, "_glass"), strings.HasSuffix(b.Name, "_glass_pane"):
		default:
			opacity[b.ID] = 15
		}

		if b.replaceable {
			flags[b.ID] |= flagReplaceable
		}
	}

	for _, name := range airBlocks {
		opacity[byName["minecraft:"+name].ID] = 0
		flags[byName["minecraft:"+name].ID] |= flagAir
	}

	for _, name := range clearBlocks {
		opacity[byName["minecraft:"+name].ID] = 0
	}

	for _, name := range dimBlocks {
		opacity[byName["minecraft:"+name].ID] = 1
	}

	for _, name := range fluidBlocks {
		flags[byName["minecraft:"+name].ID] |= flagFluid
	}

	statePhysics = make([]physics, len(stateOwner))

	for _, b := range blocks {
		waterlogged := hasProperty(b, "waterlogged")

		for s := b.FirstState; s < b.FirstState+StateID(b.StateCount); s++ {
			beh := physics{opacity: opacity[b.ID], flags: flags[b.ID]}

			if waterlogged && b.Bool(s, "waterlogged") {
				beh.flags |= flagFluid
			}

			if len(collisionShapes[s]) > 0 {
				beh.flags |= flagSolid
			}

			statePhysics[s] = beh
		}
	}
}

func physicsOf(s StateID) physics {
	if s < 0 || int(s) >= len(statePhysics) {
		return physics{opacity: 15, flags: flagSolid}
	}

	return statePhysics[s]
}

// IsAir reports whether s is one of the air blocks.
func IsAir(s StateID) bool {
	return physicsOf(s).flags&flagAir != 0
}

// LightOpacity returns how much sky light s absorbs, from 0 (none) to 15 (all).
func LightOpacity(s StateID) uint8 {
	return physicsOf(s).opacity
}

// HasFluid reports whether s contains a fluid, including waterlogged blocks.
func HasFluid(s StateID) bool {
	return physicsOf(s).flags&flagFluid != 0
}

// IsReplaceable reports whether s is a block vanilla marks replaceable, like
// air, water and grass. CanBeReplaced decides whether a placement replaces it.
func IsReplaceable(s StateID) bool {
	return physicsOf(s).flags&flagReplaceable != 0
}

// IsSolid reports whether s has a collision shape entities cannot pass.
func IsSolid(s StateID) bool {
	return physicsOf(s).flags&flagSolid != 0
}

// BlocksMotion reports whether s is counted by the MOTION_BLOCKING heightmap:
// it either blocks motion the way vanilla's BlockState.blocksMotion says, or
// contains a fluid.
func BlocksMotion(s StateID) bool {
	if HasFluid(s) {
		return true
	}

	return IsLegacySolid(s) && s != cobweb && ByState(s) != bambooSapling
}

// Friction returns how much of an entity's horizontal speed s keeps when the
// entity slides on it.
func Friction(s StateID) float32 {
	if f, ok := slipperyBlocks[ByState(s).Name]; ok {
		return f
	}

	return defaultFriction
}

// IsLava reports whether s is lava.
func IsLava(s StateID) bool {
	return ByState(s).Name == "minecraft:lava"
}
