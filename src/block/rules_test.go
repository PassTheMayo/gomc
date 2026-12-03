package block

import (
	"slices"
	"testing"
)

func TestUnsupportedBlocksBreak(t *testing.T) {
	cases := []struct {
		name   string
		setup  func(w *testWorld)
		remove Pos
		gone   []Pos
	}{
		{"torch on a block", func(w *testWorld) { w.set(0, 2, 0, "torch") }, Pos{0, 1, 0}, []Pos{{0, 2, 0}}},
		{"wall torch", func(w *testWorld) { w.set(1, 1, 0, "wall_torch[facing=east]") }, Pos{0, 1, 0}, []Pos{{1, 1, 0}}},
		{"button", func(w *testWorld) { w.set(0, 1, 1, "stone_button[face=wall,facing=south]") }, Pos{0, 1, 0}, []Pos{{0, 1, 1}}},
		{"ladder", func(w *testWorld) { w.set(-1, 1, 0, "ladder[facing=west]") }, Pos{0, 1, 0}, []Pos{{-1, 1, 0}}},
		{"wall sign", func(w *testWorld) { w.set(0, 1, -1, "oak_wall_sign[facing=north]") }, Pos{0, 1, 0}, []Pos{{0, 1, -1}}},
		{"carpet", func(w *testWorld) { w.set(0, 2, 0, "white_carpet") }, Pos{0, 1, 0}, []Pos{{0, 2, 0}}},
		{"hanging lantern", func(w *testWorld) { w.set(0, 0, 0, "lantern[hanging=true]") }, Pos{0, 1, 0}, []Pos{{0, 0, 0}}},
		{"door", func(w *testWorld) {
			w.set(0, 2, 0, "oak_door[half=lower]")
			w.set(0, 3, 0, "oak_door[half=upper]")
		}, Pos{0, 1, 0}, []Pos{{0, 2, 0}, {0, 3, 0}}},
		{"tall flower", func(w *testWorld) {
			w.set(0, 1, 0, "grass_block")
			w.set(0, 2, 0, "peony[half=lower]")
			w.set(0, 3, 0, "peony[half=upper]")
		}, Pos{0, 1, 0}, []Pos{{0, 2, 0}, {0, 3, 0}}},
		{"bed without its head", func(w *testWorld) {
			w.set(3, 1, 0, "red_bed[part=foot,facing=east]")
			w.set(4, 1, 0, "red_bed[part=head,facing=east]")
		}, Pos{4, 1, 0}, []Pos{{3, 1, 0}}},
		{"vine", func(w *testWorld) { w.set(1, 1, 0, "vine[west=true]") }, Pos{0, 1, 0}, []Pos{{1, 1, 0}}},
		{"snow", func(w *testWorld) { w.set(0, 2, 0, "snow") }, Pos{0, 1, 0}, []Pos{{0, 2, 0}}},
		{"glow lichen", func(w *testWorld) { w.set(0, 2, 0, "glow_lichen[down=true]") }, Pos{0, 1, 0}, []Pos{{0, 2, 0}}},
	}

	for _, c := range cases {
		w := pillarWorld()
		c.setup(w)
		w.level().SetBlock(c.remove, Air, UpdateAll)

		for _, pos := range c.gone {
			if !IsAir(w.Block(pos)) {
				t.Errorf("%s: %s is still at %v", c.name, w.Block(pos), pos)
			}
		}

		// Each block that broke left its loot and showed its break effect.
		if len(w.drops) != len(c.gone) || len(w.events) != len(c.gone) {
			t.Errorf("%s: %d blocks dropped loot with %d break effects, want %d", c.name, len(w.drops), len(w.events), len(c.gone))
		}
	}
}

