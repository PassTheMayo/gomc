package block

import "strings"

// Plants grow on the blocks their tags name and break when those go. The
// rules follow vanilla's VegetationBlock and its subclasses, and the plants
// that have classes of their own. Plants that need light, like crops and
// mushrooms, grow at any light level until the world has block light.

var (
	supportsVegetation           = newTag("supports_vegetation")
	supportsCrops                = newTag("supports_crops")
	supportsDryVegetation        = newTag("supports_dry_vegetation")
	supportsNetherWart           = newTag("supports_nether_wart")
	supportsAzalea               = newTag("supports_azalea")
	supportsWitherRose           = newTag("supports_wither_rose")
	supportsNetherSprouts        = newTag("supports_nether_sprouts")
	supportsMangrovePropagule    = newTag("supports_mangrove_propagule")
	supportsHangingPropagule     = newTag("supports_hanging_mangrove_propagule")
	supportsSmallDripleaf        = newTag("supports_small_dripleaf")
	supportsLilyPad              = newTag("supports_lily_pad")
	supportsFrogspawn            = newTag("supports_frogspawn")
	supportsSugarCane            = newTag("supports_sugar_cane")
	supportsSugarCaneAdjacently  = newTag("supports_sugar_cane_adjacently")
	supportsCactus               = newTag("supports_cactus")
	supportsBamboo               = newTag("supports_bamboo")
	supportsCocoa                = newTag("supports_cocoa")
	cannotSupportSeagrass        = newTag("cannot_support_seagrass")
	cactusFlowerSupportOverride  = newTag("support_override_cactus_flower")
	overridesMushroomLight       = newTag("overrides_mushroom_light_requirement")
	fluidSupportsLilyPad         = newFluidTag("supports_lily_pad")
	fluidSupportsFrogspawn       = newFluidTag("supports_frogspawn")
	fluidSupportsSugarCaneBeside = newFluidTag("supports_sugar_cane_adjacently")
	lavaFluids                   = newFluidTag("lava")
)

// pitcherCropDoubleAge is the age from which a pitcher crop is two blocks
// tall.
const pitcherCropDoubleAge = "3"

