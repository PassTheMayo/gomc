package server

import (
	"fmt"
	"strconv"
	"strings"

	"main/src/command"
	"main/src/profile"
	"main/src/text"
	"main/src/userlist"
)

// openWhitelist reads whitelist.json from beside the configuration file,
// creating it if it doesn't exist, and turns the whitelist on if white_list
// says so.
func (s *Server) openWhitelist() error {
	var err error

	s.whitelist, err = userlist.Open[userlist.WhitelistEntry](s.conf.FilePath("whitelist.json"))
	s.whitelistOn.Store(s.conf.WhiteList)

	return err
}

// isWhitelisted reports whether a player may join as far as the whitelist
// is concerned: while it is on, only listed players and operators may.
func (s *Server) isWhitelisted(prof profile.GameProfile) bool {
	return !s.whitelistOn.Load() || s.isOperator(prof.Name) || s.whitelist.Contains(prof.ID.String())
}

// kickUnlistedPlayers kicks players missing from the whitelist while it is
// on and enforce_whitelist is set, like vanilla, which kicks unlisted
// operators too, though they may join again.
func (s *Server) kickUnlistedPlayers() {
	if !s.conf.EnforceWhitelist || !s.whitelistOn.Load() {
		return
	}

	for _, p := range s.joinedPlayers() {
		if !s.whitelist.Contains(p.Profile.ID.String()) {
			p.session.disconnect(text.Translatable("multiplayer.disconnect.not_whitelisted"))
		}
	}
}

// registerWhitelistCommand adds vanilla's /whitelist, with which operators
// of level 3 turn the whitelist on and off, list, add and remove players
// and reload whitelist.json.
func (s *Server) registerWhitelistCommand() {
	s.commands.Register(command.Literal("whitelist",
		command.Literal("on").Executes(func(ctx *command.Context) { s.switchWhitelist(ctx, true) }),
		command.Literal("off").Executes(func(ctx *command.Context) { s.switchWhitelist(ctx, false) }),
		command.Literal("list").Executes(s.listWhitelist),
		command.Literal("add", command.GameProfile("targets").Executes(func(ctx *command.Context) {
			s.addToWhitelist(ctx, ctx.String("targets"))
		})),
		command.Literal("remove", command.GameProfile("targets").Executes(func(ctx *command.Context) {
			s.removeFromWhitelist(ctx, ctx.String("targets"))
		})),
		command.Literal("reload").Executes(s.reloadWhitelist),
	), command.LevelAdmins)
}

// switchWhitelist turns the whitelist on or off and saves white_list to the
// configuration file, like vanilla saves server.properties.
func (s *Server) switchWhitelist(ctx *command.Context, on bool) {
	if s.whitelistOn.Swap(on) == on {
		if on {
			ctx.Fail(text.Translatable("commands.whitelist.alreadyOn"))
		} else {
			ctx.Fail(text.Translatable("commands.whitelist.alreadyOff"))
		}

		return
	}

	if err := s.conf.Persist("white_list", strconv.FormatBool(on)); err != nil {
		s.log.Error("Couldn't save the whitelist setting", "error", err)
	}

	if !on {
		ctx.Success(text.Translatable("commands.whitelist.disabled"), true)
		return
	}

	ctx.Success(text.Translatable("commands.whitelist.enabled"), true)
	s.kickUnlistedPlayers()
}

// listWhitelist shows the players on the whitelist.
func (s *Server) listWhitelist(ctx *command.Context) {
	entries := s.whitelist.Entries()

	if len(entries) == 0 {
		ctx.Success(text.Translatable("commands.whitelist.none"), false)
		return
	}

	names := make([]string, len(entries))

	for i, e := range entries {
		names[i] = e.Name
	}

	ctx.Success(text.Translatable("commands.whitelist.list", text.Text(fmt.Sprint(len(names))), text.Text(strings.Join(names, ", "))), false)
}

// addToWhitelist adds the player a command names to the whitelist.
func (s *Server) addToWhitelist(ctx *command.Context, name string) {
	prof, ok := s.resolveProfile(name)

	if !ok {
		ctx.Fail(text.Translatable("argument.player.unknown"))
		return
	}

	if s.whitelist.Contains(prof.ID.String()) {
		ctx.Fail(text.Translatable("commands.whitelist.add.failed"))
		return
	}

	if err := s.whitelist.Add(userlist.WhitelistEntry{UUID: prof.ID, Name: prof.Name}); err != nil {
		s.log.Warn("Could not save the list after adding a user", "error", err)
	}

	ctx.Success(text.Translatable("commands.whitelist.add.success", text.Text(prof.Name)), true)
}

// removeFromWhitelist removes the player a command names from the
// whitelist and kicks it if it may no longer stay.
func (s *Server) removeFromWhitelist(ctx *command.Context, name string) {
	prof, ok := s.resolveProfile(name)

	if !ok {
		ctx.Fail(text.Translatable("argument.player.unknown"))
		return
	}

	removed, err := s.whitelist.Remove(prof.ID.String())

	if err != nil {
		s.log.Warn("Could not save the list after removing a user", "error", err)
	}

	if !removed {
		ctx.Fail(text.Translatable("commands.whitelist.remove.failed"))
		return
	}

	ctx.Success(text.Translatable("commands.whitelist.remove.success", text.Text(prof.Name)), true)
	s.kickUnlistedPlayers()
}

// reloadWhitelist reads whitelist.json again and kicks the players it no
// longer lists.
func (s *Server) reloadWhitelist(ctx *command.Context) {
	if err := s.whitelist.Reload(); err != nil {
		s.log.Warn("Failed to load white-list", "error", err)
	}

	ctx.Success(text.Translatable("commands.whitelist.reloaded"), true)
	s.kickUnlistedPlayers()
}