func TestUnsupportedBlocksBreakLater(t *testing.T) {
	w := pillarWorld()
	w.set(3, 0, 0, "sand")
	w.set(4, 0, 0, "water")

	for y := 1; y <= 3; y++ {
		w.set(3, y, 0, "sugar_cane")
	}

	w.level().SetBlock(Pos{3, 1, 0}, Air, UpdateAll)

	if w.at(3, 2, 0) != "minecraft:sugar_cane[age=0]" {
		t.Error("sugar cane broke before its tick")
	}

	w.runTicks()

	if w.at(3, 2, 0) != "minecraft:air" || w.at(3, 3, 0) != "minecraft:air" {
		t.Error("sugar cane didn't topple")
	}

	// Rails, repeaters and redstone wire drop without break particles.
	for _, spec := range []string{"rail", "repeater", "redstone_wire"} {
		w = pillarWorld()
		w.set(0, 2, 0, spec)
		w.level().SetBlock(Pos{0, 1, 0}, Air, UpdateAll)

		if w.at(0, 2, 0) != "minecraft:air" || len(w.drops) != 1 || len(w.events) != 0 {
			t.Errorf("%s without support is %s with %d drops and %d effects", spec, w.at(0, 2, 0), len(w.drops), len(w.events))
		}
	}

	// Farmland under a block turns to dirt.
	w = pillarWorld()
	w.set(3, 0, 0, "farmland")
	w.level().SetBlock(Pos{3, 1, 0}, MustParse("stone"), UpdateAll)
	w.runTicks()

	if w.at(3, 0, 0) != "minecraft:dirt" {
		t.Errorf("farmland under stone is %s", w.at(3, 0, 0))
	}
}

func TestConnectingBlocks(t *testing.T) {
	w := pillarWorld()

	for x := 3; x <= 5; x++ {
		w.place(t, "oak_fence", click{x: x, face: Up})
	}

	if got := w.at(4, 1, 0); got != "minecraft:oak_fence[east=true,north=false,south=false,waterlogged=false,west=true]" {
		t.Errorf("a fence between fences is %s", got)
	}

	// Fences join full blocks but not leaves or fences of another kind.
	w.set(3, 1, 1, "stone")
	w.set(4, 1, 1, "oak_leaves")
	w.set(5, 1, 1, "nether_brick_fence")
	w.level().SetBlock(Pos{3, 1, -1}, MustParse("oak_fence_gate[facing=east]"), UpdateAll)

	for x := 3; x <= 5; x++ {
		w.level().SetBlock(Pos{x, 3, 0}, MustParse("stone"), UpdateAll)
		w.level().SetBlock(Pos{x, 1, 0}, Air, UpdateAll)
		w.place(t, "oak_fence", click{x: x, face: Up})
	}

	if b := byName["minecraft:oak_fence"]; !b.Bool(w.Block(Pos{3, 1, 0}), "south") || !b.Bool(w.Block(Pos{3, 1, 0}), "north") {
		t.Errorf("a fence beside stone and a gate is %s", w.at(3, 1, 0))
	}

	if b := byName["minecraft:oak_fence"]; b.Bool(w.Block(Pos{4, 1, 0}), "south") || b.Bool(w.Block(Pos{5, 1, 0}), "south") {
		t.Errorf("fences joined leaves or nether brick: %s, %s", w.at(4, 1, 0), w.at(5, 1, 0))
	}

	// Panes join glass and walls.
	w = pillarWorld()
	w.set(3, 1, 1, "cobblestone_wall")
	w.place(t, "glass_pane", click{x: 3, face: Up})

	if got := w.at(3, 1, 0); got != "minecraft:glass_pane[east=false,north=false,south=true,waterlogged=false,west=false]" {
		t.Errorf("a pane beside a wall is %s", got)
	}

	if b := byName["minecraft:cobblestone_wall"]; b.Value(w.Block(Pos{3, 1, 1}), "north") != "low" {
		t.Errorf("a wall beside a pane is %s", w.at(3, 1, 1))
	}
}

