package block

// fallDamage is the damage type of ordinary falls.
const fallDamage = "minecraft:fall"

// Fall is how landing on a block hurts: fall damage counts Distance blocks of
// falling, scaled by Multiplier, as damage of the damage type DamageType.
type Fall struct {
	Distance   float64
	Multiplier float32
	DamageType string
}

// FallOn returns how landing on s after falling distance blocks hurts, like
// vanilla's Block.fallOn. Entities that suppress bouncing, like sneaking
// players, land on slime blocks as on any other block.
func FallOn(s StateID, distance float64, suppressBounce bool) Fall {
	b := ByState(s)

	if b == nil {
		return defaultHooks.fall(nil, s, distance, suppressBounce)
	}

	return b.hooks.fall(b, s, distance, suppressBounce)
}

// fallReduced is a family of blocks that cushion falls, cutting the distance
// that counts by reduction.
func fallReduced(reduction float64, match func(b *Block) bool) behavior {
	return behavior{
		match: match,
		hooks: hooks{fall: func(_ *Block, _ StateID, distance float64, _ bool) Fall {
			return Fall{Distance: distance * (1 - reduction), Multiplier: 1, DamageType: fallDamage}
		}},
	}
}

// fallScaled is a family of blocks that scale fall damage by multiplier.
func fallScaled(multiplier float32, match func(b *Block) bool) behavior {
	return behavior{
		match: match,
		hooks: hooks{fall: func(_ *Block, _ StateID, distance float64, _ bool) Fall {
			return Fall{Distance: distance, Multiplier: multiplier, DamageType: fallDamage}
		}},
	}
}
