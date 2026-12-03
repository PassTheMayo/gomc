package block

import "testing"

// Leaves count their distance from the nearest log through other leaves,
// and decay once it is too far, unless a player placed them.
func TestLeafDecay(t *testing.T) {
	w := newTestWorld()
	w.set(0, 0, 0, "oak_log[axis=y]")

	for x := 1; x <= 7; x++ {
		w.set(x, 0, 0, "oak_leaves[distance=7,persistent=false]")
	}

	// A neighbour change makes the leaves work out their distances, one
	// step at a time.
	w.level().SetBlock(Pos{1, 1, 0}, MustParse("stone"), UpdateAll)
	w.level().SetBlock(Pos{1, 1, 0}, Air, UpdateAll)
	w.runTicks()

	for x := 1; x <= 7; x++ {
		want := min(x, maxLeafDistance)

		if got := atoi(ByState(w.Block(Pos{x, 0, 0})).Value(w.Block(Pos{x, 0, 0}), "distance")); got != want {
			t.Fatalf("leaves %d blocks from the log have distance %d, want %d", x, got, want)
		}
	}

	if RandomlyTicks(w.Block(Pos{6, 0, 0})) || !RandomlyTicks(w.Block(Pos{7, 0, 0})) {
		t.Fatal("only leaves too far from a log should tick randomly")
	}

	// Leaves near the log stay; those too far decay, leaving their loot.
	RandomTick(w.Block(Pos{6, 0, 0}), w.level(), Pos{6, 0, 0})
	RandomTick(w.Block(Pos{7, 0, 0}), w.level(), Pos{7, 0, 0})

	if ByState(w.Block(Pos{6, 0, 0})).Name != "minecraft:oak_leaves" || !IsAir(w.Block(Pos{7, 0, 0})) || len(w.drops) != 1 {
		t.Fatalf("after random ticks: %s, %s, %d drops", w.at(6, 0, 0), w.at(7, 0, 0), len(w.drops))
	}

	// Cutting the log leaves every leaf too far away.
	w.level().SetBlock(Pos{0, 0, 0}, Air, UpdateAll)
	w.runTicks()

	for x := 1; x <= 6; x++ {
		if s := w.Block(Pos{x, 0, 0}); !decaying(ByState(s), s) {
			t.Fatalf("leaves at %d don't decay without their log: %s", x, s)
		}
	}
}

func TestPlacedLeavesPersist(t *testing.T) {
	w := newTestWorld()
	w.floor()
	w.set(0, 1, 0, "birch_log[axis=y]")

	if !w.place(t, "birch_leaves", click{x: 0, y: 1, z: 0, face: East}) {
		t.Fatal("leaves were not placed")
	}

	if got := w.at(1, 1, 0); got != "minecraft:birch_leaves[distance=1,persistent=true,waterlogged=false]" {
		t.Fatalf("placed %s", got)
	}

	if RandomlyTicks(w.Block(Pos{1, 1, 0})) {
		t.Fatal("placed leaves must never decay")
	}
}
