package server

import (
	"math"
	"strconv"

	"main/src/block"
	"main/src/damage"
	"main/src/physics"
	"main/src/registry"
)

// The blocks players touch decide how they fall, how hungry swimming makes
// them and how their deaths are told. These checks read the world, so callers
// must not hold the player's lock: block changes lock the chunk and then the
// players who see it.

var (
	climbable        = blockTag("minecraft:climbable")
	fallResetting    = blockTag("minecraft:fall_damage_resetting")
	trapdoors        = blockTag("minecraft:trapdoors")
	stuckInBlocks    = blockSet("cobweb", "sweet_berry_bush")
	powderSnow       = block.MustParse("powder_snow")
	climbableFallsBy = map[string]string{
		"minecraft:ladder":               damage.FallLadder,
		"minecraft:vine":                 damage.FallVines,
		"minecraft:weeping_vines":        damage.FallWeepingVines,
		"minecraft:weeping_vines_plant":  damage.FallWeepingVines,
		"minecraft:twisting_vines":       damage.FallTwistingVines,
		"minecraft:twisting_vines_plant": damage.FallTwistingVines,
		"minecraft:scaffolding":          damage.FallScaffolding,
	}
)

// blockTag returns the block IDs of a block tag.
func blockTag(tag string) map[int32]bool {
	entries, ok := registry.TagEntries(registry.Block, tag)

	if !ok {
		panic("server: unknown block tag " + tag)
	}

	set := make(map[int32]bool, len(entries))

	for _, id := range entries {
		set[id] = true
	}

	return set
}

// blockSet returns the block IDs of blocks named without their namespace.
func blockSet(names ...string) map[int32]bool {
	set := make(map[int32]bool, len(names))

	for _, name := range names {
		b, ok := block.ByName(name)

		if !ok {
			panic("server: unknown block " + name)
		}

		set[b.ID] = true
	}

	return set
}

// inTag reports whether a state's block is in a block set.
func inTag(set map[int32]bool, s block.StateID) bool {
	b := block.ByState(s)

	return b != nil && set[b.ID]
}

// fluidHeight returns how high the water, or lava if lava, in a block
// reaches from its bottom, or 0 if it holds none. Fluid under more of itself
// fills its block; otherwise sources and falling fluid fill eight ninths of
// it, and flowing fluid less the further it has spread.
func (s *Server) fluidHeight(x, y, z int, lava bool) float64 {
	st, loaded := s.world.Block(x, y, z)

	if !loaded || !holdsFluid(st, lava) {
		return 0
	}

	if above, _ := s.world.Block(x, y+1, z); holdsFluid(above, lava) {
		return 1
	}

	b := block.ByState(st)
	level, err := strconv.Atoi(b.StateValues(st)["level"])

	if err != nil || level == 0 || level >= 8 {
		return 8.0 / 9
	}

	return float64(8-level) / 9
}

// holdsFluid reports whether a state contains water, or lava if lava.
// Waterlogged blocks count as water sources.
func holdsFluid(s block.StateID, lava bool) bool {
	return block.HasFluid(s) && block.IsLava(s) == lava
}

// touchingFluid reports whether a box touches water, or lava if lava: the
// fluid's surface must reach the bottom of the box.
func (s *Server) touchingFluid(box physics.AABB, lava bool) bool {
	box = box.Inflate(-0.001, -0.001, -0.001)
	touching := false

	eachBlockIn(box, func(x, y, z int) bool {
		h := s.fluidHeight(x, y, z, lava)
		touching = h > 0 && float64(y)+h >= box.Min.Y

		return !touching
	})

	return touching
}

// eyesInWater reports whether a player's eyes are underwater.
func (s *Server) eyesInWater(snap snapshot) bool {
	eyes := snap.Y + snap.eyeHeight() - 1.0/9
	x, y, z := floor(snap.X), floor(eyes), floor(snap.Z)

	return float64(y)+s.fluidHeight(x, y, z, false) > eyes
}

