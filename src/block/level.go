package block

import (
	"math/rand/v2"

	"main/src/blockentity"
	"main/src/uuid"
)

// Reader is the blocks around a position, as block behaviour sees them.
type Reader interface {
	// Block returns the state at a position. Positions above and below the
	// world read as void air.
	Block(pos Pos) StateID

	// InBounds reports whether a position is inside the world's height.
	InBounds(pos Pos) bool
}

// Ticker is a Reader that can also schedule block ticks, which is all a
// block may do while its shape is updated.
type Ticker interface {
	Reader

	// ScheduleTick runs the tick hook of the block at a position after delay
	// game ticks, if the block is still b by then. A block has at most one
	// tick scheduled at a position.
	ScheduleTick(pos Pos, b *Block, delay int)

	// HasScheduledTick reports whether b has a tick scheduled at a position.
	HasScheduledTick(pos Pos, b *Block) bool
}

// Update says what else happens when a block changes, like the flags of
// vanilla's Level.setBlock. Every change is shown to players, and lets the
// blocks around it adjust their shape, as fences connecting and torches
// losing their support do.
type Update int

// Update flags.
const (
	// UpdateNeighbors also tells the blocks around the change that their
	// neighbour changed, which is how redstone parts and rails react.
	UpdateNeighbors Update = 1 << iota

	// UpdateBlock is a change that only concerns the block itself and the
	// shape of those around it, like a door opening.
	UpdateBlock Update = 0

	// UpdateAll is what placing or breaking a block does.
	UpdateAll = UpdateNeighbors
)

// maxUpdateDepth is how many block changes may follow from one another
// before the rest are dropped, like vanilla.
const maxUpdateDepth = 512

// World is the level block behaviour acts on.
type World interface {
	Ticker

	// SetBlock changes a block and reports whether it did.
	SetBlock(pos Pos, s StateID, update Update) bool

	// DestroyBlock breaks a block the way the world itself does, with its
	// break particles and sound, leaving the fluid it held behind. With drop
	// it leaves its loot, as if broken without a tool.
	DestroyBlock(pos Pos, drop bool) bool

	// PlaySound plays a block sound at the middle of a position to everyone
	// nearby except one user, whose client plays it itself; nil for no one.
	PlaySound(pos Pos, sound string, volume, pitch float32, except User)

	// LevelEvent shows a world event, such as a block's break particles, to
	// everyone near a position.
	LevelEvent(pos Pos, event, data int32)

	// Pop drops items out of a block, like vanilla's Block.popResource.
	Pop(pos Pos, item string, count int32)

	// DropLoot drops the loot of the block at a position, as if broken
	// without a tool, and leaves the block there.
	DropLoot(pos Pos)

	// Fall turns the block at a position into a falling block entity of
	// state s.
	Fall(pos Pos, s StateID, options FallOptions)

	// BlockEntity returns the data of the block entity at a position, or nil
	// if the block there keeps none.
	BlockEntity(pos Pos) blockentity.Entity

	// SetBlockEntity replaces the data of the block entity at a position,
	// and shows players what changed for them.
	SetBlockEntity(pos Pos, e blockentity.Entity)

	// Random returns the world's random source.
	Random() *rand.Rand
}

// Store is the bare world a Level works on: it changes single blocks and
// carries out effects, without any of the rules that follow from them.
type Store interface {
	Ticker

	// Set changes a block and reports whether it did.
	Set(pos Pos, s StateID) bool

	PlaySound(pos Pos, sound string, volume, pitch float32, except User)
	LevelEvent(pos Pos, event, data int32)
	Pop(pos Pos, item string, count int32)
	DropLoot(pos Pos)
	Fall(pos Pos, s StateID, options FallOptions)
	BlockEntity(pos Pos) blockentity.Entity
	SetBlockEntity(pos Pos, e blockentity.Entity)
	Random() *rand.Rand
}

// Level is a World over a Store: it follows every block change with the
// updates vanilla's Level.setBlock makes, so that fences connect, torches
// drop with their support and sand starts to fall.
type Level struct {
	Store
}

