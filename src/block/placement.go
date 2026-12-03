package block

import (
	"math"
	"slices"
	"strconv"
	"strings"
)

// Hit is where a click landed on a block: the block, its clicked face, and
// the clicked point in world coordinates.
type Hit struct {
	Pos     Pos
	Face    Direction
	X, Y, Z float64

	// Inside reports that the player's head was inside the clicked block.
	Inside bool
}

// PlaceContext describes a click that places a block item, like vanilla's
// BlockPlaceContext.
type PlaceContext struct {
	// World is the blocks around the click.
	World Reader

	// Hit is the click.
	Hit Hit

	// Yaw and Pitch are the player's rotation, and SecondaryUse whether it
	// sneaks.
	Yaw, Pitch   float32
	SecondaryUse bool

	// Item is the name of the item being placed.
	Item string

	// Pos is where the block goes: the clicked block when the placement
	// replaces it, as ReplacingClicked reports, and otherwise the block
	// against the clicked face.
	Pos              Pos
	ReplacingClicked bool
}

// HorizontalDirection returns the horizontal direction the player faces.
func (c *PlaceContext) HorizontalDirection() Direction {
	return HorizontalFacing(c.Yaw)
}

// NearestLookingDirection returns the direction the player looks most along.
func (c *PlaceContext) NearestLookingDirection() Direction {
	return orderedByNearest(c.Yaw, c.Pitch)[0]
}

// NearestLookingDirections returns the directions to try attaching a block
// in: the one into the clicked block first, unless that block is being
// replaced, then those the player looks along, nearest first.
func (c *PlaceContext) NearestLookingDirections() [6]Direction {
	directions := orderedByNearest(c.Yaw, c.Pitch)

	if c.ReplacingClicked {
		return directions
	}

	into := c.Hit.Face.Opposite()
	i := slices.Index(directions[:], into)
	copy(directions[1:i+1], directions[:i])
	directions[0] = into

	return directions
}

// ClickedHigh reports whether the click was on the upper half of the
// position the block goes to.
func (c *PlaceContext) ClickedHigh() bool {
	return c.Hit.Y-float64(c.Pos.Y) > 0.5
}

// Rotation returns the 16 step rotation of a sign or banner that faces the
// player turned by an angle in degrees.
func (c *PlaceContext) Rotation(turn float32) string {
	return strconv.Itoa(int(math.Floor(float64(c.Yaw+turn)*16/360+0.5)) & 15)
}

// InWater reports whether the block goes into a still block of water, which
// waterlogs blocks that can hold water.
func (c *PlaceContext) InWater() bool {
	return c.World.Block(c.Pos) == waterSource
}

// Placement is a state to place at a position.
type Placement struct {
	Pos   Pos
	State StateID
}

// CanBeReplaced reports whether placing the item of a context into state s
// replaces it, like vanilla's BlockState.canBeReplaced.
func CanBeReplaced(s StateID, ctx *PlaceContext) bool {
	b := ByState(s)

	return b != nil && b.hooks.canBeReplaced(b, s, ctx)
}

// CanSurvive reports whether state s can stay at a position, like vanilla's
// BlockState.canSurvive: a torch needs a block to stand on.
func CanSurvive(s StateID, r Reader, pos Pos) bool {
	b := ByState(s)

	return b == nil || b.hooks.survives(b, s, r, pos)
}

// PlaceItem returns what a click with a block item places, like vanilla's
// BlockItem.place: the block itself first, then the other block of a two
// block object such as a door. It reports false if the item can't be placed
// with that click. The context's item must be set; its position is worked
// out here.
func PlaceItem(ctx *PlaceContext) ([]Placement, bool) {
	b, ok := itemBlocks[ctx.Item]

	if !ok {
		return nil, false
	}

	// The clicked block is asked first, while it still counts as replaced.
	ctx.Pos, ctx.ReplacingClicked = ctx.Hit.Pos, true

	if !CanBeReplaced(ctx.World.Block(ctx.Hit.Pos), ctx) {
		ctx.Pos, ctx.ReplacingClicked = ctx.Hit.Pos.Offset(ctx.Hit.Face), false
	}

	if b.hooks.reposition != nil && !b.hooks.reposition(b, ctx) {
		return nil, false
	}

	if !ctx.World.InBounds(ctx.Pos) || !ctx.ReplacingClicked && !CanBeReplaced(ctx.World.Block(ctx.Pos), ctx) {
		return nil, false
	}

	state, ok := placementState(b, ctx)

	if !ok {
		return nil, false
	}

	out := []Placement{{Pos: ctx.Pos, State: state}}
	owner := ByState(state)

	// Pitcher crops are planted as a single block.
	if d, linked := LinkedPart(state); linked && !owner.Is("PitcherCropBlock") {
		pos := ctx.Pos.Offset(d)

		if !ctx.World.InBounds(pos) || !CanBeReplaced(ctx.World.Block(pos), ctx) {
			return nil, false
		}

		other := state

		switch owner.Value(state, "half") {
		case "lower":
			other = owner.With(state, "half", "upper")
		default:
			other = owner.With(state, "part", "head")
		}

		if hasProperty(owner, "waterlogged") {
			other = owner.WithBool(other, "waterlogged", ctx.World.Block(pos) == waterSource)
		}

		out = append(out, Placement{Pos: pos, State: other})
	}

	return out, true
}