func TestWalls(t *testing.T) {
	w := pillarWorld()

	for x := 3; x <= 5; x++ {
		w.place(t, "cobblestone_wall", click{x: x, face: Up})
	}

	if got := w.at(3, 1, 0); got != "minecraft:cobblestone_wall[east=low,north=none,south=none,up=true,waterlogged=false,west=none]" {
		t.Errorf("the end of a wall is %s", got)
	}

	if got := w.at(4, 1, 0); got != "minecraft:cobblestone_wall[east=low,north=none,south=none,up=false,waterlogged=false,west=low]" {
		t.Errorf("the middle of a wall is %s", got)
	}

	// A torch keeps the post up; a block makes the sides tall.
	w.level().SetBlock(Pos{4, 2, 0}, MustParse("torch"), UpdateAll)

	if b := byName["minecraft:cobblestone_wall"]; !b.Bool(w.Block(Pos{4, 1, 0}), "up") {
		t.Errorf("a wall under a torch is %s", w.at(4, 1, 0))
	}

	w.level().SetBlock(Pos{4, 2, 0}, MustParse("stone"), UpdateAll)

	if got := w.at(4, 1, 0); got != "minecraft:cobblestone_wall[east=tall,north=none,south=none,up=false,waterlogged=false,west=tall]" {
		t.Errorf("a wall under a block is %s", got)
	}

	// A gate between walls sits in them.
	w.level().SetBlock(Pos{4, 1, 0}, Air, UpdateAll)
	w.place(t, "oak_fence_gate", click{x: 4, face: Up, yaw: lookNorth})

	if got := w.at(4, 1, 0); got != "minecraft:oak_fence_gate[facing=north,in_wall=true,open=false,powered=false]" {
		t.Errorf("a gate between walls is %s", got)
	}
}

func TestStairCorners(t *testing.T) {
	w := pillarWorld()
	w.set(3, 1, -1, "oak_stairs[facing=east,half=bottom]")
	w.place(t, "oak_stairs", click{x: 3, face: Up, yaw: lookNorth})

	if got := w.at(3, 1, 0); got != "minecraft:oak_stairs[facing=north,half=bottom,shape=outer_right,waterlogged=false]" {
		t.Errorf("stairs before stairs facing east are %s", got)
	}

	w.set(5, 1, 1, "oak_stairs[facing=west,half=bottom]")
	w.place(t, "oak_stairs", click{x: 5, face: Up, yaw: lookNorth})

	if got := w.at(5, 1, 0); got != "minecraft:oak_stairs[facing=north,half=bottom,shape=inner_left,waterlogged=false]" {
		t.Errorf("stairs behind stairs facing west are %s", got)
	}

	// Removing the other stairs straightens them again.
	w.level().SetBlock(Pos{5, 1, 1}, Air, UpdateAll)

	if got := w.at(5, 1, 0); got != "minecraft:oak_stairs[facing=north,half=bottom,shape=straight,waterlogged=false]" {
		t.Errorf("stairs left alone are %s", got)
	}
}

func TestChests(t *testing.T) {
	w := pillarWorld()
	w.place(t, "chest", click{x: 3, face: Up, yaw: lookSouth})
	w.place(t, "chest", click{x: 4, face: Up, yaw: lookSouth})

	if w.at(3, 1, 0) != "minecraft:chest[facing=north,type=left,waterlogged=false]" || w.at(4, 1, 0) != "minecraft:chest[facing=north,type=right,waterlogged=false]" {
		t.Errorf("two chests are %s and %s", w.at(3, 1, 0), w.at(4, 1, 0))
	}

	// A third chest stays single, as does one placed while sneaking.
	w.place(t, "chest", click{x: 5, face: Up, yaw: lookSouth})
	w.place(t, "chest", click{x: 3, z: 3, face: Up, yaw: lookSouth})
	w.place(t, "chest", click{x: 4, z: 3, face: Up, yaw: lookSouth, sneaking: true})

	for _, pos := range []Pos{{5, 1, 0}, {3, 1, 3}, {4, 1, 3}} {
		if got := byName["minecraft:chest"].Value(w.Block(pos), "type"); got != "single" {
			t.Errorf("the chest at %v is %s", pos, got)
		}
	}

	w.level().SetBlock(Pos{4, 1, 0}, Air, UpdateAll)

	if got := w.at(3, 1, 0); got != "minecraft:chest[facing=north,type=single,waterlogged=false]" {
		t.Errorf("half a double chest is %s", got)
	}
}

