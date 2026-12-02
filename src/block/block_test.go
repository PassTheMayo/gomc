package block

import "testing"

// Expected values were computed from the 26.3 server jar's block registration
// order and cross-checked against the published 26.1 state table.
func TestKnownStateIDs(t *testing.T) {
	cases := map[string]StateID{
		"minecraft:air":                      0,
		"minecraft:stone":                    1,
		"minecraft:grass_block[snowy=false]": 9,
		"minecraft:dirt":                     10,
	}

	for spec, want := range cases {
		got, err := Parse(spec)

		if err != nil {
			t.Fatalf("Parse(%q): %v", spec, err)
		}

		if got != want {
			t.Errorf("Parse(%q) = %d, want %d", spec, got, want)
		}
	}

	if StateCount() != 35723 {
		t.Errorf("StateCount() = %d, want 35723", StateCount())
	}
}

func TestStateRoundTrip(t *testing.T) {
	for s := StateID(0); int(s) < StateCount(); s += 97 {
		parsed, err := Parse(s.String())

		if err != nil {
			t.Fatalf("Parse(%q): %v", s.String(), err)
		}

		if parsed != s {
			t.Fatalf("Parse(%q) = %d, want %d", s.String(), parsed, s)
		}
	}
}

func TestBehavior(t *testing.T) {
	water := MustParse("water")
	leaves := MustParse("oak_leaves[waterlogged=true]")

	if !HasFluid(water) || !BlocksMotion(water) || LightOpacity(water) != 1 {
		t.Error("water should be a motion blocking fluid with opacity 1")
	}

	if !HasFluid(leaves) {
		t.Error("waterlogged leaves should contain a fluid")
	}

	if !IsAir(MustParse("cave_air")) || BlocksMotion(MustParse("short_grass")) {
		t.Error("air and plants should not block motion")
	}

	if LightOpacity(MustParse("stone")) != 15 {
		t.Error("stone should be opaque")
	}
}

func TestPickItem(t *testing.T) {
	cases := map[string]string{
		"stone":                              "minecraft:stone",
		"wheat[age=7]":                       "minecraft:wheat_seeds",
		"redstone_wire":                      "minecraft:redstone",
		"wall_torch[facing=north]":           "minecraft:torch",
		"oak_wall_hanging_sign":              "minecraft:oak_hanging_sign",
		"white_wall_banner":                  "minecraft:white_banner",
		"tube_coral_wall_fan":                "minecraft:tube_coral_fan",
		"skeleton_wall_skull":                "minecraft:skeleton_skull",
		"water_cauldron[level=2]":            "minecraft:cauldron",
		"potted_azalea_bush":                 "minecraft:azalea",
		"potted_bamboo":                      "minecraft:bamboo",
		"flower_pot":                         "minecraft:flower_pot",
		"white_candle_cake":                  "minecraft:cake",
		"piston_head[type=sticky,facing=up]": "minecraft:sticky_piston",
		"piston_head[type=normal,facing=up]": "minecraft:piston",
		"attached_melon_stem[facing=east]":   "minecraft:melon_seeds",
		"cave_vines_plant[berries=true]":     "minecraft:glow_berries",
		"oak_door[half=upper,facing=north]":  "minecraft:oak_door",
	}

	for spec, want := range cases {
		if got, ok := PickItem(MustParse(spec)); !ok || got != want {
			t.Errorf("PickItem(%s) = %q, %v, want %q", spec, got, ok, want)
		}
	}

	// Exactly the blocks vanilla gives no item for.
	none := map[string]bool{
		"minecraft:air": true, "minecraft:void_air": true, "minecraft:cave_air": true,
		"minecraft:water": true, "minecraft:lava": true, "minecraft:bubble_column": true,
		"minecraft:fire": true, "minecraft:soul_fire": true, "minecraft:moving_piston": true,
		"minecraft:nether_portal": true, "minecraft:end_portal": true, "minecraft:end_gateway": true,
		"minecraft:frosted_ice": true,
	}

	for _, name := range Names() {
		b, _ := ByName(name)

		if _, ok := PickItem(b.DefaultState); ok == none[name] {
			t.Errorf("PickItem(%s) found an item: %v", name, ok)
		}
	}
}

// Each hook comes from the first matching behavior that defines it, and
// blocks without one use the default.
func TestBehaviorResolution(t *testing.T) {
	saved := behaviors
	defer func() {
		behaviors = saved
		resolveHooks()
	}()

	behaviors = []behavior{
		{match: named("stone"), pickItem: func(*Block, StateID) string { return "first" }},
		{match: named("stone", "dirt"), pickItem: func(*Block, StateID) string { return "second" }},
	}
	resolveHooks()

	cases := map[string]string{"stone": "first", "dirt": "second", "oak_planks": "minecraft:oak_planks"}

	for name, want := range cases {
		if got, _ := PickItem(MustParse(name)); got != want {
			t.Errorf("%s picks as %q, want %q", name, got, want)
		}
	}
}

func TestHarvestAndFriction(t *testing.T) {
	if !RequiresCorrectTool(MustParse("stone")) || !RequiresCorrectTool(MustParse("iron_ore")) || RequiresCorrectTool(MustParse("dirt")) {
		t.Error("stone and ores need the correct tool; dirt doesn't")
	}

	for name := range slipperyBlocks {
		if _, ok := ByName(name); !ok {
			t.Errorf("slippery block %s doesn't exist", name)
		}
	}

	if Friction(MustParse("ice")) != 0.98 || Friction(MustParse("stone")) != defaultFriction {
		t.Error("ice must be slippery and stone not")
	}
}

// Cushioning blocks soften falls like vanilla's fallOn.
func TestFallOn(t *testing.T) {
	cases := []struct {
		state      string
		sneaking   bool
		distance   float64
		multiplier float32
		damage     string
	}{
		{"stone", false, 10, 1, "minecraft:fall"},
		{"hay_block", false, 10, 0.2, "minecraft:fall"},
		{"honey_block", false, 10, 0.2, "minecraft:fall"},
		{"red_bed[part=foot]", false, 5, 1, "minecraft:fall"},
		{"shelf_mushroom", false, 5, 1, "minecraft:fall"},
		{"straw_bed", false, 10, 1, "minecraft:fall"},
		{"slime_block", false, 10, 0, "minecraft:fall"},
		{"slime_block", true, 10, 1, "minecraft:fall"},
		{"powder_snow", false, 10, 0, "minecraft:fall"},
		{"pointed_dripstone[vertical_direction=up,thickness=tip]", false, 12.5, 2, "minecraft:stalagmite"},
		{"pointed_dripstone[vertical_direction=down,thickness=tip]", false, 10, 1, "minecraft:fall"},
	}

	for _, c := range cases {
		got := FallOn(MustParse(c.state), 10, c.sneaking)

		if got.Distance != c.distance || got.Multiplier != c.multiplier || got.DamageType != c.damage {
			t.Errorf("landing on %s (sneaking %v) gives %+v", c.state, c.sneaking, got)
		}
	}
}
