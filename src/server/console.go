package server

import (
	"strings"

	"main/src/command"
	"main/src/text"
)

// consoleSource is the server console as a command source, like vanilla's
// MinecraftServer: it may use every command and sees replies in the log.
type consoleSource struct {
	s *Server
}

// Name implements command.Source.
func (c *consoleSource) Name() text.Component {
	return text.Text("Server")
}

// PermissionLevel implements command.Source.
func (c *consoleSource) PermissionLevel() int {
	return command.LevelOwners
}

// Reply implements command.Source by logging the message.
func (c *consoleSource) Reply(msg text.Component) {
	c.s.log.Info(msg.PlainText())
}

// AcceptsSuccess implements command.Source.
func (c *consoleSource) AcceptsSuccess() bool {
	return true
}

// InformsAdmins implements command.Source: operators see what the console
// did while broadcast_console_to_ops is on.
func (c *consoleSource) InformsAdmins() bool {
	return c.s.conf.BroadcastConsoleToOps
}

// RunConsoleCommand runs a command typed into the server console, with or
// without its leading slash, like vanilla's handleConsoleInput.
func (s *Server) RunConsoleCommand(line string) {
	line = strings.TrimPrefix(strings.TrimSpace(line), "/")

	if line == "" {
		return
	}

	s.commands.Execute(&consoleSource{s: s}, line)
}