func TestSnowyGrass(t *testing.T) {
	w := pillarWorld()
	w.set(3, 0, 0, "grass_block[snowy=false]")
	w.place(t, "snow", click{x: 3, face: Up})

	if w.at(3, 0, 0) != "minecraft:grass_block[snowy=true]" {
		t.Errorf("grass under snow is %s", w.at(3, 0, 0))
	}

	w.level().SetBlock(Pos{3, 1, 0}, Air, UpdateAll)

	if w.at(3, 0, 0) != "minecraft:grass_block[snowy=false]" {
		t.Errorf("grass under air is %s", w.at(3, 0, 0))
	}
}

func TestDoorsAndGates(t *testing.T) {
	w := pillarWorld()
	w.place(t, "oak_door", click{x: 3, face: Up, yaw: lookEast})
	user := &testUser{facing: East}

	if w.use(3, 2, 0, user) != Success {
		t.Fatal("a door ignored a click")
	}

	door := byName["minecraft:oak_door"]

	if !door.Bool(w.Block(Pos{3, 1, 0}), "open") || !door.Bool(w.Block(Pos{3, 2, 0}), "open") {
		t.Errorf("an opened door is %s and %s", w.at(3, 1, 0), w.at(3, 2, 0))
	}

	if !slices.Contains(w.sounds, "minecraft:block.wooden_door.open") {
		t.Errorf("an opened door played %v", w.sounds)
	}

	w.place(t, "iron_door", click{x: 5, face: Up, yaw: lookEast})

	if w.use(5, 1, 0, user) != Pass {
		t.Error("an iron door opened by hand")
	}

	w.place(t, "oak_trapdoor", click{x: -3, face: Up})

	if w.use(-3, 1, 0, user); !byName["minecraft:oak_trapdoor"].Bool(w.Block(Pos{-3, 1, 0}), "open") {
		t.Error("a trapdoor didn't open")
	}

	// A gate opens away from whoever opens it.
	w.set(-5, 1, 0, "oak_fence_gate[facing=west,open=false]")

	if w.use(-5, 1, 0, user); w.at(-5, 1, 0) != "minecraft:oak_fence_gate[facing=east,in_wall=false,open=true,powered=false]" {
		t.Errorf("an opened gate is %s", w.at(-5, 1, 0))
	}

	// Breaking the upper half in creative mode takes the lower with it.
	Breaking(w.Block(Pos{3, 2, 0}), w.level(), Pos{3, 2, 0}, true, true)

	// Only the upper half, whose loot is empty, is asked for drops.
	if w.at(3, 1, 0) != "minecraft:air" || !slices.Equal(w.drops, []Pos{{3, 2, 0}}) {
		t.Errorf("the lower half is %s after drops at %v", w.at(3, 1, 0), w.drops)
	}
}

func TestSwitches(t *testing.T) {
	w := pillarWorld()
	user := &testUser{}
	w.set(3, 1, 0, "lever[face=floor]")
	w.set(4, 1, 0, "oak_button[face=floor]")
	w.set(5, 1, 0, "repeater")
	w.set(6, 1, 0, "comparator")

	w.use(3, 1, 0, user)
	w.use(4, 1, 0, user)
	w.use(5, 1, 0, user)
	w.use(6, 1, 0, user)

	if got := w.at(3, 1, 0); got != "minecraft:lever[face=floor,facing=north,powered=true]" {
		t.Errorf("a pulled lever is %s", got)
	}

	if got := w.at(4, 1, 0); got != "minecraft:oak_button[face=floor,facing=north,powered=true]" || w.delays[Pos{4, 1, 0}] != 30 {
		t.Errorf("a pressed button is %s for %d ticks", got, w.delays[Pos{4, 1, 0}])
	}

	if w.use(4, 1, 0, user) != Consume {
		t.Error("a pressed button was pressed again")
	}

	if got := w.at(5, 1, 0); got != "minecraft:repeater[delay=2,facing=north,locked=false,powered=false]" {
		t.Errorf("a clicked repeater is %s", got)
	}

	if got := w.at(6, 1, 0); got != "minecraft:comparator[facing=north,mode=subtract,powered=false]" {
		t.Errorf("a clicked comparator is %s", got)
	}

	w.runTicks()

	if got := w.at(4, 1, 0); got != "minecraft:oak_button[face=floor,facing=north,powered=false]" {
		t.Errorf("a button after its time is %s", got)
	}

	if !slices.Contains(w.sounds, "minecraft:block.wooden_button.click_off") || !slices.Contains(w.sounds, "minecraft:block.lever.click") {
		t.Errorf("switches played %v", w.sounds)
	}
}

