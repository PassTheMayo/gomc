package block

import (
	"math/rand/v2"
	"testing"
)

// testWorld is a small world for testing block behaviour: every position
// holds air until set, and effects are recorded instead of shown.
type testWorld struct {
	blocks map[Pos]StateID
	ticks  map[Pos]*Block
	delays map[Pos]int
	events []int32
	sounds []string
	drops  []Pos
	popped map[string]int32
	fallen []Pos
	rand   *rand.Rand
}

func newTestWorld() *testWorld {
	return &testWorld{
		blocks: make(map[Pos]StateID),
		ticks:  make(map[Pos]*Block),
		delays: make(map[Pos]int),
		popped: make(map[string]int32),
		rand:   rand.New(rand.NewPCG(1, 2)),
	}
}

func (w *testWorld) Block(pos Pos) StateID {
	if s, ok := w.blocks[pos]; ok {
		return s
	}

	return Air
}

func (w *testWorld) InBounds(pos Pos) bool {
	return pos.Y >= -64 && pos.Y < 320
}

func (w *testWorld) Set(pos Pos, s StateID) bool {
	w.blocks[pos] = s

	return true
}

func (w *testWorld) ScheduleTick(pos Pos, b *Block, delay int) {
	if _, scheduled := w.ticks[pos]; !scheduled {
		w.ticks[pos], w.delays[pos] = b, delay
	}
}

func (w *testWorld) HasScheduledTick(pos Pos, b *Block) bool {
	return w.ticks[pos] == b
}

func (w *testWorld) PlaySound(_ Pos, sound string, _, _ float32, _ User) {
	w.sounds = append(w.sounds, sound)
}

func (w *testWorld) LevelEvent(_ Pos, event, _ int32) {
	w.events = append(w.events, event)
}

func (w *testWorld) Pop(_ Pos, item string, count int32) {
	w.popped[item] += count
}

func (w *testWorld) DropLoot(pos Pos) {
	w.drops = append(w.drops, pos)
}

func (w *testWorld) Fall(pos Pos, _ StateID, _ FallOptions) {
	w.fallen = append(w.fallen, pos)
	w.blocks[pos] = Air
}

func (w *testWorld) Random() *rand.Rand {
	return w.rand
}

// level returns the world with vanilla's update rules.
func (w *testWorld) level() Level {
	return Level{Store: w}
}

// set puts a state written like "oak_log[axis=y]" at a position, without
// any updates.
func (w *testWorld) set(x, y, z int, spec string) {
	w.blocks[Pos{x, y, z}] = MustParse(spec)
}

// at returns the state at a position as text.
func (w *testWorld) at(x, y, z int) string {
	return w.Block(Pos{x, y, z}).String()
}

// runTicks runs every scheduled tick, and those they schedule, a few times.
func (w *testWorld) runTicks() {
	for range 16 {
		due := w.ticks
		w.ticks, w.delays = make(map[Pos]*Block), make(map[Pos]int)

		for pos, b := range due {
			if s := w.Block(pos); ByState(s) == b {
				Tick(s, w.level(), pos)
			}
		}
	}
}

// testUser is a player that clicks blocks.
type testUser struct {
	held     string
	facing   Direction
	hungry   bool
	eaten    int32
	given    []string
	consumed int
}

func (u *testUser) Facing() Direction      { return u.facing }
func (u *testUser) HeldItem() string       { return u.held }
func (u *testUser) ConsumeHeld()           { u.consumed++ }
func (u *testUser) MayBuild() bool         { return true }
func (u *testUser) CanEat() bool           { return u.hungry }
func (u *testUser) Eat(n int32, _ float32) { u.eaten += n }
func (u *testUser) Give(item string)       { u.given = append(u.given, item) }

// click describes a click on a face of the block at a position, at a height
// within the block, by a player looking with yaw and pitch.
type click struct {
	x, y, z    int
	face       Direction
	height     float64
	yaw, pitch float32
	sneaking   bool
}

// place clicks with a block item and applies what it places, with updates.
// It reports whether anything was placed.
func (w *testWorld) place(t *testing.T, item string, c click) bool {
	t.Helper()

	dx, dy, dz := c.face.Offset()
	hit := Hit{
		Pos: Pos{c.x, c.y, c.z}, Face: c.face,
		X: float64(c.x) + 0.5 + float64(dx)*0.5, Y: float64(c.y) + c.height, Z: float64(c.z) + 0.5 + float64(dz)*0.5,
	}

	if !c.face.Horizontal() {
		hit.Y = float64(c.y) + 0.5 + float64(dy)*0.5
	}

	ctx := &PlaceContext{World: w, Hit: hit, Yaw: c.yaw, Pitch: c.pitch, SecondaryUse: c.sneaking, Item: "minecraft:" + item}
	placements, ok := PlaceItem(ctx)

	if !ok {
		return false
	}

	for _, p := range placements {
		w.level().SetBlock(p.Pos, p.State, UpdateAll)
	}

	PlacedBy(placements[0].State, w.level(), placements[0].Pos)

	return true
}

// use right clicks the block at a position with what a user holds.
func (w *testWorld) use(x, y, z int, u *testUser) Result {
	pos := Pos{x, y, z}

	return Use(w.Block(pos), w.level(), pos, u, Hit{Pos: pos, Face: Up, X: float64(x) + 0.5, Y: float64(y) + 1, Z: float64(z) + 0.5}, true)
}

// floor fills a square of stone at y=0 around the origin.
func (w *testWorld) floor() {
	for x := -8; x <= 8; x++ {
		for z := -8; z <= 8; z++ {
			w.set(x, 0, z, "stone")
		}
	}
}
