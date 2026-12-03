package server

import (
	"main/src/command"
	"main/src/gamerule"
	"main/src/packet"
	"main/src/text"
)

// registerGameModeCommand adds /gamemode <gamemode> [<target>], which
// operators use to change their own or another player's game mode, and
// handles their game mode switcher, which works like the command.
func (s *Server) registerGameModeCommand() {
	on(&s.router, func(p *Player, pk *packet.ChangeGameMode) {
		if p.permission < command.LevelGamemasters {
			p.session.log.Warn("Player tried to change game mode without permission", "game_mode", packet.GameModeNames[pk.GameMode])
			return
		}

		s.switchGameMode(p, p, pk.GameMode)
	})

	s.commands.Register(command.Literal("gamemode",
		command.GameMode("gamemode",
			command.Players("target").Executes(func(ctx *command.Context) {
				target := s.playerByName(ctx.String("target"))

				if target == nil {
					ctx.Fail(text.Translatable("argument.entity.notfound.player"))
					return
				}

				s.changeGameMode(ctx, target)
			}),
		).Executes(func(ctx *command.Context) {
			p, ok := ctx.Source.(*Player)

			if !ok {
				ctx.Fail(text.Translatable("permissions.requires.player"))
				return
			}

			s.changeGameMode(ctx, p)
		}),
	), command.LevelGamemasters)
}

// changeGameMode sets the target's game mode from the command's argument.
func (s *Server) changeGameMode(ctx *command.Context, target *Player) {
	s.switchGameMode(ctx.Source, target, ctx.GameMode("gamemode"))
}

// switchGameMode sets a player's game mode for a command source and tells
// the source, operators and, while command feedback is on, the player, like
// vanilla's GameModeCommand.setGameMode. Like vanilla, nothing is shown when
// the player is already in that game mode.
func (s *Server) switchGameMode(src command.Source, target *Player, mode int32) {
	if !s.setGameMode(target, mode) {
		return
	}

	name := text.Translatable("gameMode." + packet.GameModeNames[mode])

	if src == command.Source(target) {
		s.commands.Report(src, text.Translatable("commands.gamemode.success.self", name), true)
		return
	}

	if s.rules.Bool(gamerule.SendCommandFeedback) {
		target.Reply(text.Translatable("gameMode.changed", name))
	}

	s.commands.Report(src, text.Translatable("commands.gamemode.success.other", target.displayName(), name), true)
}
