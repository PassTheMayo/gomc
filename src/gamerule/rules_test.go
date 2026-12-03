package gamerule

import "testing"

func TestDefaultsAndFormatting(t *testing.T) {
	r := New()

	if len(All()) != 58 {
		t.Fatalf("got %d rules, want the 58 vanilla rules without experiments", len(All()))
	}

	if r.Bool(KeepInventory) || !r.Bool(AdvanceTime) || r.Get(RandomTickSpeed) != 3 || r.Get(RespawnRadius) != 10 {
		t.Fatal("rules don't start at vanilla's defaults")
	}

	if s := r.String(PvP); s != "true" {
		t.Fatalf("pvp formatted as %q", s)
	}

	if s := r.String(MaxEntityCramming); s != "24" {
		t.Fatalf("max_entity_cramming formatted as %q", s)
	}
}

func TestByName(t *testing.T) {
	for _, id := range []string{"keep_inventory", "minecraft:keep_inventory"} {
		if rule, ok := ByName(id); !ok || rule != KeepInventory {
			t.Errorf("ByName(%q) = %v, %v", id, rule, ok)
		}
	}

	for _, id := range []string{"keepInventory", "max_minecart_speed", "other:keep_inventory"} {
		if _, ok := ByName(id); ok {
			t.Errorf("ByName(%q) found a rule", id)
		}
	}
}

func TestParse(t *testing.T) {
	cases := []struct {
		rule *Rule
		in   string
		want int32
		ok   bool
	}{
		{KeepInventory, "true", 1, true},
		{KeepInventory, "false", 0, true},
		{KeepInventory, "1", 0, false},
		{KeepInventory, "True", 0, false},
		{RandomTickSpeed, "100", 100, true},
		{RandomTickSpeed, "-5", -5, true},
		{RandomTickSpeed, "1.5", 0, false},
		{RandomTickSpeed, "99999999999", 0, false},
	}

	for _, c := range cases {
		if got, ok := c.rule.Parse(c.in); ok != c.ok || (ok && got != c.want) {
			t.Errorf("%s.Parse(%q) = %d, %v", c.rule.Name, c.in, got, ok)
		}
	}
}

func TestSaveAndLoad(t *testing.T) {
	r := New()

	if !r.Set(KeepInventory, 1) || r.Set(KeepInventory, 1) {
		t.Fatal("Set must report whether the value changed")
	}

	r.Set(RandomTickSpeed, 20)
	saved := r.Save()

	if saved["keep_inventory"] != "true" || saved["random_tick_speed"] != "20" || len(saved) != len(All()) {
		t.Fatalf("saved %v", saved)
	}

	loaded := New()
	loaded.Load(map[string]string{"keep_inventory": "true", "random_tick_speed": "20", "removed_rule": "true", "pvp": "maybe"})

	if !loaded.Bool(KeepInventory) || loaded.Get(RandomTickSpeed) != 20 || !loaded.Bool(PvP) {
		t.Fatal("loading didn't restore the saved values and keep the rest")
	}
}
