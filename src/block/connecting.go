package block

import "strings"

// Blocks that take their shape from their neighbours: fences, panes, bars
// and walls reach out to them, stairs turn corners, chests pair up and grass
// wears the snow on top of it. Each follows the vanilla class of its family.

var (
	fences           = newTag("fences")
	woodenFences     = newTag("wooden_fences")
	walls            = newTag("walls")
	shulkerBoxes     = newTag("shulker_boxes")
	wallPostOverride = newTag("wall_post_override")
	snowBlocks       = newTag("snow")
	copperChests     = newTag("copper_chests")
)

// The parts of the block above a wall that make it tall on a side, or keep
// its post up: vanilla's wall test shapes, as seen from above.
var (
	wallPostTest  = rect{7.0 / 16, 7.0 / 16, 9.0 / 16, 9.0 / 16}
	wallSideTests = map[Direction]rect{
		North: {7.0 / 16, 0, 9.0 / 16, 9.0 / 16},
		East:  {7.0 / 16, 7.0 / 16, 1, 9.0 / 16},
		South: {7.0 / 16, 7.0 / 16, 9.0 / 16, 1},
		West:  {0, 7.0 / 16, 9.0 / 16, 9.0 / 16},
	}
)

var _ = register(
	// Fences join fences of their kind, gates in line with them and any
	// full face.
	behavior{class: "FenceBlock", hooks: crossConnecting(func(b *Block, neighbor StateID, toward Direction) bool {
		sameFence := fences.Has(neighbor) && woodenFences.Has(neighbor) == woodenFences.Has(b.DefaultState)

		return sturdyForConnection(neighbor, toward) || sameFence || gateInLine(neighbor, toward)
	})},

	// Panes and bars join each other, walls and any full face.
	behavior{class: "IronBarsBlock", hooks: crossConnecting(func(_ *Block, neighbor StateID, toward Direction) bool {
		return sturdyForConnection(neighbor, toward) || ByState(neighbor).Is("IronBarsBlock") || walls.Has(neighbor)
	})},

	// Walls join walls, bars, gates in line and full faces. A side is tall
	// under a block that covers it, and the post stays up at corners, ends
	// and under anything that needs it.
	behavior{class: "WallBlock", hooks: hooks{
		place: func(b *Block, ctx *PlaceContext) (StateID, bool) {
			var sides [4]bool

			for i, d := range horizontals {
				sides[i] = wallConnects(ctx.World.Block(ctx.Pos.Offset(d)), d.Opposite())
			}

			state := b.WithBool(b.DefaultState, "waterlogged", ctx.InWater())

			return wallShape(b, state, ctx.World.Block(ctx.Pos.Above()), sides), true
		},
		updateShape: func(b *Block, s StateID, t Ticker, pos Pos, d Direction, neighbor StateID) StateID {
			if d == Down {
				return s
			}

			var sides [4]bool

			for i, side := range horizontals {
				sides[i] = b.Value(s, side.Name()) != "none"

				if side == d {
					sides[i] = wallConnects(neighbor, d.Opposite())
				}
			}

			return wallShape(b, s, t.Block(pos.Above()), sides)
		},
	}},

	// A fence gate between walls sits lower, to line up with them.
	behavior{class: "FenceGateBlock", hooks: hooks{
		place: func(b *Block, ctx *PlaceContext) (StateID, bool) {
			facing := ctx.HorizontalDirection()
			state := b.With(b.DefaultState, "facing", facing.Name())

			return b.WithBool(state, "in_wall", gateInWall(ctx.World, ctx.Pos, facing)), true
		},
		updateShape: func(b *Block, s StateID, t Ticker, pos Pos, d Direction, _ StateID) StateID {
			facing := directionNamed(b.Value(s, "facing"))

			if d.Axis() != facing.Clockwise().Axis() {
				return s
			}

			return b.WithBool(s, "in_wall", gateInWall(t, pos, facing))
		},
	}},

	// Stairs turn into corners beside stairs that face across them.
	behavior{class: "StairBlock", hooks: hooks{
		place: func(b *Block, ctx *PlaceContext) (StateID, bool) {
			face := ctx.Hit.Face
			state := b.With(b.DefaultState, "facing", ctx.HorizontalDirection().Name())
			state = b.With(state, "half", pick(face != Down && (face == Up || !ctx.ClickedHigh()), "bottom", "top"))
			state = b.WithBool(state, "waterlogged", ctx.InWater())

			return b.With(state, "shape", stairsShape(b, state, ctx.World, ctx.Pos)), true
		},
		updateShape: func(b *Block, s StateID, t Ticker, pos Pos, d Direction, _ StateID) StateID {
			if !d.Horizontal() {
				return s
			}

			return b.With(s, "shape", stairsShape(b, s, t, pos))
		},
	}},

	// Grass, podzol and mycelium turn snowy under snow.
	behavior{class: "SnowyBlock", hooks: hooks{
		place: func(b *Block, ctx *PlaceContext) (StateID, bool) {
			return b.WithBool(b.DefaultState, "snowy", snowBlocks.Has(ctx.World.Block(ctx.Pos.Above()))), true
		},
		updateShape: func(b *Block, s StateID, _ Ticker, _ Pos, d Direction, neighbor StateID) StateID {
			if d != Up {
				return s
			}

			return b.WithBool(s, "snowy", snowBlocks.Has(neighbor))
		},
	}},

	// Chests pair up with a single chest beside them that faces the same
	// way, unless the player sneaks; sneaking against a chest pairs with it.
	behavior{class: "ChestBlock", hooks: hooks{
		place:       placeChest,
		updateShape: chestUpdateShape,
	}},

	// Copper chests pair across oxidation levels, taking the less oxidized.
	behavior{class: "CopperChestBlock", hooks: hooks{
		place: func(b *Block, ctx *PlaceContext) (StateID, bool) {
			state, _ := placeChest(b, ctx)

			if b.Value(state, "type") == "single" {
				return state, true
			}

			other := ByState(ctx.World.Block(ctx.Pos.Offset(chestPartner(b, state))))

			if !other.Is("CopperChestBlock") {
				return state, true
			}

			// A waxed and an unwaxed chest pair up unwaxed.
			mine, theirs := b, other

			if (unwaxed(mine) != mine) != (unwaxed(theirs) != theirs) {
				mine, theirs = unwaxed(mine), unwaxed(theirs)
			}

			if copperOxidation(theirs) < copperOxidation(mine) {
				mine = theirs
			}

			return withPropertiesOf(mine, b, state), true
		},
		updateShape: func(b *Block, s StateID, t Ticker, pos Pos, d Direction, neighbor StateID) StateID {
			s = chestUpdateShape(b, s, t, pos, d, neighbor)

			if chestsConnect(b, neighbor) && b.Value(s, "type") != "single" && chestPartner(b, s) == d {
				return withPropertiesOf(ByState(neighbor), b, s)
			}

			return s
		},
	}},
)

