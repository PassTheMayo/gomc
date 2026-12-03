package server

import (
	"math"
	"slices"
	"testing"
	"time"

	"main/src/attribute"
	"main/src/block"
	"main/src/damage"
	"main/src/enchantment"
	"main/src/food"
	"main/src/item"
	"main/src/packet"
	"main/src/registry"
)

var itemIDs = registry.MustGet(registry.Item)

// arm gives a survival player a stack in its first hotbar slot, which it
// holds, through creative mode.
func (c *testClient) arm(stack item.Stack) {
	c.t.Helper()

	c.switchGameMode(packet.GameModeCreative)
	c.send(&packet.SetCreativeModeSlot{Slot: 36, Stack: stack})
	c.switchGameMode(packet.GameModeSurvival)
}

// waitTicks waits at least n game ticks, counting the time updates the server
// sends every 20 ticks.
func (c *testClient) waitTicks(n int) {
	c.t.Helper()

	for range n/timeSyncTicks + 1 {
		waitFor[*packet.SetTime](c, nil)
	}
}

// stepEast moves the client a block east onto the ground and waits until the
// server moved its player.
func (c *testClient) stepEast(srv *Server, name string) {
	c.t.Helper()

	x := c.pos[0] + 1
	c.send(&packet.MovePlayerPos{X: x, Y: c.pos[1], Z: c.pos[2], MoveFlags: packet.MoveFlags{OnGround: true}})

	for deadline := time.Now().Add(5 * time.Second); srv.playerByName(name).snapshot().X != x; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			c.t.Fatalf("%s didn't step east", name)
		}
	}
}

// keepHungry stops a player regenerating health, so damage can be measured.
func keepHungry(srv *Server, name string) {
	p := srv.playerByName(name)
	p.mu.Lock()
	p.food = food.Data{Level: 17}
	p.mu.Unlock()
}

// snapshotOf finds an attribute in an attribute update.
func snapshotOf(p *packet.UpdateAttributes, a *attribute.Attribute) (packet.AttributeSnapshot, bool) {
	i := slices.IndexFunc(p.Attributes, func(s packet.AttributeSnapshot) bool { return s.Attribute == a.ID })

	if i < 0 {
		return packet.AttributeSnapshot{}, false
	}

	return p.Attributes[i], true
}

// near reports whether two numbers are within a thousandth of each other.
func near[T float32 | float64](got, want T) bool {
	return math.Abs(float64(got-want)) < 1e-3
}