var _ = register(
	// Most plants stand on the block below and break whenever a neighbour
	// changes and it no longer suits them.
	behavior{class: "VegetationBlock", hooks: hooks{
		survives:    vegetationSurvives,
		updateShape: breaksUnlessSurvives,
	}},

	behavior{class: "CropBlock", hooks: hooks{mayPlaceOn: onTag(supportsCrops)}},
	behavior{class: "DryVegetationBlock", hooks: hooks{mayPlaceOn: onTag(supportsDryVegetation)}},
	behavior{class: "NetherWartBlock", hooks: hooks{mayPlaceOn: onTag(supportsNetherWart)}},
	behavior{class: "AzaleaBlock", hooks: hooks{mayPlaceOn: onTag(supportsAzalea)}},
	behavior{class: "WitherRoseBlock", hooks: hooks{mayPlaceOn: onTag(supportsWitherRose)}},
	behavior{class: "NetherSproutsBlock", hooks: hooks{mayPlaceOn: onTag(supportsNetherSprouts)}},

	// Pitcher crops are a single block until they are tall enough to need
	// their upper half.
	behavior{class: "PitcherCropBlock", hooks: hooks{
		mayPlaceOn: onTag(supportsCrops),
		updateShape: func(b *Block, s StateID, t Ticker, pos Pos, d Direction, neighbor StateID) StateID {
			if b.Value(s, "age") >= pitcherCropDoubleAge {
				return doublePlantUpdateShape(b, s, t, pos, d, neighbor)
			}

			return breaksUnlessSurvives(b, s, t, pos, d, neighbor)
		},
		place: func(b *Block, _ *PlaceContext) (StateID, bool) { return b.DefaultState, true },
	}},

	// Stems, fungi and roots each grow on a tag of their own.
	behavior{class: "StemBlock", hooks: hooks{mayPlaceOn: onOwnTag}},

	// A stem attached to its fruit turns back into a grown stem when the
	// fruit goes.
	behavior{class: "AttachedStemBlock", hooks: hooks{
		mayPlaceOn: onOwnTag,
		updateShape: func(b *Block, s StateID, t Ticker, pos Pos, d Direction, neighbor StateID) StateID {
			fruit := strings.TrimSuffix(strings.TrimPrefix(b.Name, "minecraft:attached_"), "_stem")

			if d.Name() == b.Value(s, "facing") && ByState(neighbor).Name != "minecraft:"+fruit {
				stem := byName["minecraft:"+fruit+"_stem"]

				return stem.With(stem.DefaultState, "age", "7")
			}

			return breaksUnlessSurvives(b, s, t, pos, d, neighbor)
		},
	}},
	behavior{class: "NetherFungusBlock", hooks: hooks{mayPlaceOn: onOwnTag}},
	behavior{class: "NetherRootsBlock", hooks: hooks{mayPlaceOn: onOwnTag}},

	// Mushrooms grow on any block that is solid all the way through.
	behavior{class: "MushroomBlock", hooks: hooks{
		mayPlaceOn: func(_ *Block, on StateID, _ Reader, _ Pos) bool { return IsSolidRender(on) },
		survives: func(b *Block, s StateID, r Reader, pos Pos) bool {
			below := r.Block(pos.Below())

			return overridesMushroomLight.Has(below) || b.hooks.mayPlaceOn(b, below, r, pos.Below())
		},
	}},

	// Cactus flowers grow on cactus and on anything that holds their middle.
	behavior{class: "CactusFlowerBlock", hooks: hooks{
		mayPlaceOn: func(_ *Block, on StateID, _ Reader, _ Pos) bool {
			return cactusFlowerSupportOverride.Has(on) || IsFaceSturdy(on, Up, SupportCenter)
		},
	}},

	// Leaf litter lies on full faces.
	behavior{class: "LeafLitterBlock", hooks: hooks{
		survives: func(_ *Block, _ StateID, r Reader, pos Pos) bool {
			return IsFaceSturdy(r.Block(pos.Below()), Up, SupportFull)
		},
	}},

	// Lily pads float on still water and lie on ice, with nothing but air
	// around themselves.
	behavior{class: "LilyPadBlock", hooks: hooks{
		mayPlaceOn: func(_ *Block, on StateID, r Reader, pos Pos) bool {
			above, _ := fluidOf(r.Block(pos.Above()))

			return (fluidSupportsLilyPad.Has(on) || supportsLilyPad.Has(on)) && above == ""
		},
	}},

	// Seagrass grows in still water on full faces.
	behavior{class: "SeagrassBlock", hooks: hooks{
		mayPlaceOn: seagrassMayPlaceOn,
		place: func(b *Block, ctx *PlaceContext) (StateID, bool) {
			return b.DefaultState, isFullWater(ctx.World.Block(ctx.Pos))
		},
	}},
	behavior{class: "TallSeagrassBlock", hooks: hooks{
		mayPlaceOn: seagrassMayPlaceOn,
		survives: func(b *Block, s StateID, r Reader, pos Pos) bool {
			if b.Value(s, "half") == "upper" {
				return doublePlantSurvives(b, s, r, pos)
			}

			return vegetationSurvives(b, s, r, pos) && isFullWater(r.Block(pos))
		},
		place: func(b *Block, ctx *PlaceContext) (StateID, bool) {
			return b.With(b.DefaultState, "half", "lower"), isFullWater(ctx.World.Block(ctx.Pos.Above()))
		},
	}},

	// Sea pickles sit on anything with a top to sit on.
	behavior{class: "SeaPickleBlock", hooks: hooks{
		mayPlaceOn: func(_ *Block, on StateID, _ Reader, _ Pos) bool {
			return len(faceRects(CollisionShape(on), Up)) > 0 || IsFaceSturdy(on, Up, SupportFull)
		},
	}},

	// Tall plants are two blocks: the lower half stands like any plant, the
	// upper half on the lower, and each breaks without the other.
	behavior{class: "DoublePlantBlock", hooks: hooks{
		survives:    doublePlantSurvives,
		updateShape: doublePlantUpdateShape,
	}},

	// Small dripleaves also grow in still water on anything plants grow on.
	behavior{class: "SmallDripleafBlock", hooks: hooks{
		mayPlaceOn: func(_ *Block, on StateID, r Reader, pos Pos) bool {
			return supportsSmallDripleaf.Has(on) || isWaterSource(r.Block(pos.Above())) && supportsVegetation.Has(on)
		},
		survives: func(b *Block, s StateID, r Reader, pos Pos) bool {
			if b.Value(s, "half") == "upper" {
				return doublePlantSurvives(b, s, r, pos)
			}

			return b.hooks.mayPlaceOn(b, r.Block(pos.Below()), r, pos.Below())
		},
		place: func(b *Block, ctx *PlaceContext) (StateID, bool) {
			state := b.With(b.DefaultState, "facing", ctx.HorizontalDirection().Opposite().Name())

			return b.WithBool(b.With(state, "half", "lower"), "waterlogged", ctx.InWater()), true
		},
	}},

	// Mangrove propagules are planted like saplings or hang under leaves.
	behavior{class: "MangrovePropaguleBlock", hooks: hooks{
		mayPlaceOn: onTag(supportsMangrovePropagule),
		survives: func(b *Block, s StateID, r Reader, pos Pos) bool {
			if b.Bool(s, "hanging") {
				return supportsHangingPropagule.Has(r.Block(pos.Above()))
			}

			return vegetationSurvives(b, s, r, pos)
		},
		place: func(b *Block, ctx *PlaceContext) (StateID, bool) {
			return b.With(b.WithBool(b.DefaultState, "waterlogged", ctx.InWater()), "age", "4"), true
		},
	}},

	// Sugar cane grows on itself, or beside water on what it grows on. It
	// breaks a tick after losing that.
	behavior{class: "SugarCaneBlock", hooks: hooks{
		survives: func(b *Block, _ StateID, r Reader, pos Pos) bool {
			below := r.Block(pos.Below())

			if ByState(below) == b {
				return true
			}

			if !supportsSugarCane.Has(below) {
				return false
			}

			for _, d := range horizontals {
				beside := r.Block(pos.Below().Offset(d))

				if fluidSupportsSugarCaneBeside.Has(beside) || supportsSugarCaneAdjacently.Has(beside) {
					return true
				}
			}

			return false
		},
		updateShape: breaksLaterUnlessSurvives,
		tick:        breakUnlessSurvives,
	}},

	// Cactus grows on itself and what it grows on, with nothing solid
	// beside it and no liquid above.
	behavior{class: "CactusBlock", hooks: hooks{
		survives: func(b *Block, _ StateID, r Reader, pos Pos) bool {
			for _, d := range horizontals {
				if beside := r.Block(pos.Offset(d)); IsLegacySolid(beside) || lavaFluids.Has(beside) {
					return false
				}
			}

			below := r.Block(pos.Below())

			return (ByState(below) == b || supportsCactus.Has(below)) && !ByState(r.Block(pos.Above())).liquid
		},
		updateShape: breaksLaterUnlessSurvives,
		tick:        breakUnlessSurvives,
	}},

	// Bamboo shoots turn into bamboo once bamboo grows on them.
	behavior{class: "BambooSaplingBlock", hooks: hooks{
		survives: onTagBelow(supportsBamboo),
		updateShape: func(b *Block, s StateID, t Ticker, pos Pos, d Direction, neighbor StateID) StateID {
			switch bamboo := byName["minecraft:bamboo"]; {
			case !b.hooks.survives(b, s, t, pos):
				return Air
			case d == Up && ByState(neighbor) == bamboo:
				return bamboo.DefaultState
			}

			return s
		},
	}},

	// Bamboo thickens as it grows: a stalk under a thicker one catches up.
	behavior{class: "BambooStalkBlock", hooks: hooks{
		survives: onTagBelow(supportsBamboo),
		tick:     breakUnlessSurvives,
		updateShape: func(b *Block, s StateID, t Ticker, pos Pos, d Direction, neighbor StateID) StateID {
			if !b.hooks.survives(b, s, t, pos) {
				t.ScheduleTick(pos, b, 1)
			}

			if d == Up && ByState(neighbor) == b && b.Value(neighbor, "age") > b.Value(s, "age") {
				return b.Cycle(s, "age")
			}

			return s
		},
		place: func(b *Block, ctx *PlaceContext) (StateID, bool) {
			below := ctx.World.Block(ctx.Pos.Below())

			if name, _ := fluidOf(ctx.World.Block(ctx.Pos)); name != "" || !supportsBamboo.Has(below) {
				return 0, false
			}

			switch above := ctx.World.Block(ctx.Pos.Above()); {
			case ByState(below) == bambooSapling:
				return b.With(b.DefaultState, "age", "0"), true
			case ByState(below) == b:
				return b.With(b.DefaultState, "age", pick(b.Value(below, "age") != "0", "1", "0")), true
			case ByState(above) == b:
				return b.With(b.DefaultState, "age", b.Value(above, "age")), true
			}

			return bambooSapling.DefaultState, true
		},
	}},

	// Cocoa grows on the side of jungle wood.
	behavior{class: "CocoaBlock", hooks: hooks{
		survives: func(b *Block, s StateID, r Reader, pos Pos) bool {
			return supportsCocoa.Has(r.Block(pos.Offset(directionNamed(b.Value(s, "facing")))))
		},
		updateShape: breaksWithout(func(b *Block, s StateID) Direction { return directionNamed(b.Value(s, "facing")) }),
		place: func(b *Block, ctx *PlaceContext) (StateID, bool) {
			for _, d := range ctx.NearestLookingDirections() {
				if !d.Horizontal() {
					continue
				}

				if state := b.With(b.DefaultState, "facing", d.Name()); CanSurvive(state, ctx.World, ctx.Pos) {
					return state, true
				}
			}

			return 0, false
		},
	}},

	// Frogspawn floats on still water under air.
	behavior{class: "FrogspawnBlock", hooks: hooks{
		survives: func(_ *Block, _ StateID, r Reader, pos Pos) bool {
			below := r.Block(pos.Below())
			here, _ := fluidOf(r.Block(pos))

			return (fluidSupportsFrogspawn.Has(below) || supportsFrogspawn.Has(below)) && here == ""
		},
		updateShape: breaksUnlessSurvives,
	}},
)