// sturdyForConnection reports whether a neighbour offers a full face towards
// a fence, pane or wall, and isn't one of the blocks they never join, like
// leaves and pumpkins.
func sturdyForConnection(neighbor StateID, toward Direction) bool {
	owner := ByState(neighbor)

	switch owner.Name {
	case "minecraft:barrier", "minecraft:carved_pumpkin", "minecraft:jack_o_lantern", "minecraft:melon", "minecraft:pumpkin":
		return false
	}

	return !owner.Is("LeavesBlock") && !shulkerBoxes.Has(neighbor) && IsFaceSturdy(neighbor, toward, SupportFull)
}

// gateInLine reports whether a neighbour is a fence gate whose posts face a
// fence or wall in the direction toward it.
func gateInLine(neighbor StateID, toward Direction) bool {
	owner := ByState(neighbor)

	return owner.Is("FenceGateBlock") && directionNamed(owner.Value(neighbor, "facing")).Axis() == toward.Clockwise().Axis()
}

// crossConnecting returns the hooks of blocks with an arm to each side, like
// fences and panes: an arm reaches out wherever connects says so.
func crossConnecting(connects func(b *Block, neighbor StateID, toward Direction) bool) hooks {
	return hooks{
		place: func(b *Block, ctx *PlaceContext) (StateID, bool) {
			state := b.WithBool(b.DefaultState, "waterlogged", ctx.InWater())

			for _, d := range horizontals {
				state = b.WithBool(state, d.Name(), connects(b, ctx.World.Block(ctx.Pos.Offset(d)), d.Opposite()))
			}

			return state, true
		},
		updateShape: func(b *Block, s StateID, _ Ticker, _ Pos, d Direction, neighbor StateID) StateID {
			if !d.Horizontal() {
				return s
			}

			return b.WithBool(s, d.Name(), connects(b, neighbor, d.Opposite()))
		},
	}
}

