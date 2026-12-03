package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"regexp"
	"time"

	"main/src/auth"
	"main/src/packet"
	"main/src/profile"
	"main/src/text"
	"main/src/uuid"
)

// validName matches the player names the vanilla server accepts offline.
var validName = regexp.MustCompile(`^[a-zA-Z0-9_]{1,16}$`)

// login authenticates the player and checks that it may join. It returns
// false if the connection was rejected or lost.
func (s *session) login() bool {
	prof, err := s.authenticate()

	if err != nil {
		s.log.Info("Login failed", "error", err)
		return false
	}

	s.profile = prof
	s.log = s.log.With("player", prof.Name)

	if reason, refused := s.srv.refuseLogin(s.addr, prof); refused {
		s.disconnect(reason)
		return false
	}

	if threshold := s.srv.conf.CompressionThreshold; threshold >= 0 {
		s.send(&packet.LoginCompression{Threshold: int32(threshold)})
		s.conn.SetCompression(threshold)
	}

	s.send(&packet.LoginFinished{Profile: prof, SessionID: s.srv.sessionID})

	p, err := s.readLogin()

	if err != nil {
		return false
	}

	if _, ok := p.(*packet.LoginAcknowledged); !ok {
		s.log.Info("Expected login acknowledgement", "packet", fmt.Sprintf("%T", p))
		return false
	}

	s.setState(stateConfiguration, packet.ConfigurationServerbound, packet.ConfigurationClientbound)

	return true
}

// readLogin reads the next login packet. Like vanilla, a client that
// answers a question the server didn't ask is disconnected.
func (s *session) readLogin() (packet.Packet, error) {
	p, err := s.read(false)

	if err != nil {
		return nil, err
	}

	switch p.(type) {
	case *packet.CookieResponse, *packet.CustomQueryAnswer:
		s.disconnect(unexpectedQueryResponse)
		return nil, fmt.Errorf("unexpected %T", p)
	}

	return p, nil
}

// authenticate reads the login start packet and returns the player's
// profile: the one its proxy forwards, the one the session server verifies
// in online mode, or one made up from its name.
func (s *session) authenticate() (profile.GameProfile, error) {
	p, err := s.readLogin()

	if err != nil {
		return profile.GameProfile{}, err
	}

	hello, ok := p.(*packet.LoginHello)

	if !ok {
		return profile.GameProfile{}, fmt.Errorf("expected login start, got %T", p)
	}

	switch {
	case s.srv.conf.Velocity.Enabled:
		return s.forwardedProfile()
	case s.srv.conf.OnlineMode:
		return s.verify(hello.Name)
	}

	if !validName.MatchString(hello.Name) {
		s.disconnect(text.Translatable("multiplayer.disconnect.invalid_player_data"))
		return profile.GameProfile{}, fmt.Errorf("invalid player name %q", hello.Name)
	}

	return profile.GameProfile{ID: uuid.OfflinePlayer(hello.Name), Name: hello.Name}, nil
}

// verify performs the encryption handshake and asks the session server
// whether the player really joined this server.
func (s *session) verify(name string) (profile.GameProfile, error) {
	challenge := make([]byte, 4)
	_, _ = rand.Read(challenge)

	s.send(&packet.EncryptionRequest{PublicKey: s.srv.keys.PublicDER, Challenge: challenge, ShouldAuthenticate: true})

	p, err := s.readLogin()

	if err != nil {
		return profile.GameProfile{}, err
	}

	res, ok := p.(*packet.EncryptionResponse)

	if !ok {
		return profile.GameProfile{}, fmt.Errorf("expected encryption response, got %T", p)
	}

	secret, err := s.srv.keys.Decrypt(res.SharedSecret)

	if err != nil || len(secret) != 16 {
		return profile.GameProfile{}, errors.New("invalid shared secret")
	}

	answer, err := s.srv.keys.Decrypt(res.Challenge)

	if err != nil || !bytes.Equal(answer, challenge) {
		return profile.GameProfile{}, errors.New("invalid challenge response")
	}

	if err = s.conn.EnableEncryption(secret); err != nil {
		return profile.GameProfile{}, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// With prevent_proxy_connections, the session server also checks that
	// the player authenticated from the address it joins from.
	var ip string

	if s.srv.conf.PreventProxyConnections {
		ip = s.addr
	}

	prof, err := s.srv.sessions.HasJoined(ctx, name, auth.ServerHash("", secret, s.srv.keys.PublicDER), ip)

	switch {
	case errors.Is(err, auth.ErrNotAuthenticated):
		s.disconnect(text.Translatable("multiplayer.disconnect.unverified_username"))
		return profile.GameProfile{}, err
	case err != nil:
		s.disconnect(text.Translatable("multiplayer.disconnect.authservers_down"))
		return profile.GameProfile{}, err
	}

	return prof, nil
}
