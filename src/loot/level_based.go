package loot

import (
	"bytes"
	"encoding/json"
)

// LevelBased is a value that grows with an enchantment's level, like
// vanilla's LevelBasedValue.
type LevelBased interface {
	Value(level int32) float32
}

var levelBasedTypes = decoders[LevelBased]{}

// DecodeLevelBased decodes a level-based value, where a bare number is the
// same at every level.
func DecodeLevelBased(raw json.RawMessage) (LevelBased, error) {
	if !bytes.HasPrefix(bytes.TrimSpace(raw), []byte("{")) {
		var v float32
		err := json.Unmarshal(raw, &v)

		return constantLevel(v), err
	}

	return levelBasedTypes.decode("level-based value", raw)
}

func init() {
	levelBasedTypes["minecraft:linear"] = func(raw json.RawMessage) (LevelBased, error) {
		var v struct {
			Type               string  `json:"type"`
			Base               float32 `json:"base"`
			PerLevelAboveFirst float32 `json:"per_level_above_first"`
		}

		err := decodeStrict(raw, &v)

		return linearLevel{base: v.Base, perLevel: v.PerLevelAboveFirst}, err
	}

	levelBasedTypes["minecraft:clamped"] = func(raw json.RawMessage) (LevelBased, error) {
		var v struct {
			Type  string          `json:"type"`
			Value json.RawMessage `json:"value"`
			Min   float32         `json:"min"`
			Max   float32         `json:"max"`
		}

		if err := decodeStrict(raw, &v); err != nil {
			return nil, err
		}

		value, err := DecodeLevelBased(v.Value)

		return clampedLevel{value: value, min: v.Min, max: v.Max}, err
	}

	levelBasedTypes["minecraft:fraction"] = func(raw json.RawMessage) (LevelBased, error) {
		var v struct {
			Type        string          `json:"type"`
			Numerator   json.RawMessage `json:"numerator"`
			Denominator json.RawMessage `json:"denominator"`
		}

		if err := decodeStrict(raw, &v); err != nil {
			return nil, err
		}

		numerator, err := DecodeLevelBased(v.Numerator)

		if err != nil {
			return nil, err
		}

		denominator, err := DecodeLevelBased(v.Denominator)

		return fractionLevel{numerator: numerator, denominator: denominator}, err
	}

	levelBasedTypes["minecraft:levels_squared"] = func(raw json.RawMessage) (LevelBased, error) {
		var v struct {
			Type  string  `json:"type"`
			Added float32 `json:"added"`
		}

		err := decodeStrict(raw, &v)

		return levelsSquared(v.Added), err
	}

	levelBasedTypes["minecraft:lookup"] = func(raw json.RawMessage) (LevelBased, error) {
		var v struct {
			Type     string          `json:"type"`
			Values   []float32       `json:"values"`
			Fallback json.RawMessage `json:"fallback"`
		}

		if err := decodeStrict(raw, &v); err != nil {
			return nil, err
		}

		fallback, err := DecodeLevelBased(v.Fallback)

		return lookupLevel{values: v.Values, fallback: fallback}, err
	}
}

// constantLevel is the same at every level.
type constantLevel float32

func (c constantLevel) Value(int32) float32 { return float32(c) }

// linearLevel starts at base and grows by perLevel for each level above the
// first.
type linearLevel struct {
	base, perLevel float32
}

func (l linearLevel) Value(level int32) float32 {
	return l.base + l.perLevel*float32(level-1)
}

// clampedLevel keeps a value within bounds.
type clampedLevel struct {
	value    LevelBased
	min, max float32
}

func (c clampedLevel) Value(level int32) float32 {
	return max(c.min, min(c.value.Value(level), c.max))
}

// fractionLevel divides one value by another, and is 0 when dividing by 0.
type fractionLevel struct {
	numerator, denominator LevelBased
}

func (f fractionLevel) Value(level int32) float32 {
	d := f.denominator.Value(level)

	if d == 0 {
		return 0
	}

	return f.numerator.Value(level) / d
}

// levelsSquared is the level squared plus a constant.
type levelsSquared float32

func (l levelsSquared) Value(level int32) float32 {
	return float32(level*level) + float32(l)
}

// lookupLevel lists the values of the first levels and falls back to
// another value beyond them.
type lookupLevel struct {
	values   []float32
	fallback LevelBased
}

func (l lookupLevel) Value(level int32) float32 {
	if level >= 1 && int(level) <= len(l.values) {
		return l.values[level-1]
	}

	return l.fallback.Value(level)
}
