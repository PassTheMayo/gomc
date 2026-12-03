package server

import (
	"main/src/profile"
	"main/src/text"
	"main/src/userlist"
)

// banDateLayout is how ban messages show when a ban ends, like vanilla's
// yyyy-MM-dd 'at' HH:mm:ss z.
const banDateLayout = "2006-01-02 at 15:04:05 MST"

// refuseLogin returns why a player may not join from an address, if it may
// not, like vanilla's canPlayerLogin: the player is banned, isn't on the
// whitelist while it is on, joins from a banned address, or the server is
// full. Players are checked when they log in and again when they finish
// configuring.
func (s *Server) refuseLogin(addr string, prof profile.GameProfile) (text.Component, bool) {
	if ban, ok := s.bans.Get(prof.ID.String()); ok {
		return banMessage("multiplayer.disconnect.banned", ban.Ban), true
	}

	if !s.isWhitelisted(prof) {
		return text.Translatable("multiplayer.disconnect.not_whitelisted"), true
	}

	if ban, ok := s.ipBans.Get(addr); ok {
		return banMessage("multiplayer.disconnect.banned_ip", ban.Ban), true
	}

	if s.playerCount() >= s.conf.MaxPlayers {
		return text.Translatable("multiplayer.disconnect.server_full"), true
	}

	return text.Component{}, false
}

// banMessage tells a banned player why it is banned and, for a ban that
// ends, when. key is the message's translation key without .reason.
func banMessage(key string, ban userlist.Ban) text.Component {
	msg := text.Translatable(key+".reason", ban.ReasonMessage())

	if !ban.Expires.IsZero() {
		msg = msg.Append(text.Translatable(key+".expiration", text.Text(ban.Expires.Local().Format(banDateLayout))))
	}

	return msg
}
