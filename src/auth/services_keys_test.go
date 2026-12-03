package auth

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/x509"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"main/src/uuid"
)

// signProfileKey signs a chat key the way Mojang does.
func signProfileKey(t *testing.T, signer *rsa.PrivateKey, player uuid.UUID, expiresAt int64, key []byte) []byte {
	t.Helper()

	var payload bytes.Buffer
	payload.Write(player[:])
	_ = binary.Write(&payload, binary.BigEndian, expiresAt)
	payload.Write(key)

	digest := sha1.Sum(payload.Bytes())
	signature, err := rsa.SignPKCS1v15(rand.Reader, signer, crypto.SHA1, digest[:])

	if err != nil {
		t.Fatal(err)
	}

	return signature
}

func TestServicesKeys(t *testing.T) {
	mojang, err := rsa.GenerateKey(rand.Reader, 2048)

	if err != nil {
		t.Fatal(err)
	}

	der, err := x509.MarshalPKIXPublicKey(&mojang.PublicKey)

	if err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"profilePropertyKeys":   []map[string][]byte{{"publicKey": []byte("unused")}},
			"playerCertificateKeys": []map[string][]byte{{"publicKey": der}},
		})
	}))
	defer srv.Close()

	keys, err := FetchServicesKeys(context.Background(), srv.Client(), srv.URL)

	if err != nil || !keys.CanVerify() {
		t.Fatalf("fetched %+v, %v", keys, err)
	}

	player := uuid.New()
	chatKey := []byte("the player's chat key")
	signature := signProfileKey(t, mojang, player, 1700000000000, chatKey)

	if !keys.VerifyProfileKey(player, 1700000000000, chatKey, signature) {
		t.Fatal("rejected a key Mojang signed")
	}

	if keys.VerifyProfileKey(uuid.New(), 1700000000000, chatKey, signature) {
		t.Fatal("accepted a key signed for another player")
	}

	if keys.VerifyProfileKey(player, 1800000000000, chatKey, signature) {
		t.Fatal("accepted a key with a changed expiry")
	}

	if (&ServicesKeys{}).CanVerify() {
		t.Fatal("an empty key set claims it can verify keys")
	}
}

func TestFindProfileByName(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/jeb_" {
			w.WriteHeader(http.StatusNotFound)
			return
		}

		_, _ = w.Write([]byte(`{"id":"853c80ef3c3749fdaa49938b674adae6","name":"jeb_"}`))
	}))
	defer srv.Close()

	repo := NewProfileRepository()
	repo.BaseURL = srv.URL + "/"

	p, err := repo.FindByName(context.Background(), "JEB_")

	if err != nil || p.Name != "jeb_" || p.ID.String() != "853c80ef-3c37-49fd-aa49-938b674adae6" {
		t.Fatalf("found %+v, %v", p, err)
	}

	if _, err = repo.FindByName(context.Background(), "nobody"); err != ErrProfileNotFound {
		t.Fatalf("looking up a missing account gave %v", err)
	}
}
