package block

import "testing"

// Yaw 0 looks south, 90 west, 180 north and -90 east; a positive pitch looks
// down.
const (
	lookSouth float32 = 0
	lookWest  float32 = 90
	lookNorth float32 = 180
	lookEast  float32 = -90
)

// pillarWorld is a stone floor with a stone block standing on it at 0,1,0.
func pillarWorld() *testWorld {
	w := newTestWorld()
	w.floor()
	w.set(0, 1, 0, "stone")

	return w
}

func TestPlacement(t *testing.T) {
	cases := []struct {
		item    string
		click   click
		x, y, z int
		want    string
	}{
		{"stone", click{x: 3, face: Up}, 3, 1, 0, "minecraft:stone"},
		{"oak_log", click{y: 1, face: East}, 1, 1, 0, "minecraft:oak_log[axis=x]"},
		{"oak_log", click{y: 1, face: Up}, 0, 2, 0, "minecraft:oak_log[axis=y]"},
		// A furnace faces back at the player.
		{"furnace", click{x: 3, face: Up, yaw: lookSouth}, 3, 1, 0, "minecraft:furnace[facing=north,lit=false]"},
		{"oak_stairs", click{y: 1, face: North, height: 0.8, yaw: lookWest}, 0, 1, -1,
			"minecraft:oak_stairs[facing=west,half=top,shape=straight,waterlogged=false]"},
		{"stone_slab", click{y: 1, face: Up}, 0, 2, 0, "minecraft:stone_slab[type=bottom,waterlogged=false]"},
		{"stone_slab", click{y: 1, face: East, height: 0.8}, 1, 1, 0, "minecraft:stone_slab[type=top,waterlogged=false]"},
		{"torch", click{x: 3, face: Up, pitch: 60}, 3, 1, 0, "minecraft:torch"},
		{"torch", click{y: 1, face: West, yaw: lookEast}, -1, 1, 0, "minecraft:wall_torch[facing=west]"},
		{"light_blue_banner", click{y: 1, face: South, yaw: lookNorth}, 0, 1, 1, "minecraft:light_blue_wall_banner[facing=south]"},
		{"oak_sign", click{x: 3, face: Up, yaw: lookSouth, pitch: 60}, 3, 1, 0, "minecraft:oak_sign[rotation=8,waterlogged=false]"},
		{"stone_button", click{y: 1, face: North, yaw: lookSouth}, 0, 1, -1, "minecraft:stone_button[face=wall,facing=north,powered=false]"},
		{"lever", click{x: 3, face: Up, yaw: lookEast, pitch: 60}, 3, 1, 0, "minecraft:lever[face=floor,facing=east,powered=false]"},
		{"ladder", click{y: 1, face: East, yaw: lookWest}, 1, 1, 0, "minecraft:ladder[facing=east,waterlogged=false]"},
		{"lantern", click{y: 1, face: Down}, 0, 0, 0, "minecraft:stone"},
		{"string", click{x: 3, face: Up}, 3, 1, 0,
			"minecraft:tripwire[attached=false,disarmed=false,east=false,north=false,powered=false,south=false,west=false]"},
		{"anvil", click{x: 3, face: Up, yaw: lookSouth}, 3, 1, 0, "minecraft:anvil[facing=west]"},
		{"oak_trapdoor", click{y: 1, face: East, height: 0.2, yaw: lookWest}, 1, 1, 0,
			"minecraft:oak_trapdoor[facing=east,half=bottom,open=false,powered=false,waterlogged=false]"},
		{"oak_trapdoor", click{x: 3, face: Up, yaw: lookSouth}, 3, 1, 0,
			"minecraft:oak_trapdoor[facing=north,half=bottom,open=false,powered=false,waterlogged=false]"},
		{"oak_fence_gate", click{x: 3, face: Up, yaw: lookEast}, 3, 1, 0,
			"minecraft:oak_fence_gate[facing=east,in_wall=false,open=false,powered=false]"},
		{"skeleton_skull", click{x: 3, face: Up, yaw: lookSouth}, 3, 1, 0, "minecraft:skeleton_skull[powered=false,rotation=0]"},
		{"rail", click{x: 3, face: Up, yaw: lookEast}, 3, 1, 0, "minecraft:rail[shape=east_west,waterlogged=false]"},
		{"amethyst_cluster", click{y: 1, face: East}, 1, 1, 0, "minecraft:amethyst_cluster[facing=east,waterlogged=false]"},
	}

	for _, c := range cases {
		w := pillarWorld()
		w.place(t, c.item, c.click)

		if got := w.at(c.x, c.y, c.z); got != c.want {
			t.Errorf("%s placed %s, want %s", c.item, got, c.want)
		}
	}
}

func TestPlacementIntoWater(t *testing.T) {
	w := pillarWorld()
	w.set(3, 1, 0, "water")

	if !w.place(t, "stone_slab", click{x: 3, face: Up}) || w.at(3, 1, 0) != "minecraft:stone_slab[type=bottom,waterlogged=true]" {
		t.Errorf("a slab placed into water is %s", w.at(3, 1, 0))
	}
}