// vegetationSurvives is how plants check the block under them.
func vegetationSurvives(b *Block, _ StateID, r Reader, pos Pos) bool {
	return b.hooks.mayPlaceOn(b, r.Block(pos.Below()), r, pos.Below())
}

// onTag returns a mayPlaceOn hook for plants that grow on a tag of blocks.
func onTag(t *Tag) func(*Block, StateID, Reader, Pos) bool {
	return func(_ *Block, on StateID, _ Reader, _ Pos) bool { return t.Has(on) }
}

// onOwnTag is the mayPlaceOn hook of plants whose tag is their own.
func onOwnTag(b *Block, on StateID, _ Reader, _ Pos) bool {
	return b.supportTag.Has(on)
}

// onTagBelow returns a survives hook for blocks that stand on a tag of blocks.
func onTagBelow(t *Tag) func(*Block, StateID, Reader, Pos) bool {
	return func(_ *Block, _ StateID, r Reader, pos Pos) bool { return t.Has(r.Block(pos.Below())) }
}

// breaksUnlessSurvives is the updateShape hook of blocks that break as soon
// as any neighbour changes and they can't stay.
func breaksUnlessSurvives(b *Block, s StateID, t Ticker, pos Pos, _ Direction, _ StateID) StateID {
	if !b.hooks.survives(b, s, t, pos) {
		return Air
	}

	return s
}

