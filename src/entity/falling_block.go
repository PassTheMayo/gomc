package entity

import (
	"math"

	"main/src/block"
	"main/src/packet"
	"main/src/physics"
	"main/src/registry"
	"main/src/uuid"
)

const (
	fallingBlockSize    = 0.98
	fallingBlockGravity = 0.04
	fallingBlockDrag    = 0.98

	// A falling block that has been outside the world for
	// fallingBlockOutsideTicks, or falling for fallingBlockLifetime, gives up.
	fallingBlockOutsideTicks = 100
	fallingBlockLifetime     = 600
)

var fallingBlockEntityType = registry.MustGet(registry.EntityType).MustID("minecraft:falling_block")

// FallingBlock is a block falling as an entity, like vanilla's
// FallingBlockEntity. Tick moves it; whoever owns the world decides what
// happens where it lands. It isn't safe for concurrent use.
type FallingBlock struct {
	id   int32
	uuid uuid.UUID

	// Block is the state that falls, which an anvil changes when it chips.
	// Options is how it falls, and Removed that it is gone from the world.
	Block   block.StateID
	Options block.FallOptions
	Removed bool

	start        block.Pos
	pos, vel     physics.Vec3
	onGround     bool
	time         int32
	fallDistance float64
}

// NewFallingBlock returns a block that starts to fall from a position.
func NewFallingBlock(id int32, state block.StateID, from block.Pos, options block.FallOptions) *FallingBlock {
	return &FallingBlock{
		id: id, uuid: uuid.New(), Block: state, Options: options, start: from,
		pos: physics.Vec3{X: float64(from.X) + 0.5, Y: float64(from.Y), Z: float64(from.Z) + 0.5},
	}
}

// ID implements Entity.
func (f *FallingBlock) ID() int32 { return f.id }

// UUID implements Entity.
func (f *FallingBlock) UUID() uuid.UUID { return f.uuid }

// Type implements Entity.
func (f *FallingBlock) Type() int32 { return fallingBlockEntityType }

// State implements Entity. Clients are told the block and where it started.
func (f *FallingBlock) State() State {
	return State{
		X: f.pos.X, Y: f.pos.Y, Z: f.pos.Z,
		VX: f.vel.X, VY: f.vel.Y, VZ: f.vel.Z,
		OnGround: f.onGround,
		Data:     int32(f.Block),
		Metadata: []packet.EntityDataValue{{
			Index: packet.DataFallingBlockStart, Type: packet.DataTypeBlockPos,
			Pos: packet.BlockPos{X: int32(f.start.X), Y: int32(f.start.Y), Z: int32(f.start.Z)},
		}},
	}
}

// Position returns where the block is.
func (f *FallingBlock) Position() physics.Vec3 {
	return f.pos
}

// BlockPos returns the block position the falling block is in.
func (f *FallingBlock) BlockPos() block.Pos {
	return block.Pos{X: floor(f.pos.X), Y: floor(f.pos.Y), Z: floor(f.pos.Z)}
}

// Box returns the block's bounding box.
func (f *FallingBlock) Box() physics.AABB {
	return physics.Box(f.pos, fallingBlockSize, fallingBlockSize)
}

// Tick lets the block fall for one game tick and reports whether it came to
// rest on something, along with how far it fell to get there.
func (f *FallingBlock) Tick(w physics.Blocks) (landed bool, fell float64) {
	f.time++
	f.vel.Y -= fallingBlockGravity

	moved := physics.Move(w, f.Box(), f.vel)
	f.pos = f.pos.Add(moved)
	f.onGround = !nearlyEqual(moved.Y, f.vel.Y) && f.vel.Y < 0

	if !nearlyEqual(moved.X, f.vel.X) {
		f.vel.X = 0
	}

	if !nearlyEqual(moved.Z, f.vel.Z) {
		f.vel.Z = 0
	}

	if !f.onGround {
		f.fallDistance -= math.Min(moved.Y, 0)

		return false, 0
	}

	fell, f.fallDistance = f.fallDistance, 0
	f.vel.Y = 0

	return true, fell
}

// Bounce is what a block's motion does when it lands, and Slow what the air
// does to it every tick.
func (f *FallingBlock) Bounce() {
	f.vel = physics.Vec3{X: f.vel.X * 0.7, Y: f.vel.Y * -0.5, Z: f.vel.Z * 0.7}
}

func (f *FallingBlock) Slow() {
	f.vel = physics.Vec3{X: f.vel.X * fallingBlockDrag, Y: f.vel.Y * fallingBlockDrag, Z: f.vel.Z * fallingBlockDrag}
}

// Speed returns how fast the block moves, squared.
func (f *FallingBlock) Speed() float64 {
	return f.vel.LengthSqr()
}

// Expired reports whether a block still in the air has fallen for too long,
// or left the world between minY and maxY for good.
func (f *FallingBlock) Expired(minY, maxY int) bool {
	y := floor(f.pos.Y)

	return f.time > fallingBlockOutsideTicks && (y <= minY || y > maxY) || f.time > fallingBlockLifetime
}
