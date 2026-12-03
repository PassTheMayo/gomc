package block

import (
	"fmt"
	"math/rand/v2"
	"strings"
)

// behavior is how a family of blocks acts, such as stairs facing the player
// or torches needing a block to stand on. A family is a vanilla block class
// with its subclasses, a set of names, or both. Every hook is optional: a
// block takes each hook from the families it belongs to, or from
// defaultHooks. A new mechanic adds a hook to hooks, a default, and behaviors
// for the blocks it affects, in a file of their own.
type behavior struct {
	// class is the vanilla block class the behavior belongs to, which
	// includes its subclasses.
	class string

	// match selects the blocks the behavior applies to by something other
	// than their class.
	match func(b *Block) bool

	hooks
}

// hooks are the ways a block's behavior can differ from other blocks'.
type hooks struct {
	// facing picks the facing of a newly placed block that has a facing
	// property, given the horizontal direction the player looks in.
	facing func(b *Block, ctx *PlaceContext, player Direction) Direction

	// pickItem returns the item middle-clicking state s gives, or "" for none.
	pickItem func(b *Block, s StateID) string

	// fall returns how landing on state s after falling distance blocks
	// hurts an entity, which may suppress bouncing.
	fall func(b *Block, s StateID, distance float64, suppressBounce bool) Fall

	// supportShape returns the shape of state s that other blocks rest on,
	// given its collision shape.
	supportShape func(b *Block, s StateID, collision []Box) []Box

	// reposition moves where a click places the block before it is placed,
	// and reports false to refuse the click.
	reposition func(b *Block, ctx *PlaceContext) bool

	// place returns the state a click places, or false if the block can't
	// be placed that way.
	place func(b *Block, ctx *PlaceContext) (StateID, bool)

	// canBeReplaced reports whether placing the held item into state s
	// replaces it.
	canBeReplaced func(b *Block, s StateID, ctx *PlaceContext) bool

	// survives reports whether state s can stay at a position.
	survives func(b *Block, s StateID, r Reader, pos Pos) bool

	// mayPlaceOn reports whether a plant grows on the state under it, which
	// is at pos.
	mayPlaceOn func(b *Block, on StateID, r Reader, pos Pos) bool

	// updateShape returns what state s becomes when the block next to it in
	// direction d changes to neighbor. Air means the block breaks.
	updateShape func(b *Block, s StateID, t Ticker, pos Pos, d Direction, neighbor StateID) StateID

	// indirectNeighbors returns the blocks that aren't next to state s but
	// take their shape from it, to update when it appears or goes.
	indirectNeighbors func(b *Block, s StateID, r Reader, pos Pos) []ShapeUpdate

	// neighborChanged reacts to a block next to state s changing.
	neighborChanged func(b *Block, s StateID, w World, pos Pos)

	// placed runs when state s appears at a position that held old.
	placed func(b *Block, s StateID, w World, pos Pos, old StateID)

	// placedBy runs after user u placed state s, for blocks that bring more
	// than themselves or react to who placed them.
	placedBy func(b *Block, s StateID, w World, pos Pos, u User)

	// tick runs a tick the block scheduled.
	tick func(b *Block, s StateID, w World, pos Pos)

	// use handles a right click with an empty hand, or with an item the
	// block has no use for.
	use func(b *Block, s StateID, w World, pos Pos, u User, hit Hit) Result

	// useItem handles a right click with whatever the user holds, before
	// use, which only follows if it returns TryEmptyHand.
	useItem func(b *Block, s StateID, w World, pos Pos, u User, hit Hit) Result

	// breaking runs before a player breaks state s. dropless reports that
	// the player gets nothing for it: in creative mode, or for want of the
	// right tool.
	breaking func(b *Block, s StateID, w World, pos Pos, creative, dropless bool)

	// broken runs after a player broke state s and got its drops.
	broken func(b *Block, s StateID, w World, pos Pos)

	// landed runs when the block lands as a falling block, replacing what
	// was at its position, and shattered when it breaks there instead.
	landed    func(b *Block, s StateID, w World, pos Pos, replaced StateID)
	shattered func(b *Block, s StateID, w World, pos Pos)

	// punched runs when a player starts to break state s.
	punched func(b *Block, s StateID, w World, pos Pos)

	// experience returns the experience state s drops when a player
	// harvests it, and whether enchantments like silk touch may change it.
	experience func(b *Block, s StateID, r *rand.Rand) (xp int32, enchantable bool)

	// randomlyTicks reports whether state s takes random ticks, which
	// randomTick then runs, like vanilla's isRandomlyTicking.
	randomlyTicks func(b *Block, s StateID) bool
	randomTick    func(b *Block, s StateID, w World, pos Pos)
}

