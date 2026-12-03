package server

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"

	"main/src/auth"
	"main/src/packet"
	"main/src/profile"
	"main/src/text"
)

var errNotForwarded = errors.New("the proxy didn't forward the player")

// forwardedProfile asks the Velocity proxy the player joins through for its
// profile and address with a login query, like Paper does, and trusts what
// the proxy answers when it signed the answer with the forwarding secret.
// The proxy authenticated the player, so the server doesn't.
func (s *session) forwardedProfile() (profile.GameProfile, error) {
	var b [4]byte
	_, _ = rand.Read(b[:])
	id := int32(binary.BigEndian.Uint32(b[:]))

	s.send(&packet.CustomQuery{TransactionID: id, Channel: auth.VelocityChannel, Data: auth.VelocityQuery()})

	p, err := s.read(false)

	if err != nil {
		return profile.GameProfile{}, err
	}

	answer, ok := p.(*packet.CustomQueryAnswer)

	if !ok || answer.TransactionID != id {
		s.disconnect(unexpectedQueryResponse)
		return profile.GameProfile{}, fmt.Errorf("expected the proxy's answer, got %T", p)
	}

	// Clients that join directly don't know the channel.
	if answer.Data == nil {
		s.disconnect(text.Text("This server requires you to connect with Velocity."))
		return profile.GameProfile{}, errNotForwarded
	}

	forwarded, err := auth.ReadVelocityForwarding([]byte(s.srv.conf.Velocity.Secret), answer.Data)

	if err != nil {
		s.disconnect(text.Text("Unable to verify player details"))
		return profile.GameProfile{}, err
	}

	if ip, ok := parseIP(forwarded.Address); ok {
		s.addr = ip
	}

	s.log = s.log.With("address", s.addr)

	return forwarded.Profile, nil
}
