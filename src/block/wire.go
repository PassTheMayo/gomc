package block

// Redstone wire lies on full tops and hoppers and draws lines to what it
// connects to: other wire, also a block up or down, and the redstone parts
// around it. This follows vanilla's RedstoneWireBlock, without power.

// signalSources are the classes of blocks that give off redstone power,
// which wire connects to.
var signalSources = []string{
	"BasePressurePlateBlock", "ButtonBlock", "DaylightDetectorBlock", "DetectorRailBlock", "DiodeBlock",
	"JukeboxBlock", "LecternBlock", "LeverBlock", "LightningRodBlock", "ObserverBlock", "PoweredBlock",
	"RedstoneTorchBlock", "RedstoneWireBlock", "SculkSensorBlock", "TargetBlock", "TrappedChestBlock",
	"TripWireHookBlock",
}

var _ = register(behavior{class: "RedstoneWireBlock", hooks: hooks{
	survives: func(_ *Block, _ StateID, r Reader, pos Pos) bool {
		return wireLiesOn(r.Block(pos.Below()))
	},
	place: func(b *Block, ctx *PlaceContext) (StateID, bool) {
		return wireConnections(b, wireCross(b, b.DefaultState), ctx.World, ctx.Pos), true
	},
	updateShape: func(b *Block, s StateID, t Ticker, pos Pos, d Direction, neighbor StateID) StateID {
		switch d {
		case Down:
			if !wireLiesOn(neighbor) {
				return Air
			}

			return s
		case Up:
			return wireConnections(b, s, t, pos)
		}

		side := wireSide(b, t, pos, d, !IsRedstoneConductor(t.Block(pos.Above())))

		if (side != "none") == (b.Value(s, d.Name()) != "none") && !wireIsCross(b, s) {
			return b.With(s, d.Name(), side)
		}

		return wireConnections(b, b.With(wireCross(b, s), d.Name(), side), t, pos)
	},
	neighborChanged: func(b *Block, s StateID, w World, pos Pos) {
		if !b.hooks.survives(b, s, w, pos) {
			dropAndRemove(w, pos)
		}
	},
	// A wire's diagonal neighbours a block up or down connect to it too.
	indirectNeighbors: func(b *Block, s StateID, r Reader, pos Pos) []ShapeUpdate {
		var out []ShapeUpdate

		for _, d := range horizontals {
			beside := pos.Offset(d)

			if b.Value(s, d.Name()) == "none" || ByState(r.Block(beside)) == b {
				continue
			}

			for _, diagonal := range []Pos{beside.Below(), beside.Above()} {
				if ByState(r.Block(diagonal)) == b {
					out = append(out, ShapeUpdate{Pos: diagonal, From: d.Opposite()})
				}
			}
		}

		return out
	},
	// Clicking a wire that is a dot or a cross turns it into the other.
	use: func(b *Block, s StateID, w World, pos Pos, u User, _ Hit) Result {
		if !u.MayBuild() || !wireIsCross(b, s) && !wireIsDot(b, s) {
			return Pass
		}

		toggled := b.With(b.DefaultState, "power", b.Value(s, "power"))

		if !wireIsCross(b, s) {
			toggled = wireCross(b, s)
		}

		if toggled = wireConnections(b, toggled, w, pos); toggled == s {
			return Pass
		}

		w.SetBlock(pos, toggled, UpdateAll)

		return Success
	},
}})

// ShapeUpdate tells the block at a position that its neighbour in a
// direction changed shape.
type ShapeUpdate struct {
	Pos  Pos
	From Direction
}

// IsRedstoneConductor reports whether redstone power passes through s:
// blocks with a full collision shape, except those vanilla exempts.
func IsRedstoneConductor(s StateID) bool {
	switch b := ByState(s); b.conductor {
	case "never":
		return false
	case "always":
		return true
	}

	return IsCollisionShapeFullBlock(s)
}

// wireLiesOn reports whether wire can lie on a block.
func wireLiesOn(below StateID) bool {
	return IsFaceSturdy(below, Up, SupportFull) || ByState(below).Name == "minecraft:hopper"
}

// wireCross returns the wire with all four sides drawn, at the power of s.
func wireCross(b *Block, s StateID) StateID {
	cross := b.With(b.DefaultState, "power", b.Value(s, "power"))

	for _, d := range horizontals {
		cross = b.With(cross, d.Name(), "side")
	}

	return cross
}

func wireIsCross(b *Block, s StateID) bool {
	for _, d := range horizontals {
		if b.Value(s, d.Name()) == "none" {
			return false
		}
	}

	return true
}

func wireIsDot(b *Block, s StateID) bool {
	for _, d := range horizontals {
		if b.Value(s, d.Name()) != "none" {
			return false
		}
	}

	return true
}

// wireConnectsTo reports whether wire draws a line towards a state. from is
// the direction the wire lies in as seen from the state; ok is false when
// the state isn't beside the wire, where only other wire counts.
func wireConnectsTo(s StateID, from Direction, ok bool) bool {
	b := ByState(s)

	switch {
	case b.Is("RedstoneWireBlock"):
		return true
	case !ok:
		return false
	case b.Is("RepeaterBlock"):
		facing := directionNamed(b.Value(s, "facing"))

		return facing == from || facing.Opposite() == from
	case b.Is("ObserverBlock"):
		return directionNamed(b.Value(s, "facing")) == from
	}

	for _, class := range signalSources {
		if b.Is(class) {
			return true
		}
	}

	return false
}

// wireSide returns how wire connects in a direction: up the side of the
// block there, along the ground, or not at all. open reports that the block
// above the wire lets it climb.
func wireSide(b *Block, r Reader, pos Pos, d Direction, open bool) string {
	beside := pos.Offset(d)
	neighbor := r.Block(beside)

	if open && (ByState(neighbor).Is("TrapDoorBlock") || wireLiesOn(neighbor)) && wireConnectsTo(r.Block(beside.Above()), 0, false) {
		if IsFaceSturdy(neighbor, d.Opposite(), SupportFull) {
			return "up"
		}

		return "side"
	}

	if wireConnectsTo(neighbor, d, true) || !IsRedstoneConductor(neighbor) && wireConnectsTo(r.Block(beside.Below()), 0, false) {
		return "side"
	}

	return "none"
}

// wireConnections returns wire with its lines drawn for what is around it.
// A wire with a single line continues straight through, and one with none
// stays a dot only if it was one.
func wireConnections(b *Block, s StateID, r Reader, pos Pos) StateID {
	wasDot := wireIsDot(b, s)
	open := !IsRedstoneConductor(r.Block(pos.Above()))
	state := b.With(b.DefaultState, "power", b.Value(s, "power"))

	for _, d := range horizontals {
		state = b.With(state, d.Name(), wireSide(b, r, pos, d, open))
	}

	if wasDot && wireIsDot(b, state) {
		return state
	}

	connected := func(d Direction) bool { return b.Value(state, d.Name()) != "none" }
	north, south, east, west := connected(North), connected(South), connected(East), connected(West)

	if !west && !north && !south {
		state = b.With(state, "west", "side")
	}

	if !east && !north && !south {
		state = b.With(state, "east", "side")
	}

	if !north && !east && !west {
		state = b.With(state, "north", "side")
	}

	if !south && !east && !west {
		state = b.With(state, "south", "side")
	}

	return state
}
