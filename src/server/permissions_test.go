package server

import (
	"bytes"
	"strings"
	"sync"
	"testing"

	"main/src/config"
	"main/src/packet"
	"main/src/text"
)

// isSystemChat matches a system message with a translation key.
func isSystemChat(key string) func(*packet.SystemChat) bool {
	return func(p *packet.SystemChat) bool { return p.Content.Translate == key }
}

// syncBuffer is a buffer the server can log to while a test reads it.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.String()
}

// Operators get the commands of their permission level and learn it, and
// other operators see what they did.
func TestPermissionLevels(t *testing.T) {
	conf := testConfig(t.TempDir())
	conf.Operators = []config.Operator{{Name: "Alice"}, {Name: "Bob", Level: 1}}
	conf.OpPermissionLevel = 3
	_, addr := startServer(t, conf)

	tree := func(c *testClient, level int8) *packet.Commands {
		t.Helper()

		waitFor[*packet.EntityEvent](c, func(p *packet.EntityEvent) bool {
			return p.EntityID == c.entityID && p.Event == packet.EntityEventPermissionLevel+level
		})

		return waitFor[*packet.Commands](c, nil)
	}

	a := dial(t, addr)
	a.login("Alice")
	aliceTree := tree(a, 3)

	b := dial(t, addr)
	b.login("Bob")
	bobTree := tree(b, 1)

	c := dial(t, addr)
	c.login("Carol")
	carolTree := tree(c, 0)

	for _, want := range []struct {
		tree    *packet.Commands
		command string
		visible bool
	}{
		{aliceTree, "tick", true},
		{aliceTree, "stop", false},
		{aliceTree, "gamemode", true},
		{bobTree, "gamemode", false},
		{bobTree, "list", true},
		{carolTree, "list", true},
		{carolTree, "difficulty", false},
	} {
		if _, ok := rootCommand(want.tree, want.command); ok != want.visible {
			t.Errorf("/%s visible = %v, want %v", want.command, ok, want.visible)
		}
	}

	// Bob, an operator, sees what Alice did in gray italics; Carol doesn't.
	a.send(&packet.ChatCommand{Command: "gamemode survival"})
	waitFor[*packet.SystemChat](a, isSystemChat("commands.gamemode.success.self"))

	informed := waitFor[*packet.SystemChat](b, isSystemChat("chat.type.admin")).Content

	if informed.With[0].Text != "Alice" || informed.With[1].Translate != "commands.gamemode.success.self" || !informed.Italic || informed.Color != text.Gray {
		t.Fatalf("Bob was told %+v", informed)
	}

	// The game mode switcher works like the command, for gamemasters only.
	b.send(&packet.ChangeGameMode{GameMode: packet.GameModeSpectator})
	a.send(&packet.ChangeGameMode{GameMode: packet.GameModeSpectator})

	if event := waitFor[*packet.GameEvent](a, func(p *packet.GameEvent) bool { return p.Event == packet.GameEventChangeGameMode }); event.Value != float32(packet.GameModeSpectator) {
		t.Fatalf("the switcher put Alice in game mode %v", event.Value)
	}

	waitFor[*packet.SystemChat](a, isSystemChat("commands.gamemode.success.self"))

	// Bob's own switch was ignored, so the next thing he hears about is
	// Alice's, from the admin broadcast.
	if next := waitFor[*packet.SystemChat](b, isSystemChat("chat.type.admin")).Content; next.With[0].Text != "Alice" {
		t.Fatalf("Bob was told %+v", next)
	}

	c.send(&packet.ChatCommand{Command: "gamemode creative"})
	waitFor[*packet.SystemChat](c, isSystemChat("command.unknown.command"))
}

// The console runs commands as the server, sees replies in the log in
// English, and operators are told what it did.
func TestConsoleCommands(t *testing.T) {
	var log syncBuffer

	conf := testConfig(t.TempDir())
	conf.Operators = operators("alice")
	srv, addr := startServerLogging(t, conf, &log)

	a := dial(t, addr)
	a.login("Alice")
	waitFor[*packet.Commands](a, nil)

	waitJoined(t, srv, "Alice")

	srv.RunConsoleCommand("/list")
	srv.RunConsoleCommand("gamemode spectator Alice")

	waitFor[*packet.SystemChat](a, isSystemChat("gameMode.changed"))

	informed := waitFor[*packet.SystemChat](a, isSystemChat("chat.type.admin")).Content

	if informed.With[0].Text != "Server" || informed.With[1].Translate != "commands.gamemode.success.other" {
		t.Fatalf("Alice was told %+v", informed)
	}

	waitUntil(t, func() bool {
		return strings.Contains(log.String(), "There are 1 of a max of 10 players online: Alice") &&
			strings.Contains(log.String(), "Set Alice's game mode to Spectator Mode")
	})

	srv.RunConsoleCommand("stop")

	select {
	case <-srv.Stopping():
	default:
		t.Fatal("/stop didn't ask the server to stop")
	}
}
