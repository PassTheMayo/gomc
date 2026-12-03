package block

// Blocks that fall when nothing holds them up: sand, gravel, concrete
// powder, anvils, dragon eggs and suspicious blocks (vanilla's FallingBlock
// and BrushableBlock), and scaffolding too far from its support. They check
// a couple of ticks after being placed or after a neighbour changes.

const (
	// fallDelay is how long after a change a block starts falling, and
	// dragonEggFallDelay the same for dragon eggs.
	fallDelay          = 2
	dragonEggFallDelay = 5

	// scaffoldingReach is how far scaffolding can be from its support, in
	// blocks along the scaffolding, before it falls.
	scaffoldingReach = 7

	// Anvils hurt whoever they land on by this much per block fallen, up to
	// a maximum.
	anvilDamage    = 2
	anvilMaxDamage = 40

	// World events of anvils landing and breaking.
	eventAnvilBroken = 1029
	eventAnvilLanded = 1031

	// eventDragonEggTeleport draws the trail of a dragon egg teleporting.
	eventDragonEggTeleport = 2015
)

var (
	fire   = newTag("fire")
	anvils = newTag("anvil")
	water  = newFluidTag("water")
)

var _ = register(
	behavior{class: "FallingBlock", hooks: fallingAfter(fallDelay, 0, 0, true)},
	behavior{class: "DragonEggBlock", hooks: fallingAfter(dragonEggFallDelay, 0, 0, true)},

	// Suspicious sand and gravel shatter where they land.
	behavior{class: "BrushableBlock", hooks: func() hooks {
		h := fallingAfter(fallDelay, 0, 0, false)
		h.shattered = func(_ *Block, s StateID, w World, pos Pos) { w.LevelEvent(pos, EventDestroyBlock, int32(s)) }

		return h
	}()},

	// Anvils hurt, ring when they land, and may chip on the way.
	behavior{class: "AnvilBlock", hooks: func() hooks {
		h := fallingAfter(fallDelay, anvilDamage, anvilMaxDamage, true)
		h.landed = func(_ *Block, _ StateID, w World, pos Pos, _ StateID) { w.LevelEvent(pos, eventAnvilLanded, 0) }
		h.shattered = func(_ *Block, _ StateID, w World, pos Pos) { w.LevelEvent(pos, eventAnvilBroken, 0) }
		h.place = func(b *Block, ctx *PlaceContext) (StateID, bool) {
			return b.With(b.DefaultState, "facing", ctx.HorizontalDirection().Clockwise().Name()), true
		}

		return h
	}()},

	// Concrete powder hardens when it touches water: where it is placed,
	// where it lands, and when water reaches it.
	behavior{class: "ConcretePowderBlock", hooks: hooks{
		place: func(b *Block, ctx *PlaceContext) (StateID, bool) {
			if water.Has(ctx.World.Block(ctx.Pos)) || touchesWater(ctx.World, ctx.Pos) {
				return concreteOf(b), true
			}

			return b.DefaultState, true
		},
		updateShape: func(b *Block, s StateID, t Ticker, pos Pos, _ Direction, _ StateID) StateID {
			if touchesWater(t, pos) {
				return concreteOf(b)
			}

			t.ScheduleTick(pos, b, fallDelay)

			return s
		},
		landed: func(b *Block, _ StateID, w World, pos Pos, replaced StateID) {
			if water.Has(replaced) || touchesWater(w, pos) {
				w.SetBlock(pos, concreteOf(b), UpdateAll)
			}
		},
	}},

	// A dragon egg jumps away when touched.
	behavior{class: "DragonEggBlock", match: named("dragon_egg"), hooks: hooks{
		use: func(_ *Block, s StateID, w World, pos Pos, _ User, _ Hit) Result {
			teleportDragonEgg(s, w, pos)

			return Success
		},
		punched: func(_ *Block, s StateID, w World, pos Pos) { teleportDragonEgg(s, w, pos) },
	}},

	// Scaffolding counts its distance from a supported column. A block at
	// the limit falls; one that has just reached it breaks instead.
	behavior{class: "ScaffoldingBlock", hooks: hooks{
		canBeReplaced: func(b *Block, _ StateID, ctx *PlaceContext) bool {
			return ctx.Item == blockItems[b.ID]
		},
		survives: func(b *Block, _ StateID, r Reader, pos Pos) bool {
			return scaffoldingDistance(b, r, pos) < scaffoldingReach
		},
		reposition: repositionScaffolding,
		place: func(b *Block, ctx *PlaceContext) (StateID, bool) {
			return b.WithBool(scaffoldingState(b, b.DefaultState, ctx.World, ctx.Pos), "waterlogged", ctx.InWater()), true
		},
		placed: func(b *Block, _ StateID, w World, pos Pos, _ StateID) { w.ScheduleTick(pos, b, 1) },
		updateShape: func(b *Block, s StateID, t Ticker, pos Pos, _ Direction, _ StateID) StateID {
			t.ScheduleTick(pos, b, 1)

			return s
		},
		tick: func(b *Block, s StateID, w World, pos Pos) {
			limit := itoa(scaffoldingReach)

			switch updated := scaffoldingState(b, s, w, pos); {
			case b.Value(updated, "distance") == limit && b.Value(s, "distance") == limit:
				w.Fall(pos, updated, FallOptions{DropItem: true})
			case b.Value(updated, "distance") == limit:
				w.DestroyBlock(pos, true)
			case updated != s:
				w.SetBlock(pos, updated, UpdateAll)
			}
		},
	}},
)

