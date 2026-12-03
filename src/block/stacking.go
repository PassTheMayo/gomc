package block

import "strconv"

// Blocks that grow when more of their item is placed into them: two slabs
// make a double slab, snow piles up in layers, and candles, sea pickles,
// turtle eggs, petals and leaf litter gather up to four to a block.

const soundTurtleEggBreak = "minecraft:entity.turtle.egg_break"

var _ = register(
	// A slab takes a second slab on its open half: clicked there directly,
	// or reached from the side.
	behavior{class: "SlabBlock", hooks: hooks{
		canBeReplaced: func(b *Block, s StateID, ctx *PlaceContext) bool {
			kind := b.Value(s, "type")

			switch {
			case kind == "double", ctx.Item != blockItems[b.ID]:
				return false
			case !ctx.ReplacingClicked:
				return true
			}

			face := ctx.Hit.Face

			if kind == "bottom" {
				return face == Up || ctx.ClickedHigh() && face.Horizontal()
			}

			return face == Down || !ctx.ClickedHigh() && face.Horizontal()
		},
		place: func(b *Block, ctx *PlaceContext) (StateID, bool) {
			if existing := ctx.World.Block(ctx.Pos); ByState(existing) == b {
				return b.WithBool(b.With(existing, "type", "double"), "waterlogged", false), true
			}

			face := ctx.Hit.Face
			state := b.WithBool(b.With(b.DefaultState, "type", "bottom"), "waterlogged", ctx.InWater())

			if face == Down || face != Up && ctx.ClickedHigh() {
				state = b.With(state, "type", "top")
			}

			return state, true
		},
	}},

	// Snow piles up to eight layers, from above or from beside it, and a
	// single layer gives way to anything.
	behavior{class: "SnowLayerBlock", hooks: hooks{
		canBeReplaced: func(b *Block, s StateID, ctx *PlaceContext) bool {
			if ctx.Item == blockItems[b.ID] && b.Value(s, "layers") != "8" {
				return !ctx.ReplacingClicked || ctx.Hit.Face == Up
			}

			return b.Value(s, "layers") == "1"
		},
		place: func(b *Block, ctx *PlaceContext) (StateID, bool) {
			return stackOrDefault(b, ctx, "layers", 8), true
		},
	}},

	behavior{class: "CandleBlock", hooks: hooks{
		canBeReplaced: stacksUpTo("candles", 4),
		place: func(b *Block, ctx *PlaceContext) (StateID, bool) {
			return stackOrDefault(b, ctx, "candles", 4), true
		},
	}},
	behavior{class: "SeaPickleBlock", hooks: hooks{
		canBeReplaced: stacksUpTo("pickles", 4),
		place: func(b *Block, ctx *PlaceContext) (StateID, bool) {
			return stackOrDefault(b, ctx, "pickles", 4), true
		},
	}},

	// Turtle eggs also break one at a time.
	behavior{class: "TurtleEggBlock", hooks: hooks{
		canBeReplaced: stacksUpTo("eggs", 4),
		place: func(b *Block, ctx *PlaceContext) (StateID, bool) {
			return stackOrDefault(b, ctx, "eggs", 4), true
		},
		broken: func(b *Block, s StateID, w World, pos Pos) {
			w.PlaySound(pos, soundTurtleEggBreak, 0.7, 0.9+w.Random().Float32()*0.2, nil)

			if eggs, _ := strconv.Atoi(b.Value(s, "eggs")); eggs > 1 {
				w.SetBlock(pos, b.With(s, "eggs", strconv.Itoa(eggs-1)), UpdateBlock)
				w.LevelEvent(pos, EventDestroyBlock, int32(s))
			}
		},
	}},

	// Petals and leaf litter face the player and fill their block in four
	// segments.
	behavior{class: "FlowerBedBlock", hooks: hooks{
		canBeReplaced: stacksUpTo("flower_amount", 4),
		place:         placeSegment("flower_amount"),
	}},
	behavior{class: "LeafLitterBlock", hooks: hooks{
		canBeReplaced: stacksUpTo("segment_amount", 4),
		place:         placeSegment("segment_amount"),
	}},
)

// stacksUpTo returns a canBeReplaced hook for blocks that take more of
// their own item, counted by a property, unless the player sneaks.
func stacksUpTo(property string, limit int) func(*Block, StateID, *PlaceContext) bool {
	return func(b *Block, s StateID, ctx *PlaceContext) bool {
		if count, _ := strconv.Atoi(b.Value(s, property)); !ctx.SecondaryUse && ctx.Item == blockItems[b.ID] && count < limit {
			return true
		}

		return defaultHooks.canBeReplaced(b, s, ctx)
	}
}

// stackOrDefault returns the block already at the placement position with
// one more of what a property counts, or a new block.
func stackOrDefault(b *Block, ctx *PlaceContext, property string, limit int) StateID {
	if existing := ctx.World.Block(ctx.Pos); ByState(existing) == b {
		count, _ := strconv.Atoi(b.Value(existing, property))

		return b.With(existing, property, strconv.Itoa(min(limit, count+1)))
	}

	if hasProperty(b, "waterlogged") {
		return b.WithBool(b.DefaultState, "waterlogged", ctx.InWater())
	}

	return b.DefaultState
}

// placeSegment returns the place hook of petals and leaf litter.
func placeSegment(property string) func(*Block, *PlaceContext) (StateID, bool) {
	return func(b *Block, ctx *PlaceContext) (StateID, bool) {
		if existing := ctx.World.Block(ctx.Pos); ByState(existing) == b {
			return stackOrDefault(b, ctx, property, 4), true
		}

		return b.With(b.DefaultState, "facing", ctx.HorizontalDirection().Opposite().Name()), true
	}
}
