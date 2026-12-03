package block

// More blocks that need something to rest on or hang from, each following
// the vanilla class named in its family: they can only be placed where they
// survive, and break, at once or a tick later, when their support goes.

var (
	cannotSupportSnowLayer   = newTag("cannot_support_snow_layer")
	snowLayerSupportOverride = newTag("support_override_snow_layer")
	maintainsFarmland        = newTag("maintains_farmland")
	cannotSupportKelp        = newTag("cannot_support_kelp")
	supportsChorusPlant      = newTag("supports_chorus_plant")
	supportsChorusFlower     = newTag("supports_chorus_flower")
	supportsBigDripleaf      = newTag("supports_big_dripleaf")
	speleothems              = newTag("speleothems")
)

var _ = register(
	// Amethyst buds and clusters grow out of a full face.
	behavior{class: "AmethystClusterBlock", hooks: hooks{
		survives:    onFullFace(behind),
		updateShape: breaksWithout(behind),
	}},

	// Corals and their fans stand on full faces; wall fans hang on them.
	behavior{class: "BaseCoralPlantTypeBlock", hooks: hooks{
		survives:    onFullFace(func(*Block, StateID) Direction { return Down }),
		updateShape: breaksWithout(func(*Block, StateID) Direction { return Down }),
	}},
	behavior{class: "BaseCoralWallFanBlock", hooks: hooks{
		survives:    onFullFace(behind),
		updateShape: breaksWithout(behind),
		place:       placeOnWall(func(_ *Block, s StateID, ctx *PlaceContext) bool { return CanSurvive(s, ctx.World, ctx.Pos) }),
	}},

	// Pressure plates lie on anything that holds a rim or a middle.
	behavior{class: "BasePressurePlateBlock", hooks: hooks{
		survives: func(_ *Block, _ StateID, r Reader, pos Pos) bool {
			return IsFaceSturdy(r.Block(pos.Below()), Up, SupportRigid) || canSupportCenter(r, pos.Below(), Up)
		},
		updateShape: breaksWithout(func(*Block, StateID) Direction { return Down }),
	}},

	// Rails lie on rigid tops, and sloped rails also lean on one. They are
	// told when a neighbour changes and drop when their support is gone.
	behavior{class: "BaseRailBlock", hooks: hooks{
		survives: func(_ *Block, _ StateID, r Reader, pos Pos) bool {
			return IsFaceSturdy(r.Block(pos.Below()), Up, SupportRigid)
		},
		neighborChanged: func(b *Block, s StateID, w World, pos Pos) {
			if railUnsupported(b, s, w, pos) {
				dropAndRemove(w, pos)
			}
		},
		place: func(b *Block, ctx *PlaceContext) (StateID, bool) {
			shape := pick(ctx.HorizontalDirection().Axis() == "x", "east_west", "north_south")

			return b.WithBool(b.With(b.DefaultState, "shape", shape), "waterlogged", ctx.InWater()), true
		},
	}},

	// Cakes stand on solid blocks.
	behavior{class: "CakeBlock", hooks: hooks{
		survives:    onSolid(func(*Block, StateID) Direction { return Down }),
		updateShape: breaksWithout(func(*Block, StateID) Direction { return Down }),
	}},
	behavior{class: "CandleCakeBlock", hooks: hooks{
		survives:    onSolid(func(*Block, StateID) Direction { return Down }),
		updateShape: breaksWithout(func(*Block, StateID) Direction { return Down }),
	}},

	// Candles need a middle to stand on when placed, but stay when it goes.
	behavior{class: "CandleBlock", hooks: hooks{
		survives: func(_ *Block, _ StateID, r Reader, pos Pos) bool {
			return canSupportCenter(r, pos.Below(), Up)
		},
	}},

	// Carpets lie on anything but air.
	behavior{class: "CarpetBlock", hooks: hooks{
		survives: func(_ *Block, _ StateID, r Reader, pos Pos) bool {
			return !IsAir(r.Block(pos.Below()))
		},
		updateShape: breaksUnlessSurvives,
	}},

	// Repeaters and comparators lie on rigid tops and drop when told a
	// neighbour changed and it is gone.
	behavior{class: "DiodeBlock", hooks: hooks{
		survives: func(_ *Block, _ StateID, r Reader, pos Pos) bool {
			return IsFaceSturdy(r.Block(pos.Below()), Up, SupportRigid)
		},
		neighborChanged: func(b *Block, s StateID, w World, pos Pos) {
			if !b.hooks.survives(b, s, w, pos) {
				dropAndRemove(w, pos)
			}
		},
	}},

	// Farmland and paths turn to dirt a tick after something solid is put
	// on them, and are placed as dirt under it.
	behavior{class: "FarmlandBlock", hooks: hooks{
		survives: func(_ *Block, _ StateID, r Reader, pos Pos) bool {
			above := r.Block(pos.Above())

			return !IsLegacySolid(above) || maintainsFarmland.Has(above)
		},
		updateShape: turnsToDirtUnder,
		tick: func(b *Block, s StateID, w World, pos Pos) {
			if !b.hooks.survives(b, s, w, pos) {
				w.SetBlock(pos, dirt(), UpdateAll)
			}
		},
		place: placeOrDirt,
	}},
	behavior{class: "PathBlock", hooks: hooks{
		survives: func(_ *Block, _ StateID, r Reader, pos Pos) bool {
			above := r.Block(pos.Above())

			return !IsLegacySolid(above) || ByState(above).Is("FenceGateBlock")
		},
		updateShape: turnsToDirtUnder,
		tick:        func(_ *Block, _ StateID, w World, pos Pos) { w.SetBlock(pos, dirt(), UpdateAll) },
		place:       placeOrDirt,
	}},

	// Kelp and the nether and cave vines grow from a sturdy face in one
	// direction, as a head on a body of plant blocks.
	growingPlant("KelpBlock", "KelpPlantBlock", "kelp", "kelp_plant", Up),
	growingPlant("WeepingVinesBlock", "WeepingVinesPlantBlock", "weeping_vines", "weeping_vines_plant", Down),
	growingPlant("TwistingVinesBlock", "TwistingVinesPlantBlock", "twisting_vines", "twisting_vines_plant", Up),
	growingPlant("CaveVinesBlock", "CaveVinesPlantBlock", "cave_vines", "cave_vines_plant", Down),

	// Hanging moss hangs from a full face or more moss, and knows its tip.
	behavior{class: "HangingMossBlock", hooks: hooks{
		survives: hangingMossStays,
		updateShape: func(b *Block, s StateID, t Ticker, pos Pos, _ Direction, _ StateID) StateID {
			if !hangingMossStays(b, s, t, pos) {
				t.ScheduleTick(pos, b, 1)
			}

			return b.WithBool(s, "tip", ByState(t.Block(pos.Below())) != b)
		},
		tick: breakUnlessSurvives,
	}},

	// Hanging roots and spore blossoms hang from the block above.
	behavior{class: "HangingRootsBlock", hooks: hooks{
		survives:    onFullFace(func(*Block, StateID) Direction { return Up }),
		updateShape: breaksWithout(func(*Block, StateID) Direction { return Up }),
	}},
	behavior{class: "SporeBlossomBlock", hooks: hooks{
		survives: func(_ *Block, _ StateID, r Reader, pos Pos) bool {
			name, _ := fluidOf(r.Block(pos))

			return canSupportCenter(r, pos.Above(), Down) && name != fluidWater && name != fluidFlowingWater
		},
		updateShape: breaksWithout(func(*Block, StateID) Direction { return Up }),
	}},

	// Shelf mushrooms and tripwire hooks hang on full faces.
	behavior{class: "ShelfMushroomBlock", hooks: hooks{
		survives:    onFullFace(behind),
		updateShape: breaksWithout(behind),
		place:       placeOnWall(func(_ *Block, s StateID, ctx *PlaceContext) bool { return CanSurvive(s, ctx.World, ctx.Pos) }),
	}},
	behavior{class: "TripWireHookBlock", hooks: hooks{
		survives:    onFullFace(behind),
		updateShape: breaksWithout(behind),
		place:       placeOnWall(func(_ *Block, s StateID, ctx *PlaceContext) bool { return CanSurvive(s, ctx.World, ctx.Pos) }),
	}},

	// Snow lies on full tops and on full snow, but never on ice.
	behavior{class: "SnowLayerBlock", hooks: hooks{
		survives: func(b *Block, _ StateID, r Reader, pos Pos) bool {
			below := r.Block(pos.Below())

			switch {
			case cannotSupportSnowLayer.Has(below):
				return false
			case snowLayerSupportOverride.Has(below):
				return true
			}

			return covers(faceRects(CollisionShape(below), Up), unitRect) || ByState(below) == b && b.Value(below, "layers") == "8"
		},
		updateShape: breaksUnlessSurvives,
	}},

	// Bells hang from a ceiling, stand on a floor or hang on one or between
	// two walls.
	behavior{class: "BellBlock", hooks: hooks{
		survives:    bellSurvives,
		updateShape: bellUpdateShape,
		place:       placeBell,
	}},

	// Chorus plants branch from end stone: a plant holds on to the plant or
	// end stone under it, or under one plant beside it. They and their
	// flowers break a tick after losing that.
	behavior{class: "ChorusPlantBlock", hooks: hooks{
		survives: chorusPlantSurvives,
		tick:     breakUnlessSurvives,
		updateShape: func(b *Block, s StateID, t Ticker, pos Pos, d Direction, neighbor StateID) StateID {
			if !chorusPlantSurvives(b, s, t, pos) {
				t.ScheduleTick(pos, b, 1)

				return s
			}

			return b.WithBool(s, d.Name(), chorusConnects(b, neighbor, d))
		},
		place: func(b *Block, ctx *PlaceContext) (StateID, bool) {
			state := b.DefaultState

			for d := Down; d <= East; d++ {
				state = b.WithBool(state, d.Name(), chorusConnects(b, ctx.World.Block(ctx.Pos.Offset(d)), d))
			}

			return state, true
		},
	}},
	behavior{class: "ChorusFlowerBlock", hooks: hooks{
		survives: chorusFlowerSurvives,
		tick:     breakUnlessSurvives,
		updateShape: func(b *Block, s StateID, t Ticker, pos Pos, d Direction, _ StateID) StateID {
			if d != Up && !chorusFlowerSurvives(b, s, t, pos) {
				t.ScheduleTick(pos, b, 1)
			}

			return s
		},
	}},

	// Big dripleaves stand on their stem, which needs a leaf or more stem
	// above it. A leaf with another put on top becomes stem.
	behavior{class: "BigDripleafBlock", hooks: hooks{
		survives: func(b *Block, _ StateID, r Reader, pos Pos) bool {
			below := r.Block(pos.Below())

			return ByState(below) == b || ByState(below) == bigDripleafStem() || supportsBigDripleaf.Has(below)
		},
		updateShape: func(b *Block, s StateID, t Ticker, pos Pos, d Direction, neighbor StateID) StateID {
			switch {
			case d == Down && !b.hooks.survives(b, s, t, pos):
				return Air
			case d == Up && ByState(neighbor) == b:
				stem := bigDripleafStem()

				return stem.WithBool(stem.With(stem.DefaultState, "facing", b.Value(s, "facing")), "waterlogged", b.Bool(s, "waterlogged"))
			}

			return s
		},
		place: func(b *Block, ctx *PlaceContext) (StateID, bool) {
			below := ctx.World.Block(ctx.Pos.Below())
			facing := ctx.HorizontalDirection().Opposite().Name()

			if owner := ByState(below); owner == b || owner == bigDripleafStem() {
				facing = owner.Value(below, "facing")
			}

			return b.WithBool(b.With(b.DefaultState, "facing", facing), "waterlogged", ctx.InWater()), true
		},
	}},
	behavior{class: "BigDripleafStemBlock", hooks: hooks{
		survives: func(b *Block, _ StateID, r Reader, pos Pos) bool {
			below, above := r.Block(pos.Below()), r.Block(pos.Above())

			return (ByState(below) == b || supportsBigDripleaf.Has(below)) && (ByState(above) == b || ByState(above).Is("BigDripleafBlock"))
		},
		updateShape: func(b *Block, s StateID, t Ticker, pos Pos, d Direction, _ StateID) StateID {
			if !d.Horizontal() && !b.hooks.survives(b, s, t, pos) {
				t.ScheduleTick(pos, b, 1)
			}

			return s
		},
		tick: breakUnlessSurvives,
	}},

	// Pointed dripstone and sulfur spikes grow up or down from a sturdy
	// face or more of themselves, thickening towards their base. Without it
	// a stalagmite breaks a tick later, and a stalactite falls after two.
	behavior{class: "SpeleothemBlock", hooks: hooks{
		survives: func(b *Block, s StateID, r Reader, pos Pos) bool {
			return speleothemFits(b, r, pos, directionNamed(b.Value(s, "vertical_direction")))
		},
		updateShape: speleothemUpdateShape,
		place:       placeSpeleothem,
		tick: func(b *Block, s StateID, w World, pos Pos) {
			if b.Value(s, "vertical_direction") == "up" {
				breakUnlessSurvives(b, s, w, pos)

				return
			}

			dropStalactite(w, pos)
		},
	}},
)

