package damage

import (
	"testing"

	"main/src/item"
	"main/src/nbt"
	"main/src/registry"
	"main/src/text"
)

var customName = registry.MustGet(registry.DataComponentType).MustID("minecraft:custom_name")

func TestDeathMessages(t *testing.T) {
	steve := text.Text("Steve")

	for _, c := range []struct {
		name string
		hits []entry
		want string
	}{
		{"no damage", nil, "death.attack.generic"},
		{"the void", []entry{{source: Of(OutOfWorld)}}, "death.attack.outOfWorld"},
		{"starving", []entry{{source: Of(Starve)}}, "death.attack.starve"},
		{"a short fall", []entry{{source: Of(Fall), fallDistance: 5}}, "death.attack.fall"},
		{"a long fall", []entry{{source: Of(Fall), fallDistance: 12}}, "death.fell.accident.generic"},
		{"a fall off a ladder", []entry{{source: Of(Fall), damage: 9, fallLocation: FallLadder, fallDistance: 12}}, "death.fell.accident.ladder"},
		{"a fall after starving", []entry{{source: Of(Starve)}, {source: Of(Fall), fallDistance: 12}}, "death.fell.killer"},
		{"starving after a fall", []entry{{source: Of(Fall), fallDistance: 12}, {source: Of(Starve)}}, "death.attack.starve"},
	} {
		var tracker CombatTracker

		for _, hit := range c.hits {
			tracker.Record(hit.source, hit.damage, hit.fallLocation, hit.fallDistance, 0)
		}

		msg := tracker.DeathMessage(steve, nil)

		if msg.Translate != c.want || len(msg.With) != 1 || msg.With[0].Text != "Steve" {
			t.Errorf("death by %s: got %+v, want %s", c.name, msg, c.want)
		}
	}
}

// Deaths at the hands of other players name them, and their weapon if they
// renamed it.
func TestPlayerKillMessages(t *testing.T) {
	steve := text.Text("Steve")
	alex := &Entity{ID: 1, Name: text.Text("Alex"), Living: true, Player: true}
	excalibur := item.Stack{Count: 1, Item: 1, Components: []item.Component{{Type: customName, Data: nbt.Append(nil, text.Text("Excalibur").NBT())}}}
	armed := &Entity{ID: 1, Name: text.Text("Alex"), Living: true, Player: true, Weapon: excalibur}
	other := &Entity{ID: 2, Name: text.Text("Bob"), Living: true, Player: true}

	for _, c := range []struct {
		name       string
		hits       []entry
		killCredit *Entity
		want       string
		with       []string
	}{
		{"a hit", []entry{{source: Attack(PlayerAttack, alex)}}, alex, "death.attack.player", []string{"Steve", "Alex"}},
		{"a hit with a renamed weapon", []entry{{source: Attack(PlayerAttack, armed)}}, armed, "death.attack.player.item", []string{"Steve", "Alex", ""}},
		{"the void while fighting", []entry{{source: Of(OutOfWorld)}}, alex, "death.attack.outOfWorld.player", []string{"Steve", "Alex"}},
		{"a fall after a hit", []entry{{source: Attack(PlayerAttack, alex)}, {source: Of(Fall), fallDistance: 12}}, alex, "death.fell.assist", []string{"Steve", "Alex"}},
		{"a hit after a fall", []entry{{source: Of(Fall), fallDistance: 12}, {source: Attack(PlayerAttack, alex)}}, alex, "death.attack.player", []string{"Steve", "Alex"}},
		{"a fall after hits by two players", []entry{{source: Attack(PlayerAttack, other)}, {source: Attack(PlayerAttack, alex), fallDistance: 12}, {source: Of(Fall), fallDistance: 12}}, alex, "death.fell.assist", []string{"Steve", "Alex"}},
	} {
		var tracker CombatTracker

		for _, hit := range c.hits {
			tracker.Record(hit.source, hit.damage, hit.fallLocation, hit.fallDistance, 0)
		}

		msg := tracker.DeathMessage(steve, c.killCredit)

		if msg.Translate != c.want || len(msg.With) != len(c.with) {
			t.Errorf("death by %s: got %+v, want %s", c.name, msg, c.want)
			continue
		}

		for i, want := range c.with {
			if want != "" && msg.With[i].Text != want {
				t.Errorf("death by %s: argument %d is %+v, want %s", c.name, i, msg.With[i], want)
			}
		}
	}
}

// The history is forgotten after five seconds without damage, or fifteen
// after a living attacker's, and on death.
func TestCombatTrackerReset(t *testing.T) {
	var tracker CombatTracker
	tracker.Record(Of(Fall), 4, "", 7, 100)
	tracker.Recheck(200, true)

	if len(tracker.entries) != 1 {
		t.Fatal("the history was forgotten too early")
	}

	tracker.Recheck(201, true)

	if len(tracker.entries) != 0 {
		t.Fatal("the history was kept after 100 ticks without damage")
	}

	tracker.Record(Of(Fall), 4, "", 7, 300)
	tracker.Recheck(300, false)

	if len(tracker.entries) != 0 {
		t.Fatal("the history was kept after death")
	}

	tracker.Record(Attack(PlayerAttack, &Entity{Living: true, Player: true}), 4, "", 0, 400)
	tracker.Recheck(700, true)

	if len(tracker.entries) != 1 {
		t.Fatal("a fight was forgotten within 300 ticks")
	}

	tracker.Recheck(701, true)

	if len(tracker.entries) != 0 || tracker.inCombat {
		t.Fatal("a fight was kept after 300 ticks without damage")
	}
}

func TestDamageTypes(t *testing.T) {
	if !OutOfWorld.Is(TagBypassesInvulnerability) || Fall.Is(TagBypassesInvulnerability) {
		t.Error("only the void should bypass invulnerability")
	}

	if Fall.DeathMessage != DeathMessageFallVariants || Starve.Effects != "hurt" || Fall.Exhaustion != 0 {
		t.Errorf("unexpected fall or starve data %+v %+v", Fall, Starve)
	}

	if drown, ok := ByName("minecraft:drown"); !ok || drown.Effects != "drowning" {
		t.Errorf("drowning damage loaded as %+v", drown)
	}
}
