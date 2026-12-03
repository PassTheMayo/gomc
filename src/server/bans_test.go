package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"main/src/config"
	"main/src/packet"
	"main/src/text"
	"main/src/userlist"
	"main/src/uuid"
	"main/src/version"
)

// fileConfig returns a test configuration read from a file in dir, so the
// lists kept beside it are saved there.
func fileConfig(t *testing.T, dir string) *config.Config {
	t.Helper()

	file := filepath.Join(dir, "config.yml")

	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	conf := testConfig(filepath.Join(dir, "world"))

	if err := conf.ReadFile(file); err != nil {
		t.Fatal(err)
	}

	return conf
}

// refusedLogin logs in and returns why the server refused the player.
func (c *testClient) refusedLogin(name string) text.Component {
	c.t.Helper()

	c.handshake(packet.IntentLogin, version.Protocol)
	c.send(&packet.LoginHello{Name: name, UUID: uuid.OfflinePlayer(name)})

	return c.loginRefusal()
}

// loginRefusal reads login packets until the server refuses the login.
func (c *testClient) loginRefusal() text.Component {
	c.t.Helper()

	for {
		switch p := c.next().(type) {
		case *packet.LoginCompression:
			c.conn.SetCompression(int(p.Threshold))
		case *packet.LoginFinished:
			c.t.Fatal("the server accepted the login")
		case *packet.LoginDisconnect:
			return p.Reason
		}
	}
}

func TestBans(t *testing.T) {
	dir := t.TempDir()
	srv, addr := startServer(t, fileConfig(t, dir))
	src := &recordingSource{}

	a := dial(t, addr)
	a.login("Alice")

	success := src.expect(t, srv, "ban Alice Griefing at spawn", "commands.ban.success")[0]

	if success.With[0].Text != "Alice" || success.With[1].Text != "Griefing at spawn" {
		t.Fatalf("ban reported %+v", success)
	}

	if d := waitFor[*packet.Disconnect](a, nil); d.Reason.Translate != "multiplayer.disconnect.banned" {
		t.Fatalf("Alice was kicked with %+v", d.Reason)
	}

	reason := dial(t, addr).refusedLogin("Alice")

	if reason.Translate != "multiplayer.disconnect.banned.reason" || reason.With[0].Text != "Griefing at spawn" || len(reason.Extra) != 0 {
		t.Fatalf("a banned player was refused with %+v", reason)
	}

	src.expect(t, srv, "ban alice", "commands.ban.failed")

	list := src.expect(t, srv, "banlist players", "commands.banlist.list")

	if len(list) != 2 || list[1].Translate != "commands.banlist.entry" || list[1].With[0].Text != "Alice" || list[1].With[1].Text != "Server" {
		t.Fatalf("the ban list showed %+v", list)
	}

	// The ban is saved in vanilla's format.
	data, err := os.ReadFile(filepath.Join(dir, "banned-players.json"))

	if err != nil || !strings.Contains(string(data), `"uuid": "`+uuid.OfflinePlayer("Alice").String()+`"`) ||
		!strings.Contains(string(data), `"reason": "Griefing at spawn"`) || !strings.Contains(string(data), `"expires": "forever"`) {
		t.Fatalf("banned-players.json is %s, %v", data, err)
	}

	pardon := src.expect(t, srv, "pardon ALICE", "commands.pardon.success")[0]

	if pardon.With[0].Text != "Alice" {
		t.Fatalf("pardon reported %+v", pardon)
	}

	src.expect(t, srv, "pardon Alice", "commands.pardon.failed")
	src.expect(t, srv, "banlist", "commands.banlist.none")

	dial(t, addr).login("Alice")
}

func TestIPBans(t *testing.T) {
	srv, addr := startServer(t, testConfig(t.TempDir()))
	src := &recordingSource{}

	a := dial(t, addr)
	a.login("Alice")
	waitJoined(t, srv, "Alice")

	replies := src.expect(t, srv, "ban-ip Alice", "commands.banip.success")

	if replies[0].With[0].Text != "127.0.0.1" || replies[0].With[1].Translate != "multiplayer.disconnect.banned.reason.default" ||
		len(replies) != 2 || replies[1].Translate != "commands.banip.info" || replies[1].With[0].Text != "1" {
		t.Fatalf("banning Alice's address reported %+v", replies)
	}

	if d := waitFor[*packet.Disconnect](a, nil); d.Reason.Translate != "multiplayer.disconnect.ip_banned" {
		t.Fatalf("Alice was kicked with %+v", d.Reason)
	}

	if reason := dial(t, addr).refusedLogin("Bob"); reason.Translate != "multiplayer.disconnect.banned_ip.reason" {
		t.Fatalf("a player from a banned address was refused with %+v", reason)
	}

	src.expect(t, srv, "ban-ip 127.0.0.1", "commands.banip.failed")
	src.expect(t, srv, "ban-ip nobody", "commands.banip.invalid")
	src.expect(t, srv, "banlist ips", "commands.banlist.list")
	src.expect(t, srv, "pardon-ip localhost", "commands.pardonip.invalid")
	src.expect(t, srv, "pardon-ip 127.0.0.1", "commands.pardonip.success")
	src.expect(t, srv, "pardon-ip 127.0.0.1", "commands.pardonip.failed")

	dial(t, addr).login("Bob")
}

// Bans that end tell the player when, and stop applying once they ended.
func TestTimedBans(t *testing.T) {
	dir := t.TempDir()
	future := userlist.Time{Time: time.Now().Add(time.Hour)}
	past := userlist.Time{Time: time.Now().Add(-time.Hour)}

	bans, err := userlist.Open[userlist.UserBan](filepath.Join(dir, "banned-players.json"))

	if err != nil {
		t.Fatal(err)
	}

	for name, expires := range map[string]userlist.Time{"Alice": future, "Bob": past} {
		ban := userlist.UserBan{UUID: uuid.OfflinePlayer(name), Name: name, Ban: userlist.NewBan("Server", "Timeout")}
		ban.Expires = expires

		if err = bans.Add(ban); err != nil {
			t.Fatal(err)
		}
	}

	_, addr := startServer(t, fileConfig(t, dir))
	reason := dial(t, addr).refusedLogin("Alice")

	if len(reason.Extra) != 1 || reason.Extra[0].Translate != "multiplayer.disconnect.banned.expiration" ||
		reason.Extra[0].With[0].Text != future.Local().Format(banDateLayout) {
		t.Fatalf("a timed ban was shown as %+v", reason)
	}

	dial(t, addr).login("Bob")
}