// SetBlock implements World.
func (l Level) SetBlock(pos Pos, s StateID, update Update) bool {
	return l.set(pos, s, update, maxUpdateDepth)
}

// DestroyBlock implements World.
func (l Level) DestroyBlock(pos Pos, drop bool) bool {
	return l.destroy(pos, drop, maxUpdateDepth)
}

func (l Level) set(pos Pos, s StateID, update Update, depth int) bool {
	old := l.Block(pos)

	if old == s || !l.InBounds(pos) || !l.Set(pos, s) {
		return false
	}

	Placed(s, l, pos, old)

	if update&UpdateNeighbors != 0 {
		for _, d := range neighborUpdateOrder {
			beside := pos.Offset(d)
			NeighborChanged(l.Block(beside), l, beside)
		}
	}

	if depth <= 0 {
		return true
	}

	// The changes that follow only concern shapes.
	update &^= UpdateNeighbors

	for _, indirect := range IndirectNeighbors(old, l, pos) {
		l.shapeChanged(indirect.Pos, indirect.From, update, depth-1)
	}

	for _, d := range shapeUpdateOrder {
		l.shapeChanged(pos.Offset(d), d.Opposite(), update, depth-1)
	}

	for _, indirect := range IndirectNeighbors(s, l, pos) {
		l.shapeChanged(indirect.Pos, indirect.From, update, depth-1)
	}

	return true
}

// shapeChanged lets the block at a position adjust to its neighbour in a
// direction having changed. A block that turns to air is destroyed, with
// its drops.
func (l Level) shapeChanged(pos Pos, from Direction, update Update, depth int) {
	if !l.InBounds(pos) {
		return
	}

	state := l.Block(pos)

	switch updated := UpdateShape(state, l, pos, from, l.Block(pos.Offset(from))); {
	case updated == state:
	case IsAir(updated):
		l.destroy(pos, true, depth)
	default:
		l.set(pos, updated, update, depth)
	}
}

func (l Level) destroy(pos Pos, drop bool, depth int) bool {
	state := l.Block(pos)

	if IsAir(state) {
		return false
	}

	// Fire goes out without break particles.
	if !fire.Has(state) {
		l.LevelEvent(pos, EventDestroyBlock, int32(state))
	}

	if drop {
		l.DropLoot(pos)
	}

	return l.set(pos, FluidState(state), UpdateAll, depth)
}

// User is whoever uses or places a block.
type User interface {
	// ID returns the user's UUID.
	ID() uuid.UUID

	// Position returns where the user stands.
	Position() (x, y, z float64)

	// Facing returns the horizontal direction the user faces.
	Facing() Direction

	// HeldItem returns the name of the item in the hand that clicked, or ""
	// for an empty hand.
	HeldItem() string

	// ConsumeHeld uses up one of the held item, unless the user never runs
	// out of items.
	ConsumeHeld()

	// MayBuild reports whether the user may change blocks.
	MayBuild() bool

	// CanEat reports whether the user is hungry enough to eat.
	CanEat() bool

	// Eat feeds the user.
	Eat(nutrition int32, saturationModifier float32)

	// Give puts an item into the user's inventory, or drops it at the
	// user's feet if it doesn't fit.
	Give(item string)

	// OpenSignEditor shows the user the editor of one side of the sign at a
	// position.
	OpenSignEditor(pos Pos, front bool)
}

// Result is what using a block did, like vanilla's InteractionResult.
type Result int

// Results of using a block.
const (
	// Pass means the block ignored the click, which then uses the held item.
	Pass Result = iota

	// Success means the block reacted and the user's arm swings.
	Success

	// Consume means the block took the click without anything to show.
	Consume

	// TryEmptyHand means the block has no use for the held item, so it is
	// used as if clicked with an empty hand.
	TryEmptyHand
)

// Consumes reports whether the click is used up.
func (r Result) Consumes() bool {
	return r == Success || r == Consume
}
