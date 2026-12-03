package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"main/src/packet"
)

func TestIdleTimeout(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "config.yml")

	if err := os.WriteFile(file, []byte("player_idle_timeout: 0 # minutes\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	conf := testConfig(dir)

	if err := conf.ReadFile(file); err != nil {
		t.Fatal(err)
	}

	conf.Operators = operators("alice")
	srv, addr := startServer(t, conf)

	a := dial(t, addr)
	a.login("Alice")

	// The command changes the timeout and saves it.
	a.send(&packet.ChatCommand{Command: "setidletimeout 5"})

	if reply := waitFor[*packet.SystemChat](a, isSystemChat("commands.setidletimeout.success")).Content; reply.With[0].Text != "5" {
		t.Fatalf("/setidletimeout replied %+v", reply)
	}

	if data, err := os.ReadFile(file); err != nil || !strings.Contains(string(data), "player_idle_timeout: 5 # minutes") {
		t.Fatalf("configuration file is %q (%v)", data, err)
	}

	// Moving counts as activity; standing still for longer than the timeout
	// gets a player kicked.
	b := dial(t, addr)
	b.login("Bob")
	waitFor[*packet.PlayerPosition](b, nil)

	bob := srv.playerByName("Bob")
	bob.markActive(time.Now().Add(-4 * time.Minute))
	b.send(&packet.MovePlayerPos{X: b.pos[0] + 0.5, Y: b.pos[1], Z: b.pos[2]})
	waitUntil(t, func() bool { return time.Since(time.UnixMilli(bob.lastAction.Load())) < time.Minute })

	bob.markActive(time.Now().Add(-6 * time.Minute))

	if reason := waitFor[*packet.Disconnect](b, nil).Reason; reason.Translate != "multiplayer.disconnect.idling" {
		t.Fatalf("Bob was kicked with %+v", reason)
	}

	a.send(&packet.ChatCommand{Command: "setidletimeout 0"})
	waitFor[*packet.SystemChat](a, isSystemChat("commands.setidletimeout.success.disabled"))
}
