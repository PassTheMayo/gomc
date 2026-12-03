package block

// Blocks that cling to the faces around them: glow lichen, sculk veins and
// resin clumps (vanilla's MultifaceBlock), vines and pale moss carpets. Each
// face they cover is a property, and a face lets go when the block behind
// it no longer holds it.

var _ = register(
	// Lichen, veins and clumps cover any of six faces. More faces are added
	// by placing the item into the block again.
	behavior{class: "MultifaceBlock", hooks: hooks{
		survives: func(b *Block, s StateID, r Reader, pos Pos) bool {
			any := false

			for d := Down; d <= East; d++ {
				if !b.Bool(s, d.Name()) {
					continue
				}

				if !canAttachTo(r.Block(pos.Offset(d)), d) {
					return false
				}

				any = true
			}

			return any
		},
		updateShape: func(b *Block, s StateID, _ Ticker, _ Pos, d Direction, neighbor StateID) StateID {
			if b.Bool(s, d.Name()) && !canAttachTo(neighbor, d) {
				s = b.WithBool(s, d.Name(), false)
			}

			if !multifaceHasFace(b, s) {
				return Air
			}

			return s
		},
		canBeReplaced: func(b *Block, s StateID, ctx *PlaceContext) bool {
			if ctx.Item != blockItems[b.ID] {
				return true
			}

			for d := Down; d <= East; d++ {
				if !b.Bool(s, d.Name()) {
					return true
				}
			}

			return false
		},
		place: func(b *Block, ctx *PlaceContext) (StateID, bool) {
			existing := ctx.World.Block(ctx.Pos)
			state := b.WithBool(b.DefaultState, "waterlogged", isWaterSource(existing))

			// The default state of lichen has no faces, but a vein's has.
			for d := Down; d <= East; d++ {
				state = b.WithBool(state, d.Name(), false)
			}

			if ByState(existing) == b {
				state = existing
			}

			for _, d := range ctx.NearestLookingDirections() {
				if !b.Bool(state, d.Name()) && canAttachTo(ctx.World.Block(ctx.Pos.Offset(d)), d) {
					return b.WithBool(state, d.Name(), true), true
				}
			}

			return 0, false
		},
	}},

	// Vines hang on the four sides and under a block above. A side also
	// holds while the vine above has that side.
	behavior{class: "VineBlock", hooks: hooks{
		survives: func(b *Block, s StateID, r Reader, pos Pos) bool {
			return vineHasFaces(b, vineUpdated(b, s, r, pos))
		},
		updateShape: func(b *Block, s StateID, t Ticker, pos Pos, d Direction, _ StateID) StateID {
			if d == Down {
				return s
			}

			if updated := vineUpdated(b, s, t, pos); vineHasFaces(b, updated) {
				return updated
			}

			return Air
		},
		canBeReplaced: func(b *Block, s StateID, ctx *PlaceContext) bool {
			if existing := ctx.World.Block(ctx.Pos); ByState(existing) == b {
				faces := 0

				for _, face := range vineFaces {
					if b.Bool(existing, face.Name()) {
						faces++
					}
				}

				return faces < len(vineFaces)
			}

			return defaultHooks.canBeReplaced(b, s, ctx)
		},
		place: func(b *Block, ctx *PlaceContext) (StateID, bool) {
			existing := ctx.World.Block(ctx.Pos)
			isVine := ByState(existing) == b
			state := b.DefaultState

			if isVine {
				state = existing
			}

			for _, d := range ctx.NearestLookingDirections() {
				if d != Down && !(isVine && b.Bool(existing, d.Name())) && vineSupportedAt(b, ctx.World, ctx.Pos, d) {
					return b.WithBool(state, d.Name(), true), true
				}
			}

			return state, isVine
		},
	}},

	// Pale moss carpets lie on a block and climb the walls beside them, as
	// a base with low or tall sides and wall pieces above it.
	behavior{class: "MossyCarpetBlock", hooks: hooks{
		survives: func(b *Block, s StateID, r Reader, pos Pos) bool {
			below := r.Block(pos.Below())

			if b.Bool(s, "bottom") {
				return !IsAir(below)
			}

			return ByState(below) == b && b.Bool(below, "bottom")
		},
		updateShape: func(b *Block, s StateID, t Ticker, pos Pos, _ Direction, _ StateID) StateID {
			if !b.hooks.survives(b, s, t, pos) {
				return Air
			}

			if updated := mossyCarpetUpdated(b, s, t, pos, false); mossyCarpetHasFaces(b, updated) {
				return updated
			}

			return Air
		},
		place: func(b *Block, ctx *PlaceContext) (StateID, bool) {
			return mossyCarpetUpdated(b, b.DefaultState, ctx.World, ctx.Pos, true), true
		},
		placedBy: func(b *Block, _ StateID, w World, pos Pos, _ User) {
			if topper := mossyCarpetTopper(b, w, pos); !IsAir(topper) {
				w.SetBlock(pos.Above(), topper, UpdateAll)
			}
		},
	}},
)