func TestMeleeAttack(t *testing.T) {
	conf := testConfig(t.TempDir())
	conf.GameMode = "survival"
	conf.Operators = operators("alice")
	srv, addr := startServer(t, conf)
	sword := item.Of(itemIDs.MustID("minecraft:diamond_sword"), 1)

	a, alice := joinLoaded(t, addr, "Alice")
	b, bob := joinLoaded(t, addr, "Bob")
	keepHungry(srv, "Bob")

	// In creative mode Alice reaches further, and her client learns that her
	// sword attacks slower than her fist.
	a.switchGameMode(packet.GameModeCreative)

	reach := waitFor[*packet.UpdateAttributes](a, func(p *packet.UpdateAttributes) bool {
		_, ok := snapshotOf(p, attribute.EntityInteractionRange)
		return p.EntityID == alice && ok
	})

	if s, _ := snapshotOf(reach, attribute.EntityInteractionRange); len(s.Modifiers) != 1 || s.Modifiers[0].Amount != 2 {
		t.Fatalf("creative entity reach %+v", s)
	}

	a.send(&packet.SetCreativeModeSlot{Slot: 36, Stack: sword})
	a.switchGameMode(packet.GameModeSurvival)

	speed := waitFor[*packet.UpdateAttributes](a, func(p *packet.UpdateAttributes) bool {
		s, ok := snapshotOf(p, attribute.AttackSpeed)
		return ok && len(s.Modifiers) == 1
	})

	if s, _ := snapshotOf(speed, attribute.AttackSpeed); s.Base != 4 || s.Modifiers[0].ID != "minecraft:base_attack_speed" || !near(s.Modifiers[0].Amount, -2.4) {
		t.Fatalf("attack speed with a sword %+v", s)
	}

	// Bob stands a block east of Alice, who stands still on the ground.
	b.stepEast(srv, "Bob")
	a.send(&packet.MovePlayerStatusOnly{MoveFlags: packet.MoveFlags{OnGround: true}})
	a.waitTicks(20)

	// A fully charged sword hit sweeps, hurts Bob by the sword's 7 damage and
	// knocks him east and up.
	a.send(&packet.Attack{EntityID: bob})
	a.send(&packet.Punch{})

	if event := waitFor[*packet.DamageEvent](b, nil); event.EntityID != bob || event.DamageType != damageTypes.MustID("minecraft:player_attack") ||
		event.CauseID != alice || event.DirectID != alice || event.SourcePos != nil {
		t.Fatalf("damage event %+v", event)
	}

	waitFor[*packet.HurtAnimation](b, func(p *packet.HurtAnimation) bool { return p.EntityID == bob })

	if motion := waitFor[*packet.SetEntityMotion](b, func(p *packet.SetEntityMotion) bool { return p.EntityID == bob }); !near(motion.VX, 0.4) || !near(motion.VY, 0.4) || !near(motion.VZ, 0) {
		t.Fatalf("knocked back with %+v", motion)
	}

	if health := waitFor[*packet.SetHealth](b, func(p *packet.SetHealth) bool { return p.Health < maxHealth }); health.Health != 13 {
		t.Fatalf("health after a sword hit: %v", health.Health)
	}

	// Alice sees Bob flinch, hears the sweep and sees it, and her sword wears
	// by a point.
	waitFor[*packet.DamageEvent](a, func(p *packet.DamageEvent) bool { return p.EntityID == bob })
	waitFor[*packet.Sound](a, func(p *packet.Sound) bool { return p.Name == "minecraft:entity.player.attack.sweep" })
	waitFor[*packet.LevelParticles](a, func(p *packet.LevelParticles) bool { return p.Particle == sweepAttackParticle })

	if slot := waitFor[*packet.ContainerSetSlot](a, func(p *packet.ContainerSetSlot) bool { return p.Slot == 36 }); slot.Stack.Damage() != 1 {
		t.Fatalf("sword damage after a hit: %d", slot.Stack.Damage())
	}

	if hearts := waitFor[*packet.LevelParticles](a, func(p *packet.LevelParticles) bool { return p.Particle == damageIndicatorParticle }); hearts.Count != 3 {
		t.Fatalf("dark hearts %+v", hearts)
	}

	// Once Bob can be hurt again, an uncharged hit right after a swing is
	// weak.
	a.waitTicks(20)
	a.send(&packet.Punch{})
	a.send(&packet.Attack{EntityID: bob})
	waitFor[*packet.Sound](a, func(p *packet.Sound) bool { return p.Name == "minecraft:entity.player.attack.weak" })

	// A tick may pass between the swing and the attack.
	weak := func(ticks float32) float32 {
		strength := (ticks + 0.5) / 12.5
		return 13 - 7*(0.2+strength*strength*0.8)
	}

	if health := waitFor[*packet.SetHealth](b, func(p *packet.SetHealth) bool { return p.Health < 13 }); !near(health.Health, weak(0)) && !near(health.Health, weak(1)) {
		t.Fatalf("health after a weak hit: %v", health.Health)
	}

	// A last hit kills Bob, and everyone is told Alice slew him.
	a.waitTicks(20)
	p := srv.playerByName("Bob")
	p.mu.Lock()
	p.health.Current = 2
	p.mu.Unlock()

	a.send(&packet.Attack{EntityID: bob})

	if kill := waitFor[*packet.PlayerCombatKill](b, nil); kill.Message.Translate != "death.attack.player" || len(kill.Message.With) != 2 ||
		kill.Message.With[0].Text != "Bob" || kill.Message.With[1].Text != "Alice" {
		t.Fatalf("death message %+v", kill.Message)
	}
}

