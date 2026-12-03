package worldgen

import (
	"strconv"

	"main/src/block"
	"main/src/world"
)

// maxLeafDistance is the distance of leaves no log keeps alive.
const maxLeafDistance = 7

// tree is a tree or cactus rooted at a world position.
type tree struct {
	x, y, z int
	kind    treeKind
	height  int
	shape   uint64
}

// treesIn returns the trees rooted in a chunk. Every chunk recomputes the trees
// of its neighbours too, so canopies crossing chunk borders line up.
func (t *Terrain) treesIn(chunkX, chunkZ int) []tree {
	center := t.column(chunkX*16+8, chunkZ*16+8)
	attempts := center.biome.treeCount

	if attempts == 0 {
		return nil
	}

	var trees []tree

	for i := range attempts {
		h := hash(t.seed, chunkX, chunkZ, saltTree+uint64(i)<<8)
		wx, wz := chunkX*16+int(h&15), chunkZ*16+int(h>>4&15)
		col := t.column(wx, wz)
		b := col.biome

		if len(b.trees) == 0 || col.height < t.dim.SeaLevel {
			continue
		}

		kind := b.trees[(h>>8)%uint64(len(b.trees))]

		if (kind == treeCactus) != (b.top == sand) {
			continue
		}

		// Sparse biomes skip most of their single attempt.
		if attempts == 1 && h>>40&3 != 0 {
			continue
		}

		tr := tree{x: wx, y: col.height + 1, z: wz, kind: kind, shape: h}

		switch kind {
		case treeOak:
			tr.height = 4 + int(h>>16%3)
		case treeBirch:
			tr.height = 5 + int(h>>16%3)
		case treeSpruce:
			tr.height = 6 + int(h>>16%4)
		case treeCactus:
			tr.height = 1 + int(h>>16%3)
		}

		trees = append(trees, tr)
	}

	return trees
}

// treeBlock is a block of a tree at a world position. Logs replace leaves
// that are already there; nothing else does.
type treeBlock struct {
	x, y, z  int
	state    block.StateID
	isLog    bool
	distance int
}

// grow places the parts of the tree that fall inside the buffer's chunk.
// Its leaves know how far they are from its trunk, like vanilla's trees, so
// they decay once the trunk is cut.
func (tr tree) grow(buf *world.ChunkBuffer, originX, originZ int) {
	parts := tr.blocks()
	setLeafDistances(parts)

	for _, p := range parts {
		lx, lz := p.x-originX, p.z-originZ

		if lx < 0 || lx > 15 || lz < 0 || lz > 15 {
			continue
		}

		state := p.state

		if !p.isLog && isLeaves(state) {
			// Leaves where the trunk goes are replaced by it anyway.
			if p.distance == 0 {
				continue
			}

			state = block.ByState(state).With(state, "distance", strconv.Itoa(p.distance))
		}

		if cur := buf.Block(lx, p.y, lz); cur == air || cur == shortGrass || cur == fern || cur == snowLayer || (p.isLog && isLeaves(cur)) {
			buf.SetBlock(lx, p.y, lz, state)
		}
	}
}

// blocks returns every block of the tree, leaves before the logs that may
// replace them.
func (tr tree) blocks() []treeBlock {
	var parts []treeBlock

	add := func(x, y, z int, s block.StateID, isLog bool) {
		parts = append(parts, treeBlock{x: x, y: y, z: z, state: s, isLog: isLog})
	}

	switch tr.kind {
	case treeCactus:
		for i := range tr.height {
			add(tr.x, tr.y+i, tr.z, cactus, false)
		}
	case treeOak, treeBirch:
		log, leaves := oakLog, oakLeaves

		if tr.kind == treeBirch {
			log, leaves = birchLog, birchLeaves
		}

		top := tr.y + tr.height - 1

		for y := top - 2; y <= top+1; y++ {
			radius := 2

			if y >= top {
				radius = 1
			}

			for dx := -radius; dx <= radius; dx++ {
				for dz := -radius; dz <= radius; dz++ {
					corner := abs(dx) == radius && abs(dz) == radius

					// Corners of the wide layers are trimmed at random, and the
					// top layer is a plus shape.
					if corner && (radius == 1 || tr.shape>>(uint(y-top+2)*4+uint(dx+2)+uint(dz+2))&1 == 0) {
						continue
					}

					add(tr.x+dx, y, tr.z+dz, leaves, false)
				}
			}
		}

		for i := range tr.height {
			add(tr.x, tr.y+i, tr.z, log, true)
		}
	case treeSpruce:
		top := tr.y + tr.height

		add(tr.x, top, tr.z, spruceLeaves, false)

		for y := top - 1; y >= tr.y+2; y-- {
			step := top - y
			radius := min(3, (step+1)/2)

			if step%2 == 0 {
				radius--
			}

			for dx := -radius; dx <= radius; dx++ {
				for dz := -radius; dz <= radius; dz++ {
					if radius > 0 && abs(dx) == radius && abs(dz) == radius {
						continue
					}

					add(tr.x+dx, y, tr.z+dz, spruceLeaves, false)
				}
			}
		}

		for i := range tr.height {
			add(tr.x, tr.y+i, tr.z, spruceLog, true)
		}
	}

	return parts
}

// setLeafDistances gives every leaf of a tree its distance from the
// nearest log through other leaves, like vanilla's TreeFeature.updateLeaves:
// a breadth-first walk out from the logs, with leaves it never reaches as
// far away as leaves get. Leaves where a log goes keep a distance of 0.
func setLeafDistances(parts []treeBlock) {
	type pos struct{ x, y, z int }

	leaves := make(map[pos]int)
	var frontier []pos

	for _, p := range parts {
		if p.isLog {
			frontier = append(frontier, pos{p.x, p.y, p.z})
		}
	}

	logs := make(map[pos]bool, len(frontier))

	for _, p := range frontier {
		logs[p] = true
	}

	for _, p := range parts {
		if at := (pos{p.x, p.y, p.z}); !p.isLog && isLeaves(p.state) && !logs[at] {
			leaves[at] = maxLeafDistance
		}
	}

	neighbors := [...]pos{{0, -1, 0}, {0, 1, 0}, {0, 0, -1}, {0, 0, 1}, {-1, 0, 0}, {1, 0, 0}}

	for distance := 1; distance < maxLeafDistance && len(frontier) > 0; distance++ {
		var next []pos

		for _, p := range frontier {
			for _, n := range neighbors {
				at := pos{p.x + n.x, p.y + n.y, p.z + n.z}

				if d, ok := leaves[at]; ok && d > distance {
					leaves[at] = distance
					next = append(next, at)
				}
			}
		}

		frontier = next
	}

	for i, p := range parts {
		if d, ok := leaves[pos{p.x, p.y, p.z}]; ok {
			parts[i].distance = d
		}
	}
}

// isLeaves reports whether a state is leaves, at any distance.
func isLeaves(s block.StateID) bool {
	return block.ByState(s).Is("LeavesBlock")
}

func abs(v int) int {
	if v < 0 {
		return -v
	}

	return v
}
