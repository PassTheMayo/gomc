package server

import (
	"testing"

	"main/src/difficulty"
	"main/src/packet"
)

func TestDifficulty(t *testing.T) {
	conf := testConfig(t.TempDir())
	conf.GameMode = "survival"
	conf.Operators = operators("alice")
	srv, addr := startServer(t, conf)

	a, _ := joinLoaded(t, addr, "Alice")
	b := dial(t, addr)
	b.login("Bob")

	if d := waitFor[*packet.ChangeDifficultyUpdate](b, nil); d.Difficulty != int32(difficulty.Normal) || d.Locked {
		t.Fatalf("joined with difficulty %+v", d)
	}

	a.send(&packet.ChatCommand{Command: "difficulty"})

	if q := waitFor[*packet.SystemChat](a, isSystemChat("commands.difficulty.query")).Content; q.With[0].Translate != "options.difficulty.normal" {
		t.Fatalf("query replied %+v", q)
	}

	a.send(&packet.ChatCommand{Command: "difficulty hard"})
	waitFor[*packet.SystemChat](a, isSystemChat("commands.difficulty.success"))

	if d := waitFor[*packet.ChangeDifficultyUpdate](b, nil); d.Difficulty != int32(difficulty.Hard) {
		t.Fatalf("Bob was told difficulty %+v", d)
	}

	a.send(&packet.ChatCommand{Command: "difficulty hard"})
	waitFor[*packet.SystemChat](a, isSystemChat("commands.difficulty.failure"))

	// Operators change and lock the difficulty from their options screen;
	// others can't, and a locked difficulty only changes by command.
	b.send(&packet.ChangeDifficulty{Difficulty: int32(difficulty.Easy)})
	a.send(&packet.ChangeDifficulty{Difficulty: int32(difficulty.Peaceful)})

	if d := waitFor[*packet.ChangeDifficultyUpdate](b, nil); d.Difficulty != int32(difficulty.Peaceful) {
		t.Fatalf("Bob was told difficulty %+v", d)
	}

	a.send(&packet.LockDifficulty{Locked: true})

	if d := waitFor[*packet.ChangeDifficultyUpdate](b, nil); !d.Locked {
		t.Fatalf("locking sent %+v", d)
	}

	a.send(&packet.ChangeDifficulty{Difficulty: int32(difficulty.Hard)})
	a.send(&packet.ChatCommand{Command: "difficulty easy"})

	if d := waitFor[*packet.ChangeDifficultyUpdate](b, nil); d.Difficulty != int32(difficulty.Easy) || !d.Locked {
		t.Fatalf("after a locked change and a command, Bob was told %+v", d)
	}

	// On peaceful, the hurt and hungry heal and get fed.
	a.send(&packet.ChatCommand{Command: "difficulty peaceful"})
	waitFor[*packet.SystemChat](a, isSystemChat("commands.difficulty.success"))

	alice := srv.playerByName("Alice")
	alice.mu.Lock()
	alice.health.Current, alice.food.Level = 10, 10
	alice.mu.Unlock()

	waitFor[*packet.SetHealth](a, func(p *packet.SetHealth) bool { return p.Health > 10 && p.Food > 10 })
}

// Hardcore worlds are hard, show their hearts, and turn players who die
// into spectators, which they stay when they come back.
func TestHardcore(t *testing.T) {
	dir := t.TempDir()
	conf := testConfig(dir)
	conf.GameMode = "survival"
	conf.Hardcore = true
	srv, addr := startServer(t, conf)

	a := dial(t, addr)

	if login := a.login("Alice"); !login.Hardcore || login.Spawn.GameMode != packet.GameModeSurvival {
		t.Fatalf("joined a hardcore world with %+v", login)
	}

	waitFor[*packet.PlayerPosition](a, nil)

	if d := waitFor[*packet.ChangeDifficultyUpdate](a, nil); d.Difficulty != int32(difficulty.Hard) {
		t.Fatalf("hardcore difficulty %+v", d)
	}

	a.waitForNearbyChunks()
	a.send(&packet.PlayerLoaded{})

	a.fallOnto(a.pos, 30)
	waitFor[*packet.PlayerCombatKill](a, nil)

	a.send(&packet.ClientCommand{Action: packet.ClientCommandRespawn})

	if event := waitFor[*packet.GameEvent](a, func(p *packet.GameEvent) bool { return p.Event == packet.GameEventChangeGameMode }); event.Value != float32(packet.GameModeSpectator) {
		t.Fatalf("respawned in game mode %v", event.Value)
	}

	a.conn.Close()
	stopWhenEmpty(t, srv)

	_, addr = startServer(t, conf)
	a = dial(t, addr)

	if login := a.login("Alice"); login.Spawn.GameMode != packet.GameModeSpectator || login.Spawn.PreviousGameMode != packet.GameModeSurvival {
		t.Fatalf("came back with %+v", login.Spawn)
	}
}
