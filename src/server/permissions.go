package server

import (
	"strings"

	"main/src/command"
	"main/src/config"
	"main/src/gamerule"
	"main/src/packet"
	"main/src/text"
)

// operator returns the configured operator entry of a player, matched by
// name in any case like vanilla, and whether it is an operator.
func (s *Server) operator(name string) (config.Operator, bool) {
	for _, op := range s.conf.Operators {
		if strings.EqualFold(strings.TrimSpace(op.Name), name) {
			return op, true
		}
	}

	return config.Operator{}, false
}

// isOperator reports whether a player is an operator, at any permission
// level, like vanilla's isOp.
func (s *Server) isOperator(name string) bool {
	_, ok := s.operator(name)

	return ok
}

// permissionLevel returns a player's permission level: its level as an
// operator, which defaults to op_permission_level, or none.
func (s *Server) permissionLevel(name string) int {
	op, ok := s.operator(name)

	switch {
	case !ok:
		return command.LevelAll
	case op.Level > 0:
		return op.Level
	}

	return s.conf.OpPermissionLevel
}

// sendPermissionLevel tells a player its permission level, which decides
// what its client offers, like the game mode switcher, and the commands it
// may use, like vanilla's sendPlayerPermissionLevel.
func (s *Server) sendPermissionLevel(p *Player) {
	p.Send(&packet.EntityEvent{EntityID: p.EntityID, Event: packet.EntityEventPermissionLevel + int8(p.permission)})
	p.Send(s.commands.Tree(p))
}

// informAdmins tells operators what a command source did, like vanilla's
// broadcastToAdmins: other operators see it in gray italics while command
// feedback is on, and the log records it while log_admin_commands is on,
// unless the console itself did it.
func (s *Server) informAdmins(src command.Source, msg text.Component) {
	line := text.Translatable("chat.type.admin", src.Name(), msg).Colored(text.Gray)
	line.Italic = true

	if s.rules.Bool(gamerule.SendCommandFeedback) {
		for _, p := range s.joinedPlayers() {
			if command.Source(p) != src && s.isOperator(p.Profile.Name) {
				p.Reply(line)
			}
		}
	}

	if _, console := src.(*consoleSource); !console && s.rules.Bool(gamerule.LogAdminCommands) {
		s.log.Info(line.PlainText())
	}
}

// Name implements command.Source.
func (p *Player) Name() text.Component {
	return p.displayName()
}

// PermissionLevel implements command.Source.
func (p *Player) PermissionLevel() int {
	return p.permission
}

// AcceptsSuccess implements command.Source: players see what their commands
// did while the send_command_feedback game rule is on.
func (p *Player) AcceptsSuccess() bool {
	return p.session.srv.rules.Bool(gamerule.SendCommandFeedback)
}

// InformsAdmins implements command.Source.
func (p *Player) InformsAdmins() bool {
	return true
}
