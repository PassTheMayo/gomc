package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"fmt"

	"main/src/profile"
	"main/src/protocol"
)

// VelocityChannel is the login query channel on which a Velocity proxy
// answers with the details of the player joining through it.
const VelocityChannel = "velocity:player_info"

// Velocity modern forwarding versions. The server asks for the newest it
// reads and the proxy answers with the newest both know. From
// VelocityLazySession on, which proxies use for current clients, the
// forwarding data carries no chat key.
const (
	VelocityForwardingDefault   = 1
	VelocityForwardingWithKey   = 2
	VelocityForwardingWithKeyV2 = 3
	VelocityLazySession         = 4

	// VelocityMaxVersion is the newest version the server reads.
	VelocityMaxVersion = VelocityLazySession
)

// velocitySignatureSize is the size of the HMAC-SHA256 signature in front of
// the forwarding data.
const velocitySignatureSize = sha256.Size

// ErrVelocitySignature is returned for forwarding data not signed with the
// shared secret, which proxies other than the server's own can't sign.
var ErrVelocitySignature = errors.New("auth: forwarding data is not signed with the forwarding secret")

// ForwardedPlayer is what a Velocity proxy tells the server about a player
// joining through it: its address and its profile, which the proxy
// authenticated.
type ForwardedPlayer struct {
	Address string
	Profile profile.GameProfile
}

// VelocityQuery returns the data of the login query that asks the proxy for
// forwarding data: the newest version the server reads.
func VelocityQuery() []byte {
	return []byte{VelocityMaxVersion}
}

// ReadVelocityForwarding checks that a proxy signed its forwarding data with
// the secret the server shares with it, then reads the data, like Paper's
// VelocityProxy. Chat key data that older versions append is left unread.
func ReadVelocityForwarding(secret, data []byte) (ForwardedPlayer, error) {
	if len(data) < velocitySignatureSize {
		return ForwardedPlayer{}, ErrVelocitySignature
	}

	signature, payload := data[:velocitySignatureSize], data[velocitySignatureSize:]
	mac := hmac.New(sha256.New, secret)
	mac.Write(payload)

	if !hmac.Equal(signature, mac.Sum(nil)) {
		return ForwardedPlayer{}, ErrVelocitySignature
	}

	r := protocol.NewReader(payload)

	if version := r.VarInt(); r.Err() == nil && (version < VelocityForwardingDefault || version > VelocityMaxVersion) {
		return ForwardedPlayer{}, fmt.Errorf("auth: unsupported forwarding version %d, wanted up to %d", version, VelocityMaxVersion)
	}

	var p ForwardedPlayer

	p.Address = r.String(32767)
	p.Profile.ID = r.UUID()
	p.Profile.Name = r.String(16)
	p.Profile.Properties = profile.ReadProperties(r)

	if err := r.Err(); err != nil {
		return ForwardedPlayer{}, err
	}

	return p, nil
}