// placementState returns the state a block item places. Items with a wall
// variant, like torches and signs, choose between standing on the floor and
// hanging on a wall by trying the directions the player looks in, like
// vanilla's StandingAndWallBlockItem.
func placementState(b *Block, ctx *PlaceContext) (StateID, bool) {
	wall, hasWall := b.wallVariant()

	if !hasWall {
		state, ok := b.hooks.place(b, ctx)

		// Scaffolding may be placed where it will fall.
		return state, ok && (b.Is("ScaffoldingBlock") || CanSurvive(state, ctx.World, ctx.Pos))
	}

	// Hanging signs attach upwards, everything else stands on the floor.
	attach := Down

	if b.Is("CeilingHangingSignBlock") {
		attach = Up
	}

	wallState, wallOK := wall.hooks.place(wall, ctx)

	for _, d := range ctx.NearestLookingDirections() {
		state, ok := wallState, wallOK

		switch d {
		case attach.Opposite():
			continue
		case attach:
			state, ok = b.hooks.place(b, ctx)
		}

		if ok && CanSurvive(state, ctx.World, ctx.Pos) {
			return state, true
		}
	}

	return 0, false
}

// placeByProperties is how blocks without a placement rule of their own pick
// the state a click places: pillars lie along the clicked face's axis, the
// facing comes from the block's facing hook, two block objects start with
// their lower half or foot, and blocks that can hold water are waterlogged
// when placed into it.
func placeByProperties(b *Block, ctx *PlaceContext) (StateID, bool) {
	state := b.DefaultState
	axis := ctx.Hit.Face.Axis()

	for _, p := range b.Properties {
		switch p.Name {
		case "axis":
			if slices.Contains(p.Values, axis) {
				state = b.With(state, "axis", axis)
			}
		case "facing":
			state = b.With(state, "facing", b.hooks.facing(b, ctx, ctx.HorizontalDirection()).Name())
		case "half":
			state = b.With(state, "half", "lower")
		case "part":
			state = b.With(state, "part", "foot")
		case "waterlogged":
			state = b.WithBool(state, "waterlogged", ctx.InWater())
		}
	}

	return state, true
}

// wallVariant returns the block placed when b is attached to a wall, such as
// wall_torch for torch or oak_wall_sign for oak_sign.
func (b *Block) wallVariant() (*Block, bool) {
	if hasProperty(b, "facing") {
		return nil, false
	}

	name := strings.TrimPrefix(b.Name, "minecraft:")
	candidates := []string{"wall_" + name}

	for i, c := range name {
		if c == '_' {
			candidates = append(candidates, name[:i]+"_wall"+name[i:])
		}
	}

	for _, c := range candidates {
		if wall, ok := ByName(c); ok && hasProperty(wall, "facing") {
			return wall, true
		}
	}

	return nil, false
}

// LinkedPart returns the direction to the other block of a two block object,
// such as the other half of a door, a tall flower or a bed.
func LinkedPart(s StateID) (Direction, bool) {
	b := ByState(s)

	switch b.Value(s, "half") {
	case "lower":
		return Up, true
	case "upper":
		return Down, true
	}

	facing := b.Value(s, "facing")

	if facing == "" {
		return 0, false
	}

	switch b.Value(s, "part") {
	case "foot":
		return directionNamed(facing), true
	case "head":
		return directionNamed(facing).Opposite(), true
	}

	return 0, false
}

func pick(cond bool, a, b string) string {
	if cond {
		return a
	}

	return b
}
