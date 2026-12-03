package block

import "sync"

// Blocks that react to a right click: doors, trapdoors and gates open,
// levers and buttons switch, repeaters and comparators change their setting,
// cakes are eaten, candles put out, berries picked and flower pots filled.
// Each follows the vanilla class of its family.

// Sounds of blocks whose material doesn't choose them.
const (
	soundLeverClick      = "minecraft:block.lever.click"
	soundComparatorClick = "minecraft:block.comparator.click"
	soundCandleOut       = "minecraft:block.candle.extinguish"
	soundCakeAddCandle   = "minecraft:block.cake.add_candle"
	soundPickSweetBerry  = "minecraft:block.sweet_berry_bush.pick_berries"
	soundPickGlowBerry   = "minecraft:block.cave_vines.pick_berries"
)

var candles = newTag("candles")

var _ = register(
	// Doors are two halves that open together: the half that is clicked
	// changes, and the other copies it when its shape is updated.
	behavior{class: "DoorBlock", hooks: hooks{
		survives: func(b *Block, s StateID, r Reader, pos Pos) bool {
			below := r.Block(pos.Below())

			if b.Value(s, "half") == "lower" {
				return IsFaceSturdy(below, Up, SupportFull)
			}

			return ByState(below) == b
		},
		updateShape: func(b *Block, s StateID, t Ticker, pos Pos, d Direction, neighbor StateID) StateID {
			lower := b.Value(s, "half") == "lower"

			if !d.Horizontal() && lower == (d == Up) {
				if owner := ByState(neighbor); owner.Is("DoorBlock") && owner.Value(neighbor, "half") != b.Value(s, "half") {
					return owner.With(neighbor, "half", b.Value(s, "half"))
				}

				return Air
			}

			if lower && d == Down && !b.hooks.survives(b, s, t, pos) {
				return Air
			}

			return s
		},
		place: func(b *Block, ctx *PlaceContext) (StateID, bool) {
			state := b.With(b.DefaultState, "facing", ctx.HorizontalDirection().Name())

			return b.With(b.With(state, "hinge", doorHinge(ctx)), "half", "lower"), true
		},
		use: func(b *Block, s StateID, w World, pos Pos, u User, _ Hit) Result {
			if !b.SetType.CanOpenByHand {
				return Pass
			}

			s = b.Cycle(s, "open")
			w.SetBlock(pos, s, UpdateBlock)
			w.PlaySound(pos, pick(b.Bool(s, "open"), b.SetType.DoorOpen, b.SetType.DoorClose), 1, openPitch(w), u)

			return Success
		},
		// The lower half would drop the door when the upper is broken for
		// nothing, so it goes first, quietly.
		breaking: func(b *Block, s StateID, w World, pos Pos, _, dropless bool) {
			if dropless {
				removeLowerHalf(b, s, w, pos)
			}
		},
	}},

	behavior{class: "TrapDoorBlock", hooks: hooks{
		place: func(b *Block, ctx *PlaceContext) (StateID, bool) {
			face := ctx.Hit.Face
			state := b.With(b.With(b.DefaultState, "facing", ctx.HorizontalDirection().Opposite().Name()), "half", pick(face == Up, "bottom", "top"))

			if !ctx.ReplacingClicked && face.Horizontal() {
				state = b.With(b.With(b.DefaultState, "facing", face.Name()), "half", pick(ctx.ClickedHigh(), "top", "bottom"))
			}

			return b.WithBool(state, "waterlogged", ctx.InWater()), true
		},
		use: func(b *Block, s StateID, w World, pos Pos, u User, _ Hit) Result {
			if !b.SetType.CanOpenByHand {
				return Pass
			}

			s = b.Cycle(s, "open")
			w.SetBlock(pos, s, UpdateBlock)
			w.PlaySound(pos, pick(b.Bool(s, "open"), b.SetType.TrapdoorOpen, b.SetType.TrapdoorClose), 1, openPitch(w), u)

			return Success
		},
	}},

	// Fence gates swing away from whoever opens them.
	behavior{class: "FenceGateBlock", hooks: hooks{
		use: func(b *Block, s StateID, w World, pos Pos, u User, _ Hit) Result {
			if b.Bool(s, "open") {
				s = b.WithBool(s, "open", false)
			} else {
				if b.Value(s, "facing") == u.Facing().Opposite().Name() {
					s = b.With(s, "facing", u.Facing().Name())
				}

				s = b.WithBool(s, "open", true)
			}

			w.SetBlock(pos, s, UpdateBlock)
			w.PlaySound(pos, pick(b.Bool(s, "open"), b.WoodType.FenceGateOpen, b.WoodType.FenceGateClose), 1, openPitch(w), u)

			return Success
		},
	}},

	behavior{class: "LeverBlock", hooks: hooks{
		use: func(b *Block, s StateID, w World, pos Pos, _ User, _ Hit) Result {
			s = b.Cycle(s, "powered")
			w.SetBlock(pos, s, UpdateAll)
			w.PlaySound(pos, soundLeverClick, 0.3, map[bool]float32{true: 0.6, false: 0.5}[b.Bool(s, "powered")], nil)

			return Success
		},
	}},

	// Buttons stay pressed for a while, then pop back out.
	behavior{class: "ButtonBlock", hooks: hooks{
		use: func(b *Block, s StateID, w World, pos Pos, u User, _ Hit) Result {
			if b.Bool(s, "powered") {
				return Consume
			}

			w.SetBlock(pos, b.WithBool(s, "powered", true), UpdateAll)
			w.ScheduleTick(pos, b, b.TicksPressed)
			w.PlaySound(pos, b.SetType.ButtonClickOn, 1, 1, u)

			return Success
		},
		tick: func(b *Block, s StateID, w World, pos Pos) {
			if b.Bool(s, "powered") {
				w.SetBlock(pos, b.WithBool(s, "powered", false), UpdateAll)
				w.PlaySound(pos, b.SetType.ButtonClickOff, 1, 1, nil)
			}
		},
	}},

	behavior{class: "RepeaterBlock", hooks: hooks{
		use: func(b *Block, s StateID, w World, pos Pos, u User, _ Hit) Result {
			if !u.MayBuild() {
				return Pass
			}

			w.SetBlock(pos, b.Cycle(s, "delay"), UpdateAll)

			return Success
		},
	}},

	behavior{class: "ComparatorBlock", hooks: hooks{
		use: func(b *Block, s StateID, w World, pos Pos, u User, _ Hit) Result {
			if !u.MayBuild() {
				return Pass
			}

			s = b.Cycle(s, "mode")
			w.PlaySound(pos, soundComparatorClick, 0.3, map[bool]float32{true: 0.55, false: 0.5}[b.Value(s, "mode") == "subtract"], u)
			w.SetBlock(pos, s, UpdateBlock)

			return Success
		},
	}},

	behavior{class: "DaylightDetectorBlock", hooks: hooks{
		use: func(b *Block, s StateID, w World, pos Pos, u User, _ Hit) Result {
			if !u.MayBuild() {
				return Pass
			}

			w.SetBlock(pos, b.Cycle(s, "inverted"), UpdateBlock)

			return Success
		},
	}},

	// Cakes are eaten a slice at a time, and take a candle while whole.
	behavior{class: "CakeBlock", hooks: hooks{
		use: func(b *Block, s StateID, w World, pos Pos, u User, _ Hit) Result {
			return eatCake(b, s, w, pos, u)
		},
		useItem: func(b *Block, s StateID, w World, pos Pos, u User, _ Hit) Result {
			candle, isCandle := itemBlocks[u.HeldItem()]

			if !isCandle || !candles.Has(candle.DefaultState) || b.Value(s, "bites") != "0" {
				return TryEmptyHand
			}

			u.ConsumeHeld()
			w.PlaySound(pos, soundCakeAddCandle, 1, 1, nil)
			w.SetBlock(pos, byName[candle.Name+"_cake"].DefaultState, UpdateAll)

			return Success
		},
	}},

	// Eating a cake with a candle knocks the candle off.
	behavior{class: "CandleCakeBlock", hooks: hooks{
		use: func(b *Block, s StateID, w World, pos Pos, u User, _ Hit) Result {
			if !u.CanEat() {
				return Pass
			}

			w.DropLoot(pos)

			cake := byName["minecraft:cake"]

			return eatCake(cake, cake.DefaultState, w, pos, u)
		},
		useItem: func(b *Block, s StateID, w World, pos Pos, u User, hit Hit) Result {
			switch held := u.HeldItem(); {
			case held == "minecraft:flint_and_steel", held == "minecraft:fire_charge":
				return Pass
			case hit.Y-float64(pos.Y) > 0.5 && held == "" && b.Bool(s, "lit"):
				extinguish(b, s, w, pos)

				return Success
			}

			return TryEmptyHand
		},
	}},

	// Lit candles are put out with an empty hand.
	behavior{class: "CandleBlock", hooks: hooks{
		useItem: func(b *Block, s StateID, w World, pos Pos, u User, _ Hit) Result {
			if u.HeldItem() != "" || !u.MayBuild() || !b.Bool(s, "lit") {
				return TryEmptyHand
			}

			extinguish(b, s, w, pos)

			return Success
		},
	}},

	// Ripe berries are picked, which leaves the bush to grow them again.
	behavior{class: "SweetBerryBushBlock", hooks: hooks{
		use: func(b *Block, s StateID, w World, pos Pos, _ User, _ Hit) Result {
			age := b.Value(s, "age")

			if age < "2" {
				return Pass
			}

			if age == "3" {
				w.Pop(pos, "minecraft:sweet_berries", 1)
			}

			w.Pop(pos, "minecraft:sweet_berries", int32(1+w.Random().IntN(2)))
			w.PlaySound(pos, soundPickSweetBerry, 1, 0.8+w.Random().Float32()*0.4, nil)
			w.SetBlock(pos, b.With(s, "age", "1"), UpdateBlock)

			return Success
		},
		useItem: func(b *Block, s StateID, _ World, _ Pos, u User, _ Hit) Result {
			if b.Value(s, "age") != "3" && u.HeldItem() == "minecraft:bone_meal" {
				return Pass
			}

			return TryEmptyHand
		},
	}},
	behavior{class: "CaveVinesBlock", hooks: hooks{use: pickGlowBerries}},
	behavior{class: "CaveVinesPlantBlock", hooks: hooks{use: pickGlowBerries}},

	// Flower pots take a plant and give it back.
	behavior{class: "FlowerPotBlock", hooks: hooks{
		use: func(b *Block, _ StateID, w World, pos Pos, u User, _ Hit) Result {
			if IsAir(b.content.DefaultState) {
				return Consume
			}

			u.Give(blockItems[b.content.ID])
			w.SetBlock(pos, byName["minecraft:flower_pot"].DefaultState, UpdateAll)

			return Success
		},
		useItem: func(b *Block, _ StateID, w World, pos Pos, u User, _ Hit) Result {
			potted, fits := pottedPlants()[itemBlocks[u.HeldItem()]]

			switch {
			case !fits:
				return TryEmptyHand
			case !IsAir(b.content.DefaultState):
				return Consume
			}

			w.SetBlock(pos, potted.DefaultState, UpdateAll)
			u.ConsumeHeld()

			return Success
		},
	}},

	// Beds are two parts, placed with the head the way the player faces. In
	// creative mode the head goes with the foot without a trace, and
	// otherwise each breaks when the other does.
	behavior{class: "AbstractBedBlock", hooks: hooks{
		facing: func(_ *Block, _ *PlaceContext, player Direction) Direction { return player },
		updateShape: func(b *Block, s StateID, _ Ticker, _ Pos, d Direction, neighbor StateID) StateID {
			other, _ := LinkedPart(s)

			if d != other {
				return s
			}

			if ByState(neighbor) == b && b.Value(neighbor, "part") != b.Value(s, "part") {
				return b.With(s, "occupied", b.Value(neighbor, "occupied"))
			}

			return Air
		},
		breaking: func(b *Block, s StateID, w World, pos Pos, creative, _ bool) {
			if !creative || b.Value(s, "part") != "foot" {
				return
			}

			head := pos.Offset(directionNamed(b.Value(s, "facing")))

			if other := w.Block(head); ByState(other) == b && b.Value(other, "part") == "head" {
				w.LevelEvent(head, EventDestroyBlock, int32(other))
				w.SetBlock(head, FluidState(other), UpdateAll)
			}
		},
	}},

	// Tall plants lose their lower half first when broken in creative mode.
	behavior{class: "DoublePlantBlock", hooks: hooks{
		breaking: func(b *Block, s StateID, w World, pos Pos, creative, _ bool) {
			if creative {
				removeLowerHalf(b, s, w, pos)
			}
		},
	}},
)

