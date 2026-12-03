package server

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/x509"
	"encoding/binary"
	"testing"
	"time"

	"main/src/auth"
	"main/src/packet"
	"main/src/uuid"
)

// chatSession returns a chat session update with a fresh key that Mojang's
// key signed for a player, expiring at expiresAt.
func chatSession(t *testing.T, mojang *rsa.PrivateKey, player uuid.UUID, expiresAt int64) *packet.ChatSessionUpdate {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 1024)

	if err != nil {
		t.Fatal(err)
	}

	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)

	if err != nil {
		t.Fatal(err)
	}

	var payload bytes.Buffer
	payload.Write(player[:])
	_ = binary.Write(&payload, binary.BigEndian, expiresAt)
	payload.Write(der)

	digest := sha1.Sum(payload.Bytes())
	signature, err := rsa.SignPKCS1v15(rand.Reader, mojang, crypto.SHA1, digest[:])

	if err != nil {
		t.Fatal(err)
	}

	return &packet.ChatSessionUpdate{SessionID: uuid.New(), ExpiresAt: expiresAt, PublicKey: der, KeySignature: signature}
}

// stillConnected checks that the server still answers the player.
func (c *testClient) stillConnected() {
	c.t.Helper()

	c.send(&packet.ChatCommand{Command: "list"})
	waitFor[*packet.SystemChat](c, isSystemChat("commands.list.players"))
}

func TestChatSessionKeys(t *testing.T) {
	srv, addr := startServer(t, testConfig(t.TempDir()))

	mojang, err := rsa.GenerateKey(rand.Reader, 2048)

	if err != nil {
		t.Fatal(err)
	}

	srv.servicesKeys.Store(&auth.ServicesKeys{ProfileKeys: []*rsa.PublicKey{&mojang.PublicKey}})
	expiry := time.Now().Add(time.Hour).UnixMilli()

	a := dial(t, addr)
	a.login("Alice")
	a.send(chatSession(t, mojang, uuid.OfflinePlayer("Alice"), expiry))
	a.stillConnected()

	// A key that expires before the one it replaces is refused.
	a.send(chatSession(t, mojang, uuid.OfflinePlayer("Alice"), expiry-1000))

	if d := waitFor[*packet.Disconnect](a, nil); d.Reason.Translate != "multiplayer.disconnect.expired_public_key" {
		t.Fatalf("an older key disconnected with %+v", d.Reason)
	}

	// So is a key signed for another player.
	b := dial(t, addr)
	b.login("Bob")
	b.send(chatSession(t, mojang, uuid.OfflinePlayer("Alice"), expiry))

	if d := waitFor[*packet.Disconnect](b, nil); d.Reason.Translate != "multiplayer.disconnect.invalid_public_key_signature" {
		t.Fatalf("another player's key disconnected with %+v", d.Reason)
	}

	// Without Mojang's keys, chat sessions are ignored.
	srv.servicesKeys.Store(&auth.ServicesKeys{})

	c := dial(t, addr)
	c.login("Carol")
	c.send(chatSession(t, mojang, uuid.OfflinePlayer("Alice"), expiry))
	c.stillConnected()
}
