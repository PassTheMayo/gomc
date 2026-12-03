package block

// Blocks whose support shape, which other blocks rest on, differs from the
// shape entities collide with, like vanilla's getBlockSupportShape overrides.

// snowLayerHeight is how many pixels each layer of snow adds.
const snowLayerHeight = 2

var _ = register(
	// Nothing rests on leaves.
	behavior{class: "LeavesBlock", hooks: hooks{
		supportShape: func(*Block, StateID, []Box) []Box { return nil },
	}},

	// Mud and soul sand sink entities in a little but support like full
	// blocks, as closed shulker boxes do.
	behavior{class: "MudBlock", hooks: hooks{supportShape: supportsAsFullCube}},
	behavior{class: "SoulSandBlock", hooks: hooks{supportShape: supportsAsFullCube}},
	behavior{class: "ShulkerBoxBlock", hooks: hooks{supportShape: supportsAsFullCube}},

	// Snow supports with its full height, one layer more than it collides.
	behavior{class: "SnowLayerBlock", hooks: hooks{
		supportShape: func(b *Block, s StateID, _ []Box) []Box {
			return []Box{column(16, 16, 0, float64(atoi(b.Value(s, "layers"))*snowLayerHeight))}
		},
	}},

	// A closed fence gate supports along its bar; an open one not at all.
	behavior{class: "FenceGateBlock", hooks: hooks{
		supportShape: func(b *Block, s StateID, _ []Box) []Box {
			if b.Bool(s, "open") {
				return nil
			}

			return []Box{alongAxis(column(16, 4, 5, 24), directionNamed(b.Value(s, "facing")))}
		},
	}},

	// Chorus flowers support a little less than a full block.
	behavior{class: "ChorusFlowerBlock", hooks: hooks{
		supportShape: func(*Block, StateID, []Box) []Box { return []Box{column(14, 14, 0, 15)} },
	}},

	// Hanging signs support with their whole outline: the board, and for
	// wall signs the plank it hangs from.
	behavior{class: "CeilingHangingSignBlock", hooks: hooks{
		supportShape: func(b *Block, s StateID, _ []Box) []Box {
			board := column(14, 2, 0, 10)

			switch b.Value(s, "rotation") {
			case "0", "8":
				return []Box{board}
			case "4", "12":
				return []Box{board.rotatedY()}
			}

			return []Box{column(10, 10, 0, 16)}
		},
	}},
	behavior{class: "WallHangingSignBlock", hooks: hooks{
		supportShape: func(b *Block, s StateID, _ []Box) []Box {
			facing := directionNamed(b.Value(s, "facing"))

			return []Box{alongAxis(column(16, 4, 14, 16), facing), alongAxis(column(14, 2, 0, 10), facing)}
		},
	}},
)

func supportsAsFullCube(*Block, StateID, []Box) []Box {
	return fullCube
}

// alongAxis returns a box defined for blocks facing north or south, turned
// for a block facing d.
func alongAxis(box Box, d Direction) Box {
	if d.Axis() == "x" {
		return box.rotatedY()
	}

	return box
}
