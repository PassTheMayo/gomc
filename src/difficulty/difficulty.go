// Package difficulty provides the game difficulties, which scale damage and
// decide how harsh hunger is.
package difficulty

import (
	"slices"
	"strconv"
)

// Difficulty is a game difficulty, numbered like vanilla's.
type Difficulty int32

// Difficulties, from easiest to hardest.
const (
	Peaceful Difficulty = iota
	Easy
	Normal
	Hard
)

var names = [...]string{"peaceful", "easy", "normal", "hard"}

// All lists the difficulties in order.
var All = [...]Difficulty{Peaceful, Easy, Normal, Hard}

// Parse returns the difficulty with a name, like hard, or a number from 0
// to 3, which vanilla's server.properties accepts too.
func Parse(s string) (Difficulty, bool) {
	if i := slices.Index(names[:], s); i >= 0 {
		return Difficulty(i), true
	}

	if n, err := strconv.Atoi(s); err == nil && n >= 0 && n < len(names) {
		return Difficulty(n), true
	}

	return 0, false
}

// Name returns the difficulty's name, like hard.
func (d Difficulty) Name() string {
	return names[d]
}

// TranslationKey returns the key of the difficulty's name in the client's
// language files.
func (d Difficulty) TranslationKey() string {
	return "options.difficulty." + d.Name()
}
