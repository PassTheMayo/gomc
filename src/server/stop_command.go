package server

import (
	"main/src/command"
	"main/src/text"
)

// registerStopCommand adds /stop, which saves the world and stops the
// server, like vanilla's StopCommand.
func (s *Server) registerStopCommand() {
	s.commands.Register(command.Literal("stop").Executes(func(ctx *command.Context) {
		ctx.Success(text.Translatable("commands.stop.stopping"), true)
		s.stopOnce.Do(func() { close(s.stopping) })
	}), command.LevelOwners)
}

// Stopping returns a channel that is closed once a command asks the server
// to stop; whoever runs the server then calls Shutdown.
func (s *Server) Stopping() <-chan struct{} {
	return s.stopping
}