var defaultHooks = hooks{
	// Blocks facing any of six directions face away from where the player
	// looks; others, like furnaces and chests, face the player.
	facing: func(b *Block, ctx *PlaceContext, player Direction) Direction {
		if values := propertyValues(b, "facing"); len(values) == 6 {
			return ctx.NearestLookingDirection().Opposite()
		}

		return player.Opposite()
	},

	// Blocks pick as the item that places them, which covers wall-mounted
	// variants too.
	pickItem: func(b *Block, _ StateID) string {
		return blockItems[b.ID]
	},

	// Falls count in full.
	fall: func(_ *Block, _ StateID, distance float64, _ bool) Fall {
		return Fall{Distance: distance, Multiplier: 1, DamageType: fallDamage}
	},

	// Blocks support others with the shape entities collide with.
	supportShape: func(_ *Block, _ StateID, collision []Box) []Box {
		return collision
	},

	place: placeByProperties,

	// Blocks marked replaceable give way to anything but more of themselves.
	canBeReplaced: func(b *Block, _ StateID, ctx *PlaceContext) bool {
		return b.replaceable && (ctx.Item == "" || ctx.Item != blockItems[b.ID])
	},

	survives: func(*Block, StateID, Reader, Pos) bool { return true },

	mayPlaceOn: func(_ *Block, on StateID, _ Reader, _ Pos) bool { return supportsVegetation.Has(on) },

	updateShape: func(_ *Block, s StateID, _ Ticker, _ Pos, _ Direction, _ StateID) StateID { return s },

	neighborChanged: func(*Block, StateID, World, Pos) {},
	placed:          func(*Block, StateID, World, Pos, StateID) {},
	placedBy:        func(*Block, StateID, World, Pos, User) {},
	tick:            func(*Block, StateID, World, Pos) {},

	use: func(*Block, StateID, World, Pos, User, Hit) Result { return Pass },

	useItem: func(*Block, StateID, World, Pos, User, Hit) Result { return TryEmptyHand },

	breaking: func(*Block, StateID, World, Pos, bool, bool) {},
	broken:   func(*Block, StateID, World, Pos) {},

	landed: func(*Block, StateID, World, Pos, StateID) {},

	experience: func(*Block, StateID, *rand.Rand) (int32, bool) { return 0, true },

	randomlyTicks: func(*Block, StateID) bool { return false },
	randomTick:    func(*Block, StateID, World, Pos) {},
}

// behaviors holds every block family that differs from the defaults. Family
// files add theirs with register.
var behaviors []behavior

// register adds families of blocks. It is called while package variables are
// initialized, before the block table is loaded.
func register(families ...behavior) bool {
	behaviors = append(behaviors, families...)

	return true
}

// applies reports whether a block belongs to the behavior's family.
func (beh *behavior) applies(b *Block) bool {
	return (beh.class == "" || b.Is(beh.class)) && (beh.match == nil || beh.match(b))
}

