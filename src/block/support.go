package block

import "slices"

// Support is how much of a block's face must be covered for something to
// rest on it, like vanilla's SupportType.
type Support int

// Kinds of support.
const (
	// SupportFull needs the whole face, as buttons and wall torches do.
	SupportFull Support = iota

	// SupportCenter needs the middle of the face, as torches on fence posts do.
	SupportCenter

	// SupportRigid needs the rim of the face, as rails on hoppers do.
	SupportRigid

	supportKinds
)

// State shape flags, stored after the six faces of each kind of support.
const (
	flagFullCollision uint32 = 1 << (iota + int(supportKinds)*6)
	flagLegacySolid
	flagCollisionTopFull
)

// legacySolidSize is the average size a collision box needs for its block to
// count as solid, from vanilla's BlockStateBase.calculateSolid.
const legacySolidSize = 0.7291666666666666

// faceEpsilon is how close to a face a shape must come to touch it.
const faceEpsilon = 1e-7

// stateSupport holds, for every state, which faces give which support and
// its shape flags.
var stateSupport []uint32

// rect is the part of a face a box covers.
type rect struct {
	minU, minV, maxU, maxV float64
}

var (
	unitRect = rect{0, 0, 1, 1}

	// centerRects are what a face must cover to support something in its
	// middle, by the face's axis: vanilla's center support shape is a post 2
	// pixels wide and 10 high.
	centerRects = map[string]rect{
		"y": {7.0 / 16, 7.0 / 16, 9.0 / 16, 9.0 / 16},
		"x": {7.0 / 16, 0, 9.0 / 16, 10.0 / 16},
		"z": {7.0 / 16, 0, 9.0 / 16, 10.0 / 16},
	}

	// rigidRects are the 2 pixel rim a horizontal face must cover to give
	// rigid support.
	rigidRects = []rect{
		{0, 0, 1, 2.0 / 16},
		{0, 14.0 / 16, 1, 1},
		{0, 0, 2.0 / 16, 1},
		{14.0 / 16, 0, 1, 1},
	}
)

func initSupport() {
	stateSupport = make([]uint32, len(stateOwner))

	for _, b := range blocks {
		for s := b.FirstState; s < b.FirstState+StateID(b.StateCount); s++ {
			collision := collisionShapes[s]
			flags := supportFlags(b.hooks.supportShape(b, s, collision))

			if isFullCube(collision) {
				flags |= flagFullCollision
			}

			if legacySolid(b, collision) {
				flags |= flagLegacySolid
			}

			if covers(faceRects(collision, Up), unitRect) {
				flags |= flagCollisionTopFull
			}

			stateSupport[s] = flags
		}
	}
}

// supportFlags returns which faces of a support shape give which support.
func supportFlags(shape []Box) uint32 {
	var flags uint32

	for d := Down; d <= East; d++ {
		face := faceRects(shape, d)

		if covers(face, unitRect) {
			flags |= supportBit(d, SupportFull)
		}

		if covers(face, centerRects[d.Axis()]) {
			flags |= supportBit(d, SupportCenter)
		}

		rigid := covers(face, unitRect)

		if d.Axis() == "y" {
			rigid = !slices.ContainsFunc(rigidRects, func(r rect) bool { return !covers(face, r) })
		}

		if rigid {
			flags |= supportBit(d, SupportRigid)
		}
	}

	return flags
}

func supportBit(d Direction, kind Support) uint32 {
	return 1 << (uint(kind)*6 + uint(d))
}

// faceRects returns the parts of a block's face a shape covers: the cross
// section of the shape just inside that face, like vanilla's
// VoxelShape.getFaceShape. On vertical faces u runs along z or x and v up; on
// horizontal faces u and v are x and z.
func faceRects(shape []Box, d Direction) []rect {
	var out []rect

	for _, b := range shape {
		var lo, hi float64
		var r rect

		switch d.Axis() {
		case "y":
			lo, hi, r = b.MinY, b.MaxY, rect{b.MinX, b.MinZ, b.MaxX, b.MaxZ}
		case "x":
			lo, hi, r = b.MinX, b.MaxX, rect{b.MinZ, b.MinY, b.MaxZ, b.MaxY}
		default:
			lo, hi, r = b.MinZ, b.MaxZ, rect{b.MinX, b.MinY, b.MaxX, b.MaxY}
		}

		at := faceEpsilon

		if d == Up || d == South || d == East {
			at = 1 - faceEpsilon
		}

		if lo <= at && at < hi {
			out = append(out, r)
		}
	}

	return out
}

