// Package blockentity implements the data some blocks keep beside their
// state, like the text on signs: vanilla's block entities. Each type that
// keeps data registers how to read it from a file of its own.
package blockentity

import "main/src/nbt"

// Entity is the data of one block entity. Entities are values: changing one
// means storing a changed copy, so a copy read from the world never changes
// under whoever holds it.
type Entity interface {
	// Save returns the data stored with the chunk, like vanilla's
	// saveAdditional.
	Save() nbt.Compound

	// UpdateTag returns the data clients get with the chunk and after every
	// change, like vanilla's getUpdateTag.
	UpdateTag() nbt.Compound
}

// loaders maps each block entity type that keeps data to how to read it.
var loaders = make(map[string]func(data nbt.Compound) Entity)

// register adds block entity types that keep data, read by load. It is
// called while package variables are initialized.
func register(load func(data nbt.Compound) Entity, types ...string) bool {
	for _, typ := range types {
		loaders[typ] = load
	}

	return true
}

// New returns the data of a new block entity of a type, like vanilla's
// newBlockEntity, or nil if the server keeps no data for the type.
func New(typ string) Entity {
	return Load(typ, nil)
}

// Load reads the stored data of a block entity of a type, or returns nil if
// the server keeps no data for the type. Missing or broken fields take their
// defaults, like vanilla.
func Load(typ string, data nbt.Compound) Entity {
	if load, ok := loaders[typ]; ok {
		return load(data)
	}

	return nil
}

// boolEntry returns a byte entry of a compound as a bool, or false.
func boolEntry(c nbt.Compound, name string) bool {
	v, _ := c.Get(name)
	b, _ := v.(nbt.Byte)

	return b != 0
}

// boolTag returns the byte tag vanilla stores bools as.
func boolTag(b bool) nbt.Byte {
	if b {
		return 1
	}

	return 0
}