// hookFields lists every hook, for resolveHooks to take from one family and
// give to a block. A new hook needs a line here.
var hookFields = []struct {
	name    string
	defined func(h *hooks) bool
	copy    func(dst, src *hooks)
}{
	{"facing", func(h *hooks) bool { return h.facing != nil }, func(d, s *hooks) { d.facing = s.facing }},
	{"pickItem", func(h *hooks) bool { return h.pickItem != nil }, func(d, s *hooks) { d.pickItem = s.pickItem }},
	{"fall", func(h *hooks) bool { return h.fall != nil }, func(d, s *hooks) { d.fall = s.fall }},
	{"supportShape", func(h *hooks) bool { return h.supportShape != nil }, func(d, s *hooks) { d.supportShape = s.supportShape }},
	{"reposition", func(h *hooks) bool { return h.reposition != nil }, func(d, s *hooks) { d.reposition = s.reposition }},
	{"place", func(h *hooks) bool { return h.place != nil }, func(d, s *hooks) { d.place = s.place }},
	{"canBeReplaced", func(h *hooks) bool { return h.canBeReplaced != nil }, func(d, s *hooks) { d.canBeReplaced = s.canBeReplaced }},
	{"survives", func(h *hooks) bool { return h.survives != nil }, func(d, s *hooks) { d.survives = s.survives }},
	{"mayPlaceOn", func(h *hooks) bool { return h.mayPlaceOn != nil }, func(d, s *hooks) { d.mayPlaceOn = s.mayPlaceOn }},
	{"updateShape", func(h *hooks) bool { return h.updateShape != nil }, func(d, s *hooks) { d.updateShape = s.updateShape }},
	{"indirectNeighbors", func(h *hooks) bool { return h.indirectNeighbors != nil }, func(d, s *hooks) { d.indirectNeighbors = s.indirectNeighbors }},
	{"neighborChanged", func(h *hooks) bool { return h.neighborChanged != nil }, func(d, s *hooks) { d.neighborChanged = s.neighborChanged }},
	{"placed", func(h *hooks) bool { return h.placed != nil }, func(d, s *hooks) { d.placed = s.placed }},
	{"placedBy", func(h *hooks) bool { return h.placedBy != nil }, func(d, s *hooks) { d.placedBy = s.placedBy }},
	{"tick", func(h *hooks) bool { return h.tick != nil }, func(d, s *hooks) { d.tick = s.tick }},
	{"use", func(h *hooks) bool { return h.use != nil }, func(d, s *hooks) { d.use = s.use }},
	{"useItem", func(h *hooks) bool { return h.useItem != nil }, func(d, s *hooks) { d.useItem = s.useItem }},
	{"breaking", func(h *hooks) bool { return h.breaking != nil }, func(d, s *hooks) { d.breaking = s.breaking }},
	{"broken", func(h *hooks) bool { return h.broken != nil }, func(d, s *hooks) { d.broken = s.broken }},
	{"landed", func(h *hooks) bool { return h.landed != nil }, func(d, s *hooks) { d.landed = s.landed }},
	{"shattered", func(h *hooks) bool { return h.shattered != nil }, func(d, s *hooks) { d.shattered = s.shattered }},
	{"punched", func(h *hooks) bool { return h.punched != nil }, func(d, s *hooks) { d.punched = s.punched }},
	{"experience", func(h *hooks) bool { return h.experience != nil }, func(d, s *hooks) { d.experience = s.experience }},
	{"randomlyTicks", func(h *hooks) bool { return h.randomlyTicks != nil }, func(d, s *hooks) { d.randomlyTicks = s.randomlyTicks }},
	{"randomTick", func(h *hooks) bool { return h.randomTick != nil }, func(d, s *hooks) { d.randomTick = s.randomTick }},
}

// resolveHooks gives every block its hooks, like method resolution: a hook
// comes from the first family in behaviors that picks the block without
// naming a class and, failing that, from the family of the block's nearest
// class. It runs once the block table, items and properties are loaded.
func resolveHooks() {
	for i := range behaviors {
		if beh := &behaviors[i]; beh.class != "" && !knownClass(beh.class) {
			panic(fmt.Errorf("block: a behavior names the unknown class %s", beh.class))
		}
	}

	distances := make([]int, len(hookFields))

	for _, b := range blocks {
		b.hooks = defaultHooks

		for i := range distances {
			distances[i] = -1
		}

		for i := range behaviors {
			beh := &behaviors[i]

			if !beh.applies(b) {
				continue
			}

			// Families without a class come first and win by order.
			distance := 0

			if beh.class != "" {
				distance = 1 + b.classDistance(beh.class)
			}

			for f, field := range hookFields {
				switch {
				case !field.defined(&beh.hooks):
				case distances[f] == distance && distance > 0:
					panic(fmt.Errorf("block: two behaviors of class %s define %s", beh.class, field.name))
				case distances[f] == -1 || distance < distances[f]:
					field.copy(&b.hooks, &beh.hooks)
					distances[f] = distance
				}
			}
		}
	}
}

// named matches blocks by their names without the namespace.
func named(names ...string) func(b *Block) bool {
	set := make(map[string]bool, len(names))

	for _, n := range names {
		set["minecraft:"+n] = true
	}

	return func(b *Block) bool { return set[b.Name] }
}

// nameMatches matches blocks whose name without the namespace satisfies test,
// for families named by a pattern.
func nameMatches(test func(name string) bool) func(b *Block) bool {
	return func(b *Block) bool { return test(strings.TrimPrefix(b.Name, "minecraft:")) }
}

// propertyValues returns the values of a block's property, or nil.
func propertyValues(b *Block, name string) []string {
	for _, p := range b.Properties {
		if p.Name == name {
			return p.Values
		}
	}

	return nil
}

// hasProperty reports whether a block has a property.
func hasProperty(b *Block, name string) bool {
	return propertyValues(b, name) != nil
}
