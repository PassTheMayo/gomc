package server

import (
	"net"

	"main/src/command"
	"main/src/userlist"
)

// openBanLists reads banned-players.json and banned-ips.json from beside
// the configuration file, creating them if they don't exist.
func (s *Server) openBanLists() error {
	var err error

	if s.bans, err = userlist.Open[userlist.UserBan](s.conf.FilePath("banned-players.json")); err != nil {
		return err
	}

	s.ipBans, err = userlist.Open[userlist.IPBan](s.conf.FilePath("banned-ips.json"))

	return err
}

// banSource names who banned someone in the ban lists, like vanilla's
// getTextName: a player's name, Server for the console or Rcon.
func banSource(src command.Source) string {
	return src.Name().PlainText()
}

// playersWithAddress returns the players in the world who joined from an
// address.
func (s *Server) playersWithAddress(addr string) []*Player {
	var out []*Player

	for _, p := range s.joinedPlayers() {
		if p.session.addr == addr {
			out = append(out, p)
		}
	}

	return out
}

// parseIP returns an IP address in its canonical form, as connections show
// it, and whether s is one.
func parseIP(s string) (string, bool) {
	ip := net.ParseIP(s)

	if ip == nil {
		return "", false
	}

	return ip.String(), true
}