// dropAndRemove removes a block that lost its support the way redstone
// parts and rails go: with its drops, but without break particles.
func dropAndRemove(w World, pos Pos) {
	w.DropLoot(pos)
	w.SetBlock(pos, FluidState(w.Block(pos)), UpdateAll)
}

// railUnsupported reports whether a rail lost the block under it or, for a
// sloped rail, the block it climbs.
func railUnsupported(b *Block, s StateID, r Reader, pos Pos) bool {
	if !IsFaceSturdy(r.Block(pos.Below()), Up, SupportRigid) {
		return true
	}

	for _, d := range horizontals {
		if b.Value(s, "shape") == "ascending_"+d.Name() {
			return !IsFaceSturdy(r.Block(pos.Offset(d)), Up, SupportRigid)
		}
	}

	return false
}

func dirt() StateID {
	return byName["minecraft:dirt"].DefaultState
}

// turnsToDirtUnder is the updateShape hook of farmland and paths.
func turnsToDirtUnder(b *Block, s StateID, t Ticker, pos Pos, d Direction, _ StateID) StateID {
	if d == Up && !b.hooks.survives(b, s, t, pos) {
		t.ScheduleTick(pos, b, 1)
	}

	return s
}

// placeOrDirt is the place hook of farmland and paths.
func placeOrDirt(b *Block, ctx *PlaceContext) (StateID, bool) {
	if !b.hooks.survives(b, b.DefaultState, ctx.World, ctx.Pos) {
		return dirt(), true
	}

	return b.DefaultState, true
}

