package block

// Blocks that hang on to another block: torches, signs, banners, heads,
// ladders, lanterns, buttons and levers. They can only be placed where that
// block holds them and break when it goes. The rules follow the vanilla
// classes named in each family.

var (
	unstableBottomCenter = newTag("unstable_bottom_center")
	allHangingSigns      = newTag("all_hanging_signs")
	wallHangingSigns     = newTag("wall_hanging_signs")
)

var _ = register(
	// Torches stand on anything that supports the middle of its top.
	behavior{class: "BaseTorchBlock", hooks: hooks{
		survives: func(_ *Block, _ StateID, r Reader, pos Pos) bool {
			return canSupportCenter(r, pos.Below(), Up)
		},
		updateShape: breaksWithout(func(*Block, StateID) Direction { return Down }),
	}},

	// Wall torches need a full face behind them.
	behavior{class: "WallTorchBlock", hooks: wallTorch},
	behavior{class: "RedstoneWallTorchBlock", hooks: wallTorch},

	// Standing signs and banners stand on solid blocks and face the player.
	behavior{class: "StandingSignBlock", hooks: hooks{
		survives:    onSolid(func(*Block, StateID) Direction { return Down }),
		updateShape: breaksWithout(func(*Block, StateID) Direction { return Down }),
		place: func(b *Block, ctx *PlaceContext) (StateID, bool) {
			return b.WithBool(b.With(b.DefaultState, "rotation", ctx.Rotation(180)), "waterlogged", ctx.InWater()), true
		},
	}},
	behavior{class: "BannerBlock", hooks: hooks{
		survives:    onSolid(func(*Block, StateID) Direction { return Down }),
		updateShape: breaksWithout(func(*Block, StateID) Direction { return Down }),
		place: func(b *Block, ctx *PlaceContext) (StateID, bool) {
			return b.With(b.DefaultState, "rotation", ctx.Rotation(180)), true
		},
	}},

	// Wall signs and banners hang on solid blocks.
	behavior{class: "WallSignBlock", hooks: hooks{
		survives:    onSolid(behind),
		updateShape: breaksWithout(behind),
		place:       placeOnWall(func(b *Block, s StateID, ctx *PlaceContext) bool { return CanSurvive(s, ctx.World, ctx.Pos) }),
	}},
	behavior{class: "WallBannerBlock", hooks: hooks{
		survives:    onSolid(behind),
		updateShape: breaksWithout(behind),
		place:       placeOnWall(func(b *Block, s StateID, ctx *PlaceContext) bool { return CanSurvive(s, ctx.World, ctx.Pos) }),
	}},

	// Hanging signs hang from the middle of the block above. Under a full
	// block, or another hanging sign in line with the player, they hang
	// straight on two chains, facing the player squarely; otherwise, or when
	// the player sneaks, they hang from one point at any of 16 rotations.
	behavior{class: "CeilingHangingSignBlock", hooks: hooks{
		survives: func(_ *Block, _ StateID, r Reader, pos Pos) bool {
			return IsFaceSturdy(r.Block(pos.Above()), Down, SupportCenter)
		},
		updateShape: breaksWithout(func(*Block, StateID) Direction { return Up }),
		place:       placeHangingSign,
	}},

	// Wall hanging signs hang between the blocks at their sides: a full
	// face, or another wall hanging sign across them.
	behavior{class: "WallHangingSignBlock", hooks: hooks{
		place: func(b *Block, ctx *PlaceContext) (StateID, bool) {
			for _, d := range ctx.NearestLookingDirections() {
				if !d.Horizontal() || d.Axis() == ctx.Hit.Face.Axis() {
					continue
				}

				if state := b.With(b.DefaultState, "facing", d.Opposite().Name()); canPlaceWallHangingSign(b, state, ctx.World, ctx.Pos) {
					return b.WithBool(state, "waterlogged", ctx.InWater()), true
				}
			}

			return 0, false
		},
	}},

	// Heads face the player; on a wall they need something behind them.
	behavior{class: "SkullBlock", hooks: hooks{
		place: func(b *Block, ctx *PlaceContext) (StateID, bool) {
			return b.With(b.DefaultState, "rotation", ctx.Rotation(0)), true
		},
	}},
	behavior{class: "WallSkullBlock", hooks: hooks{
		place: placeOnWall(func(_ *Block, s StateID, ctx *PlaceContext) bool {
			return !CanBeReplaced(ctx.World.Block(ctx.Pos.Offset(behind(ByState(s), s))), ctx)
		}),
	}},

	// Ladders need a full face behind them, and can't be put on the front of
	// a ladder facing the player.
	behavior{class: "LadderBlock", hooks: hooks{
		survives:    onFullFace(behind),
		updateShape: breaksWithout(behind),
		place: func(b *Block, ctx *PlaceContext) (StateID, bool) {
			if !ctx.ReplacingClicked {
				clicked := ctx.World.Block(ctx.Pos.Offset(ctx.Hit.Face.Opposite()))

				if ByState(clicked) == b && b.Value(clicked, "facing") == ctx.Hit.Face.Name() {
					return 0, false
				}
			}

			return placeOnWall(func(_ *Block, s StateID, ctx *PlaceContext) bool { return CanSurvive(s, ctx.World, ctx.Pos) })(b, ctx)
		},
	}},

	// Lanterns stand on or hang from the middle of a block.
	behavior{class: "LanternBlock", hooks: hooks{
		survives: func(b *Block, s StateID, r Reader, pos Pos) bool {
			d := lanternSupport(b, s)

			return canSupportCenter(r, pos.Offset(d), d.Opposite())
		},
		updateShape: breaksWithout(lanternSupport),
		place: func(b *Block, ctx *PlaceContext) (StateID, bool) {
			for _, d := range ctx.NearestLookingDirections() {
				if d.Horizontal() {
					continue
				}

				if state := b.WithBool(b.DefaultState, "hanging", d == Up); CanSurvive(state, ctx.World, ctx.Pos) {
					return b.WithBool(state, "waterlogged", ctx.InWater()), true
				}
			}

			return 0, false
		},
	}},

	// Buttons and levers go on the full face of a floor, wall or ceiling.
	behavior{class: "FaceAttachedHorizontalDirectionalBlock", hooks: hooks{
		survives:    onFullFace(faceAttachedSupport),
		updateShape: breaksWithout(faceAttachedSupport),
		place: func(b *Block, ctx *PlaceContext) (StateID, bool) {
			for _, d := range ctx.NearestLookingDirections() {
				face, facing := "wall", d.Opposite()

				if !d.Horizontal() {
					face, facing = pick(d == Up, "ceiling", "floor"), ctx.HorizontalDirection()
				}

				state := b.With(b.With(b.DefaultState, "face", face), "facing", facing.Name())

				if CanSurvive(state, ctx.World, ctx.Pos) {
					return state, true
				}
			}

			return 0, false
		},
	}},

	// Rods and amethyst buds point away from the face they are placed on.
	behavior{class: "RodBlock", hooks: hooks{facing: clickedFace}},
	behavior{class: "AmethystClusterBlock", hooks: hooks{facing: clickedFace}},

	// Grindstones go anywhere.
	behavior{class: "GrindstoneBlock", hooks: hooks{
		survives:    defaultHooks.survives,
		updateShape: defaultHooks.updateShape,
	}},
)

