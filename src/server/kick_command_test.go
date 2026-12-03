package server

import (
	"testing"

	"main/src/packet"
)

func TestKickCommand(t *testing.T) {
	srv, addr := startServer(t, testConfig(t.TempDir()))
	src := &recordingSource{}

	a := dial(t, addr)
	a.login("Alice")
	b := dial(t, addr)
	b.login("Bob")
	waitJoined(t, srv, "Alice", "Bob")

	reply := src.expect(t, srv, "kick Alice Too much noise", "commands.kick.success")[0]

	if reply.With[0].Text != "Alice" || reply.With[1].Text != "Too much noise" {
		t.Fatalf("the kick was reported as %+v", reply)
	}

	if d := waitFor[*packet.Disconnect](a, nil); d.Reason.Text != "Too much noise" {
		t.Fatalf("Alice was kicked with %+v", d.Reason)
	}

	src.expect(t, srv, "kick Bob", "commands.kick.success")

	if d := waitFor[*packet.Disconnect](b, nil); d.Reason.Translate != "multiplayer.disconnect.kicked" {
		t.Fatalf("Bob was kicked with %+v", d.Reason)
	}

	src.expect(t, srv, "kick Nobody", "argument.entity.notfound.player")
}

// Clients send commands with message arguments, like a kick's reason, as
// signed commands, which run like any other.
func TestSignedCommands(t *testing.T) {
	conf := testConfig(t.TempDir())
	conf.Operators = operators("Alice")
	srv, addr := startServer(t, conf)

	a := dial(t, addr)
	a.login("Alice")
	b := dial(t, addr)
	b.login("Bob")
	waitJoined(t, srv, "Bob")

	a.send(&packet.ChatCommandSigned{Command: "kick Bob Signed off", Signatures: []packet.ArgumentSignature{{Name: "reason", Signature: make([]byte, 256)}}})

	if d := waitFor[*packet.Disconnect](b, nil); d.Reason.Text != "Signed off" {
		t.Fatalf("Bob was kicked with %+v", d.Reason)
	}
}