// growingPlant returns the families of a plant that grows as a head block on
// a body of plant blocks, like vanilla's GrowingPlantBlock.
func growingPlant(headClass, bodyClass, headName, bodyName string, growth Direction) behavior {
	head := func() *Block { return byName["minecraft:"+headName] }
	body := func() *Block { return byName["minecraft:"+bodyName] }
	isPart := func(s StateID) bool { return ByState(s) == head() || ByState(s) == body() }

	// Cave vines keep their berries when they turn from head to body or back.
	convert := func(from *Block, s StateID, to *Block) StateID {
		state := to.DefaultState

		if hasProperty(to, "berries") {
			state = to.WithBool(state, "berries", from.Bool(s, "berries"))
		}

		return state
	}

	survives := func(_ *Block, _ StateID, r Reader, pos Pos) bool {
		attached := r.Block(pos.Offset(growth.Opposite()))

		if headName == "kelp" && cannotSupportKelp.Has(attached) {
			return false
		}

		return isPart(attached) || IsFaceSturdy(attached, growth, SupportFull)
	}

	isHead := func(b *Block) bool { return b.Is(headClass) }

	return behavior{
		match: func(b *Block) bool { return b.Is(headClass) || b.Is(bodyClass) },
		hooks: hooks{
			survives: survives,
			tick:     breakUnlessSurvives,
			updateShape: func(b *Block, s StateID, t Ticker, pos Pos, d Direction, neighbor StateID) StateID {
				if d == growth.Opposite() && !survives(b, s, t, pos) {
					t.ScheduleTick(pos, b, 1)
				}

				switch {
				case isHead(b) && d == growth.Opposite() && survives(b, s, t, pos) && isPart(t.Block(pos.Offset(growth))):
					return convert(b, s, body())
				case isHead(b) && d == growth && isPart(neighbor):
					return convert(b, s, body())
				case !isHead(b) && d == growth && !isPart(neighbor):
					return convert(b, s, head())
				}

				return s
			},
			place: func(b *Block, ctx *PlaceContext) (StateID, bool) {
				if headName == "kelp" && !isFullWater(ctx.World.Block(ctx.Pos)) {
					return 0, false
				}

				if isPart(ctx.World.Block(ctx.Pos.Offset(growth))) {
					return body().DefaultState, true
				}

				return b.DefaultState, true
			},
		},
	}
}