// climbing reports whether a player's feet are in a climbable block, like a
// ladder or an open trapdoor above a ladder facing the same way, and returns
// the fall location that block names in death messages.
func (s *Server) climbing(snap snapshot) (string, bool) {
	x, y, z := floor(snap.X), floor(snap.Y), floor(snap.Z)
	st, _ := s.world.Block(x, y, z)
	b := block.ByState(st)

	switch {
	case climbable[b.ID]:
		if location, ok := climbableFallsBy[b.Name]; ok {
			return location, true
		}

		return damage.FallOtherClimbable, true
	case trapdoors[b.ID]:
		below, _ := s.world.Block(x, y-1, z)
		under := block.ByState(below)
		values := b.StateValues(st)

		if values["open"] == "true" && under.Name == "minecraft:ladder" && under.StateValues(below)["facing"] == values["facing"] {
			return damage.FallLadder, true
		}
	}

	return "", false
}

// stuck reports whether a player is caught in a block that slows it to a
// crawl, like cobwebs, berry bushes and the powder snow it stands in.
func (s *Server) stuck(snap snapshot) bool {
	if feet, _ := s.world.Block(floor(snap.X), floor(snap.Y), floor(snap.Z)); feet == powderSnow {
		return true
	}

	caught := false

	eachBlockIn(snap.box().Inflate(-1e-5, -1e-5, -1e-5), func(x, y, z int) bool {
		st, _ := s.world.Block(x, y, z)
		caught = inTag(stuckInBlocks, st)

		return !caught
	})

	return caught
}

// crossesFallResetting reports whether a fast move, along up to 8 blocks of
// it, passes through water or a block that resets falls, like a ladder or a
// cobweb, which a player falling fast may skip between movement packets.
func (s *Server) crossesFallResetting(from, to physics.Vec3) bool {
	d := to.Sub(from)

	if length := math.Sqrt(d.LengthSqr()); length > 8 {
		scale := 8 / length
		to = from.Add(physics.Vec3{X: d.X * scale, Y: d.Y * scale, Z: d.Z * scale})
	}

	crosses := false

	eachBlockOnSegment(from, to, func(x, y, z int) bool {
		st, _ := s.world.Block(x, y, z)
		crosses = inTag(fallResetting, st) || holdsFluid(st, false)

		return !crosses
	})

	return crosses
}

// eachBlockIn calls visit for every block a box overlaps until it returns
// false.
func eachBlockIn(box physics.AABB, visit func(x, y, z int) bool) {
	for x := floor(box.Min.X); x < int(math.Ceil(box.Max.X)); x++ {
		for y := floor(box.Min.Y); y < int(math.Ceil(box.Max.Y)); y++ {
			for z := floor(box.Min.Z); z < int(math.Ceil(box.Max.Z)); z++ {
				if !visit(x, y, z) {
					return
				}
			}
		}
	}
}

// eachBlockOnSegment calls visit for the blocks a segment passes through, in
// order, until it returns false.
func eachBlockOnSegment(from, to physics.Vec3, visit func(x, y, z int) bool) {
	pos := [3]int{floor(from.X), floor(from.Y), floor(from.Z)}
	end := [3]int{floor(to.X), floor(to.Y), floor(to.Z)}
	start, delta := [3]float64{from.X, from.Y, from.Z}, [3]float64{to.X - from.X, to.Y - from.Y, to.Z - from.Z}

	// For each axis, the step direction, the fraction of the segment to the
	// next block boundary and the fraction one block takes.
	var step [3]int
	var next, across [3]float64

	for i := range 3 {
		switch {
		case delta[i] > 0:
			step[i], across[i] = 1, 1/delta[i]
			next[i] = (float64(pos[i]+1) - start[i]) * across[i]
		case delta[i] < 0:
			step[i], across[i] = -1, -1/delta[i]
			next[i] = (start[i] - float64(pos[i])) * across[i]
		default:
			next[i] = math.Inf(1)
		}
	}

	for visit(pos[0], pos[1], pos[2]) && pos != end {
		axis := 0

		for i := 1; i < 3; i++ {
			if next[i] < next[axis] {
				axis = i
			}
		}

		if next[axis] > 1 {
			return
		}

		pos[axis] += step[axis]
		next[axis] += across[axis]
	}
}

// floor returns the block coordinate containing v.
func floor(v float64) int {
	return int(math.Floor(v))
}
