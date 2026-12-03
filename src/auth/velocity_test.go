package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"testing"

	"main/src/profile"
	"main/src/protocol"
	"main/src/uuid"
)

// velocityData builds forwarding data the way Velocity does.
func velocityData(secret []byte, version int32, p ForwardedPlayer) []byte {
	w := protocol.NewWriter()
	w.VarInt(version)
	w.String(p.Address)
	w.UUID(p.Profile.ID)
	w.String(p.Profile.Name)
	profile.WriteProperties(w, p.Profile.Properties)

	if version >= VelocityForwardingWithKey && version < VelocityLazySession {
		w.Long(1700000000000)
		w.ByteArray([]byte{1, 2, 3})
		w.ByteArray([]byte{4, 5})
	}

	mac := hmac.New(sha256.New, secret)
	mac.Write(w.Bytes())

	return append(mac.Sum(nil), w.Bytes()...)
}

func TestReadVelocityForwarding(t *testing.T) {
	secret := []byte("forwarding secret")
	want := ForwardedPlayer{Address: "203.0.113.7", Profile: profile.GameProfile{
		ID: uuid.New(), Name: "Steve", Properties: []profile.Property{{Name: "textures", Value: "skin", Signature: "signed"}},
	}}

	for _, version := range []int32{VelocityForwardingDefault, VelocityForwardingWithKey, VelocityLazySession} {
		got, err := ReadVelocityForwarding(secret, velocityData(secret, version, want))

		if err != nil || got.Address != want.Address || got.Profile.ID != want.Profile.ID || got.Profile.Name != "Steve" ||
			len(got.Profile.Properties) != 1 || got.Profile.Properties[0] != want.Profile.Properties[0] {
			t.Fatalf("version %d read as %+v, %v", version, got, err)
		}
	}

	if _, err := ReadVelocityForwarding([]byte("another secret"), velocityData(secret, VelocityLazySession, want)); err != ErrVelocitySignature {
		t.Fatalf("data signed with another secret gave %v", err)
	}

	if _, err := ReadVelocityForwarding(secret, []byte{1, 2}); err != ErrVelocitySignature {
		t.Fatalf("truncated data gave %v", err)
	}

	if _, err := ReadVelocityForwarding(secret, velocityData(secret, VelocityMaxVersion+1, want)); err == nil {
		t.Fatal("read data of a version the server doesn't know")
	}
}