// canAttachTo reports whether a face of a state holds lichen, vines or moss:
// its support or collision shape covers the face, like vanilla's
// MultifaceBlock.canAttachTo. d points from the attached block to the state.
func canAttachTo(s StateID, d Direction) bool {
	return IsFaceSturdy(s, d.Opposite(), SupportFull) || covers(faceRects(CollisionShape(s), d.Opposite()), unitRect)
}

func hangingMossStays(b *Block, _ StateID, r Reader, pos Pos) bool {
	above := r.Block(pos.Above())

	return canAttachTo(above, Up) || ByState(above) == b
}

// bellSupport returns the direction of the block a bell is attached to.
func bellSupport(b *Block, s StateID) Direction {
	switch b.Value(s, "attachment") {
	case "floor":
		return Down
	case "ceiling":
		return Up
	}

	return directionNamed(b.Value(s, "facing"))
}

func bellSurvives(b *Block, s StateID, r Reader, pos Pos) bool {
	d := bellSupport(b, s)

	if d == Up {
		return canSupportCenter(r, pos.Above(), Down)
	}

	return IsFaceSturdy(r.Block(pos.Offset(d)), d.Opposite(), SupportFull)
}

func bellUpdateShape(b *Block, s StateID, t Ticker, pos Pos, d Direction, neighbor StateID) StateID {
	attachment, support := b.Value(s, "attachment"), bellSupport(b, s)

	if support == d && !bellSurvives(b, s, t, pos) && attachment != "double_wall" {
		return Air
	}

	if d.Axis() != directionNamed(b.Value(s, "facing")).Axis() {
		return s
	}

	switch {
	case attachment == "double_wall" && !IsFaceSturdy(neighbor, d, SupportFull):
		return b.With(b.With(s, "attachment", "single_wall"), "facing", d.Opposite().Name())
	case attachment == "single_wall" && support.Opposite() == d && IsFaceSturdy(neighbor, directionNamed(b.Value(s, "facing")), SupportFull):
		return b.With(s, "attachment", "double_wall")
	}

	return s
}

