package server

import (
	"testing"

	"main/src/gamerule"
	"main/src/item"
	"main/src/packet"
	"main/src/registry"
)

// With keep_inventory, dead players keep their items and experience; with
// show_death_messages off, nobody is told how they died.
func TestDeathRules(t *testing.T) {
	conf := testConfig(t.TempDir())
	conf.GameMode = "survival"
	conf.Operators = operators("alice")
	srv, addr := startServer(t, conf)
	stone := registry.MustGet(registry.Item).MustID("minecraft:stone")

	srv.rules.Set(gamerule.KeepInventory, 1)
	srv.rules.Set(gamerule.ShowDeathMessages, 0)

	a, _ := joinLoaded(t, addr, "Alice")
	a.arm(item.Of(stone, 5))

	alice := srv.playerByName("Alice")
	alice.mu.Lock()
	alice.experience.Level = 5
	alice.mu.Unlock()

	a.fallOnto(a.pos, 30)

	if kill := waitFor[*packet.PlayerCombatKill](a, nil); kill.Message.Translate != "" || kill.Message.Text != "" {
		t.Fatalf("the death screen said %+v", kill.Message)
	}

	a.send(&packet.ClientCommand{Action: packet.ClientCommandRespawn})
	waitFor[*packet.Respawn](a, nil)

	alice.mu.Lock()
	held, level := alice.inventory.MainHand(), alice.experience.Level
	alice.mu.Unlock()

	if held.Item != stone || held.Count != 5 || level != 5 {
		t.Fatalf("respawned holding %+v at level %d", held, level)
	}
}

// Damage rules spare players their kind of damage, and with pvp off players
// can't hurt each other.
func TestDamageRules(t *testing.T) {
	conf := testConfig(t.TempDir())
	conf.GameMode = "survival"
	srv, addr := startServer(t, conf)

	srv.rules.Set(gamerule.FallDamage, 0)
	srv.rules.Set(gamerule.PvP, 0)

	a, _ := joinLoaded(t, addr, "Alice")
	b, bob := joinLoaded(t, addr, "Bob")

	a.fallOnto(a.pos, 30)
	b.stepEast(srv, "Bob")
	a.send(&packet.Attack{EntityID: bob})
	a.waitTicks(20)

	for _, name := range []string{"Alice", "Bob"} {
		if health := srv.playerByName(name).snapshot().Health; health != maxHealth {
			t.Fatalf("%s has %v health", name, health)
		}
	}
}

// Players come back in the game mode they left in, unless force_game_mode
// puts everyone in the configured one.
func TestSavedGameMode(t *testing.T) {
	conf := testConfig(t.TempDir())
	conf.GameMode = "survival"
	conf.Operators = operators("alice")
	srv, addr := startServer(t, conf)

	a := dial(t, addr)
	a.login("Alice")
	a.switchGameMode(packet.GameModeCreative)
	a.conn.Close()
	stopWhenEmpty(t, srv)

	srv, addr = startServer(t, conf)
	a = dial(t, addr)

	if login := a.login("Alice"); login.Spawn.GameMode != packet.GameModeCreative || login.Spawn.PreviousGameMode != packet.GameModeSurvival {
		t.Fatalf("came back with %+v", login.Spawn)
	}

	a.conn.Close()
	stopWhenEmpty(t, srv)

	conf.ForceGameMode = true
	_, addr = startServer(t, conf)

	if login := dial(t, addr).login("Alice"); login.Spawn.GameMode != packet.GameModeSurvival {
		t.Fatalf("force_game_mode let Alice join in game mode %d", login.Spawn.GameMode)
	}
}