func TestEdibleAndPickable(t *testing.T) {
	w := pillarWorld()
	w.set(3, 1, 0, "cake")
	full := &testUser{}

	if w.use(3, 1, 0, full) != Pass {
		t.Error("a full player ate cake")
	}

	hungry := &testUser{hungry: true}

	for range 7 {
		w.use(3, 1, 0, hungry)
	}

	if w.at(3, 1, 0) != "minecraft:air" || hungry.eaten != 14 {
		t.Errorf("after seven slices the cake is %s and gave %d food", w.at(3, 1, 0), hungry.eaten)
	}

	// A candle goes on a whole cake, and is put out with an empty hand.
	w.set(4, 1, 0, "cake")
	baker := &testUser{held: "minecraft:red_candle"}
	w.use(4, 1, 0, baker)

	if w.at(4, 1, 0) != "minecraft:red_candle_cake[lit=false]" || baker.consumed != 1 {
		t.Errorf("a cake with a candle is %s", w.at(4, 1, 0))
	}

	w.set(5, 1, 0, "candle[lit=true,candles=2]")

	if w.use(5, 1, 0, &testUser{}); w.at(5, 1, 0) != "minecraft:candle[candles=2,lit=false,waterlogged=false]" {
		t.Errorf("a candle put out is %s", w.at(5, 1, 0))
	}

	w.set(6, 1, 0, "sweet_berry_bush[age=3]")

	if w.use(6, 1, 0, &testUser{}); w.at(6, 1, 0) != "minecraft:sweet_berry_bush[age=1]" || w.popped["minecraft:sweet_berries"] < 2 {
		t.Errorf("a picked bush is %s and gave %d berries", w.at(6, 1, 0), w.popped["minecraft:sweet_berries"])
	}

	// Flower pots take plants and give them back.
	w.set(7, 1, 0, "flower_pot")
	gardener := &testUser{held: "minecraft:poppy"}

	if w.use(7, 1, 0, gardener); w.at(7, 1, 0) != "minecraft:potted_poppy" || gardener.consumed != 1 {
		t.Errorf("a pot with a poppy is %s", w.at(7, 1, 0))
	}

	gardener.held = ""

	if w.use(7, 1, 0, gardener); w.at(7, 1, 0) != "minecraft:flower_pot" || !slices.Contains(gardener.given, "minecraft:poppy") {
		t.Errorf("an emptied pot is %s and gave %v", w.at(7, 1, 0), gardener.given)
	}
}

