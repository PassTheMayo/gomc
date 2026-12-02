package enchantment

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"

	"main/src/loot"
)

// valueEffect changes a value, like damage or the durability an item loses,
// by an enchantment's level.
type valueEffect interface {
	apply(level int32, r *rand.Rand, value float32) float32
}

// valueEffectTypes maps the JSON type of a value effect to its decoder.
var valueEffectTypes = map[string]func(raw json.RawMessage) (valueEffect, error){
	"minecraft:add":             levelEffect(func(v loot.LevelBased) valueEffect { return add{v} }, "value"),
	"minecraft:multiply":        levelEffect(func(v loot.LevelBased) valueEffect { return multiply{v} }, "factor"),
	"minecraft:set":             levelEffect(func(v loot.LevelBased) valueEffect { return set{v} }, "value"),
	"minecraft:remove_binomial": levelEffect(func(v loot.LevelBased) valueEffect { return removeBinomial{v} }, "chance"),
}

func init() {
	valueEffectTypes["minecraft:all_of"] = func(raw json.RawMessage) (valueEffect, error) {
		var v struct {
			Type    string            `json:"type"`
			Effects []json.RawMessage `json:"effects"`
		}

		if err := decodeStrict(raw, &v); err != nil {
			return nil, err
		}

		all := make(allOf, len(v.Effects))

		for i, e := range v.Effects {
			effect, err := decodeValueEffect(e)

			if err != nil {
				return nil, err
			}

			all[i] = effect
		}

		return all, nil
	}
}

// decodeValueEffect decodes a value effect by its type.
func decodeValueEffect(raw json.RawMessage) (valueEffect, error) {
	var head struct {
		Type string `json:"type"`
	}

	if err := json.Unmarshal(raw, &head); err != nil {
		return nil, err
	}

	decode, ok := valueEffectTypes[head.Type]

	if !ok {
		return nil, fmt.Errorf("unsupported value effect %q", head.Type)
	}

	return decode(raw)
}

// levelEffect returns the decoder of a value effect with a single level-based
// field.
func levelEffect(build func(loot.LevelBased) valueEffect, field string) func(json.RawMessage) (valueEffect, error) {
	return func(raw json.RawMessage) (valueEffect, error) {
		var fields map[string]json.RawMessage

		if err := json.Unmarshal(raw, &fields); err != nil {
			return nil, err
		}

		if len(fields) != 2 || fields[field] == nil {
			return nil, fmt.Errorf("value effect %s must have just a %s", raw, field)
		}

		v, err := loot.DecodeLevelBased(fields[field])

		return build(v), err
	}
}

// add adds a level-based amount.
type add struct{ amount loot.LevelBased }

func (a add) apply(level int32, _ *rand.Rand, value float32) float32 {
	return value + a.amount.Value(level)
}

// multiply multiplies by a level-based factor.
type multiply struct{ factor loot.LevelBased }

func (m multiply) apply(level int32, _ *rand.Rand, value float32) float32 {
	return value * m.factor.Value(level)
}

// set replaces the value with a level-based one.
type set struct{ value loot.LevelBased }

func (s set) apply(level int32, _ *rand.Rand, _ float32) float32 {
	return s.value.Value(level)
}

// removeBinomial takes away each whole unit of the value with a level-based
// chance, like unbreaking sparing an item durability. Large values use a
// normal approximation, like vanilla's RemoveBinomial.
type removeBinomial struct{ chance loot.LevelBased }

func (b removeBinomial) apply(level int32, r *rand.Rand, value float32) float32 {
	chance := b.chance.Value(level)
	removed := 0

	if value <= 128 || value*chance < 20 || value*(1-chance) < 20 {
		for i := 0; float32(i) < value; i++ {
			if r.Float32() < chance {
				removed++
			}
		}
	} else {
		mean := math.Floor(float64(value * chance))
		deviation := math.Sqrt(float64(value * chance * (1 - chance)))
		removed = max(0, min(int(math.Round(mean+r.NormFloat64()*deviation)), int(value)))
	}

	return value - float32(removed)
}

// allOf applies several effects in order.
type allOf []valueEffect

func (a allOf) apply(level int32, r *rand.Rand, value float32) float32 {
	for _, e := range a {
		value = e.apply(level, r, value)
	}

	return value
}