// covers reports whether rectangles together cover all of target.
func covers(rects []rect, target rect) bool {
	us, vs := []float64{target.minU, target.maxU}, []float64{target.minV, target.maxV}

	for _, r := range rects {
		us = append(us, r.minU, r.maxU)
		vs = append(vs, r.minV, r.maxV)
	}

	slices.Sort(us)
	slices.Sort(vs)

	for i := 0; i+1 < len(us); i++ {
		u := (us[i] + us[i+1]) / 2

		if us[i+1]-us[i] < faceEpsilon || u < target.minU || u > target.maxU {
			continue
		}

		for j := 0; j+1 < len(vs); j++ {
			v := (vs[j] + vs[j+1]) / 2

			if vs[j+1]-vs[j] < faceEpsilon || v < target.minV || v > target.maxV {
				continue
			}

			if !slices.ContainsFunc(rects, func(r rect) bool { return r.minU <= u && u <= r.maxU && r.minV <= v && v <= r.maxV }) {
				return false
			}
		}
	}

	return true
}

// isFullCube reports whether a shape fills its block exactly.
func isFullCube(shape []Box) bool {
	for d := Down; d <= East; d++ {
		if !covers(faceRects(shape, d), unitRect) {
			return false
		}
	}

	for _, b := range shape {
		if b.MinX < 0 || b.MinY < 0 || b.MinZ < 0 || b.MaxX > 1 || b.MaxY > 1 || b.MaxZ > 1 {
			return false
		}
	}

	// Every collision shape that covers all six faces is solid throughout.
	return len(shape) > 0
}

// legacySolid reports whether a block with a collision shape counts as
// solid, like vanilla's BlockStateBase.calculateSolid.
func legacySolid(b *Block, collision []Box) bool {
	switch {
	case b.forceSolid == "on":
		return true
	case b.forceSolid == "off", b.dynamicShape, len(collision) == 0:
		return false
	}

	bounds := collision[0]

	for _, box := range collision[1:] {
		bounds = Box{
			MinX: min(bounds.MinX, box.MinX), MinY: min(bounds.MinY, box.MinY), MinZ: min(bounds.MinZ, box.MinZ),
			MaxX: max(bounds.MaxX, box.MaxX), MaxY: max(bounds.MaxY, box.MaxY), MaxZ: max(bounds.MaxZ, box.MaxZ),
		}
	}

	x, y, z := bounds.MaxX-bounds.MinX, bounds.MaxY-bounds.MinY, bounds.MaxZ-bounds.MinZ

	return (x+y+z)/3 >= legacySolidSize || y >= 1
}

func supportOf(s StateID) uint32 {
	if s < 0 || int(s) >= len(stateSupport) {
		return 0
	}

	return stateSupport[s]
}

// IsFaceSturdy reports whether a face of state s gives a kind of support,
// like vanilla's BlockState.isFaceSturdy.
func IsFaceSturdy(s StateID, d Direction, kind Support) bool {
	return supportOf(s)&supportBit(d, kind) != 0
}

// IsCollisionTopFull reports whether the top of the collision shape of s
// covers its whole block, so entities can stand anywhere on it, like
// vanilla's Block.isFaceFull of the collision shape facing up.
func IsCollisionTopFull(s StateID) bool {
	return supportOf(s)&flagCollisionTopFull != 0
}

// IsCollisionShapeFullBlock reports whether the collision shape of s fills
// its block.
func IsCollisionShapeFullBlock(s StateID) bool {
	return supportOf(s)&flagFullCollision != 0
}

// IsLegacySolid reports whether s counts as solid the way vanilla's
// BlockState.isSolid does: blocks with a large enough collision shape, and
// those vanilla marks solid whatever their shape, like signs.
func IsLegacySolid(s StateID) bool {
	return supportOf(s)&flagLegacySolid != 0
}

// IsSolidRender reports whether s hides the faces of the blocks around it,
// like vanilla's BlockState.isSolidRender: a full block that isn't see
// through. The support shape stands in for the outline vanilla checks, which
// differs from it for no block that occludes.
func IsSolidRender(s StateID) bool {
	const allFaces = 1<<6 - 1

	b := ByState(s)

	return b != nil && !b.noOcclusion && supportOf(s)&allFaces == allFaces
}