func TestStacking(t *testing.T) {
	w := pillarWorld()
	w.place(t, "oak_slab", click{x: 3, face: Up})
	w.place(t, "oak_slab", click{x: 3, y: 1, face: Up})

	if w.at(3, 1, 0) != "minecraft:oak_slab[type=double,waterlogged=false]" || w.at(3, 2, 0) != "minecraft:air" {
		t.Errorf("two slabs are %s under %s", w.at(3, 1, 0), w.at(3, 2, 0))
	}

	// A slab of another kind goes on top instead.
	w.place(t, "oak_slab", click{x: 4, face: Up})
	w.place(t, "stone_slab", click{x: 4, y: 1, face: Up})

	if w.at(4, 1, 0) != "minecraft:oak_slab[type=bottom,waterlogged=false]" || w.at(4, 2, 0) != "minecraft:stone_slab[type=bottom,waterlogged=false]" {
		t.Errorf("an oak and a stone slab are %s under %s", w.at(4, 1, 0), w.at(4, 2, 0))
	}

	// From the side, a slab fills the open half of the slab beside the click.
	w.set(5, 1, 0, "stone")
	w.place(t, "oak_slab", click{x: 5, z: 1, face: Up})
	w.place(t, "oak_slab", click{x: 5, y: 1, face: South, height: 0.8})

	if got := w.at(5, 1, 1); got != "minecraft:oak_slab[type=double,waterlogged=false]" {
		t.Errorf("a slab reached from the side is %s", got)
	}

	counted := []struct {
		item, property string
		limit          int
	}{
		{"snow", "layers", 8},
		{"candle", "candles", 4},
		{"sea_pickle", "pickles", 4},
		{"turtle_egg", "eggs", 4},
		{"pink_petals", "flower_amount", 4},
		{"leaf_litter", "segment_amount", 4},
	}

	for i, c := range counted {
		x := -2 - i
		b := byName["minecraft:"+c.item]
		w.set(x, 0, 0, "grass_block")
		w.place(t, c.item, click{x: x, face: Up})

		for n := 2; n <= c.limit+1; n++ {
			w.place(t, c.item, click{x: x, y: 1, face: Up})

			if got := b.Value(w.Block(Pos{x, 1, 0}), c.property); got != itoa(min(n, c.limit)) {
				t.Errorf("%d %s make %s=%s", n, c.item, c.property, got)
			}
		}

		// Past the limit, only snow and eggs have room for another block.
		above := ByState(w.Block(Pos{x, 2, 0}))

		if overflows := c.item == "snow" || c.item == "turtle_egg"; (above == b) != overflows {
			t.Errorf("above a full block of %s is %s", c.item, w.at(x, 2, 0))
		}
	}
}

func TestFallingBlocks(t *testing.T) {
	w := pillarWorld()
	level := w.level()

	level.SetBlock(Pos{3, 1, 0}, MustParse("sand"), UpdateAll)
	level.SetBlock(Pos{4, 5, 0}, MustParse("sand"), UpdateAll)
	level.SetBlock(Pos{5, 5, 0}, MustParse("anvil"), UpdateAll)
	level.SetBlock(Pos{6, 5, 0}, MustParse("stone"), UpdateAll)

	if w.delays[Pos{4, 5, 0}] != fallDelay {
		t.Errorf("sand waits %d ticks before it falls", w.delays[Pos{4, 5, 0}])
	}

	w.runTicks()

	if !slices.Contains(w.fallen, Pos{4, 5, 0}) || !slices.Contains(w.fallen, Pos{5, 5, 0}) || len(w.fallen) != 2 {
		t.Errorf("fell: %v", w.fallen)
	}

	// Sand falls when the block under it goes.
	level.SetBlock(Pos{3, 2, 0}, MustParse("gravel"), UpdateAll)
	w.runTicks()
	level.SetBlock(Pos{3, 1, 0}, Air, UpdateAll)
	w.runTicks()

	if !slices.Contains(w.fallen, Pos{3, 2, 0}) {
		t.Errorf("gravel over a gap didn't fall: %v", w.fallen)
	}

	// Concrete powder hardens beside water, when placed and when water comes.
	w.set(-3, 1, 1, "water")
	w.place(t, "white_concrete_powder", click{x: -3, face: Up})
	w.place(t, "red_concrete_powder", click{x: -5, face: Up})

	if w.at(-3, 1, 0) != "minecraft:white_concrete" || w.at(-5, 1, 0) != "minecraft:red_concrete_powder" {
		t.Errorf("concrete powder is %s by water and %s away from it", w.at(-3, 1, 0), w.at(-5, 1, 0))
	}

	level.SetBlock(Pos{-5, 1, 1}, MustParse("water"), UpdateAll)

	if w.at(-5, 1, 0) != "minecraft:red_concrete" {
		t.Errorf("concrete powder reached by water is %s", w.at(-5, 1, 0))
	}
}