// wallTorch is how torches on walls behave.
var wallTorch = hooks{
	survives:    onFullFace(behind),
	updateShape: breaksWithout(behind),
	place:       placeOnWall(func(_ *Block, s StateID, ctx *PlaceContext) bool { return CanSurvive(s, ctx.World, ctx.Pos) }),
}

// clickedFace is the facing hook of blocks that point the way the clicked
// face does.
func clickedFace(_ *Block, ctx *PlaceContext, _ Direction) Direction {
	return ctx.Hit.Face
}

// behind returns the direction of the block a wall-mounted block hangs on.
func behind(b *Block, s StateID) Direction {
	return directionNamed(b.Value(s, "facing")).Opposite()
}

// lanternSupport returns the direction of the block a lantern hangs from or
// stands on.
func lanternSupport(b *Block, s StateID) Direction {
	if b.Bool(s, "hanging") {
		return Up
	}

	return Down
}

// faceAttachedSupport returns the direction of the block a button or lever
// is attached to.
func faceAttachedSupport(b *Block, s StateID) Direction {
	switch b.Value(s, "face") {
	case "ceiling":
		return Up
	case "floor":
		return Down
	}

	return behind(b, s)
}

// canSupportCenter reports whether the block at a position holds something
// in the middle of a face, like vanilla's Block.canSupportCenter.
func canSupportCenter(r Reader, pos Pos, d Direction) bool {
	state := r.Block(pos)

	if d == Down && unstableBottomCenter.Has(state) {
		return false
	}

	return IsFaceSturdy(state, d, SupportCenter)
}

