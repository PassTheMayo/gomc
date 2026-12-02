package block

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

// destroy_time.json holds the destroy time of every block that doesn't break
// instantly, derived from vanilla's block properties.
//
//go:embed destroy_time.json
var destroyTimeJSON []byte

// destroyTimes is indexed by block ID.
var destroyTimes []float32

func initDestroyTime() {
	var times map[string]float32

	if err := json.Unmarshal(destroyTimeJSON, &times); err != nil {
		panic(fmt.Errorf("block: decoding destroy_time.json: %w", err))
	}

	destroyTimes = make([]float32, len(blocks))

	for name, t := range times {
		b, ok := ByName(name)

		if !ok {
			panic(fmt.Errorf("block: destroy_time.json lists unknown block %s", name))
		}

		destroyTimes[b.ID] = t
	}
}

// DestroyTime returns how long a block takes to break, its hardness in
// vanilla: 0 for blocks that break at once, like flowers, and -1 for those
// that never break, like bedrock.
func DestroyTime(s StateID) float32 {
	return destroyTimes[ByState(s).ID]
}
