package block

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

// shapes.json holds the collision shape of every block state: a list of
// shapes, each a list of boxes, and for every block either the shape all its
// states share or one shape per state.
//
//go:embed shapes.json
var shapesJSON []byte

// Box is an axis-aligned box of a block's shape, in blocks from the block's
// minimum corner. Fences and walls reach half a block above their own block.
type Box struct {
	MinX, MinY, MinZ float64
	MaxX, MaxY, MaxZ float64
}

// fullCube is the shape of an ordinary block.
var fullCube = []Box{{MaxX: 1, MaxY: 1, MaxZ: 1}}

// collisionShapes holds the collision shape of every state.
var collisionShapes [][]Box

func initShapes() {
	var data struct {
		Blocks map[string]json.RawMessage `json:"blocks"`
		Shapes [][][6]float64             `json:"shapes"`
	}

	if err := json.Unmarshal(shapesJSON, &data); err != nil {
		panic(fmt.Errorf("block: decoding shapes.json: %w", err))
	}

	shapes := make([][]Box, len(data.Shapes))

	for i, boxes := range data.Shapes {
		for _, b := range boxes {
			shapes[i] = append(shapes[i], Box{MinX: b[0], MinY: b[1], MinZ: b[2], MaxX: b[3], MaxY: b[4], MaxZ: b[5]})
		}
	}

	collisionShapes = make([][]Box, len(stateOwner))

	for _, b := range blocks {
		raw, ok := data.Blocks[b.Name[len("minecraft:"):]]

		if !ok {
			panic(fmt.Errorf("block: shapes.json has no entry for %s", b.Name))
		}

		var shared int
		var perState []int

		if err := json.Unmarshal(raw, &shared); err == nil {
			perState = make([]int, b.StateCount)

			for i := range perState {
				perState[i] = shared
			}
		} else if err = json.Unmarshal(raw, &perState); err != nil || len(perState) != b.StateCount {
			panic(fmt.Errorf("block: shapes.json has a malformed entry for %s", b.Name))
		}

		for i, id := range perState {
			if id < 0 || id >= len(shapes) {
				panic(fmt.Errorf("block: shapes.json gives %s the unknown shape %d", b.Name, id))
			}

			collisionShapes[int(b.FirstState)+i] = shapes[id]
		}
	}
}

// CollisionShape returns the boxes entities collide with in state s, none if
// they pass through it. The result must not be modified.
func CollisionShape(s StateID) []Box {
	if s < 0 || int(s) >= len(collisionShapes) {
		return fullCube
	}

	return collisionShapes[s]
}

// PlacementShape returns the part of a block's position that must be clear of
// entities for state s to be placed there: its collision shape, except for
// scaffolding, which players climb through as they place it.
func PlacementShape(s StateID) []Box {
	if b := ByState(s); b == nil || b.Is("ScaffoldingBlock") {
		return nil
	}

	return CollisionShape(s)
}

// column returns a box centered in the block horizontally, sizeX by sizeZ
// pixels wide and from minY to maxY pixels high, like vanilla's Block.column.
func column(sizeX, sizeZ, minY, maxY float64) Box {
	return Box{
		MinX: (8 - sizeX/2) / 16, MinY: minY / 16, MinZ: (8 - sizeZ/2) / 16,
		MaxX: (8 + sizeX/2) / 16, MaxY: maxY / 16, MaxZ: (8 + sizeZ/2) / 16,
	}
}

// rotatedY returns the box turned a quarter around the block's vertical
// axis, which swaps what it does along x and z.
func (b Box) rotatedY() Box {
	return Box{MinX: b.MinZ, MinY: b.MinY, MinZ: b.MinX, MaxX: b.MaxZ, MaxY: b.MaxY, MaxZ: b.MaxX}
}
