package server

import "main/src/packet"

// registerCommands runs chat commands and tells joining players their
// permission level and the command tree it lets them use. Features add
// their commands to s.commands. Like vanilla, operators are told what other
// sources' commands did.
func (s *Server) registerCommands() {
	s.commands.Inform = s.informAdmins
	s.router.onJoin(s.sendPermissionLevel)

	on(&s.router, func(p *Player, pk *packet.ChatCommand) { s.runPlayerCommand(p, pk.Command) })

	// Commands with message arguments come signed, which the server doesn't
	// check, like the unsigned chat it relays.
	on(&s.router, func(p *Player, pk *packet.ChatCommandSigned) { s.runPlayerCommand(p, pk.Command) })
}

// runPlayerCommand runs a command a player typed.
func (s *Server) runPlayerCommand(p *Player, line string) {
	p.session.log.Info("Player ran a command", "command", line)
	s.commands.Execute(p, line)
}
