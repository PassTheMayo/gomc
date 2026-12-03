package entity

import (
	"math"
	"math/rand/v2"

	"main/src/block"
	"main/src/packet"
	"main/src/physics"
	"main/src/registry"
	"main/src/uuid"
)

const (
	orbSize      = 0.5
	orbEyeHeight = orbSize * 0.85
	orbGravity   = 0.03
	orbDrag      = 0.98
	orbDespawn   = 6000

	// orbFollowRange is how near a player must be for orbs to drift towards
	// it.
	orbFollowRange = 8

	// orbMergeInterval is how often, in ticks, an orb merges with the orbs
	// around it, and orbMergeSpread spreads the work: orbs only merge into
	// orbs whose entity IDs differ by a multiple of it.
	orbMergeInterval = 20
	orbMergeSpread   = 40
)

var experienceOrbType = registry.MustGet(registry.EntityType).MustID("minecraft:experience_orb")

// orbValues are the worths experience is split into orbs of, largest first.
var orbValues = [...]int32{2477, 1237, 617, 307, 149, 73, 37, 17, 7, 3}

// OrbValue returns the worth of the largest orb experience points make, like
// vanilla's ExperienceOrb.getExperienceValue.
func OrbValue(points int32) int32 {
	for _, v := range orbValues {
		if points >= v {
			return v
		}
	}

	return 1
}

// OrbTarget is a player experience orbs may drift towards: where it stands
// and how high its eyes are.
type OrbTarget struct {
	ID        int32
	Pos       physics.Vec3
	EyeHeight float64
}

// ExperienceOrb is a ball of experience that falls, drifts towards the
// nearest player and merges with orbs of the same worth nearby, like
// vanilla's ExperienceOrb, until players collect it or it despawns after five
// minutes. It holds Count orbs merged into one, each worth Value points. It
// isn't safe for concurrent use.
type ExperienceOrb struct {
	id   int32
	uuid uuid.UUID
	body

	// Value is what each of the Count merged orbs is worth. Removed orbs are
	// gone from the world.
	Value   int32
	Count   int32
	Removed bool

	age       int32
	ticks     int32
	following int32
	impulse   bool
}

// NewExperienceOrb returns an orb worth value points at a position, thrown
// in a random direction, like vanilla's ExperienceOrb constructor.
func NewExperienceOrb(id, value int32, pos physics.Vec3, r *rand.Rand) *ExperienceOrb {
	vel := physics.Vec3{X: (r.Float64()*0.2 - 0.1) * 2, Y: r.Float64() * 0.2 * 2, Z: (r.Float64()*0.2 - 0.1) * 2}

	return &ExperienceOrb{id: id, uuid: uuid.New(), body: body{pos: pos, vel: vel, size: orbSize}, Value: value, Count: 1}
}

// ID implements Entity.
func (o *ExperienceOrb) ID() int32 { return o.id }

// UUID implements Entity.
func (o *ExperienceOrb) UUID() uuid.UUID { return o.uuid }

// Type implements Entity.
func (o *ExperienceOrb) Type() int32 { return experienceOrbType }

// State implements Entity: clients size orbs by their worth.
func (o *ExperienceOrb) State() State {
	return State{
		X: o.pos.X, Y: o.pos.Y, Z: o.pos.Z,
		VX: o.vel.X, VY: o.vel.Y, VZ: o.vel.Z,
		OnGround: o.onGround,
		Impulse:  o.impulse,
		Metadata: []packet.EntityDataValue{{Index: packet.DataExperienceValue, Type: packet.DataTypeInt, Int: o.Value}},
	}
}

