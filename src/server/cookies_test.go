package server

import (
	"testing"

	"main/src/packet"
	"main/src/uuid"
	"main/src/version"
)

// Like vanilla, which never asks clients for cookies or sends them login
// queries, answers to either disconnect the client in every phase.
func TestUnexpectedAnswers(t *testing.T) {
	_, addr := startServer(t, testConfig(t.TempDir()))

	for _, answer := range []packet.Packet{&packet.CookieResponse{Key: "minecraft:ticket"}, &packet.CustomQueryAnswer{TransactionID: 1}} {
		c := dial(t, addr)
		c.handshake(packet.IntentLogin, version.Protocol)
		c.send(&packet.LoginHello{Name: "Alice", UUID: uuid.OfflinePlayer("Alice")})

		// The answer comes before the client acknowledges the login.
		for finished := false; !finished; {
			switch p := c.next().(type) {
			case *packet.LoginCompression:
				c.conn.SetCompression(int(p.Threshold))
			case *packet.LoginFinished:
				finished = true
			}
		}

		c.send(answer)

		if p := waitFor[*packet.LoginDisconnect](c, nil); p.Reason.Translate != "multiplayer.disconnect.unexpected_query_response" {
			t.Fatalf("answering %T at login was refused with %+v", answer, p.Reason)
		}
	}

	c := dial(t, addr)
	c.handshake(packet.IntentLogin, version.Protocol)
	c.send(&packet.LoginHello{Name: "Bob", UUID: uuid.OfflinePlayer("Bob")})
	c.finishLogin()
	c.send(&packet.CookieResponse{Key: "minecraft:ticket", Payload: []byte{1}})

	if d := waitFor[*packet.Disconnect](c, nil); d.Reason.Translate != "multiplayer.disconnect.unexpected_query_response" {
		t.Fatalf("a cookie in configuration disconnected with %+v", d.Reason)
	}

	c = dial(t, addr)
	c.login("Carol")
	c.send(&packet.CookieResponse{Key: "minecraft:ticket"})

	if d := waitFor[*packet.Disconnect](c, nil); d.Reason.Translate != "multiplayer.disconnect.unexpected_query_response" {
		t.Fatalf("a cookie in play disconnected with %+v", d.Reason)
	}
}
