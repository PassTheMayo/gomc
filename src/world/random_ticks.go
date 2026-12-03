package world

import (
	"math/rand/v2"

	"main/src/block"
)

// BlockAt is a block at a position.
type BlockAt struct {
	X, Y, Z int
	State   block.StateID
}

// RandomTickBlocks picks speed random blocks in every section of the loaded
// chunks ticking accepts and returns those that take random ticks, like
// vanilla's ServerLevel.tickChunk. Sections without such blocks are
// skipped.
func (w *World) RandomTickBlocks(ticking func(ChunkPos) bool, speed int, r *rand.Rand) []BlockAt {
	if speed <= 0 {
		return nil
	}

	w.mu.Lock()
	var chunks []*Chunk

	for pos, e := range w.chunks {
		if e.chunk != nil && ticking(pos) {
			chunks = append(chunks, e.chunk)
		}
	}

	w.mu.Unlock()

	var out []BlockAt

	for _, c := range chunks {
		out = c.randomTickBlocks(out, speed, r)
	}

	return out
}

// randomTickBlocks appends the random blocks of the chunk that take random
// ticks.
func (c *Chunk) randomTickBlocks(out []BlockAt, speed int, r *rand.Rand) []BlockAt {
	c.mu.Lock()
	defer c.mu.Unlock()

	minX, minZ := int(c.Pos.X)*16, int(c.Pos.Z)*16

	for i, s := range c.sections {
		if s.ticking == 0 {
			continue
		}

		for range speed {
			n := r.IntN(4096)
			x, y, z := n&15, n>>8&15, n>>4&15

			if state := s.Block(x, y, z); block.RandomlyTicks(state) {
				out = append(out, BlockAt{X: minX + x, Y: c.dim.MinY + i*16 + y, Z: minZ + z, State: state})
			}
		}
	}

	return out
}
