package block

import "strings"

// behaviors lists every block family that differs from the defaults, in
// priority order. The rules follow the vanilla block classes.
var behaviors = []behavior{
	// Lightning and end rods and amethyst buds face the clicked face.
	{
		match:  nameMatches(func(n string) bool { return strings.HasSuffix(n, "_rod") || strings.Contains(n, "amethyst") }),
		facing: func(_ *Block, ctx PlaceContext, _ Direction) Direction { return ctx.Face },
	},

	// Trapdoors placed on a side face away from the block they are on.
	{
		match: nameMatches(func(n string) bool { return strings.HasSuffix(n, "_trapdoor") }),
		facing: func(_ *Block, ctx PlaceContext, player Direction) Direction {
			if ctx.Face.horizontal() {
				return ctx.Face
			}

			return player.Opposite()
		},
	},

	// Stairs, doors, fence gates and beds face the way the player looks.
	{
		match: nameMatches(func(n string) bool {
			return strings.HasSuffix(n, "_stairs") || strings.HasSuffix(n, "_door") ||
				strings.HasSuffix(n, "_fence_gate") || strings.HasSuffix(n, "_bed")
		}),
		facing: func(_ *Block, _ PlaceContext, player Direction) Direction { return player },
	},

	// Piston heads pick as the piston they belong to.
	{
		match: named("piston_head"),
		pickItem: func(b *Block, s StateID) string {
			if b.StateValues(s)["type"] == "sticky" {
				return "minecraft:sticky_piston"
			}

			return "minecraft:piston"
		},
	},

	// Flower pots with a plant pick as the plant.
	{
		match: nameMatches(func(n string) bool { return strings.HasPrefix(n, "potted_") }),
		pickItem: func(b *Block, _ StateID) string {
			plant := strings.TrimPrefix(b.Name, "minecraft:potted_")

			// potted_azalea_bush holds an azalea.
			if _, ok := byName["minecraft:"+plant]; !ok {
				plant = strings.TrimSuffix(plant, "_bush")
			}

			if p, ok := byName["minecraft:"+plant]; ok {
				return blockItems[p.ID]
			}

			return ""
		},
	},

	// The bodies of growing plants pick as their head.
	{
		match: named("kelp_plant", "weeping_vines_plant", "twisting_vines_plant"),
		pickItem: func(b *Block, _ StateID) string {
			return strings.TrimSuffix(b.Name, "_plant")
		},
	},

	// Slime blocks bounce entities back up unharmed unless they sneak.
	{
		match: named("slime_block"),
		fall: func(b *Block, s StateID, distance float64, suppressBounce bool) Fall {
			if suppressBounce {
				return defaultHooks.fall(b, s, distance, suppressBounce)
			}

			return Fall{Distance: distance, DamageType: fallDamage}
		},
	},

	// Pointed dripstone tips pointing up impale whoever lands on them.
	{
		match: named("pointed_dripstone"),
		fall: func(b *Block, s StateID, distance float64, suppressBounce bool) Fall {
			if values := b.StateValues(s); values["vertical_direction"] != "up" || values["thickness"] != "tip" {
				return defaultHooks.fall(b, s, distance, suppressBounce)
			}

			return Fall{Distance: distance + 2.5, Multiplier: 2, DamageType: "minecraft:stalagmite"}
		},
	},

	// Dyed beds and shelf mushrooms halve the distance that counts, though
	// straw beds don't; hay and honey take most of the damage, and powder
	// snow all of it.
	fallReduced(0.5, nameMatches(func(n string) bool {
		return strings.HasSuffix(n, "_bed") && n != "straw_bed" || n == "shelf_mushroom"
	})),
	fallScaled(0.2, named("hay_block", "honey_block")),
	fallScaled(0, named("powder_snow")),

	pickedAs("cake", nameMatches(func(n string) bool { return strings.HasSuffix(n, "candle_cake") })),
	pickedAs("cauldron", named("water_cauldron", "lava_cauldron", "powder_snow_cauldron")),
	pickedAs("big_dripleaf", named("big_dripleaf_stem")),
	pickedAs("seagrass", named("tall_seagrass")),
	pickedAs("pumpkin_seeds", named("attached_pumpkin_stem")),
	pickedAs("melon_seeds", named("attached_melon_stem")),
	pickedAs("glow_berries", named("cave_vines_plant")),
	pickedAs("bamboo", named("bamboo_sapling")),
}

// pickedAs is a family of blocks that picks as one item.
func pickedAs(item string, match func(b *Block) bool) behavior {
	return behavior{match: match, pickItem: func(*Block, StateID) string { return "minecraft:" + item }}
}