func placeBell(b *Block, ctx *PlaceContext) (StateID, bool) {
	face, r, pos := ctx.Hit.Face, ctx.World, ctx.Pos

	if !face.Horizontal() {
		state := b.With(b.With(b.DefaultState, "attachment", pick(face == Down, "ceiling", "floor")), "facing", ctx.HorizontalDirection().Name())

		return state, CanSurvive(state, r, pos)
	}

	sturdy := func(d Direction) bool {
		return IsFaceSturdy(r.Block(pos.Offset(d)), d.Opposite(), SupportFull)
	}

	between := face.Axis() == "x" && sturdy(West) && sturdy(East) || face.Axis() == "z" && sturdy(North) && sturdy(South)
	state := b.With(b.With(b.DefaultState, "facing", face.Opposite().Name()), "attachment", pick(between, "double_wall", "single_wall"))

	if CanSurvive(state, r, pos) {
		return state, true
	}

	state = b.With(state, "attachment", pick(sturdy(Down), "floor", "ceiling"))

	return state, CanSurvive(state, r, pos)
}

func chorusPlantSurvives(b *Block, _ StateID, r Reader, pos Pos) bool {
	below := r.Block(pos.Below())
	enclosed := !IsAir(r.Block(pos.Above())) && !IsAir(below)

	for _, d := range horizontals {
		if ByState(r.Block(pos.Offset(d))) != b {
			continue
		}

		if enclosed {
			return false
		}

		if under := r.Block(pos.Offset(d).Below()); ByState(under) == b || supportsChorusPlant.Has(under) {
			return true
		}
	}

	return ByState(below) == b || supportsChorusPlant.Has(below)
}

// chorusConnects reports whether a chorus plant reaches out to its neighbour
// in a direction.
func chorusConnects(b *Block, neighbor StateID, d Direction) bool {
	owner := ByState(neighbor)

	return owner == b || owner.Is("ChorusFlowerBlock") || d == Down && supportsChorusPlant.Has(neighbor)
}

