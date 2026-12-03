package world

import (
	"cmp"
	"slices"
)

// MaxTicksPerGameTick is how many scheduled ticks run in one game tick, like
// vanilla; the rest wait for the next.
const MaxTicksPerGameTick = 65536

// ScheduledTick is a tick a block or fluid asked for: at Trigger, a game
// time, the block or fluid named Type runs its tick at a position if it is
// still there. Ticks due at the same time run by Priority, lowest first, and
// then in the order they were scheduled.
type ScheduledTick struct {
	X, Y, Z  int
	Fluid    bool
	Type     string
	Trigger  int64
	Priority int8

	order int64
}

// SavedTick is a scheduled tick as it is stored with its chunk: Delay is
// how long it still had to wait when the chunk was saved, so that time
// stands still for it while the chunk is unloaded.
type SavedTick struct {
	X, Y, Z  int
	Fluid    bool
	Type     string
	Delay    int64
	Priority int8
}

// tickKey identifies what a tick is for; a position has at most one tick
// scheduled for a block or fluid.
type tickKey struct {
	x, y, z int
	fluid   bool
	typ     string
}

func (t ScheduledTick) key() tickKey {
	return tickKey{x: t.X, y: t.Y, z: t.Z, fluid: t.Fluid, typ: t.Type}
}

// compareTicks orders ticks the way they run.
func compareTicks(a, b ScheduledTick) int {
	return cmp.Or(cmp.Compare(a.Trigger, b.Trigger), cmp.Compare(a.Priority, b.Priority), cmp.Compare(a.order, b.order))
}

// schedule adds a tick unless one like it is waiting already, and reports
// whether it did.
func (c *Chunk) schedule(t ScheduledTick) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.scheduled[t.key()] {
		return false
	}

	if c.scheduled == nil {
		c.scheduled = make(map[tickKey]bool)
	}

	c.scheduled[t.key()] = true
	c.ticks = append(c.ticks, t)
	c.version++

	return true
}

// hasTick reports whether a tick is waiting.
func (c *Chunk) hasTick(key tickKey) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.scheduled[key]
}

// takeDue removes the ticks due by now and returns them with the number
// still waiting.
func (c *Chunk) takeDue(now int64) (due []ScheduledTick, waiting int) {
	c.mu.Lock()
	defer c.mu.Unlock()

	kept := c.ticks[:0]

	for _, t := range c.ticks {
		if t.Trigger > now {
			kept = append(kept, t)
			continue
		}

		due = append(due, t)
		delete(c.scheduled, t.key())
	}

	clear(c.ticks[len(kept):])
	c.ticks = kept

	if len(due) > 0 {
		c.version++
	}

	return due, len(kept)
}

// restore puts back ticks that were taken but didn't get to run.
func (c *Chunk) restore(ticks []ScheduledTick) {
	c.mu.Lock()
	defer c.mu.Unlock()

	for _, t := range ticks {
		if c.scheduled == nil {
			c.scheduled = make(map[tickKey]bool)
		}

		c.scheduled[t.key()] = true
		c.ticks = append(c.ticks, t)
	}
}

// SavedTicks returns the chunk's scheduled ticks for storing, with the time
// each still has to wait.
func (c *Chunk) SavedTicks() []SavedTick {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.clock == nil {
		return slices.Clone(c.saved)
	}

	now := c.clock()
	out := make([]SavedTick, len(c.ticks))

	for i, t := range c.ticks {
		out[i] = SavedTick{X: t.X, Y: t.Y, Z: t.Z, Fluid: t.Fluid, Type: t.Type, Delay: t.Trigger - now, Priority: t.Priority}
	}

	return out
}

// RestoreTicks gives a chunk read from storage its scheduled ticks, which
// start to count down again once a world loads the chunk.
func (c *Chunk) RestoreTicks(saved []SavedTick) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.saved = saved
}

// start lets the chunk's stored ticks count down again on a world's clock,
// in the order they were stored, and reports whether it has any.
func (c *Chunk) start(w *World) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := w.now()
	c.clock = w.now

	for _, s := range c.saved {
		t := ScheduledTick{X: s.X, Y: s.Y, Z: s.Z, Fluid: s.Fluid, Type: s.Type, Trigger: now + s.Delay, Priority: s.Priority, order: w.tickOrder.Add(1)}

		if c.scheduled == nil {
			c.scheduled = make(map[tickKey]bool)
		}

		c.scheduled[t.key()] = true
		c.ticks = append(c.ticks, t)
	}

	c.saved = nil

	return len(c.ticks) > 0
}

// now returns the world's game time.
func (w *World) now() int64 {
	if w.Clock == nil {
		return 0
	}

	return w.Clock()
}

// ScheduleTick asks for the block, or with fluid the fluid, named typ to be
// ticked at a position delay game ticks from now. It does nothing if such a
// tick is already waiting there or the chunk isn't loaded.
func (w *World) ScheduleTick(x, y, z int, fluid bool, typ string, delay int64, priority int8) {
	pos := ChunkPos{X: int32(x >> 4), Z: int32(z >> 4)}
	c := w.loaded(pos)

	if c == nil {
		return
	}

	t := ScheduledTick{X: x, Y: y, Z: z, Fluid: fluid, Type: typ, Trigger: w.now() + delay, Priority: priority, order: w.tickOrder.Add(1)}

	if !c.schedule(t) {
		return
	}

	w.mu.Lock()
	defer w.mu.Unlock()

	// A chunk unloaded meanwhile has stopped ticking.
	if e, ok := w.chunks[pos]; ok && e.chunk == c {
		w.ticking[pos] = c
	}
}

// HasScheduledTick reports whether a tick for a block or fluid is waiting at
// a position.
func (w *World) HasScheduledTick(x, y, z int, fluid bool, typ string) bool {
	c := w.loaded(ChunkPos{X: int32(x >> 4), Z: int32(z >> 4)})

	return c != nil && c.hasTick(tickKey{x: x, y: y, z: z, fluid: fluid, typ: typ})
}

// DueTicks removes and returns the scheduled ticks that are due in the
// loaded chunks ticking accepts, in the order they run, up to
// MaxTicksPerGameTick. Ticks in other chunks wait, however late, until their
// chunk ticks again. The ticks are taken while the world is locked, so a
// chunk that is being unloaded keeps its own.
func (w *World) DueTicks(ticking func(ChunkPos) bool) []ScheduledTick {
	now := w.now()

	w.mu.Lock()
	defer w.mu.Unlock()

	var due []ScheduledTick

	for pos, c := range w.ticking {
		if !ticking(pos) {
			continue
		}

		taken, waiting := c.takeDue(now)
		due = append(due, taken...)

		if waiting == 0 {
			delete(w.ticking, pos)
		}
	}

	slices.SortFunc(due, compareTicks)

	if len(due) <= MaxTicksPerGameTick {
		return due
	}

	for _, t := range due[MaxTicksPerGameTick:] {
		pos := ChunkPos{X: int32(t.X >> 4), Z: int32(t.Z >> 4)}

		if e, ok := w.chunks[pos]; ok && e.chunk != nil {
			e.chunk.restore([]ScheduledTick{t})
			w.ticking[pos] = e.chunk
		}
	}

	return due[:MaxTicksPerGameTick]
}
