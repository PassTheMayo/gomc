package server

import (
	"context"
	"errors"
	"time"

	"main/src/auth"
	"main/src/profile"
	"main/src/userlist"
	"main/src/uuid"
)

// profileLookupTimeout bounds looking an account up by name.
const profileLookupTimeout = 10 * time.Second

// openUserCache reads usercache.json from beside the configuration file,
// creating it if it doesn't exist.
func (s *Server) openUserCache() error {
	var err error

	s.userCache, err = userlist.Open[userlist.CachedProfile](s.conf.FilePath("usercache.json"))

	return err
}

// cacheProfile remembers whose a name is, as vanilla does for players who
// join and names it looks up.
func (s *Server) cacheProfile(prof profile.GameProfile) {
	if err := s.userCache.Add(userlist.NewCachedProfile(prof.ID, prof.Name)); err != nil {
		s.log.Warn("Couldn't save the user cache", "error", err)
	}
}

// resolveProfile finds the player a command names, online or not, like
// vanilla's game profile argument: an online player by name, then a name
// the cache remembers, ignoring case, or else the account with that name.
// Servers that don't authenticate players make the profile up from the
// name, as they do when such players join.
func (s *Server) resolveProfile(name string) (profile.GameProfile, bool) {
	if p := s.playerByName(name); p != nil {
		return profile.GameProfile{ID: p.Profile.ID, Name: p.Profile.Name}, true
	}

	if cached, ok := s.userCache.Get(userlist.CacheKey(name)); ok {
		return profile.GameProfile{ID: cached.UUID, Name: cached.Name}, true
	}

	prof, ok := s.lookUpProfile(name)

	if ok {
		s.cacheProfile(prof)
	}

	return prof, ok
}

// lookUpProfile finds the account with a name.
func (s *Server) lookUpProfile(name string) (profile.GameProfile, bool) {
	if !s.authenticatesPlayers() {
		return profile.GameProfile{ID: uuid.OfflinePlayer(name), Name: name}, true
	}

	if !validName.MatchString(name) {
		return profile.GameProfile{}, false
	}

	ctx, cancel := context.WithTimeout(context.Background(), profileLookupTimeout)
	defer cancel()

	prof, err := s.profiles.FindByName(ctx, name)

	if err != nil {
		if !errors.Is(err, auth.ErrProfileNotFound) {
			s.log.Warn("Couldn't look up a player", "name", name, "error", err)
		}

		return profile.GameProfile{}, false
	}

	return prof, true
}

// authenticatesPlayers reports whether players' profiles are authenticated,
// by Mojang or by the proxy they join through, so they have their accounts'
// UUIDs.
func (s *Server) authenticatesPlayers() bool {
	return s.conf.OnlineMode || s.conf.Velocity.Enabled
}
