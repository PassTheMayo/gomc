package server

import (
	"testing"

	"main/src/packet"
	"main/src/uuid"
	"main/src/version"
)

func TestTransferCommand(t *testing.T) {
	conf := testConfig(t.TempDir())
	conf.Operators = operators("Alice")
	srv, addr := startServer(t, conf)
	src := &recordingSource{}

	a := dial(t, addr)
	a.login("Alice")
	waitFor[*packet.Commands](a, nil)

	a.send(&packet.ChatCommand{Command: "transfer example.com"})

	if p := waitFor[*packet.Transfer](a, nil); p.Host != "example.com" || p.Port != defaultPort {
		t.Fatalf("transferred to %+v", p)
	}

	reply := waitFor[*packet.SystemChat](a, isSystemChat("commands.transfer.success.single")).Content

	if reply.With[1].Text != "example.com" || reply.With[2].Text != "25565" {
		t.Fatalf("the transfer was reported as %+v", reply)
	}

	src.expect(t, srv, `transfer "other.example" 25570 Alice`, "commands.transfer.success.single")

	if p := waitFor[*packet.Transfer](a, nil); p.Host != "other.example" || p.Port != 25570 {
		t.Fatalf("transferred to %+v", p)
	}

	src.expect(t, srv, "transfer example.com", "permissions.requires.player")
	src.expect(t, srv, "transfer example.com 25565 Nobody", "argument.entity.notfound.player")
}

// Like vanilla, servers only accept transferred players with
// accepts_transfers.
func TestTransferIntent(t *testing.T) {
	_, addr := startServer(t, testConfig(t.TempDir()))
	c := dial(t, addr)

	c.handshake(packet.IntentTransfer, version.Protocol)
	c.send(&packet.LoginHello{Name: "Alice", UUID: uuid.OfflinePlayer("Alice")})

	if reason := c.loginRefusal(); reason.Translate != "multiplayer.disconnect.transfers_disabled" {
		t.Fatalf("a transferred player was refused with %+v", reason)
	}

	conf := testConfig(t.TempDir())
	conf.AcceptsTransfers = true
	_, addr = startServer(t, conf)
	c = dial(t, addr)

	c.handshake(packet.IntentTransfer, version.Protocol)
	c.send(&packet.LoginHello{Name: "Alice", UUID: uuid.OfflinePlayer("Alice")})
	c.finishLogin()
	c.configure()
}
