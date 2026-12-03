package block

import (
	"fmt"
	"sync"

	"main/src/tag"
)

// blockRegistry is the name of the block registry, whose tags blocks use.
const blockRegistry = "minecraft:block"

// Tag is a vanilla block tag, such as the blocks vegetation grows on.
type Tag struct {
	name string
	ids  func() []bool
}

// tags lists every tag block behaviour uses, so a test can check they exist.
var tags []*Tag

// newTag returns the block tag with a name, without the namespace. Its
// blocks are looked up when first needed, once the block table is loaded.
func newTag(name string) *Tag {
	t := &Tag{name: "minecraft:" + name}

	t.ids = sync.OnceValue(func() []bool {
		entries, ok := tag.Entries(blockRegistry, t.name)

		if !ok {
			panic(fmt.Errorf("block: unknown block tag %s", t.name))
		}

		ids := make([]bool, len(blocks))

		for _, name := range entries {
			b, known := byName[name]

			if !known {
				panic(fmt.Errorf("block: tag %s lists the unknown block %s", t.name, name))
			}

			ids[b.ID] = true
		}

		return ids
	})

	tags = append(tags, t)

	return t
}

// Has reports whether the block of state s is in the tag.
func (t *Tag) Has(s StateID) bool {
	b := ByState(s)

	return b != nil && t.ids()[b.ID]
}