func TestScaffolding(t *testing.T) {
	w := pillarWorld()
	w.place(t, "scaffolding", click{x: 3, face: Up})

	// Clicking the top of scaffolding builds outwards the way the player faces.
	for range 7 {
		w.place(t, "scaffolding", click{x: 3, y: 1, face: Up, yaw: lookSouth})
		w.runTicks()
	}

	if got := w.at(3, 1, 3); got != "minecraft:scaffolding[bottom=false,distance=0,waterlogged=false]" {
		t.Errorf("scaffolding on the floor is %s", got)
	}

	// Over a gap it counts its distance, and falls at the limit.
	w = newTestWorld()
	w.set(0, 0, 0, "stone")
	w.place(t, "scaffolding", click{face: Up})

	for range 8 {
		w.place(t, "scaffolding", click{y: 1, face: Up, yaw: lookEast})
		w.runTicks()
	}

	if got := w.at(6, 1, 0); got != "minecraft:scaffolding[bottom=true,distance=6,waterlogged=false]" {
		t.Errorf("scaffolding six blocks out is %s", got)
	}

	if w.at(7, 1, 0) != "minecraft:air" || len(w.fallen) == 0 {
		t.Errorf("scaffolding seven blocks out is %s, fell: %v", w.at(7, 1, 0), w.fallen)
	}
}

func TestRedstoneWire(t *testing.T) {
	w := pillarWorld()
	w.place(t, "redstone", click{x: 3, face: Up})

	if got := w.at(3, 1, 0); got != "minecraft:redstone_wire[east=side,north=side,power=0,south=side,west=side]" {
		t.Errorf("a lone wire is %s", got)
	}

	w.place(t, "redstone", click{x: 4, face: Up})

	if got := w.at(3, 1, 0); got != "minecraft:redstone_wire[east=side,north=none,power=0,south=none,west=side]" {
		t.Errorf("a wire beside a wire is %s", got)
	}

	// Wire climbs a block to wire on top of it.
	w.set(5, 1, 0, "stone")
	w.place(t, "redstone", click{x: 5, y: 1, face: Up})

	if got := w.at(4, 1, 0); got != "minecraft:redstone_wire[east=up,north=none,power=0,south=none,west=side]" {
		t.Errorf("a wire below a wire is %s", got)
	}

	// Clicking a cross turns it into a dot.
	w.set(-3, 1, 0, "redstone_wire[east=side,north=side,south=side,west=side]")

	if w.use(-3, 1, 0, &testUser{}); w.at(-3, 1, 0) != "minecraft:redstone_wire[east=none,north=none,power=0,south=none,west=none]" {
		t.Errorf("a clicked cross is %s", w.at(-3, 1, 0))
	}
}

func TestGrowingPlants(t *testing.T) {
	w := pillarWorld()
	w.set(3, 0, 0, "netherrack")
	w.place(t, "twisting_vines", click{x: 3, face: Up})
	w.place(t, "twisting_vines", click{x: 3, y: 1, face: Up})

	if w.at(3, 1, 0) != "minecraft:twisting_vines_plant" || ByState(w.Block(Pos{3, 2, 0})).Name != "minecraft:twisting_vines" {
		t.Errorf("two twisting vines are %s under %s", w.at(3, 1, 0), w.at(3, 2, 0))
	}

	// Breaking the top leaves a new tip; breaking the base topples the rest.
	w.level().SetBlock(Pos{3, 2, 0}, Air, UpdateAll)

	if ByState(w.Block(Pos{3, 1, 0})).Name != "minecraft:twisting_vines" {
		t.Errorf("a vine without its tip is %s", w.at(3, 1, 0))
	}

	w.level().SetBlock(Pos{3, 0, 0}, Air, UpdateAll)
	w.runTicks()

	if w.at(3, 1, 0) != "minecraft:air" {
		t.Errorf("a vine without its base is %s", w.at(3, 1, 0))
	}
}
