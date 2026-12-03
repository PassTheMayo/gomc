package server

import (
	"main/src/command"
	"main/src/text"
)

// registerKickCommand adds vanilla's /kick <targets> [<reason>], with which
// operators of level 3 disconnect players.
func (s *Server) registerKickCommand() {
	s.commands.Register(command.Literal("kick",
		command.Players("targets",
			command.Message("reason").Executes(func(ctx *command.Context) {
				s.kickPlayer(ctx, ctx.String("targets"), text.Text(ctx.String("reason")))
			}),
		).Executes(func(ctx *command.Context) {
			s.kickPlayer(ctx, ctx.String("targets"), text.Translatable("multiplayer.disconnect.kicked"))
		}),
	), command.LevelAdmins)
}

// kickPlayer disconnects the player a command names, telling it why, like
// vanilla's KickCommand.
func (s *Server) kickPlayer(ctx *command.Context, name string, reason text.Component) {
	target := s.playerByName(name)

	if target == nil {
		ctx.Fail(text.Translatable("argument.entity.notfound.player"))
		return
	}

	target.session.disconnect(reason)
	ctx.Success(text.Translatable("commands.kick.success", target.displayName(), reason), true)
}
