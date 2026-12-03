package block

// The entry points the world calls to run a block's behavior.

// UpdateShape returns what state s becomes when its neighbour in direction d
// changes to neighbor, like vanilla's BlockState.updateShape. Air means the
// block breaks.
func UpdateShape(s StateID, t Ticker, pos Pos, d Direction, neighbor StateID) StateID {
	b := ByState(s)

	return b.hooks.updateShape(b, s, t, pos, d, neighbor)
}

// IndirectNeighbors returns the blocks that take their shape from state s
// at a position without being next to it.
func IndirectNeighbors(s StateID, r Reader, pos Pos) []ShapeUpdate {
	b := ByState(s)

	if b.hooks.indirectNeighbors == nil {
		return nil
	}

	return b.hooks.indirectNeighbors(b, s, r, pos)
}

// NeighborChanged tells state s that a block next to it changed.
func NeighborChanged(s StateID, w World, pos Pos) {
	b := ByState(s)
	b.hooks.neighborChanged(b, s, w, pos)
}

// Placed tells state s that it appeared at a position that held old.
func Placed(s StateID, w World, pos Pos, old StateID) {
	b := ByState(s)
	b.hooks.placed(b, s, w, pos, old)
}

// PlacedBy tells state s that a user placed it.
func PlacedBy(s StateID, w World, pos Pos, u User) {
	b := ByState(s)
	b.hooks.placedBy(b, s, w, pos, u)
}

// Tick runs a scheduled tick of state s.
func Tick(s StateID, w World, pos Pos) {
	b := ByState(s)
	b.hooks.tick(b, s, w, pos)
}

// RandomlyTicks reports whether state s takes random ticks.
func RandomlyTicks(s StateID) bool {
	return int(s) < len(randomTicking) && randomTicking[s]
}

// RandomTick runs a random tick of state s, which the world gives a few
// random blocks of every section near players each game tick.
func RandomTick(s StateID, w World, pos Pos) {
	if RandomlyTicks(s) {
		b := ByState(s)
		b.hooks.randomTick(b, s, w, pos)
	}
}

// Use handles a right click on state s, like vanilla's block interaction:
// the block first sees what the user holds, then the click as if made with
// an empty hand. emptyHand reports that the block may be used that way,
// which only the main hand does.
func Use(s StateID, w World, pos Pos, u User, hit Hit, emptyHand bool) Result {
	b := ByState(s)
	result := b.hooks.useItem(b, s, w, pos, u, hit)

	if result != TryEmptyHand {
		return result
	}

	if !emptyHand {
		return Pass
	}

	return b.hooks.use(b, s, w, pos, u, hit)
}

// Breaking tells state s that a player is about to break it; see the
// breaking hook.
func Breaking(s StateID, w World, pos Pos, creative, dropless bool) {
	b := ByState(s)
	b.hooks.breaking(b, s, w, pos, creative, dropless)
}

// Broken tells state s that a player broke it and got its drops.
func Broken(s StateID, w World, pos Pos) {
	b := ByState(s)
	b.hooks.broken(b, s, w, pos)
}

// Punched tells state s that a player started to break it.
func Punched(s StateID, w World, pos Pos) {
	if b := ByState(s); b.hooks.punched != nil {
		b.hooks.punched(b, s, w, pos)
	}
}
