package entity

import (
	"math"
	"math/rand/v2"

	"main/src/block"
	"main/src/physics"
)

// body is the position and motion of a small entity that falls and collides
// with blocks, like a dropped item or an experience orb: a cube of size
// blocks standing on its position.
type body struct {
	pos, vel physics.Vec3
	onGround bool
	size     float64
}

// Position returns where the body is.
func (b *body) Position() physics.Vec3 {
	return b.pos
}

// Box returns the body's bounding box.
func (b *body) Box() physics.AABB {
	return physics.Box(b.pos, b.size, b.size)
}

// move moves the body by its velocity, stopping at blocks unless it is stuck
// inside one. Landing on a slime block bounces it back up; other blocks stop
// it falling.
func (b *body) move(w physics.Blocks, stuck bool) {
	if stuck {
		b.pos = b.pos.Add(b.vel)
		return
	}

	moved := physics.Move(w, b.Box(), b.vel)
	b.pos = b.pos.Add(moved)

	vertical := !nearlyEqual(moved.Y, b.vel.Y)
	b.onGround = vertical && b.vel.Y < 0

	if !nearlyEqual(moved.X, b.vel.X) {
		b.vel.X = 0
	}

	if !nearlyEqual(moved.Z, b.vel.Z) {
		b.vel.Z = 0
	}

	if !vertical {
		return
	}

	if on, _ := w.Block(floor(b.pos.X), floor(b.pos.Y-0.2), floor(b.pos.Z)); block.ByState(on).Name == "minecraft:slime_block" {
		if b.vel.Y < 0 {
			b.vel.Y *= -0.8
		}

		return
	}

	b.vel.Y = 0
}

// moveTowardsClosestSpace pushes a body stuck inside a block towards the
// nearest open side, or up, like vanilla's Entity.moveTowardsClosestSpace.
func (b *body) moveTowardsClosestSpace(w physics.Blocks, r *rand.Rand, centerY float64) {
	bx, by, bz := floor(b.pos.X), floor(centerY), floor(b.pos.Z)
	frac := physics.Vec3{X: b.pos.X - float64(bx), Y: centerY - float64(by), Z: b.pos.Z - float64(bz)}

	sides := []struct {
		dx, dy, dz int
		distance   float64
	}{
		{0, 0, -1, frac.Z},
		{0, 0, 1, 1 - frac.Z},
		{-1, 0, 0, frac.X},
		{1, 0, 0, 1 - frac.X},
		{0, 1, 0, 1 - frac.Y},
	}

	best, closest := sides[4], math.MaxFloat64

	for _, side := range sides {
		if !physics.IsFullBlock(w, bx+side.dx, by+side.dy, bz+side.dz) && side.distance < closest {
			best, closest = side, side.distance
		}
	}

	speed := float64(r.Float32()*0.2 + 0.1)
	b.vel = physics.Vec3{X: b.vel.X * 0.75, Y: b.vel.Y * 0.75, Z: b.vel.Z * 0.75}

	switch {
	case best.dx != 0:
		b.vel.X = float64(best.dx) * speed
	case best.dy != 0:
		b.vel.Y = float64(best.dy) * speed
	default:
		b.vel.Z = float64(best.dz) * speed
	}
}

// blockFriction returns the friction of the block at a position. Unloaded
// blocks read as air, which has the friction of most blocks.
func blockFriction(w physics.Blocks, x, y, z float64) float32 {
	s, _ := w.Block(floor(x), floor(y), floor(z))

	return block.Friction(s)
}

func blockOf(v physics.Vec3) [3]int {
	return [3]int{floor(v.X), floor(v.Y), floor(v.Z)}
}

func floor(v float64) int {
	return int(math.Floor(v))
}

// nearlyEqual compares like vanilla's Mth.equal.
func nearlyEqual(a, b float64) bool {
	return math.Abs(b-a) < 1e-5
}
