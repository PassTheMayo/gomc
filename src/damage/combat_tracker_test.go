package damage

import (
	"testing"

	"main/src/text"
)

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

		msg := tracker.DeathMessage(steve)

		if msg.Translate != c.want || len(msg.With) != 1 || msg.With[0].Text != "Steve" {
			t.Errorf("death by %s: got %+v, want %s", c.name, msg, c.want)
		}
	}
}

// The history is forgotten after five seconds without damage, and on death.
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
