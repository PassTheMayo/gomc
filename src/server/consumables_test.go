package server

import (
	"math"
	"testing"

	"main/src/config"
	"main/src/food"
	"main/src/item"
	"main/src/packet"
	"main/src/registry"
	"main/src/worldgen"
)

// survivalConfig is the test configuration with Alice as an operator playing
// survival on a superflat world, which has room everywhere to teleport to.
func survivalConfig(t *testing.T) *config.Config {
	conf := testConfig(t.TempDir())
	conf.GameMode = "survival"
	conf.Operators = operators("alice")
	conf.World.Generator = worldgen.NameFlat

	return conf
}

// usingItem reports whether the server sees the player using an item.
func (p *Player) usingItem() bool {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.using.active()
}

func TestEating(t *testing.T) {
	srv, addr := startServer(t, survivalConfig(t))
	bread := registry.MustGet(registry.Item).MustID("minecraft:bread")

	a, alice := joinLoaded(t, addr, "Alice")
	b := watch(t, addr, alice)

	a.switchGameMode(packet.GameModeCreative)
	a.send(&packet.SetCreativeModeSlot{Slot: 36, Stack: item.Of(bread, 3)})
	a.switchGameMode(packet.GameModeSurvival)
	p := srv.playerByName("Alice")

	// A full player can't eat bread.
	a.send(&packet.UseItem{Hand: packet.HandMain, Sequence: 1})
	waitFor[*packet.BlockChangedAck](a, func(p *packet.BlockChangedAck) bool { return p.Sequence == 1 })

	if p.usingItem() {
		t.Fatal("Alice started eating with a full food bar")
	}

	// Hungry, Alice eats a loaf in 1.6 seconds while Bob watches her.
	p.mu.Lock()
	p.food = food.Data{Level: 10}
	p.mu.Unlock()

	a.send(&packet.UseItem{Hand: packet.HandMain, Sequence: 2})
	waitFor[*packet.SetEntityData](b, func(p *packet.SetEntityData) bool {
		for _, v := range p.Values {
			if v.Index == packet.DataLivingFlags && v.Byte == packet.LivingUsingItem {
				return p.EntityID == alice
			}
		}

		return false
	})

	waitFor[*packet.EntityEvent](a, isEntityEvent(alice, packet.EntityEventUseItemComplete))

	if slot := waitFor[*packet.ContainerSetSlot](a, func(p *packet.ContainerSetSlot) bool { return p.Slot == 36 }); slot.Stack.Count != 2 {
		t.Fatalf("Alice has %d bread after eating one", slot.Stack.Count)
	}

	if vitals := waitFor[*packet.SetHealth](a, func(p *packet.SetHealth) bool { return p.Food != 10 }); vitals.Food != 15 || vitals.Saturation != 6 {
		t.Fatalf("hunger after eating bread: %+v", vitals)
	}

	waitFor[*packet.Sound](b, func(p *packet.Sound) bool { return p.Name == "minecraft:entity.player.burp" })

	// Letting go of right-click stops eating.
	a.send(&packet.UseItem{Hand: packet.HandMain, Sequence: 3})
	a.send(&packet.PlayerAction{Action: packet.ActionReleaseUseItem})
	a.send(&packet.ChatCommand{Command: "list"})
	waitFor[*packet.SystemChat](a, func(p *packet.SystemChat) bool { return p.Content.Translate == "commands.list.players" })

	if p.usingItem() {
		t.Fatal("Alice kept eating after letting go")
	}
}

// Stews leave their bowl, drinks from a stack leave a bottle in the
// inventory, chorus fruit teleports and goes on cooldown, and creative
// players keep what they eat.
func TestConsumeRemaindersAndEffects(t *testing.T) {
	srv, addr := startServer(t, survivalConfig(t))
	items := registry.MustGet(registry.Item)
	stew, bowl := item.Of(items.MustID("minecraft:mushroom_stew"), 1), item.Of(items.MustID("minecraft:bowl"), 1)
	honey, bottle := item.Of(items.MustID("minecraft:honey_bottle"), 2), items.MustID("minecraft:glass_bottle")
	chorus := item.Of(items.MustID("minecraft:chorus_fruit"), 1)

	a, _ := joinLoaded(t, addr, "Alice")
	p := srv.playerByName("Alice")

	if left := srv.finishConsuming(p, stew); !item.Equal(left, bowl) {
		t.Fatalf("eating a stew left %+v", left)
	}

	if left := srv.finishConsuming(p, honey); left.Count != 1 {
		t.Fatalf("drinking one of two honey bottles left %+v", left)
	}

	waitFor[*packet.ContainerSetSlot](a, func(p *packet.ContainerSetSlot) bool { return p.Stack.Item == bottle })

	start := a.pos
	srv.finishConsuming(p, chorus)

	if pos := waitFor[*packet.PlayerPosition](a, nil); math.Abs(pos.X-start[0]) > 8 || math.Abs(pos.Z-start[2]) > 8 {
		t.Fatalf("chorus fruit teleported Alice from %v to %v, %v, %v", start, pos.X, pos.Y, pos.Z)
	}

	if cooldown := waitFor[*packet.Cooldown](a, nil); cooldown.Group != "minecraft:chorus_fruit" || cooldown.Ticks != 20 {
		t.Fatalf("chorus fruit cooldown %+v", cooldown)
	}

	if !p.onCooldown(chorus, srv.tickCount.Load()) {
		t.Fatal("chorus fruit isn't on cooldown")
	}

	waitFor[*packet.Cooldown](a, func(p *packet.Cooldown) bool { return p.Ticks == 0 })

	p.gameMode.Store(packet.GameModeCreative)

	if left := srv.finishConsuming(p, stew); !item.Equal(left, stew) {
		t.Fatalf("a creative player's stew left %+v", left)
	}
}
