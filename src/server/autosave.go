package server

import (
	"errors"
	"sync/atomic"
	"time"
)

// autosaveInterval is how often changed chunks, players and the level are
// saved, like the vanilla server, which keeps to five minutes whatever the
// tick rate.
const autosaveInterval = 5 * time.Minute

// registerAutosave saves the world in the background every five minutes.
func (s *Server) registerAutosave() {
	var running atomic.Bool

	last := time.Now()

	s.ticks.every(1, func(t *tick) {
		if t.now.Sub(last) < autosaveInterval || !running.CompareAndSwap(false, true) {
			return
		}

		last = t.now

		s.wg.Go(func() {
			defer running.Store(false)
			s.autosave(t.players)
		})
	})
}

// autosave saves changed chunks, the given players and the level.
func (s *Server) autosave(players []*Player) {
	err := s.world.Save()

	for _, p := range players {
		err = errors.Join(err, s.store.SavePlayer(p.Profile.ID, p.savedData()))
	}

	if err = errors.Join(err, s.store.SaveLevel(s.levelData())); err != nil {
		s.log.Error("Autosave failed", "error", err)
	}
}
