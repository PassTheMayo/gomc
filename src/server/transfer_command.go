package server

import (
	"fmt"

	"main/src/command"
	"main/src/packet"
	"main/src/text"
)

// defaultPort is the port /transfer sends players to without one.
const defaultPort = 25565

// registerTransferCommand adds vanilla's /transfer <hostname> [<port>]
// [<players>], with which operators of level 3 send players to another
// server. Their clients join it with the transfer intent, which servers only
// accept with accepts_transfers.
func (s *Server) registerTransferCommand() {
	s.commands.Register(command.Literal("transfer",
		command.String("hostname",
			command.Integer("port", 1, 65535,
				command.Players("players").Executes(func(ctx *command.Context) {
					target := s.playerByName(ctx.String("players"))

					if target == nil {
						ctx.Fail(text.Translatable("argument.entity.notfound.player"))
						return
					}

					s.transfer(ctx, ctx.String("hostname"), ctx.Int("port"), target)
				}),
			).Executes(func(ctx *command.Context) { s.transferSelf(ctx, ctx.String("hostname"), ctx.Int("port")) }),
		).Executes(func(ctx *command.Context) { s.transferSelf(ctx, ctx.String("hostname"), defaultPort) }),
	), command.LevelAdmins)
}

// transferSelf transfers the player that ran the command.
func (s *Server) transferSelf(ctx *command.Context, host string, port int32) {
	p, ok := ctx.Source.(*Player)

	if !ok {
		ctx.Fail(text.Translatable("permissions.requires.player"))
		return
	}

	s.transfer(ctx, host, port, p)
}

// transfer sends players to another server, like vanilla's TransferCommand.
func (s *Server) transfer(ctx *command.Context, host string, port int32, players ...*Player) {
	if len(players) == 0 {
		ctx.Fail(text.Translatable("commands.transfer.error.no_players"))
		return
	}

	for _, p := range players {
		p.Send(&packet.Transfer{Host: host, Port: port})
	}

	hostArg, portArg := text.Text(host), text.Text(fmt.Sprint(port))

	if len(players) == 1 {
		ctx.Success(text.Translatable("commands.transfer.success.single", players[0].displayName(), hostArg, portArg), true)
		return
	}

	ctx.Success(text.Translatable("commands.transfer.success.multiple", text.Text(fmt.Sprint(len(players))), hostArg, portArg), true)
}