// Tick advances the orb by one game tick, like vanilla's ExperienceOrb.tick,
// and reports whether it should merge with the orbs around it, once a
// second. targets are the players it may drift towards, without spectators
// or the dead.
func (o *ExperienceOrb) Tick(w physics.Blocks, r *rand.Rand, targets []OrbTarget) bool {
	o.ticks++
	before := o.vel
	stuck := physics.Collides(w, o.Box().Inflate(-1e-7, -1e-7, -1e-7))

	switch {
	case o.eyesInWater(w):
		o.vel = physics.Vec3{X: o.vel.X * float64(float32(0.99)), Y: min(o.vel.Y+float64(float32(5e-4)), float64(float32(0.06))), Z: o.vel.Z * float64(float32(0.99))}
	case !stuck:
		o.vel.Y -= orbGravity
	}

	if o.inLava(w) {
		o.vel = physics.Vec3{X: float64((r.Float32() - r.Float32()) * 0.2), Y: float64(float32(0.2)), Z: float64((r.Float32() - r.Float32()) * 0.2)}
	}

	following := o.follow(targets)
	pushed := !following && stuck && physics.Collides(w, o.Box().Offset(o.vel).Inflate(-1e-7, -1e-7, -1e-7))

	if pushed {
		box := o.Box()
		o.moveTowardsClosestSpace(w, r, (box.Min.Y+box.Max.Y)/2)
	}

	fall := o.vel.Y
	o.move(w, false)

	friction := float64(float32(orbDrag))

	if o.onGround {
		friction = float64(blockFriction(w, o.pos.X, o.pos.Y-0.999999, o.pos.Z) * orbDrag)
	}

	o.vel = physics.Vec3{X: o.vel.X * friction, Y: o.vel.Y * friction, Z: o.vel.Z * friction}

	// Orbs that land fast bounce.
	if o.onGround && fall < -orbGravity {
		o.vel.Y = -fall * 0.4
	}

	o.age++
	o.Removed = o.Removed || o.age >= orbDespawn
	o.impulse = pushed || o.vel.Sub(before).LengthSqr() > 0.01

	return o.ticks%orbMergeInterval == 1
}

// follow pulls the orb towards the eyes of the player it follows, harder the
// nearer it is, like vanilla's followNearbyPlayer, and reports whether it
// follows one. It keeps following a player while the player stays within
// range, and otherwise picks the nearest one in range.
func (o *ExperienceOrb) follow(targets []OrbTarget) bool {
	var target *OrbTarget

	for i := range targets {
		if t := &targets[i]; t.ID == o.following && t.Pos.Sub(o.pos).LengthSqr() <= orbFollowRange*orbFollowRange {
			target = t
		}
	}

	if target == nil {
		nearest := float64(orbFollowRange * orbFollowRange)
		o.following = 0

		for i := range targets {
			if d := targets[i].Pos.Sub(o.pos).LengthSqr(); d < nearest {
				target, nearest = &targets[i], d
			}
		}
	}

	if target == nil {
		return false
	}

	o.following = target.ID
	delta := physics.Vec3{X: target.Pos.X - o.pos.X, Y: target.Pos.Y + target.EyeHeight/2 - o.pos.Y, Z: target.Pos.Z - o.pos.Z}
	length := math.Sqrt(delta.LengthSqr())

	if length >= 1e-5 {
		pull := 1 - length/orbFollowRange
		scale := pull * pull * 0.1 / length
		o.vel = o.vel.Add(physics.Vec3{X: delta.X * scale, Y: delta.Y * scale, Z: delta.Z * scale})
	}

	return true
}

// eyesInWater reports whether the block at the orb's eyes holds water.
// Vanilla also checks how high the water stands in the block.
func (o *ExperienceOrb) eyesInWater(w physics.Blocks) bool {
	s, loaded := w.Block(floor(o.pos.X), floor(o.pos.Y+orbEyeHeight-1.0/9), floor(o.pos.Z))

	return loaded && block.HasFluid(s) && !block.IsLava(s)
}

// inLava reports whether the orb is in lava, which tosses it about.
func (o *ExperienceOrb) inLava(w physics.Blocks) bool {
	s, loaded := w.Block(floor(o.pos.X), floor(o.pos.Y), floor(o.pos.Z))

	return loaded && block.IsLava(s)
}

// MergeNearby merges the orbs of the same worth within half a block into
// this one, like vanilla's scanForMerges.
func (o *ExperienceOrb) MergeNearby(orbs []*ExperienceOrb) {
	if o.Removed {
		return
	}

	area := o.Box().Inflate(0.5, 0.5, 0.5)

	for _, other := range orbs {
		if other != o && other.MergesInto(o.id, o.Value) && area.Intersects(other.Box()) {
			o.Count += other.Count
			o.age = min(o.age, other.age)
			other.Removed = true
		}
	}
}

// MergesInto reports whether the orb may merge into one with an entity ID and
// worth, like vanilla's canMerge.
func (o *ExperienceOrb) MergesInto(id, value int32) bool {
	return !o.Removed && (o.id-id)%orbMergeSpread == 0 && o.Value == value
}

// Absorb adds an orb that would have appeared beside this one to it, and
// starts its despawn timer over, like vanilla's tryMergeToExisting.
func (o *ExperienceOrb) Absorb() {
	o.Count++
	o.age = 0
}