// EventDestroyBlock is the world event that shows a block breaking: its
// particles and its break sound. Its data is the block state.
const EventDestroyBlock = 2001

// openPitch returns the random pitch of a door, trapdoor or gate.
func openPitch(w World) float32 {
	return w.Random().Float32()*0.1 + 0.9
}

// doorHinge picks the side a new door hinges on: away from a door beside it,
// towards the more solid side, and otherwise the side that was clicked.
func doorHinge(ctx *PlaceContext) string {
	facing := ctx.HorizontalDirection()
	left, right := ctx.Pos.Offset(facing.CounterClockwise()), ctx.Pos.Offset(facing.Clockwise())
	score := 0

	for _, side := range []struct {
		pos    Pos
		weight int
	}{{left, -1}, {left.Above(), -1}, {right, 1}, {right.Above(), 1}} {
		if IsCollisionShapeFullBlock(ctx.World.Block(side.pos)) {
			score += side.weight
		}
	}

	isDoor := func(pos Pos) bool {
		s := ctx.World.Block(pos)

		return ByState(s).Is("DoorBlock") && ByState(s).Value(s, "half") == "lower"
	}

	doorLeft, doorRight := isDoor(left), isDoor(right)

	switch {
	case doorLeft && !doorRight, score > 0:
		return "right"
	case doorRight && !doorLeft, score < 0:
		return "left"
	}

	dx, _, dz := facing.Offset()
	x, z := ctx.Hit.X-float64(ctx.Pos.X), ctx.Hit.Z-float64(ctx.Pos.Z)

	if dx < 0 && z < 0.5 || dx > 0 && z > 0.5 || dz < 0 && x > 0.5 || dz > 0 && x < 0.5 {
		return "right"
	}

	return "left"
}

