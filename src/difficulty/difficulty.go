// Package difficulty provides the game difficulties, which scale damage and
// decide how harsh hunger is.
package difficulty

// Difficulty is a game difficulty, numbered like vanilla's.
type Difficulty int32

// Difficulties, from easiest to hardest.
const (
	Peaceful Difficulty = iota
	Easy
	Normal
	Hard
)