// vineFaces are the faces a vine can cover.
var vineFaces = [...]Direction{Up, North, East, South, West}

func multifaceHasFace(b *Block, s StateID) bool {
	for d := Down; d <= East; d++ {
		if b.Bool(s, d.Name()) {
			return true
		}
	}

	return false
}

func vineHasFaces(b *Block, s StateID) bool {
	for _, face := range vineFaces {
		if b.Bool(s, face.Name()) {
			return true
		}
	}

	return false
}

// vineSupportedAt reports whether a vine can cover a face: on a block that
// holds it, or on a side the vine above covers too.
func vineSupportedAt(b *Block, r Reader, pos Pos, d Direction) bool {
	switch {
	case d == Down:
		return false
	case canAttachTo(r.Block(pos.Offset(d)), d):
		return true
	case d == Up:
		return false
	}

	above := r.Block(pos.Above())

	return ByState(above) == b && b.Bool(above, d.Name())
}

// vineUpdated returns a vine with the faces that nothing holds removed. Its
// top stays on the top face of the block above, not the bottom face it was
// placed against: vanilla's VineBlock.getUpdatedState asks about the face
// that looks up, so only blocks full at both ends hold it.
func vineUpdated(b *Block, s StateID, r Reader, pos Pos) StateID {
	above := r.Block(pos.Above())

	if b.Bool(s, "up") {
		s = b.WithBool(s, "up", canAttachTo(above, Down))
	}

	for _, d := range horizontals {
		if b.Bool(s, d.Name()) {
			held := vineSupportedAt(b, r, pos, d) || ByState(above) == b && b.Bool(above, d.Name())
			s = b.WithBool(s, d.Name(), held)
		}
	}

	return s
}

func mossyCarpetHasFaces(b *Block, s StateID) bool {
	if b.Bool(s, "bottom") {
		return true
	}

	for _, d := range horizontals {
		if b.Value(s, d.Name()) != "none" {
			return true
		}
	}

	return false
}

// mossyCarpetUpdated returns a moss carpet with its sides brought in line
// with the walls around it. With create, as when it is placed, it climbs
// every wall; otherwise it only keeps the sides it has.
func mossyCarpetUpdated(b *Block, s StateID, r Reader, pos Pos, create bool) StateID {
	create = create || b.Bool(s, "bottom")
	above, below := r.Block(pos.Above()), r.Block(pos.Below())

	for _, d := range horizontals {
		side := "none"

		if canAttachTo(r.Block(pos.Offset(d)), d) {
			side = pick(create, "low", b.Value(s, d.Name()))
		}

		if side == "low" {
			if ByState(above) == b && b.Value(above, d.Name()) != "none" && !b.Bool(above, "bottom") {
				side = "tall"
			}

			if !b.Bool(s, "bottom") && ByState(below) == b && b.Value(below, d.Name()) == "none" {
				side = "none"
			}
		}

		s = b.With(s, d.Name(), side)
	}

	return s
}

// mossyCarpetTopper returns the wall piece that grows over a newly placed
// moss carpet, with each side there by chance, or air for none.
func mossyCarpetTopper(b *Block, w World, pos Pos) StateID {
	above := w.Block(pos.Above())

	if (ByState(above) != b || b.Bool(above, "bottom")) && !IsReplaceable(above) {
		return Air
	}

	base := b.WithBool(b.DefaultState, "bottom", false)
	topper := mossyCarpetUpdated(b, base, w, pos.Above(), true)

	for _, d := range horizontals {
		if b.Value(topper, d.Name()) != "none" && w.Random().IntN(2) == 0 {
			topper = b.With(topper, d.Name(), "none")
		}
	}

	if mossyCarpetHasFaces(b, topper) && topper != above {
		return topper
	}

	return Air
}