func wallConnects(neighbor StateID, toward Direction) bool {
	return walls.Has(neighbor) || sturdyForConnection(neighbor, toward) || ByState(neighbor).Is("IronBarsBlock") || gateInLine(neighbor, toward)
}

// wallShape returns a wall with its sides, given in the order of horizontals,
// and its post brought in line with the block above.
func wallShape(b *Block, s StateID, above StateID, sides [4]bool) StateID {
	cover := faceRects(CollisionShape(above), Down)
	low, tall := 0, 0

	for i, d := range horizontals {
		side := "none"

		if sides[i] {
			side = pick(covers(cover, wallSideTests[d]), "tall", "low")
		}

		s = b.With(s, d.Name(), side)
	}

	value := func(d Direction) string { return b.Value(s, d.Name()) }
	north, east, south, west := value(North), value(East), value(South), value(West)

	for _, side := range []string{north, east, south, west} {
		switch side {
		case "low":
			low++
		case "tall":
			tall++
		}
	}

	post := true

	switch owner := ByState(above); {
	case owner.Is("WallBlock") && owner.Bool(above, "up"):
	case low+tall == 0, (north == "none") != (south == "none"), (east == "none") != (west == "none"):
	case north == "tall" && south == "tall", east == "tall" && west == "tall":
		post = false
	default:
		post = wallPostOverride.Has(above) || covers(cover, wallPostTest)
	}

	return b.WithBool(s, "up", post)
}

// gateInWall reports whether a fence gate has a wall at either end.
func gateInWall(r Reader, pos Pos, facing Direction) bool {
	return walls.Has(r.Block(pos.Offset(facing.Clockwise()))) || walls.Has(r.Block(pos.Offset(facing.CounterClockwise())))
}

// stairsShape returns the shape stairs take from the stairs behind and in
// front of them, like vanilla's StairBlock.getStairsShape.
func stairsShape(b *Block, s StateID, r Reader, pos Pos) string {
	facing := directionNamed(b.Value(s, "facing"))

	// across returns the facing of stairs in a direction that are on the
	// same half and face across these.
	across := func(d Direction) (Direction, bool) {
		other := r.Block(pos.Offset(d))
		owner := ByState(other)

		if !owner.Is("StairBlock") || owner.Value(other, "half") != b.Value(s, "half") {
			return 0, false
		}

		otherFacing := directionNamed(owner.Value(other, "facing"))

		return otherFacing, otherFacing.Axis() != facing.Axis()
	}

	// free reports whether the stairs in a direction leave room for a corner.
	free := func(d Direction) bool {
		other := r.Block(pos.Offset(d))
		owner := ByState(other)

		return !owner.Is("StairBlock") || owner.Value(other, "facing") != b.Value(s, "facing") || owner.Value(other, "half") != b.Value(s, "half")
	}

	if behind, ok := across(facing); ok && free(behind.Opposite()) {
		return pick(behind == facing.CounterClockwise(), "outer_left", "outer_right")
	}

	if front, ok := across(facing.Opposite()); ok && free(front) {
		return pick(front == facing.CounterClockwise(), "inner_left", "inner_right")
	}

	return "straight"
}