func TestCriticalHit(t *testing.T) {
	conf := testConfig(t.TempDir())
	conf.GameMode = "survival"
	conf.Operators = operators("alice")
	srv, addr := startServer(t, conf)

	a, _ := joinLoaded(t, addr, "Alice")
	b, bob := joinLoaded(t, addr, "Bob")
	keepHungry(srv, "Bob")
	a.arm(item.Of(itemIDs.MustID("minecraft:diamond_sword"), 1))
	b.stepEast(srv, "Bob")

	// Alice falls half a block and hits Bob on the way down.
	a.send(&packet.MovePlayerPos{X: a.pos[0], Y: a.pos[1] + 1, Z: a.pos[2]})
	a.send(&packet.MovePlayerPos{X: a.pos[0], Y: a.pos[1] + 0.5, Z: a.pos[2]})
	a.waitTicks(20)
	a.send(&packet.Attack{EntityID: bob})

	waitFor[*packet.Sound](a, func(p *packet.Sound) bool { return p.Name == "minecraft:entity.player.attack.crit" })
	waitFor[*packet.Animate](a, func(p *packet.Animate) bool { return p.EntityID == bob && p.Animation == packet.AnimateCriticalHit })
	waitFor[*packet.Animate](b, func(p *packet.Animate) bool { return p.EntityID == bob && p.Animation == packet.AnimateCriticalHit })

	if health := waitFor[*packet.SetHealth](b, func(p *packet.SetHealth) bool { return p.Health < maxHealth }); health.Health != maxHealth-10.5 {
		t.Fatalf("health after a critical hit: %v", health.Health)
	}
}

func TestArmor(t *testing.T) {
	conf := testConfig(t.TempDir())
	conf.GameMode = "survival"
	conf.Operators = operators("alice", "bob")
	srv, addr := startServer(t, conf)
	chestplate := item.Of(itemIDs.MustID("minecraft:diamond_chestplate"), 1)

	a, _ := joinLoaded(t, addr, "Alice")
	b, bob := joinLoaded(t, addr, "Bob")
	keepHungry(srv, "Bob")
	b.arm(chestplate)

	// Right-clicking puts the chestplate on: Bob hears it, his client learns
	// his armor, and Alice sees it on him.
	b.send(&packet.UseItem{Hand: packet.HandMain, Sequence: 1})

	if slot := waitFor[*packet.ContainerSetSlot](b, func(p *packet.ContainerSetSlot) bool { return p.Slot == 6 }); !item.Equal(slot.Stack, chestplate) {
		t.Fatalf("chest slot holds %+v", slot.Stack)
	}

	waitFor[*packet.Sound](b, func(p *packet.Sound) bool { return p.Name == "minecraft:item.armor.equip_diamond" })

	if slot := waitFor[*packet.ContainerSetSlot](b, func(p *packet.ContainerSetSlot) bool { return p.Slot == 36 }); !slot.Stack.IsEmpty() {
		t.Fatalf("hand still holds %+v", slot.Stack)
	}

	armor := waitFor[*packet.UpdateAttributes](b, func(p *packet.UpdateAttributes) bool {
		_, ok := snapshotOf(p, attribute.Armor)
		return p.EntityID == bob && ok
	})

	if s, _ := snapshotOf(armor, attribute.Armor); len(s.Modifiers) != 1 || s.Modifiers[0].Amount != 8 {
		t.Fatalf("armor %+v", s)
	}

	waitFor[*packet.SetEquipment](a, func(p *packet.SetEquipment) bool {
		return p.EntityID == bob && slices.ContainsFunc(p.Slots, func(e packet.Equipment) bool {
			return e.Slot == item.SlotChest && item.Equal(e.Stack, chestplate)
		})
	})

	// A sword hit wears the chestplate, which softens the hit's 7 damage by
	// armor 8 and toughness 2.
	a.arm(item.Of(itemIDs.MustID("minecraft:diamond_sword"), 1))
	a.waitTicks(20)
	a.send(&packet.Attack{EntityID: bob})

	if slot := waitFor[*packet.ContainerSetSlot](b, func(p *packet.ContainerSetSlot) bool { return p.Slot == 6 }); slot.Stack.Damage() != 1 {
		t.Fatalf("chestplate damage after a hit: %d", slot.Stack.Damage())
	}

	if health := waitFor[*packet.SetHealth](b, func(p *packet.SetHealth) bool { return p.Health < maxHealth }); !near(health.Health, maxHealth-7*(1-(8-7/2.5)/25)) {
		t.Fatalf("health after a hit on armor: %v", health.Health)
	}
}