// breaksWithout returns an updateShape hook for a block attached to the
// block in the direction support returns: it breaks when that block changes
// and no longer holds it.
func breaksWithout(support func(b *Block, s StateID) Direction) func(*Block, StateID, Ticker, Pos, Direction, StateID) StateID {
	return func(b *Block, s StateID, t Ticker, pos Pos, d Direction, _ StateID) StateID {
		if d == support(b, s) && !b.hooks.survives(b, s, t, pos) {
			return Air
		}

		return s
	}
}

// onSolid returns a survives hook for blocks that need a solid block in the
// direction support returns.
func onSolid(support func(b *Block, s StateID) Direction) func(*Block, StateID, Reader, Pos) bool {
	return func(b *Block, s StateID, r Reader, pos Pos) bool {
		return IsLegacySolid(r.Block(pos.Offset(support(b, s))))
	}
}

// onFullFace returns a survives hook for blocks that need the full face of
// the block in the direction support returns.
func onFullFace(support func(b *Block, s StateID) Direction) func(*Block, StateID, Reader, Pos) bool {
	return func(b *Block, s StateID, r Reader, pos Pos) bool {
		d := support(b, s)

		return IsFaceSturdy(r.Block(pos.Offset(d)), d.Opposite(), SupportFull)
	}
}

// placeOnWall returns a place hook for wall-mounted blocks: they hang on
// the first wall, of those the player looks at, that fits them.
func placeOnWall(fits func(b *Block, s StateID, ctx *PlaceContext) bool) func(*Block, *PlaceContext) (StateID, bool) {
	return func(b *Block, ctx *PlaceContext) (StateID, bool) {
		for _, d := range ctx.NearestLookingDirections() {
			if !d.Horizontal() {
				continue
			}

			state := b.With(b.DefaultState, "facing", d.Opposite().Name())

			if !fits(b, state, ctx) {
				continue
			}

			if hasProperty(b, "waterlogged") {
				state = b.WithBool(state, "waterlogged", ctx.InWater())
			}

			return state, true
		}

		return 0, false
	}
}

// rotationSegment returns the 16 step rotation vanilla gives a direction, and
// rotationDirection the direction it reads a rotation as, if it is square
// on. The two don't agree with each other, but only their axes matter.
func rotationSegment(d Direction) string {
	return map[Direction]string{South: "0", West: "4", North: "8", East: "12"}[d]
}

func rotationDirection(rotation string) (Direction, bool) {
	d, ok := map[string]Direction{"0": North, "4": East, "8": South, "12": West}[rotation]

	return d, ok
}

// placeHangingSign places a hanging sign under a block.
func placeHangingSign(b *Block, ctx *PlaceContext) (StateID, bool) {
	above := ctx.World.Block(ctx.Pos.Above())
	facing := ctx.HorizontalDirection()
	attached := !covers(faceRects(CollisionShape(above), Down), unitRect) || ctx.SecondaryUse

	if owner := ByState(above); allHangingSigns.Has(above) && !ctx.SecondaryUse {
		if owner.Is("WallHangingSignBlock") {
			if directionNamed(owner.Value(above, "facing")).Axis() == facing.Axis() {
				attached = false
			}
		} else if d, square := rotationDirection(owner.Value(above, "rotation")); square && d.Axis() == facing.Axis() {
			attached = false
		}
	}

	rotation := ctx.Rotation(180)

	if !attached {
		rotation = rotationSegment(facing.Opposite())
	}

	state := b.WithBool(b.DefaultState, "attached", attached)

	return b.WithBool(b.With(state, "rotation", rotation), "waterlogged", ctx.InWater()), true
}

// canPlaceWallHangingSign reports whether a wall hanging sign has something
// to hang between.
func canPlaceWallHangingSign(b *Block, s StateID, r Reader, pos Pos) bool {
	facing := directionNamed(b.Value(s, "facing"))

	attaches := func(side Direction) bool {
		other := r.Block(pos.Offset(side))

		if wallHangingSigns.Has(other) {
			return directionNamed(ByState(other).Value(other, "facing")).Axis() == facing.Axis()
		}

		return IsFaceSturdy(other, side.Opposite(), SupportFull)
	}

	return attaches(facing.Clockwise()) || attaches(facing.CounterClockwise())
}
