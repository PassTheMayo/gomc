package block

import "testing"

func TestSupport(t *testing.T) {
	type faces struct {
		full, center, rigid string
	}

	// Each string lists the faces that give a kind of support: d, u, n, s,
	// w and e.
	cases := map[string]faces{
		"stone":                                  {"dunswe", "dunswe", "dunswe"},
		"oak_slab[type=bottom]":                  {"d", "d", "d"},
		"oak_slab[type=top]":                     {"u", "u", "u"},
		"oak_slab[type=double]":                  {"dunswe", "dunswe", "dunswe"},
		"oak_fence":                              {"", "du", ""},
		"hopper":                                 {"", "d", "u"},
		"oak_leaves":                             {"", "", ""},
		"torch":                                  {"", "", ""},
		"snow[layers=1]":                         {"d", "d", "d"},
		"snow[layers=8]":                         {"dunswe", "dunswe", "dunswe"},
		"soul_sand":                              {"dunswe", "dunswe", "dunswe"},
		"farmland":                               {"d", "dnswe", "d"},
		"oak_stairs[half=bottom,facing=north]":   {"dn", "dn", "dn"},
		"scaffolding":                            {"u", "u", "u"},
		"oak_fence_gate[open=true]":              {"", "", ""},
		"oak_fence_gate[open=false,facing=east]": {"", "u", ""},
		"glass":                                  {"dunswe", "dunswe", "dunswe"},
		"oak_trapdoor[half=top,open=false]":      {"u", "u", "u"},
		"cobblestone_wall":                       {"", "du", ""},
		"chorus_flower":                          {"", "d", ""},
	}

	names := map[Direction]byte{Down: 'd', Up: 'u', North: 'n', South: 's', West: 'w', East: 'e'}

	for spec, want := range cases {
		s := MustParse(spec)

		for kind, expected := range map[Support]string{SupportFull: want.full, SupportCenter: want.center, SupportRigid: want.rigid} {
			got := ""

			for _, d := range []Direction{Down, Up, North, South, West, East} {
				if IsFaceSturdy(s, d, kind) {
					got += string(names[d])
				}
			}

			if got != expected {
				t.Errorf("%s gives support %d on %q, want %q", spec, kind, got, expected)
			}
		}
	}
}

func TestSolidity(t *testing.T) {
	cases := []struct {
		spec                           string
		collides, legacy, full, render bool
	}{
		{"stone", true, true, true, true},
		{"glass", true, true, true, false},
		{"oak_leaves", true, true, true, false},
		{"oak_slab[type=bottom]", true, true, false, false},
		{"oak_fence", true, true, false, false},
		{"oak_sign", false, true, false, false},
		{"torch", false, false, false, false},
		{"snow[layers=1]", false, false, false, false},
		{"snow[layers=4]", true, false, false, false},
		{"white_carpet", true, false, false, false},
		{"short_grass", false, false, false, false},
		{"scaffolding", true, false, false, false},
		{"soul_sand", true, true, false, true},
	}

	for _, c := range cases {
		s := MustParse(c.spec)

		if IsSolid(s) != c.collides || IsLegacySolid(s) != c.legacy || IsCollisionShapeFullBlock(s) != c.full || IsSolidRender(s) != c.render {
			t.Errorf("%s: collides %v, solid %v, full %v, solid render %v", c.spec, IsSolid(s), IsLegacySolid(s), IsCollisionShapeFullBlock(s), IsSolidRender(s))
		}
	}

	if BlocksMotion(MustParse("cobweb")) || !BlocksMotion(MustParse("oak_sign")) || !BlocksMotion(MustParse("kelp")) {
		t.Error("cobwebs don't block motion; signs and water plants do")
	}

	if shape := CollisionShape(MustParse("oak_fence[east=true,north=false,south=false,west=false]")); len(shape) != 1 || shape[0].MaxY != 1.5 || shape[0].MaxX != 1 {
		t.Errorf("a fence with an arm to the east collides with %v", shape)
	}

	if FluidState(MustParse("kelp")) != waterSource || FluidState(MustParse("stone")) != Air || FluidState(MustParse("oak_slab[waterlogged=true]")) != waterSource {
		t.Error("water plants and waterlogged blocks leave water behind")
	}
}
