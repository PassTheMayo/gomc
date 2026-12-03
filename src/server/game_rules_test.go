package server

import (
	"testing"

	"main/src/gamerule"
	"main/src/packet"
	"main/src/text"
)

func TestGameRuleCommand(t *testing.T) {
	dir := t.TempDir()
	conf := testConfig(dir)
	conf.Operators = operators("alice")
	srv, addr := startServer(t, conf)

	a := dial(t, addr)
	a.login("Alice")

	// Rules are named with or without their namespace.
	a.send(&packet.ChatCommand{Command: "gamerule keep_inventory"})

	if q := waitFor[*packet.SystemChat](a, isSystemChat("commands.gamerule.query")).Content; q.With[0].Text != "keep_inventory" || q.With[1].Text != "false" {
		t.Fatalf("query replied %+v", q)
	}

	a.send(&packet.ChatCommand{Command: "gamerule minecraft:keep_inventory true"})

	if set := waitFor[*packet.SystemChat](a, isSystemChat("commands.gamerule.set")).Content; set.With[1].Text != "true" {
		t.Fatalf("setting replied %+v", set)
	}

	a.send(&packet.ChatCommand{Command: "gamerule keep_inventory true"})

	if same := waitFor[*packet.SystemChat](a, isSystemChat("commands.gamerule.not_set")).Content; same.Color != text.Red {
		t.Fatalf("setting the same value replied %+v", same)
	}

	a.send(&packet.ChatCommand{Command: "gamerule random_tick_speed 30"})
	waitFor[*packet.SystemChat](a, isSystemChat("commands.gamerule.set"))

	a.send(&packet.ChatCommand{Command: "gamerule random_tick_speed fast"})
	waitFor[*packet.SystemChat](a, isSystemChat("parsing.int.invalid"))

	if !srv.rules.Bool(gamerule.KeepInventory) || srv.rules.Get(gamerule.RandomTickSpeed) != 30 {
		t.Fatal("the server didn't record the rules")
	}

	// Rules clients act on themselves are sent to them.
	a.send(&packet.ChatCommand{Command: "gamerule immediate_respawn true"})

	if event := waitFor[*packet.GameEvent](a, func(p *packet.GameEvent) bool { return p.Event == packet.GameEventImmediateRespawn }); event.Value != 1 {
		t.Fatalf("immediate respawn event %+v", event)
	}

	a.send(&packet.ChatCommand{Command: "gamerule reduced_debug_info true"})
	waitFor[*packet.EntityEvent](a, isEntityEvent(a.entityID, packet.EntityEventReducedDebugInfo))

	// The game rule screen shows and changes every rule.
	a.send(&packet.ClientCommand{Action: packet.ClientCommandRequestGameRuleValues})
	values := waitFor[*packet.GameRuleValues](a, nil).Values

	if len(values) != len(gamerule.All()) {
		t.Fatalf("got %d game rule values", len(values))
	}

	for _, v := range values {
		if v.Rule == "minecraft:keep_inventory" && v.Value != "true" {
			t.Fatalf("keep_inventory shown as %q", v.Value)
		}
	}

	a.send(&packet.SetGameRule{Entries: []packet.GameRuleValue{{Rule: "minecraft:pvp", Value: "false"}, {Rule: "minecraft:no_such_rule", Value: "1"}}})
	waitUntil(t, func() bool { return !srv.rules.Bool(gamerule.PvP) })

	// Players who join later learn the rules from the login packet.
	b := dial(t, addr)

	if login := b.login("Bob"); login.ShowDeathScreen || !login.ReducedDebugInfo || login.LimitedCrafting {
		t.Fatalf("Bob joined with %+v", login)
	}

	// Others may not use the game rule screen.
	b.send(&packet.SetGameRule{Entries: []packet.GameRuleValue{{Rule: "minecraft:pvp", Value: "true"}}})
	b.send(&packet.ChatCommand{Command: "gamerule pvp true"})
	waitFor[*packet.SystemChat](b, isSystemChat("command.unknown.command"))

	if srv.rules.Bool(gamerule.PvP) {
		t.Fatal("a player who isn't an operator changed a rule")
	}

	// The rules are saved with the world.
	stopWhenEmpty(t, srv)
	srv, _ = startServer(t, conf)

	if !srv.rules.Bool(gamerule.KeepInventory) || srv.rules.Get(gamerule.RandomTickSpeed) != 30 || srv.rules.Bool(gamerule.PvP) {
		t.Fatal("the rules weren't restored when the world loaded again")
	}
}

// With advance_time off, the day stands still while game time goes on, and
// clients are told the clock is paused.
func TestAdvanceTime(t *testing.T) {
	conf := testConfig(t.TempDir())
	conf.Operators = operators("alice")
	_, addr := startServer(t, conf)

	a := dial(t, addr)
	a.login("Alice")
	a.send(&packet.ChatCommand{Command: "gamerule advance_time false"})

	paused := waitFor[*packet.SetTime](a, func(p *packet.SetTime) bool { return p.Clocks[0].Rate == 0 })
	later := waitFor[*packet.SetTime](a, func(p *packet.SetTime) bool { return p.GameTime > paused.GameTime })

	if later.Clocks[0].TotalTicks != paused.Clocks[0].TotalTicks || later.Clocks[0].Rate != 0 {
		t.Fatalf("the clock went from %+v to %+v", paused.Clocks[0], later.Clocks[0])
	}
}
