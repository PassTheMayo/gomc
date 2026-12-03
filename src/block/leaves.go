package block

// maxLeafDistance is the distance of leaves no log keeps alive. They decay
// unless a player placed them.
const maxLeafDistance = 7

// preventsLeafDecay holds the blocks that keep the leaves around them alive:
// logs and wood.
var preventsLeafDecay = newTag("prevents_nearby_leaf_decay")

// Leaves keep track of how far they are from the nearest log, counted
// through other leaves, and at random decay once they are too far, like
// vanilla's LeavesBlock. Leaves players place never decay.
var _ = register(behavior{class: "LeavesBlock", hooks: hooks{
	place: func(b *Block, ctx *PlaceContext) (StateID, bool) {
		s := b.WithBool(b.DefaultState, "persistent", true)
		s = b.WithBool(s, "waterlogged", ctx.InWater())

		return withLeafDistance(b, s, ctx.World, ctx.Pos), true
	},

	// A changed neighbour may change the distance, which is worked out on
	// the next tick so that a chain of leaves settles one step at a time.
	updateShape: func(b *Block, s StateID, t Ticker, pos Pos, _ Direction, neighbor StateID) StateID {
		if d := leafDistanceAt(neighbor) + 1; d != 1 || leafDistanceAt(s) != d {
			t.ScheduleTick(pos, b, 1)
		}

		return s
	},

	tick: func(b *Block, s StateID, w World, pos Pos) {
		w.SetBlock(pos, withLeafDistance(b, s, w, pos), UpdateAll)
	},

	randomlyTicks: decaying,

	randomTick: func(b *Block, s StateID, w World, pos Pos) {
		if decaying(b, s) {
			w.DropLoot(pos)
			w.SetBlock(pos, FluidState(s), UpdateAll)
		}
	},
}})

// decaying reports whether leaves are too far from a log to stay.
func decaying(b *Block, s StateID) bool {
	return b.Value(s, "persistent") == "false" && atoi(b.Value(s, "distance")) == maxLeafDistance
}

// withLeafDistance returns leaves with their distance from the nearest log
// worked out from their neighbours.
func withLeafDistance(b *Block, s StateID, r Reader, pos Pos) StateID {
	d := maxLeafDistance

	for dir := Down; dir <= East && d > 1; dir++ {
		d = min(d, leafDistanceAt(r.Block(pos.Offset(dir)))+1)
	}

	return b.With(s, "distance", itoa(d))
}

// leafDistanceAt returns how far a block is from a log, for the leaves next
// to it: none for logs, their distance for leaves, and too far for anything
// else.
func leafDistanceAt(s StateID) int {
	switch b := ByState(s); {
	case preventsLeafDecay.Has(s):
		return 0
	case b.Is("LeavesBlock"):
		return atoi(b.Value(s, "distance"))
	}

	return maxLeafDistance
}
