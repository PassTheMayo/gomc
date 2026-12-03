package server

import (
	"main/src/packet"
	"main/src/text"
)

// unexpectedQueryResponse disconnects clients that answer a question the
// server never asked. Like vanilla, the server never stores or requests
// cookies, nor sends custom login queries but those of proxy forwarding, so
// cookie responses and other answers are unexpected in every phase.
var unexpectedQueryResponse = text.Translatable("multiplayer.disconnect.unexpected_query_response")

// registerCookies refuses cookie responses in play, as the login and
// configuration phases do.
func (s *Server) registerCookies() {
	onChecked(&s.router, func(*Player, *packet.CookieResponse) error {
		return &kickError{reason: unexpectedQueryResponse}
	})
}
