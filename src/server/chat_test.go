package server

import (
	"testing"

	"main/src/packet"
	"main/src/uuid"
)

func TestChat(t *testing.T) {
	_, addr := startServer(t, testConfig(t.TempDir()))
	aliceID := uuid.OfflinePlayer("Alice")

	a := dial(t, addr)
	a.login("Alice")
	waitFor[*packet.PlayerPosition](a, nil)

	b := dial(t, addr)
	bob := b.login("Bob").EntityID
	waitFor[*packet.AddEntity](a, func(p *packet.AddEntity) bool { return p.EntityID == bob })

	// Everyone sees Alice's message from her, with her name decorated like
	// vanilla's.
	a.send(&packet.Chat{Message: "hello", Timestamp: 1, Salt: 2})

	for _, c := range []*testClient{a, b} {
		msg := waitFor[*packet.PlayerChat](c, nil)
		name := msg.Name

		if msg.GlobalIndex != 0 || msg.Sender != aliceID || msg.Message != "hello" || msg.ChatType != chatType {
			t.Fatalf("chat arrived as %+v", msg)
		}

		if name.Text != "Alice" || name.Insertion != "Alice" || name.Click == nil || name.Click.Command != "/tell Alice " ||
			name.Hover == nil || name.Hover.EntityID != aliceID || name.Hover.EntityType != "minecraft:player" {
			t.Fatalf("sender name %+v", name)
		}
	}

	// With chat hidden, Bob can't talk and sees no messages.
	b.send(&packet.ClientInformation{Locale: "en_us", ViewDistance: 3, ChatVisibility: chatHidden, MainHand: 1})
	b.send(&packet.Chat{Message: "can you hear me?"})

	if reply := waitFor[*packet.SystemChat](b, func(p *packet.SystemChat) bool { return p.Content.Translate != "multiplayer.player.joined" }); reply.Content.Translate != "chat.disabled.options" {
		t.Fatalf("Bob was told %+v", reply.Content)
	}

	a.send(&packet.Chat{Message: "second"})

	if msg := waitFor[*packet.PlayerChat](a, nil); msg.GlobalIndex != 1 || msg.Message != "second" {
		t.Fatalf("Alice's second message arrived as %+v", msg)
	}

	// Showing chat again, Bob's messages are numbered on from the last he got.
	b.send(&packet.ClientInformation{Locale: "en_us", ViewDistance: 3, ChatVisibility: chatShown, MainHand: 1})
	b.send(&packet.Chat{Message: "back"})

	if msg := waitFor[*packet.PlayerChat](b, nil); msg.GlobalIndex != 1 || msg.Message != "back" || msg.Name.Text != "Bob" {
		t.Fatalf("Bob's message arrived for him as %+v", msg)
	}

	if msg := waitFor[*packet.PlayerChat](a, nil); msg.GlobalIndex != 2 || msg.Message != "back" {
		t.Fatalf("Bob's message arrived for Alice as %+v", msg)
	}

	// Formatting codes get the sender kicked.
	a.send(&packet.Chat{Message: "§cred"})

	if kick := waitFor[*packet.Disconnect](a, nil); kick.Reason.Translate != "multiplayer.disconnect.illegal_characters" {
		t.Fatalf("kicked with %+v", kick.Reason)
	}
}
