package server

import (
	"math"
	"math/rand/v2"

	"main/src/block"
	"main/src/item"
	"main/src/packet"
	"main/src/physics"
)

// teleportAttempts is how many random spots a teleporting consumable, like
// chorus fruit, tries before giving up.
const teleportAttempts = 16

// registerConsumables lets players eat and drink items with a consumable
// component, like food, potions and milk, like vanilla's Consumable.
func (s *Server) registerConsumables() {
	s.addItemUse(itemUseBehavior{
		match: func(stack item.Stack) bool {
			_, ok := stack.Consumable()
			return ok
		},
		start:  s.startConsuming,
		tick:   s.chew,
		finish: s.finishConsuming,
	})
}

// startConsuming begins eating or drinking a stack, which takes as long as
// its consumable says. Food can only be eaten by the hungry, unless it can
// always be eaten or the player can't get hungry.
func (s *Server) startConsuming(p *Player, stack item.Stack) (int32, bool) {
	c, _ := stack.Consumable()

	if f, isFood := stack.Food(); isFood && !f.CanAlwaysEat && !isInvulnerable(p.GameMode()) {
		p.mu.Lock()
		hungry := p.food.NeedsFood()
		p.mu.Unlock()

		if !hungry {
			return 0, false
		}
	}

	return c.ConsumeTicks(), true
}

// chew plays the sound of a bite or a sip every four ticks once the first
// fifth of the time has passed. Clients show the crumbs themselves.
func (s *Server) chew(p *Player, stack item.Stack, remaining int32) {
	c, _ := stack.Consumable()
	total := c.ConsumeTicks()

	if total-remaining > int32(float32(total)*0.21875) && remaining%4 == 0 {
		s.consumeSound(p, c)
	}
}

// finishConsuming eats or drinks one of a stack and returns what's left,
// like vanilla's ItemStack.finishUsingItem: food fills the hunger bar, the
// consume effects happen, the item's cooldown starts and a used up item
// leaves its remainder, like a stew's bowl. Creative players keep the item.
func (s *Server) finishConsuming(p *Player, stack item.Stack) item.Stack {
	c, _ := stack.Consumable()
	creative := p.GameMode() == packet.GameModeCreative
	snap := p.snapshot()
	pos := physics.Vec3{X: snap.X, Y: snap.Y, Z: snap.Z}

	s.consumeSound(p, c)

	if f, ok := stack.Food(); ok {
		s.playSound(pos, c.Sound, packet.SoundSourceNeutral, 1, randomTriangle(1, 0.4), nil)

		p.mu.Lock()
		p.food.Eat(f.Nutrition, f.Saturation)
		p.mu.Unlock()

		s.playSound(pos, "minecraft:entity.player.burp", packet.SoundSourcePlayers, 0.5, randomBetween(0.9, 1), nil)
	}

	for _, e := range c.Effects {
		s.applyConsumeEffect(p, e)
	}

	left := stack

	if !creative {
		left = stack.WithCount(stack.Count - 1)
	}

	if cooldown, ok := stack.UseCooldown(); ok {
		p.startCooldown(cooldown.Group, cooldown.Ticks(), s.tickCount.Load())
	}

	if id, ok := stack.UseRemainder(); ok && left.Count < stack.Count {
		if left.IsEmpty() {
			return item.Of(id, 1)
		}

		s.giveOrDrop(p, item.Of(id, 1))
	}

	return left
}

// consumeSound plays the sound of a bite or a sip to everyone but the
// player, whose client plays it itself.
func (s *Server) consumeSound(p *Player, c *item.Consumable) {
	volume, pitch := float32(1), randomTriangle(1, 0.2)

	if rand.IntN(2) == 0 {
		volume = 0.5
	}

	if c.Animation == item.AnimationDrink {
		volume, pitch = 0.5, randomBetween(0.9, 1)
	}

	snap := p.snapshot()
	s.playSound(physics.Vec3{X: snap.X, Y: snap.Y, Z: snap.Z}, c.Sound, packet.SoundSourcePlayers, volume, pitch, p)
}

