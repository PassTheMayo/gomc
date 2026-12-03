package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"main/src/packet"
	"main/src/uuid"
)

func TestWhitelist(t *testing.T) {
	dir := t.TempDir()
	conf := fileConfig(t, dir)
	conf.Operators = operators("Olivia")
	conf.EnforceWhitelist = true
	srv, addr := startServer(t, conf)
	src := &recordingSource{}

	a := dial(t, addr)
	a.login("Alice")
	waitJoined(t, srv, "Alice")

	// Turning the whitelist on kicks unlisted players, as it is enforced.
	src.expect(t, srv, "whitelist on", "commands.whitelist.enabled")

	if d := waitFor[*packet.Disconnect](a, nil); d.Reason.Translate != "multiplayer.disconnect.not_whitelisted" {
		t.Fatalf("Alice was kicked with %+v", d.Reason)
	}

	if data, err := os.ReadFile(filepath.Join(dir, "config.yml")); err != nil || !strings.Contains(string(data), "white_list: true") {
		t.Fatalf("the setting wasn't saved: %q, %v", data, err)
	}

	src.expect(t, srv, "whitelist on", "commands.whitelist.alreadyOn")
	src.expect(t, srv, "whitelist list", "commands.whitelist.none")

	if reason := dial(t, addr).refusedLogin("Bob"); reason.Translate != "multiplayer.disconnect.not_whitelisted" {
		t.Fatalf("an unlisted player was refused with %+v", reason)
	}

	// Operators may join without being listed.
	olivia := dial(t, addr)
	olivia.login("Olivia")

	src.expect(t, srv, "whitelist add Bob", "commands.whitelist.add.success")
	src.expect(t, srv, "whitelist add bob", "commands.whitelist.add.failed")

	if list := src.expect(t, srv, "whitelist list", "commands.whitelist.list")[0]; list.With[0].Text != "1" || list.With[1].Text != "Bob" {
		t.Fatalf("the whitelist showed %+v", list)
	}

	data, err := os.ReadFile(filepath.Join(dir, "whitelist.json"))

	if err != nil || !strings.Contains(string(data), `"uuid": "`+uuid.OfflinePlayer("Bob").String()+`"`) {
		t.Fatalf("whitelist.json is %s, %v", data, err)
	}

	b := dial(t, addr)
	b.login("Bob")
	waitJoined(t, srv, "Bob", "Olivia")

	// Removing a player kicks it. Like vanilla, that kicks unlisted
	// operators too, though they may join again.
	src.expect(t, srv, "whitelist remove BOB", "commands.whitelist.remove.success")

	for _, c := range []*testClient{b, olivia} {
		if d := waitFor[*packet.Disconnect](c, nil); d.Reason.Translate != "multiplayer.disconnect.not_whitelisted" {
			t.Fatalf("a removed player was kicked with %+v", d.Reason)
		}
	}

	src.expect(t, srv, "whitelist remove Bob", "commands.whitelist.remove.failed")

	// Reloading picks up changes to the file.
	carol := `[{"uuid": "` + uuid.OfflinePlayer("Carol").String() + `", "name": "Carol"}]`

	if err = os.WriteFile(filepath.Join(dir, "whitelist.json"), []byte(carol), 0o644); err != nil {
		t.Fatal(err)
	}

	src.expect(t, srv, "whitelist reload", "commands.whitelist.reloaded")
	dial(t, addr).login("Carol")

	src.expect(t, srv, "whitelist off", "commands.whitelist.disabled")
	src.expect(t, srv, "whitelist off", "commands.whitelist.alreadyOff")
	dial(t, addr).login("Bob")
}

// Without enforce_whitelist, turning the whitelist on leaves unlisted
// players online.
func TestWhitelistNotEnforced(t *testing.T) {
	srv, addr := startServer(t, testConfig(t.TempDir()))
	src := &recordingSource{}

	a := dial(t, addr)
	a.login("Alice")

	src.expect(t, srv, "whitelist on", "commands.whitelist.enabled")
	a.send(&packet.ChatCommand{Command: "list"})
	waitFor[*packet.SystemChat](a, isSystemChat("commands.list.players"))
}
