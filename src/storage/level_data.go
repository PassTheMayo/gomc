package storage

import (
	"maps"
	"path/filepath"
	"slices"

	"main/src/protocol"
)

// The level file holds: magic "GMCL", version u8, seed i64, game time i64,
// generator name as a VarInt length-prefixed string. Version 2 adds the
// overworld clock's ticks i64, whether the difficulty is locked and whether
// the world is hardcore as bools, and a VarInt count of game rules, each a
// name and its value as strings. The difficulty itself is a setting, like on
// the vanilla server, so it isn't saved.
const (
	levelMagic   = "GMCL"
	levelVersion = 2

	// maxGameRules bounds the game rule count read from a level file.
	maxGameRules = 1024
)

// LevelData is the persisted metadata of a world. ClockTicks is the time of
// day of the overworld clock, which stops while the advance_time game rule
// is off. GameRules holds the game rules by name.
type LevelData struct {
	Seed             int64
	GameTime         int64
	Generator        string
	ClockTicks       int64
	DifficultyLocked bool
	Hardcore         bool
	GameRules        map[string]string
}

func (s *Store) levelPath() string {
	return filepath.Join(s.dir, "level.dat")
}

// LoadLevel returns the saved level metadata and whether it exists. Worlds
// saved before version 2 kept the clock with the game time.
func (s *Store) LoadLevel() (LevelData, bool, error) {
	r, fileVersion, found, err := readVersioned(s.levelPath(), levelMagic, levelVersion)

	if !found || err != nil {
		return LevelData{}, false, err
	}

	l := LevelData{Seed: r.Long(), GameTime: r.Long(), Generator: r.String(64)}
	l.ClockTicks = l.GameTime

	if fileVersion >= 2 {
		l.ClockTicks = r.Long()
		l.DifficultyLocked = r.Bool()
		l.Hardcore = r.Bool()
		l.GameRules = make(map[string]string)

		for i, n := 0, r.Length(maxGameRules); i < n && r.Err() == nil; i++ {
			name := r.String(256)
			l.GameRules[name] = r.String(256)
		}
	}

	if err = r.Finish(); err != nil {
		return LevelData{}, false, err
	}

	return l, true, nil
}

// SaveLevel stores the level metadata.
func (s *Store) SaveLevel(l LevelData) error {
	return writeVersioned(s.levelPath(), levelMagic, levelVersion, func(w *protocol.Writer) {
		w.Long(l.Seed)
		w.Long(l.GameTime)
		w.String(l.Generator)
		w.Long(l.ClockTicks)
		w.Bool(l.DifficultyLocked)
		w.Bool(l.Hardcore)

		names := slices.Sorted(maps.Keys(l.GameRules))
		w.VarInt(int32(len(names)))

		for _, name := range names {
			w.String(name)
			w.String(l.GameRules[name])
		}
	})
}