// applyConsumeEffect makes a consume effect happen. Status effects don't
// exist yet, so effects that give or take them away do nothing.
func (s *Server) applyConsumeEffect(p *Player, e item.ConsumeEffect) {
	switch e.Type {
	case item.EffectTeleportRandomly:
		s.teleportRandomly(p, float64(e.Diameter))
	case item.EffectPlaySound:
		snap := p.snapshot()
		center := physics.Vec3{X: math.Floor(snap.X) + 0.5, Y: math.Floor(snap.Y) + 0.5, Z: math.Floor(snap.Z) + 0.5}
		s.playSound(center, e.Sound, packet.SoundSourcePlayers, 1, 1, nil)
	}
}

// teleportRandomly moves a player to a random spot in a box diameter blocks
// across around it, like eating chorus fruit. A spot must be above ground the
// player can stand in without touching blocks or fluids; if none is found the
// player stays put.
func (s *Server) teleportRandomly(p *Player, diameter float64) {
	snap := p.snapshot()

	for range teleportAttempts {
		x := snap.X + (rand.Float64()-0.5)*diameter
		y := max(float64(s.world.Dim.MinY), min(snap.Y+(rand.Float64()-0.5)*diameter, float64(s.world.Dim.MaxY())))
		z := snap.Z + (rand.Float64()-0.5)*diameter

		if y, ok := s.groundBelow(x, y, z, snap); ok {
			p.teleport(x, y, z, snap.Yaw, snap.Pitch)

			event := &packet.EntityEvent{EntityID: p.EntityID, Event: packet.EntityEventTeleport}
			s.entities.SendToViewers(p.EntityID, event)
			p.Send(event)

			s.playSound(physics.Vec3{X: x, Y: y, Z: z}, "minecraft:item.chorus_fruit.teleport", packet.SoundSourcePlayers, 1, 1, nil)

			p.mu.Lock()
			p.fallDistance = 0
			p.mu.Unlock()

			return
		}
	}
}

// groundBelow lowers a spot block by block until it is above a solid block,
// like vanilla's randomTeleport, and returns its height if a player fits
// there without touching blocks or fluids.
func (s *Server) groundBelow(x, y, z float64, snap snapshot) (float64, bool) {
	bx, by, bz := floor(x), floor(y), floor(z)

	if _, loaded := s.world.Block(bx, by, bz); !loaded {
		return 0, false
	}

	for ; by > s.world.Dim.MinY; by, y = by-1, y-1 {
		if below, _ := s.world.Block(bx, by-1, bz); block.IsSolid(below) {
			snap.X, snap.Y, snap.Z = x, y, z
			box := snap.box()

			return y, !physics.Collides(s.world, box) && !s.containsFluid(box)
		}
	}

	return 0, false
}

// containsFluid reports whether any block a box overlaps holds a fluid.
func (s *Server) containsFluid(box physics.AABB) bool {
	found := false

	eachBlockIn(box, func(x, y, z int) bool {
		st, _ := s.world.Block(x, y, z)
		found = block.HasFluid(st)

		return !found
	})

	return found
}

// giveOrDrop puts a stack in a player's inventory, or throws what doesn't
// fit ahead of the player. Creative players lose what doesn't fit, like
// vanilla's Inventory.add.
func (s *Server) giveOrDrop(p *Player, stack item.Stack) {
	p.mu.Lock()
	rest, changed := p.inventory.Add(stack, p.GameMode() == packet.GameModeCreative)
	p.mu.Unlock()

	p.sendSlots(changed)

	if !rest.IsEmpty() {
		s.dropFromPlayer(p, rest)
	}
}

// randomTriangle returns a random value around mode, up to deviation away
// and most likely near it, like vanilla's RandomSource.triangle.
func randomTriangle(mode, deviation float32) float32 {
	return mode + deviation*(rand.Float32()-rand.Float32())
}

// randomBetween returns a random value in [low, high).
func randomBetween(low, high float32) float32 {
	return low + rand.Float32()*(high-low)
}
