package server

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"main/src/packet"
	"main/src/uuid"
	"main/src/version"
)

// With prevent_proxy_connections, the session server is asked to check that
// players join from the address they authenticated from.
func TestPreventProxyConnections(t *testing.T) {
	steve := uuid.New()

	var ip atomic.Value

	sessionServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip.Store(r.URL.Query().Get("ip"))

		_ = json.NewEncoder(w).Encode(map[string]any{"id": strings.ReplaceAll(steve.String(), "-", ""), "name": "Steve"})
	}))
	defer sessionServer.Close()

	conf := testConfig(t.TempDir())
	conf.OnlineMode = true
	conf.PreventProxyConnections = true
	srv, addr := startServer(t, conf)
	srv.sessions.BaseURL = sessionServer.URL

	c := dial(t, addr)
	c.handshake(packet.IntentLogin, version.Protocol)
	c.send(&packet.LoginHello{Name: "Steve", UUID: steve})

	req := waitFor[*packet.EncryptionRequest](c, nil)
	pub, err := x509.ParsePKIXPublicKey(req.PublicKey)

	if err != nil {
		t.Fatal(err)
	}

	secret := make([]byte, 16)
	_, _ = rand.Read(secret)
	encSecret, _ := encryptPKCS1(pub.(*rsa.PublicKey), secret)
	encChallenge, _ := encryptPKCS1(pub.(*rsa.PublicKey), req.Challenge)

	c.send(&packet.EncryptionResponse{SharedSecret: encSecret, Challenge: encChallenge})

	if err = c.conn.EnableEncryption(secret); err != nil {
		t.Fatal(err)
	}

	c.finishLogin()

	if got := ip.Load(); got != "127.0.0.1" {
		t.Fatalf("the session server was asked about the address %v", got)
	}
}

// Like vanilla, clients older than 1.16.5 are told they are outdated.
func TestVeryOldClient(t *testing.T) {
	_, addr := startServer(t, testConfig(t.TempDir()))
	c := dial(t, addr)

	c.handshake(packet.IntentLogin, 340)
	c.send(&packet.LoginHello{Name: "Alice", UUID: uuid.OfflinePlayer("Alice")})

	if p := waitFor[*packet.LoginDisconnect](c, nil); p.Reason.Translate != "multiplayer.disconnect.outdated_client" {
		t.Fatalf("unexpected disconnect reason %+v", p.Reason)
	}
}
