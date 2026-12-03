package server

import (
	"crypto/hmac"
	"crypto/sha256"
	"testing"

	"main/src/auth"
	"main/src/packet"
	"main/src/profile"
	"main/src/protocol"
	"main/src/uuid"
	"main/src/version"
)

// forwardingData builds the answer a Velocity proxy sends, signed with
// secret.
func forwardingData(secret, address string, prof profile.GameProfile) []byte {
	w := protocol.NewWriter()
	w.VarInt(auth.VelocityLazySession)
	w.String(address)
	w.UUID(prof.ID)
	w.String(prof.Name)
	profile.WriteProperties(w, prof.Properties)

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(w.Bytes())

	return append(mac.Sum(nil), w.Bytes()...)
}

// proxiedLogin starts a login through a proxy and returns its query.
func (c *testClient) proxiedLogin(name string) *packet.CustomQuery {
	c.t.Helper()

	c.handshake(packet.IntentLogin, version.Protocol)
	c.send(&packet.LoginHello{Name: name, UUID: uuid.OfflinePlayer(name)})

	q := waitFor[*packet.CustomQuery](c, nil)

	if q.Channel != auth.VelocityChannel || len(q.Data) != 1 || q.Data[0] != auth.VelocityMaxVersion {
		c.t.Fatalf("the server asked %+v", q)
	}

	return q
}

func TestVelocityForwarding(t *testing.T) {
	conf := testConfig(t.TempDir())
	conf.Velocity.Enabled = true
	conf.Velocity.Secret = "forwarding secret"
	srv, addr := startServer(t, conf)
	src := &recordingSource{}

	steve := profile.GameProfile{ID: uuid.New(), Name: "Steve", Properties: []profile.Property{{Name: "textures", Value: "skin", Signature: "signed"}}}

	c := dial(t, addr)
	q := c.proxiedLogin("Steve")
	c.send(&packet.CustomQueryAnswer{TransactionID: q.TransactionID, Data: forwardingData(conf.Velocity.Secret, "203.0.113.7", steve)})

	if finished := c.finishLogin(); finished.Profile.ID != steve.ID || finished.Profile.Name != "Steve" || len(finished.Profile.Properties) != 1 {
		t.Fatalf("the player logged in as %+v", finished.Profile)
	}

	// The proxy authenticated the player, so the server counts as online.
	if login := c.configure(); !login.OnlineMode {
		t.Fatal("the login packet must report that players are authenticated")
	}

	// The address the proxy forwarded is the player's.
	waitJoined(t, srv, "Steve")

	if reply := src.expect(t, srv, "ban-ip Steve", "commands.banip.success")[0]; reply.With[0].Text != "203.0.113.7" {
		t.Fatalf("banned %+v", reply.With[0])
	}

	// A client that joins directly doesn't know the channel.
	d := dial(t, addr)
	q = d.proxiedLogin("Alex")
	d.send(&packet.CustomQueryAnswer{TransactionID: q.TransactionID})

	if reason := d.loginRefusal(); reason.Text != "This server requires you to connect with Velocity." {
		t.Fatalf("a direct login was refused with %+v", reason)
	}

	// A proxy that doesn't know the secret can't forward players.
	e := dial(t, addr)
	q = e.proxiedLogin("Alex")
	e.send(&packet.CustomQueryAnswer{TransactionID: q.TransactionID, Data: forwardingData("guess", "203.0.113.8", steve)})

	if reason := e.loginRefusal(); reason.Text != "Unable to verify player details" {
		t.Fatalf("a forged login was refused with %+v", reason)
	}
}

func TestVelocityNeedsSecret(t *testing.T) {
	conf := testConfig(t.TempDir())
	conf.Velocity.Enabled = true

	if _, err := New(conf, discardLogger()); err == nil {
		t.Fatal("started forwarding without a secret")
	}
}
