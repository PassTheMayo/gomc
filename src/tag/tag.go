// Package tag holds the vanilla tags: named sets of registry entries, like
// the blocks that support vegetation. It knows entries only by name, so the
// packages that define registries can use tags too.
package tag

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sync"
)

// tags.json holds every vanilla tag for the registries the server can number,
// with nested tag references already flattened.
//
//go:embed tags.json
var tagsJSON []byte

// All returns the entries of every tag, keyed by registry name and then by
// tag name. The result must not be modified.
var All = sync.OnceValue(func() map[string]map[string][]string {
	var tags map[string]map[string][]string

	if err := json.Unmarshal(tagsJSON, &tags); err != nil {
		panic(fmt.Errorf("tag: decoding tags.json: %w", err))
	}

	return tags
})

// Entries returns the names of a tag's entries, such as those of
// minecraft:supports_vegetation in the block registry.
func Entries(registryName, tag string) ([]string, bool) {
	entries, ok := All()[registryName][tag]

	return entries, ok
}