// FallOptions is how a block falls.
type FallOptions struct {
	// Damage is how much the block hurts whoever it lands on per block
	// fallen, up to MaxDamage; 0 for blocks that don't hurt.
	Damage    float32
	MaxDamage int32

	// DropItem lets the block drop as an item where it can't land as a
	// block. Blocks that fall without it shatter instead.
	DropItem bool
}

// fallingAfter returns the hooks of a block that falls delay ticks after it
// is placed or a neighbour changes, if the block below gives way.
func fallingAfter(delay int, damage float32, maxDamage int32, dropItem bool) hooks {
	return hooks{
		placed: func(b *Block, _ StateID, w World, pos Pos, _ StateID) { w.ScheduleTick(pos, b, delay) },
		updateShape: func(b *Block, s StateID, t Ticker, pos Pos, _ Direction, _ StateID) StateID {
			t.ScheduleTick(pos, b, delay)

			return s
		},
		tick: func(_ *Block, s StateID, w World, pos Pos) {
			if GivesWayToFalling(w.Block(pos.Below())) {
				w.Fall(pos, s, FallOptions{Damage: damage, MaxDamage: maxDamage, DropItem: dropItem})
			}
		},
	}
}

// GivesWayToFalling reports whether a falling block falls through state s:
// air, fire, liquids and replaceable blocks, like vanilla's
// FallingBlock.isFree.
func GivesWayToFalling(s StateID) bool {
	return IsAir(s) || fire.Has(s) || ByState(s).liquid || IsReplaceable(s)
}

// Landed runs what a block does when it lands as a falling block on a
// position that held replaced.
func Landed(s StateID, w World, pos Pos, replaced StateID) {
	b := ByState(s)
	b.hooks.landed(b, s, w, pos, replaced)
}

// Shattered runs what a block does when it breaks at the end of its fall
// instead of landing.
func Shattered(s StateID, w World, pos Pos) {
	if b := ByState(s); b.hooks.shattered != nil {
		b.hooks.shattered(b, s, w, pos)
	}
}

// CanFallInto reports whether a falling block may land in state s at a
// position, replacing it, the way vanilla asks with a placement from above.
func CanFallInto(s StateID, r Reader, pos Pos) bool {
	return CanBeReplaced(s, &PlaceContext{
		World: r, Pos: pos, ReplacingClicked: true,
		Hit: Hit{Pos: pos, Face: Up, X: float64(pos.X) + 0.5, Y: float64(pos.Y) + 1, Z: float64(pos.Z) + 0.5},
	})
}

// FallDamageType returns the damage type of a falling block that hurts.
func FallDamageType(s StateID) string {
	switch b := ByState(s); {
	case b.Is("AnvilBlock"):
		return "minecraft:falling_anvil"
	case b.Is("SpeleothemBlock"):
		return "minecraft:falling_stalactite"
	}

	return "minecraft:falling_block"
}

// Waterlog returns state s holding water, if it is a block that can.
func Waterlog(s StateID) StateID {
	if b := ByState(s); hasProperty(b, "waterlogged") {
		return b.WithBool(s, "waterlogged", true)
	}

	return s
}

// HardensInWater reports whether s is concrete powder, which stops falling
// where it meets water.
func HardensInWater(s StateID) bool {
	return ByState(s).Is("ConcretePowderBlock")
}

// IsWaterSource reports whether s holds a still block of water.
func IsWaterSource(s StateID) bool {
	return isWaterSource(s)
}

// HasWater reports whether s holds water, still or flowing.
func HasWater(s StateID) bool {
	return water.Has(s)
}

// ItemOf returns the name of the item that places the block of state s, or
// "" if it has none.
func ItemOf(s StateID) string {
	return blockItems[ByState(s).ID]
}

// ChippedAnvil returns the next more damaged anvil, or false for an anvil
// that breaks.
func ChippedAnvil(s StateID) (StateID, bool) {
	b := ByState(s)
	next := map[string]string{"minecraft:anvil": "minecraft:chipped_anvil", "minecraft:chipped_anvil": "minecraft:damaged_anvil"}[b.Name]

	if next == "" {
		return 0, false
	}

	return byName[next].With(byName[next].DefaultState, "facing", b.Value(s, "facing")), true
}