// chestsConnect reports whether a chest can pair with a neighbour: one of
// its own kind, or for copper chests any copper chest.
func chestsConnect(b *Block, neighbor StateID) bool {
	if b.Is("CopperChestBlock") {
		return copperChests.Has(neighbor) && hasProperty(ByState(neighbor), "type")
	}

	return ByState(neighbor) == b
}

// chestPartner returns the direction of the other half of a double chest.
func chestPartner(b *Block, s StateID) Direction {
	facing := directionNamed(b.Value(s, "facing"))

	if b.Value(s, "type") == "left" {
		return facing.Clockwise()
	}

	return facing.CounterClockwise()
}

// singleChestFacing returns the facing of the single chest in a direction
// that a chest could pair with.
func singleChestFacing(b *Block, r Reader, pos Pos, d Direction) (Direction, bool) {
	other := r.Block(pos.Offset(d))

	if !chestsConnect(b, other) || ByState(other).Value(other, "type") != "single" {
		return 0, false
	}

	return directionNamed(ByState(other).Value(other, "facing")), true
}

func placeChest(b *Block, ctx *PlaceContext) (StateID, bool) {
	kind, facing, face := "single", ctx.HorizontalDirection().Opposite(), ctx.Hit.Face

	if face.Horizontal() && ctx.SecondaryUse {
		if partner, ok := singleChestFacing(b, ctx.World, ctx.Pos, face.Opposite()); ok && partner.Axis() != face.Axis() {
			facing = partner
			kind = pick(partner.CounterClockwise() == face.Opposite(), "right", "left")
		}
	}

	if kind == "single" && !ctx.SecondaryUse {
		if partner, ok := singleChestFacing(b, ctx.World, ctx.Pos, facing.Clockwise()); ok && partner == facing {
			kind = "left"
		} else if partner, ok = singleChestFacing(b, ctx.World, ctx.Pos, facing.CounterClockwise()); ok && partner == facing {
			kind = "right"
		}
	}

	state := b.With(b.With(b.DefaultState, "facing", facing.Name()), "type", kind)

	return b.WithBool(state, "waterlogged", ctx.InWater()), true
}

func chestUpdateShape(b *Block, s StateID, _ Ticker, _ Pos, d Direction, neighbor StateID) StateID {
	if chestsConnect(b, neighbor) && d.Horizontal() {
		owner := ByState(neighbor)
		kind := owner.Value(neighbor, "type")

		if b.Value(s, "type") == "single" && kind != "single" && b.Value(s, "facing") == owner.Value(neighbor, "facing") && chestPartner(owner, neighbor) == d.Opposite() {
			return b.With(s, "type", pick(kind == "left", "right", "left"))
		}

		return s
	}

	if chestPartner(b, s) == d {
		return b.With(s, "type", "single")
	}

	return s
}

// copperOxidation returns how weathered a copper block is, from 0 for none.
func copperOxidation(b *Block) int {
	for i, stage := range [...]string{"exposed_", "weathered_", "oxidized_"} {
		if strings.Contains(b.Name, stage) {
			return i + 1
		}
	}

	return 0
}

// unwaxed returns the block under a waxed copper block's wax, or the block
// itself.
func unwaxed(b *Block) *Block {
	if plain, ok := byName[strings.Replace(b.Name, ":waxed_", ":", 1)]; ok {
		return plain
	}

	return b
}

// withPropertiesOf returns the state of to with every property it shares
// with state s of from.
func withPropertiesOf(to, from *Block, s StateID) StateID {
	state := to.DefaultState

	for _, p := range to.Properties {
		if hasProperty(from, p.Name) {
			state = to.With(state, p.Name, from.Value(s, p.Name))
		}
	}

	return state
}
