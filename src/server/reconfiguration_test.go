package server

import (
	"slices"
	"testing"

	"main/src/packet"
	"main/src/uuid"
)

func TestReconfiguration(t *testing.T) {
	srv, addr := startServer(t, testConfig(t.TempDir()))
	src := &recordingSource{}

	a := dial(t, addr)
	first := a.login("Alice")
	b := watch(t, addr, first.EntityID)
	alice := uuid.OfflinePlayer("Alice")

	if reply := src.run(srv, "debugconfig config Alice"); len(reply) != 1 || reply[0].Text != "Switched player Alice("+alice.String()+") to config mode" {
		t.Fatalf("switching replied %+v", reply)
	}

	waitFor[*packet.StartConfiguration](a, nil)
	a.send(&packet.ConfigurationAcknowledged{})
	a.in, a.out = packet.ConfigurationClientbound, packet.ConfigurationServerbound

	// Alice leaves the world for everyone else.
	waitFor[*packet.PlayerInfoRemove](b, func(p *packet.PlayerInfoRemove) bool { return slices.Contains(p.UUIDs, alice) })

	if srv.playerByID(alice) != nil {
		t.Fatal("Alice is still in the world")
	}

	src.expect(t, srv, "debugconfig config Alice", "argument.entity.notfound.player")

	// Alice waits until she may return, then joins again.
	if reply := src.run(srv, "debugconfig unconfig "+alice.String()); len(reply) != 0 {
		t.Fatalf("letting Alice return replied %+v", reply)
	}

	waitFor[*packet.FinishConfiguration](a, nil)
	a.send(&packet.FinishConfiguration{})
	a.in, a.out = packet.PlayClientbound, packet.PlayServerbound

	if again := waitFor[*packet.Login](a, nil); again.EntityID == first.EntityID {
		t.Fatal("Alice came back as the same entity")
	}

	waitFor[*packet.SystemChat](b, isSystemChat("multiplayer.player.joined"))

	if reply := src.run(srv, "debugconfig unconfig "+alice.String()); len(reply) != 1 || reply[0].Text != "Can't find player to unconfig" {
		t.Fatalf("letting a player in play return replied %+v", reply)
	}

	// Clients only go back to configuration when asked to.
	a.send(&packet.ConfigurationAcknowledged{})

	if d := waitFor[*packet.Disconnect](a, nil); d.Reason.Translate != "disconnect.packetError" {
		t.Fatalf("an unrequested acknowledgement disconnected with %+v", d.Reason)
	}
}