func TestToolWear(t *testing.T) {
	conf := testConfig(t.TempDir())
	conf.GameMode = "survival"
	conf.Operators = operators("alice")
	_, addr := startServer(t, conf)
	pickaxe := item.Of(itemIDs.MustID("minecraft:diamond_pickaxe"), 1)

	a, alice := joinLoaded(t, addr, "Alice")
	x, z := int(math.Floor(a.pos[0])), int(math.Floor(a.pos[2]))

	a.switchGameMode(packet.GameModeCreative)
	a.send(&packet.SetCreativeModeSlot{Slot: 36, Stack: pickaxe.WithDamage(pickaxe.MaxDamage() - 1)})
	a.send(&packet.SetCreativeModeSlot{Slot: 37, Stack: item.Of(itemIDs.MustID("minecraft:stone"), 1)})
	a.switchGameMode(packet.GameModeSurvival)

	pos := a.placeOnGround(1, x+2, z, 1)
	waitFor[*packet.BlockUpdate](a, isBlockUpdate(pos))

	// Mining stone wears out the pickaxe, which breaks.
	a.send(&packet.SetCarriedItem{Slot: 0})
	a.send(&packet.PlayerAction{Action: packet.ActionStartDestroyBlock, Pos: pos, Sequence: 2})
	a.send(&packet.PlayerAction{Action: packet.ActionStopDestroyBlock, Pos: pos, Sequence: 2})

	waitFor[*packet.EntityEvent](a, isEntityEvent(alice, packet.EntityEventItemBroke[item.SlotMainHand]))

	if slot := waitFor[*packet.ContainerSetSlot](a, func(p *packet.ContainerSetSlot) bool { return p.Slot == 36 }); !slot.Stack.IsEmpty() {
		t.Fatalf("the worn out pickaxe is still %+v", slot.Stack)
	}
}

func TestMinedWear(t *testing.T) {
	stone, poppy, fire := block.MustParse("stone"), block.MustParse("poppy"), block.MustParse("fire")
	tool := func(name string) item.Stack { return item.Of(itemIDs.MustID(name), 1) }

	for _, c := range []struct {
		tool  string
		state block.StateID
		want  int32
	}{
		{"minecraft:diamond_pickaxe", stone, 1},
		{"minecraft:diamond_pickaxe", poppy, 0},
		{"minecraft:diamond_sword", stone, 2},
		{"minecraft:shears", poppy, 1},
		{"minecraft:shears", fire, 0},
		{"minecraft:stick", stone, 0},
	} {
		if got := minedWear(tool(c.tool), c.state); got != c.want {
			t.Errorf("breaking %v with %s wears %d, want %d", c.state, c.tool, got, c.want)
		}
	}
}

// Armor stops less of harder hits unless it is tough, and a weapon with
// breach makes it stop less.
func TestDamageAfterArmor(t *testing.T) {
	source := damage.Of(damage.Fall)

	for _, c := range []struct {
		amount, armor, toughness, want float32
	}{
		{10, 0, 0, 10},
		{4, 20, 0, 4 * (1 - (20-4/2.0)/25)},
		{40, 20, 0, 40 * (1 - 4.0/25)},
		{40, 20, 12, 40 * (1 - (20-40/5.0)/25)},
		{10, 30, 20, 10 * (1 - 20.0/25)},
	} {
		hit := enchantment.Hit{Target: playerEntityType, Source: source, Rand: newRand()}

		if got := damageAfterArmor(c.amount, c.armor, c.toughness, source, hit); !near(got, c.want) {
			t.Errorf("%v damage on armor %v and toughness %v leaves %v, want %v", c.amount, c.armor, c.toughness, got, c.want)
		}
	}
}