func chorusFlowerSurvives(_ *Block, _ StateID, r Reader, pos Pos) bool {
	below := r.Block(pos.Below())

	switch {
	case ByState(below).Is("ChorusPlantBlock"), supportsChorusFlower.Has(below):
		return true
	case !IsAir(below):
		return false
	}

	plants := 0

	for _, d := range horizontals {
		switch beside := r.Block(pos.Offset(d)); {
		case ByState(beside).Is("ChorusPlantBlock"):
			plants++
		case !IsAir(beside):
			return false
		}
	}

	return plants == 1
}

func bigDripleafStem() *Block {
	return byName["minecraft:big_dripleaf_stem"]
}

// isSpeleothem reports whether s is a dripstone or spike pointing in a
// direction.
func isSpeleothem(s StateID, tip Direction) bool {
	return speleothems.Has(s) && ByState(s).Value(s, "vertical_direction") == tip.Name()
}

// speleothemFits reports whether a speleothem pointing in a direction has a
// base to grow from at a position.
func speleothemFits(b *Block, r Reader, pos Pos, tip Direction) bool {
	behind := r.Block(pos.Offset(tip.Opposite()))

	return IsFaceSturdy(behind, tip, SupportFull) || isSpeleothem(behind, tip) && ByState(behind) == b
}

// speleothemThickness returns how thick a speleothem is at a position, from
// what lies ahead of and behind it. merge lets its tip fuse with one
// pointing the other way.
func speleothemThickness(b *Block, r Reader, pos Pos, tip Direction, merge bool) string {
	ahead := r.Block(pos.Offset(tip))

	switch {
	case isSpeleothem(ahead, tip.Opposite()) && ByState(ahead) == b:
		if !merge && ByState(ahead).Value(ahead, "thickness") != "tip_merge" {
			return "tip"
		}

		return "tip_merge"
	case !isSpeleothem(ahead, tip):
		return "tip"
	}

	if t := ByState(ahead).Value(ahead, "thickness"); t == "tip" || t == "tip_merge" {
		return "frustum"
	}

	if !isSpeleothem(r.Block(pos.Offset(tip.Opposite())), tip) {
		return "base"
	}

	return "middle"
}

func speleothemUpdateShape(b *Block, s StateID, t Ticker, pos Pos, d Direction, _ StateID) StateID {
	if d.Horizontal() {
		return s
	}

	tip := directionNamed(b.Value(s, "vertical_direction"))

	// A stalactite about to fall is left alone.
	if tip == Down && t.HasScheduledTick(pos, b) {
		return s
	}

	if d == tip.Opposite() && !speleothemFits(b, t, pos, tip) {
		t.ScheduleTick(pos, b, map[Direction]int{Down: 2, Up: 1}[tip])

		return s
	}

	return b.With(s, "thickness", speleothemThickness(b, t, pos, tip, b.Value(s, "thickness") == "tip_merge"))
}

func placeSpeleothem(b *Block, ctx *PlaceContext) (StateID, bool) {
	tip := Up

	if ctx.Pitch < 0 {
		tip = Down
	}

	switch {
	case speleothemFits(b, ctx.World, ctx.Pos, tip):
	case speleothemFits(b, ctx.World, ctx.Pos, tip.Opposite()):
		tip = tip.Opposite()
	default:
		return 0, false
	}

	state := b.With(b.DefaultState, "vertical_direction", tip.Name())
	state = b.With(state, "thickness", speleothemThickness(b, ctx.World, ctx.Pos, tip, !ctx.SecondaryUse))

	return b.WithBool(state, "waterlogged", ctx.InWater()), true
}

// dropStalactite lets a stalactite fall from a position down to its tip,
// which hurts whoever it lands on.
func dropStalactite(w World, pos Pos) {
	const maxDamage = 40

	top := pos

	for s := w.Block(pos); isSpeleothem(s, Down); s = w.Block(pos) {
		if t := ByState(s).Value(s, "thickness"); t == "tip" || t == "tip_merge" {
			w.Fall(pos, s, FallOptions{Damage: float32(max(1+top.Y-pos.Y, 6)), MaxDamage: maxDamage, DropItem: true})

			return
		}

		w.Fall(pos, s, FallOptions{DropItem: true})
		pos = pos.Below()
	}
}