// removeLowerHalf removes the lower half under the upper half of a door or
// tall plant, with its break effect but without drops.
func removeLowerHalf(b *Block, s StateID, w World, pos Pos) {
	if b.Value(s, "half") != "upper" {
		return
	}

	if below := w.Block(pos.Below()); ByState(below) == b && b.Value(below, "half") == "lower" {
		w.LevelEvent(pos.Below(), EventDestroyBlock, int32(below))
		w.SetBlock(pos.Below(), FluidState(below), UpdateAll)
	}
}

// eatCake feeds a user a slice of the cake at a position.
func eatCake(cake *Block, s StateID, w World, pos Pos, u User) Result {
	const lastBite = "6"

	if !u.CanEat() {
		return Pass
	}

	u.Eat(2, 0.1)

	if cake.Value(s, "bites") == lastBite {
		w.SetBlock(pos, Air, UpdateAll)
	} else {
		w.SetBlock(pos, cake.Cycle(s, "bites"), UpdateAll)
	}

	return Success
}

// extinguish puts out a candle.
func extinguish(b *Block, s StateID, w World, pos Pos) {
	w.SetBlock(pos, b.WithBool(s, "lit", false), UpdateAll)
	w.PlaySound(pos, soundCandleOut, 1, 1, nil)
}

func pickGlowBerries(b *Block, s StateID, w World, pos Pos, _ User, _ Hit) Result {
	if !b.Bool(s, "berries") {
		return Pass
	}

	w.Pop(pos, "minecraft:glow_berries", 1)
	w.PlaySound(pos, soundPickGlowBerry, 1, 0.8+w.Random().Float32()*0.4, nil)
	w.SetBlock(pos, b.WithBool(s, "berries", false), UpdateBlock)

	return Success
}

// pottedPlants maps every plant that fits a flower pot to the pot holding it.
var pottedPlants = sync.OnceValue(func() map[*Block]*Block {
	plants := make(map[*Block]*Block)

	for _, b := range blocks {
		if b.Is("FlowerPotBlock") && !IsAir(b.content.DefaultState) {
			plants[b.content] = b
		}
	}

	return plants
})
