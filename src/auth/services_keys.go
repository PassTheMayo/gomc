package auth

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/x509"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"main/src/uuid"
)

// DefaultServicesKeysURL is where Mojang publishes the public keys it signs
// players' chat keys with.
const DefaultServicesKeysURL = "https://api.minecraftservices.com/publickeys"

// ServicesKeys are the public keys Mojang signs players' chat keys with,
// from the playerCertificateKeys of its key list. Without keys, chat keys
// can't be verified.
type ServicesKeys struct {
	ProfileKeys []*rsa.PublicKey
}

// FetchServicesKeys downloads Mojang's key list from url.
func FetchServicesKeys(ctx context.Context, client *http.Client, url string) (*ServicesKeys, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)

	if err != nil {
		return nil, err
	}

	res, err := client.Do(req)

	if err != nil {
		return nil, err
	}

	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("auth: services key list returned %s", res.Status)
	}

	var body struct {
		PlayerCertificateKeys []struct {
			PublicKey []byte `json:"publicKey"`
		} `json:"playerCertificateKeys"`
	}

	if err = json.NewDecoder(res.Body).Decode(&body); err != nil {
		return nil, err
	}

	keys := &ServicesKeys{}

	for _, k := range body.PlayerCertificateKeys {
		pub, err := x509.ParsePKIXPublicKey(k.PublicKey)

		if err != nil {
			return nil, err
		}

		rsaKey, ok := pub.(*rsa.PublicKey)

		if !ok {
			return nil, errors.New("auth: services key is not an RSA key")
		}

		keys.ProfileKeys = append(keys.ProfileKeys, rsaKey)
	}

	return keys, nil
}

// CanVerify reports whether there are keys to verify chat keys with.
func (k *ServicesKeys) CanVerify() bool {
	return len(k.ProfileKeys) > 0
}

// VerifyProfileKey reports whether Mojang signed a player's chat key, which
// expires at expiresAt in Unix milliseconds. Like vanilla's
// ProfilePublicKey.Data.signedPayload, the SHA1withRSA signature covers the
// player's UUID, the expiry and the key's X.509 encoding.
func (k *ServicesKeys) VerifyProfileKey(player uuid.UUID, expiresAt int64, key, signature []byte) bool {
	var payload bytes.Buffer

	payload.Write(player[:])
	_ = binary.Write(&payload, binary.BigEndian, expiresAt)
	payload.Write(key)

	digest := sha1.Sum(payload.Bytes())

	for _, pub := range k.ProfileKeys {
		if rsa.VerifyPKCS1v15(pub, crypto.SHA1, digest[:], signature) == nil {
			return true
		}
	}

	return false
}
