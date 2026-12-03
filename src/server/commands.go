package server

import "main/src/packet"

// registerCommands runs chat commands and tells joining players their
// permission level and the command tree it lets them use. Features add
// their commands to s.commands. Like vanilla, operators are told what other
// sources' commands did.
func (s *Server) registerCommands() {
	s.commands.Inform = s.informAdmins
	s.router.onJoin(s.sendPermissionLevel)

	on(&s.router, func(p *Player, pk *packet.ChatCommand) {
		p.session.log.Info("Player ran a command", "command", pk.Command)
		s.commands.Execute(p, pk.Command)
	})
}
