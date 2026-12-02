package server

import "main/src/registry"

// blockTag returns the block IDs of a block tag.
func blockTag(tag string) map[int32]bool {
	return tagSet(registry.Block, tag)
}

// itemTag returns the item IDs of an item tag.
func itemTag(tag string) map[int32]bool {
	return tagSet(registry.Item, tag)
}

// tagSet returns the IDs of the entries of a registry's tag.
func tagSet(registryName, tag string) map[int32]bool {
	entries, ok := registry.TagEntries(registryName, tag)

	if !ok {
		panic("server: unknown tag " + tag + " of " + registryName)
	}

	set := make(map[int32]bool, len(entries))

	for _, id := range entries {
		set[id] = true
	}

	return set
}
