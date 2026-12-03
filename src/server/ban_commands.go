package server

import (
	"fmt"

	"main/src/command"
	"main/src/text"
	"main/src/userlist"
)

// registerBanCommands adds vanilla's /ban, /ban-ip, /pardon, /pardon-ip and
// /banlist, which operators of level 3 use to keep players and addresses
// out of the server.
func (s *Server) registerBanCommands() {
	s.commands.Register(command.Literal("ban",
		command.GameProfile("targets",
			command.Message("reason").Executes(func(ctx *command.Context) {
				s.banPlayer(ctx, ctx.String("targets"), ctx.String("reason"))
			}),
		).Executes(func(ctx *command.Context) { s.banPlayer(ctx, ctx.String("targets"), "") }),
	), command.LevelAdmins)

	s.commands.Register(command.Literal("ban-ip",
		command.Word("target",
			command.Message("reason").Executes(func(ctx *command.Context) {
				s.banIPOrPlayer(ctx, ctx.String("target"), ctx.String("reason"))
			}),
		).Executes(func(ctx *command.Context) { s.banIPOrPlayer(ctx, ctx.String("target"), "") }),
	), command.LevelAdmins)

	s.commands.Register(command.Literal("pardon",
		command.GameProfile("targets").Executes(func(ctx *command.Context) { s.pardonPlayer(ctx, ctx.String("targets")) }),
	), command.LevelAdmins)

	s.commands.Register(command.Literal("pardon-ip",
		command.Word("target").Executes(func(ctx *command.Context) { s.pardonIP(ctx, ctx.String("target")) }),
	), command.LevelAdmins)

	s.commands.Register(command.Literal("banlist",
		command.Literal("ips").Executes(func(ctx *command.Context) { showBanList(ctx, ipBanEntries(s.ipBans.Entries())) }),
		command.Literal("players").Executes(func(ctx *command.Context) { showBanList(ctx, userBanEntries(s.bans.Entries())) }),
	).Executes(func(ctx *command.Context) {
		showBanList(ctx, append(userBanEntries(s.bans.Entries()), ipBanEntries(s.ipBans.Entries())...))
	}), command.LevelAdmins)
}

// banPlayer bans the player a command names and kicks it if it is online,
// like vanilla's BanPlayerCommands.
func (s *Server) banPlayer(ctx *command.Context, name, reason string) {
	prof, ok := s.resolveProfile(name)

	if !ok {
		ctx.Fail(text.Translatable("argument.player.unknown"))
		return
	}

	if s.bans.Contains(prof.ID.String()) {
		ctx.Fail(text.Translatable("commands.ban.failed"))
		return
	}

	ban := userlist.UserBan{UUID: prof.ID, Name: prof.Name, Ban: userlist.NewBan(banSource(ctx.Source), reason)}

	if err := s.bans.Add(ban); err != nil {
		s.log.Warn("Could not save the list after adding a user", "error", err)
	}

	ctx.Success(text.Translatable("commands.ban.success", text.Text(prof.Name), ban.ReasonMessage()), true)

	if p := s.playerByID(prof.ID); p != nil {
		p.session.disconnect(text.Translatable("multiplayer.disconnect.banned"))
	}
}

// banIPOrPlayer bans an address, or the address of the online player a
// command names, like vanilla's BanIpCommands.
func (s *Server) banIPOrPlayer(ctx *command.Context, target, reason string) {
	if ip, ok := parseIP(target); ok {
		s.banIP(ctx, ip, reason)
		return
	}

	if p := s.playerByName(target); p != nil {
		s.banIP(ctx, p.session.addr, reason)
		return
	}

	ctx.Fail(text.Translatable("commands.banip.invalid"))
}

// banIP bans an address and kicks the players who joined from it.
func (s *Server) banIP(ctx *command.Context, ip, reason string) {
	if s.ipBans.Contains(ip) {
		ctx.Fail(text.Translatable("commands.banip.failed"))
		return
	}

	players := s.playersWithAddress(ip)
	ban := userlist.IPBan{IP: ip, Ban: userlist.NewBan(banSource(ctx.Source), reason)}

	if err := s.ipBans.Add(ban); err != nil {
		s.log.Warn("Could not save the list after adding a user", "error", err)
	}

	ctx.Success(text.Translatable("commands.banip.success", text.Text(ip), ban.ReasonMessage()), true)

	if len(players) > 0 {
		names := make([]text.Component, len(players))

		for i, p := range players {
			names[i] = p.displayName()
		}

		ctx.Success(text.Translatable("commands.banip.info", text.Text(fmt.Sprint(len(players))), text.List(names)), true)
	}

	for _, p := range players {
		p.session.disconnect(text.Translatable("multiplayer.disconnect.ip_banned"))
	}
}

// pardonPlayer lifts the ban of the player a command names, like vanilla's
// PardonCommand.
func (s *Server) pardonPlayer(ctx *command.Context, name string) {
	prof, ok := s.resolveProfile(name)

	if !ok {
		ctx.Fail(text.Translatable("argument.player.unknown"))
		return
	}

	removed, err := s.bans.Remove(prof.ID.String())

	if err != nil {
		s.log.Warn("Could not save the list after removing a user", "error", err)
	}

	if !removed {
		ctx.Fail(text.Translatable("commands.pardon.failed"))
		return
	}

	ctx.Success(text.Translatable("commands.pardon.success", text.Text(prof.Name)), true)
}

// pardonIP lifts the ban of an address, like vanilla's PardonIpCommand.
func (s *Server) pardonIP(ctx *command.Context, target string) {
	ip, ok := parseIP(target)

	if !ok {
		ctx.Fail(text.Translatable("commands.pardonip.invalid"))
		return
	}

	removed, err := s.ipBans.Remove(ip)

	if err != nil {
		s.log.Warn("Could not save the list after removing a user", "error", err)
	}

	if !removed {
		ctx.Fail(text.Translatable("commands.pardonip.failed"))
		return
	}

	ctx.Success(text.Translatable("commands.pardonip.success", text.Text(ip)), true)
}

// banListEntry is a ban as /banlist shows it.
type banListEntry struct {
	name text.Component
	ban  userlist.Ban
}

func userBanEntries(bans []userlist.UserBan) []banListEntry {
	out := make([]banListEntry, len(bans))

	for i, b := range bans {
		out[i] = banListEntry{name: text.Text(b.Name), ban: b.Ban}
	}

	return out
}

func ipBanEntries(bans []userlist.IPBan) []banListEntry {
	out := make([]banListEntry, len(bans))

	for i, b := range bans {
		out[i] = banListEntry{name: text.Text(b.IP), ban: b.Ban}
	}

	return out
}

// showBanList lists bans with who made them and why, like vanilla's
// BanListCommands.
func showBanList(ctx *command.Context, entries []banListEntry) {
	if len(entries) == 0 {
		ctx.Success(text.Translatable("commands.banlist.none"), false)
		return
	}

	ctx.Success(text.Translatable("commands.banlist.list", text.Text(fmt.Sprint(len(entries)))), false)

	for _, e := range entries {
		ctx.Success(text.Translatable("commands.banlist.entry", e.name, text.Text(e.ban.Source), e.ban.ReasonMessage()), false)
	}
}