// IsAnvil reports whether s is one of the anvils.
func IsAnvil(s StateID) bool {
	return anvils.Has(s)
}

// concreteOf returns the concrete a concrete powder hardens into.
func concreteOf(powder *Block) StateID {
	return byName[powder.Name[:len(powder.Name)-len("_powder")]].DefaultState
}

// touchesWater reports whether water reaches a block from a side that isn't
// sealed, like vanilla's ConcretePowderBlock.touchesLiquid.
func touchesWater(r Reader, pos Pos) bool {
	for d := Down; d <= East; d++ {
		if d == Down && !water.Has(r.Block(pos)) {
			continue
		}

		if neighbor := r.Block(pos.Offset(d)); water.Has(neighbor) && !IsFaceSturdy(neighbor, d.Opposite(), SupportFull) {
			return true
		}
	}

	return false
}

// teleportDragonEgg moves a dragon egg to a random free spot nearby that
// has something under it.
func teleportDragonEgg(s StateID, w World, pos Pos) {
	const tries = 1000

	r := w.Random()
	spread := func(n int) int { return r.IntN(n) - r.IntN(n) }

	for range tries {
		target := Pos{X: pos.X + spread(16), Y: pos.Y + spread(8), Z: pos.Z + spread(16)}

		if !IsAir(w.Block(target)) || IsAir(w.Block(target.Below())) || !w.InBounds(target) {
			continue
		}

		// The trail is packed as the offset to the target, a byte per axis.
		offset := (target.X-pos.X+16)&255<<16 | (target.Y-pos.Y+8)&255<<8 | (target.Z-pos.Z+16)&255
		w.LevelEvent(pos, eventDragonEggTeleport, int32(offset))
		w.SetBlock(target, s, UpdateBlock)
		w.SetBlock(pos, Air, UpdateAll)

		return
	}
}

// scaffoldingDistance returns how far scaffolding at a position is from a
// supported column: 0 on a sturdy block, one more than the nearest
// scaffolding beside it, or the reach when nothing holds it.
func scaffoldingDistance(b *Block, r Reader, pos Pos) int {
	distance := scaffoldingReach

	if below := r.Block(pos.Below()); ByState(below) == b {
		distance = atoi(b.Value(below, "distance"))
	} else if IsFaceSturdy(below, Up, SupportFull) {
		return 0
	}

	for _, d := range horizontals {
		if beside := r.Block(pos.Offset(d)); ByState(beside) == b {
			if distance = min(distance, atoi(b.Value(beside, "distance"))+1); distance == 1 {
				break
			}
		}
	}

	return distance
}

// scaffoldingState returns scaffolding with its distance and whether it is
// the bottom of an overhang brought up to date.
func scaffoldingState(b *Block, s StateID, r Reader, pos Pos) StateID {
	distance := scaffoldingDistance(b, r, pos)
	bottom := distance > 0 && ByState(r.Block(pos.Below())) != b

	return b.WithBool(b.With(s, "distance", itoa(distance)), "bottom", bottom)
}

// repositionScaffolding lets scaffolding be built outwards and upwards by
// clicking scaffolding: the new block goes to the end of the row or column
// the click points along, like vanilla's ScaffoldingBlockItem.
func repositionScaffolding(b *Block, ctx *PlaceContext) bool {
	if ByState(ctx.World.Block(ctx.Pos)) != b {
		return scaffoldingDistance(b, ctx.World, ctx.Pos) < scaffoldingReach
	}

	direction := Up

	switch {
	case ctx.SecondaryUse && ctx.Hit.Inside:
		direction = ctx.Hit.Face.Opposite()
	case ctx.SecondaryUse:
		direction = ctx.Hit.Face
	case ctx.Hit.Face == Up:
		direction = ctx.HorizontalDirection()
	}

	pos := ctx.Pos.Offset(direction)

	for steps := 0; steps < scaffoldingReach; {
		state := ctx.World.Block(pos)

		if ByState(state) != b {
			if !ctx.World.InBounds(pos) || !CanBeReplaced(state, ctx) {
				return false
			}

			// The click now counts as one on the middle of that position.
			dx, dy, dz := direction.Offset()
			ctx.Hit = Hit{
				Pos: pos, Face: direction,
				X: float64(pos.X) + 0.5 + float64(dx)*0.5, Y: float64(pos.Y) + 0.5 + float64(dy)*0.5, Z: float64(pos.Z) + 0.5 + float64(dz)*0.5,
			}
			ctx.Pos, ctx.ReplacingClicked = pos, true

			return true
		}

		pos = pos.Offset(direction)

		if direction.Horizontal() {
			steps++
		}
	}

	return false
}