func TestTwoBlockObjects(t *testing.T) {
	w := pillarWorld()
	w.place(t, "oak_door", click{x: 3, face: Up, yaw: lookEast})

	if got := w.at(3, 1, 0); got != "minecraft:oak_door[facing=east,half=lower,hinge=left,open=false,powered=false]" {
		t.Errorf("lower door half = %s", got)
	}

	if got := w.at(3, 2, 0); got != "minecraft:oak_door[facing=east,half=upper,hinge=left,open=false,powered=false]" {
		t.Errorf("upper door half = %s", got)
	}

	w.place(t, "red_bed", click{x: -3, face: Up, yaw: lookSouth})

	if w.at(-3, 1, 0) != "minecraft:red_bed[facing=south,occupied=false,part=foot]" || w.at(-3, 1, 1) != "minecraft:red_bed[facing=south,occupied=false,part=head]" {
		t.Errorf("bed = %s and %s", w.at(-3, 1, 0), w.at(-3, 1, 1))
	}

	// A second door beside the first hinges on the far side.
	w.place(t, "oak_door", click{x: 3, z: 1, face: Up, yaw: lookEast})

	if got := w.at(3, 1, 1); got != "minecraft:oak_door[facing=east,half=lower,hinge=right,open=false,powered=false]" {
		t.Errorf("door beside a door = %s", got)
	}

	// Neither half may end up inside a block.
	w.set(5, 2, 0, "stone")

	if w.place(t, "oak_door", click{x: 5, face: Up}) {
		t.Error("a door was placed under a block")
	}

	w.set(-5, 0, 0, "grass_block")
	w.place(t, "sunflower", click{x: -5, face: Up})

	if w.at(-5, 1, 0) != "minecraft:sunflower[half=lower]" || w.at(-5, 2, 0) != "minecraft:sunflower[half=upper]" {
		t.Errorf("sunflower = %s and %s", w.at(-5, 1, 0), w.at(-5, 2, 0))
	}
}

func TestLinkedPart(t *testing.T) {
	if d, ok := LinkedPart(MustParse("oak_door[half=upper]")); !ok || d != Down {
		t.Error("the upper half of a door links to the block below")
	}

	if d, ok := LinkedPart(MustParse("red_bed[part=head,facing=east]")); !ok || d != West {
		t.Error("the head of an east facing bed links to the block to its west")
	}

	if _, ok := LinkedPart(MustParse("stone")); ok {
		t.Error("stone is a single block")
	}
}

func TestPlacementSupport(t *testing.T) {
	w := pillarWorld()

	refused := []struct {
		item  string
		click click
		why   string
	}{
		{"torch", click{y: 5, face: Up}, "in mid air"},
		{"poppy", click{y: 1, face: Up}, "on stone"},
		{"oak_sapling", click{x: 3, face: Up}, "on stone"},
		{"cactus", click{x: 3, face: Up}, "on stone"},
		{"wheat_seeds", click{x: 3, face: Up}, "on stone"},
		{"sugar_cane", click{x: 3, face: Up}, "on stone"},
		{"ladder", click{x: 3, face: Up, yaw: lookSouth, pitch: 60}, "without a wall"},
		{"vine", click{x: 3, face: Up, yaw: lookSouth, pitch: 60}, "without a wall"},
	}

	for _, c := range refused {
		if w.place(t, c.item, c.click) {
			t.Errorf("%s was placed %s", c.item, c.why)
		}
	}

	w.set(3, 0, 0, "grass_block")
	w.set(4, 0, 0, "farmland")
	w.set(5, 0, 0, "sand")
	w.set(6, 0, 0, "oak_leaves")
	w.set(7, 0, 0, "oak_fence")

	allowed := []struct {
		item  string
		click click
	}{
		{"poppy", click{x: 3, face: Up}},
		{"wheat_seeds", click{x: 4, face: Up}},
		{"cactus", click{x: 5, face: Up}},
		{"dead_bush", click{x: 5, z: 3, face: Up}},
		{"torch", click{x: 7, face: Up, pitch: 60}},
		{"white_carpet", click{x: 6, face: Up}},
	}

	w.set(5, 0, 3, "sand")

	for _, c := range allowed {
		if !w.place(t, c.item, c.click) {
			t.Errorf("%s was refused", c.item)
		}
	}

	// Nothing rests on leaves, and sugar cane needs water beside its sand.
	if w.place(t, "torch", click{x: 6, z: 1, face: Up, pitch: 60}) == false {
		t.Error("a torch was refused on stone")
	}

	w.set(6, 0, 2, "oak_leaves")

	if w.place(t, "torch", click{x: 6, z: 2, face: Up, pitch: 60}) {
		t.Error("a torch was placed on leaves")
	}

	w.set(-3, 0, 0, "sand")

	if w.place(t, "sugar_cane", click{x: -3, face: Up}) {
		t.Error("sugar cane was placed away from water")
	}

	w.set(-4, 0, 0, "water")

	if !w.place(t, "sugar_cane", click{x: -3, face: Up}) {
		t.Error("sugar cane was refused beside water")
	}
}

func TestItemsAndEntities(t *testing.T) {
	if _, ok := ForItem("minecraft:diamond"); ok {
		t.Error("a diamond is not a block item")
	}

	if b, _ := ForItem("minecraft:redstone"); b == nil || b.Name != "minecraft:redstone_wire" {
		t.Error("redstone places redstone wire")
	}

	if typ, ok := EntityType(MustParse("chest")); !ok || typ != "minecraft:chest" {
		t.Errorf("chest block entity = %q, %v", typ, ok)
	}

	if _, ok := EntityType(MustParse("stone")); ok {
		t.Error("stone has no block entity")
	}

	if !IsReplaceable(MustParse("short_grass")) || IsReplaceable(MustParse("stone")) || !IsSolid(MustParse("stone")) {
		t.Error("unexpected replaceable or solid flags")
	}
}