// breaksLaterUnlessSurvives is the updateShape hook of blocks that break a
// tick after a neighbour changes and they can't stay, which topples tall
// plants one block at a time. breakUnlessSurvives is their tick hook.
func breaksLaterUnlessSurvives(b *Block, s StateID, t Ticker, pos Pos, _ Direction, _ StateID) StateID {
	if !b.hooks.survives(b, s, t, pos) {
		t.ScheduleTick(pos, b, 1)
	}

	return s
}

func breakUnlessSurvives(b *Block, s StateID, w World, pos Pos) {
	if !b.hooks.survives(b, s, w, pos) {
		w.DestroyBlock(pos, true)
	}
}

// seagrassMayPlaceOn is where seagrass grows.
func seagrassMayPlaceOn(_ *Block, on StateID, _ Reader, _ Pos) bool {
	return IsFaceSturdy(on, Up, SupportFull) && !cannotSupportSeagrass.Has(on)
}

// isFullWater reports whether a state holds water that fills its block.
func isFullWater(s StateID) bool {
	name, full := fluidOf(s)

	return full && (name == fluidWater || name == fluidFlowingWater)
}

// doublePlantSurvives is how the halves of tall plants stay.
func doublePlantSurvives(b *Block, s StateID, r Reader, pos Pos) bool {
	if b.Value(s, "half") != "upper" {
		return vegetationSurvives(b, s, r, pos)
	}

	below := r.Block(pos.Below())

	return ByState(below) == b && b.Value(below, "half") == "lower"
}

// doublePlantUpdateShape breaks a half of a tall plant when its other half
// goes, and like any plant when it can't stay.
func doublePlantUpdateShape(b *Block, s StateID, t Ticker, pos Pos, d Direction, neighbor StateID) StateID {
	if otherHalfGone(b, s, d, neighbor) {
		return Air
	}

	return breaksUnlessSurvives(b, s, t, pos, d, neighbor)
}

// otherHalfGone reports whether the block that changed in direction d was
// the other half of a block made of an upper and a lower half, and no
// longer is.
func otherHalfGone(b *Block, s StateID, d Direction, neighbor StateID) bool {
	lower := b.Value(s, "half") == "lower"

	if d != Up && d != Down || lower != (d == Up) {
		return false
	}

	return ByState(neighbor) != b || b.Value(neighbor, "half") == b.Value(s, "half")
}
