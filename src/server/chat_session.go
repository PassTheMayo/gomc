package server

import (
	"bytes"
	"context"
	"crypto/x509"
	"net/http"
	"time"

	"main/src/auth"
	"main/src/packet"
	"main/src/text"
)

const (
	// servicesKeysRefresh is how often Mojang's services keys are fetched
	// again, and servicesKeysRetry how soon after a failed fetch, doubling
	// with each failure up to servicesKeysMaxBackoff times, like vanilla's
	// RetryableFetch.
	servicesKeysRefresh    = 24 * time.Hour
	servicesKeysRetry      = 5 * time.Minute
	servicesKeysMaxBackoff = 6

	// servicesKeysTimeout bounds one fetch.
	servicesKeysTimeout = 10 * time.Second
)

// chatKey is the key a player's client signs chat with, as its last chat
// session update sent it.
type chatKey struct {
	expiresAt int64
	publicKey []byte
	signature []byte
}

func (k chatKey) equal(o chatKey) bool {
	return k.expiresAt == o.expiresAt && bytes.Equal(k.publicKey, o.publicKey) && bytes.Equal(k.signature, o.signature)
}

// registerChatSessions verifies the chat keys players' clients send, like
// vanilla's handleChatSessionUpdate: a key Mojang didn't sign for the
// player, or one that expires before the key it replaces, disconnects the
// player. The server doesn't sign chat yet, so it only remembers the key.
func (s *Server) registerChatSessions() {
	onChecked(&s.router, s.handleChatSessionUpdate)
}

func (s *Server) handleChatSessionUpdate(p *Player, pk *packet.ChatSessionUpdate) error {
	if _, err := x509.ParsePKIXPublicKey(pk.PublicKey); err != nil {
		return err
	}

	key := chatKey{expiresAt: pk.ExpiresAt, publicKey: pk.PublicKey, signature: pk.KeySignature}

	p.mu.Lock()
	previous := p.chatKey
	p.mu.Unlock()

	switch {
	case previous != nil && previous.equal(key):
		return nil
	case previous != nil && key.expiresAt < previous.expiresAt:
		return &kickError{reason: text.Translatable("multiplayer.disconnect.expired_public_key")}
	}

	keys := s.servicesKeys.Load()

	if keys == nil || !keys.CanVerify() {
		p.session.log.Warn("Ignoring chat session due to missing Services public key")
		return nil
	}

	if !keys.VerifyProfileKey(p.Profile.ID, pk.ExpiresAt, pk.PublicKey, pk.KeySignature) {
		p.session.log.Error("Failed to validate profile key")
		return &kickError{reason: text.Translatable("multiplayer.disconnect.invalid_public_key_signature")}
	}

	p.mu.Lock()
	p.chatKey = &key
	p.mu.Unlock()

	return nil
}

// fetchServicesKeys keeps Mojang's services keys, which chat keys are
// verified with, up to date until the server shuts down.
func (s *Server) fetchServicesKeys() {
	defer s.wg.Done()

	client := &http.Client{Timeout: servicesKeysTimeout}

	for failures := 0; ; {
		// A fetch in progress stops when the server does.
		ctx, cancel := context.WithTimeout(context.Background(), servicesKeysTimeout)

		go func() {
			select {
			case <-s.quit:
				cancel()
			case <-ctx.Done():
			}
		}()

		keys, err := auth.FetchServicesKeys(ctx, client, auth.DefaultServicesKeysURL)
		cancel()

		select {
		case <-s.quit:
			return
		default:
		}

		wait := servicesKeysRefresh

		if err != nil {
			s.log.Warn("Failed to request Minecraft Services public keys", "error", err)
			wait = servicesKeysRetry << min(failures, servicesKeysMaxBackoff)
			failures++
		} else {
			s.servicesKeys.Store(keys)
			failures = 0
		}

		select {
		case <-s.quit:
			return
		case <-time.After(wait):
		}
	}
}
