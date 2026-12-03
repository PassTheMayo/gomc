package server

import (
	"math"
	"testing"

	"main/src/experience"
	"main/src/item"
	"main/src/packet"
	"main/src/registry"
	"main/src/worldgen"
)

var orbType = registry.MustGet(registry.EntityType).MustID("minecraft:experience_orb")

func TestExperience(t *testing.T) {
	dir := t.TempDir()
	conf := testConfig(dir)
	conf.World.Generator = worldgen.NameFlat
	conf.GameMode = "survival"
	conf.Operators = operators("alice")
	srv, addr := startServer(t, conf)

	a, alice := joinLoaded(t, addr, "Alice")
	x, z := a.waitForNearbyChunks()

	a.switchGameMode(packet.GameModeCreative)
	a.send(&packet.SetCreativeModeSlot{Slot: 36, Stack: item.Of(itemIDs.MustID("minecraft:sculk_catalyst"), 1)})
	a.send(&packet.SetCreativeModeSlot{Slot: 37, Stack: item.Of(itemIDs.MustID("minecraft:diamond_hoe"), 1)})
	pos := a.placeOnGround(0, x+1, z, 1)
	waitFor[*packet.BlockUpdate](a, isBlockUpdate(pos))
	a.switchGameMode(packet.GameModeSurvival)
	a.standOnGround(srv, "Alice")

	// A sculk catalyst is worth five points: orbs worth 3, 1 and 1 pop out
	// of it, and Alice collects them one after another.
	a.send(&packet.SetCarriedItem{Slot: 1})
	a.dig(packet.ActionStartDestroyBlock, pos, 2)
	a.dig(packet.ActionStopDestroyBlock, pos, 2)

	orbs, taken := make(map[int32]bool), 0
	var xp *packet.SetExperience

	for xp == nil || xp.Total < 5 {
		switch p := a.next().(type) {
		case *packet.AddEntity:
			orbs[p.EntityID] = orbs[p.EntityID] || p.Type == orbType
		case *packet.TakeItemEntity:
			if orbs[p.ItemID] && p.CollectorID == alice && p.Amount == 1 {
				taken++
			}
		case *packet.SetExperience:
			xp = p
		}
	}

	if xp.Total != 5 || xp.Level != 0 || math.Abs(float64(xp.Progress)-5.0/7) > 1e-6 || taken != 3 {
		t.Fatalf("collecting a sculk catalyst's orbs, %d times, left %+v", taken, xp)
	}

	// With a worn hoe that mends, the next catalyst's points first repair the
	// hoe, which mining it wore further: two durability a point. Whatever the
	// order she collects the orbs in, 2 points are left over, which bring her
	// to level 1.
	mending := item.Stack{Count: 1, Item: itemIDs.MustID("minecraft:diamond_hoe"), Components: []item.Component{{
		Type: registry.MustGet(registry.DataComponentType).MustID("minecraft:enchantments"),
		Data: []byte{1, byte(item.Enchantment("minecraft:mending")), 1},
	}}}

	a.switchGameMode(packet.GameModeCreative)
	a.send(&packet.SetCreativeModeSlot{Slot: 36, Stack: item.Of(itemIDs.MustID("minecraft:sculk_catalyst"), 1)})
	a.send(&packet.SetCreativeModeSlot{Slot: 37, Stack: mending.WithDamage(6)})
	pos = a.placeOnGround(0, x-1, z, 3)
	waitFor[*packet.BlockUpdate](a, isBlockUpdate(pos))
	a.switchGameMode(packet.GameModeSurvival)
	a.standOnGround(srv, "Alice")
	a.send(&packet.SetCarriedItem{Slot: 1})
	a.dig(packet.ActionStartDestroyBlock, pos, 4)
	a.dig(packet.ActionStopDestroyBlock, pos, 4)

	for xp.Total < 7 {
		xp = waitFor[*packet.SetExperience](a, nil)
	}

	if xp.Total != 7 || xp.Level != 1 || xp.Progress != 0 {
		t.Fatalf("mending left Alice with %+v", xp)
	}

	waitUntil(t, func() bool { return srv.playerByName("Alice").heldStack(packet.HandMain).Damage() == 0 })

	// Her experience is saved.
	a.conn.Close()
	stopWhenEmpty(t, srv)

	srv, addr = startServer(t, conf)
	a = dial(t, addr)
	a.login("Alice")

	if xp := waitFor[*packet.SetExperience](a, nil); xp.Total != 7 || xp.Level != 1 {
		t.Fatalf("after a restart Alice has %+v", xp)
	}

	// The client answered the teleport that came before.
	a.waitForNearbyChunks()
	a.send(&packet.PlayerLoaded{})

	// At level 10, she drops 70 points when she dies, the largest orb worth
	// 37, and respawns without any. She dies far enough from the spawn that
	// the orbs don't drift to her there.
	p := srv.playerByName("Alice")
	p.mu.Lock()
	p.experience = experience.Data{Level: 10, Total: 160}
	p.mu.Unlock()

	a.fallOnto([3]float64{a.pos[0] + 20, a.pos[1], a.pos[2]}, 30)
	waitFor[*packet.PlayerCombatKill](a, nil)

	largest := waitFor[*packet.AddEntity](a, func(p *packet.AddEntity) bool { return p.Type == orbType }).EntityID

	if data := waitFor[*packet.SetEntityData](a, func(p *packet.SetEntityData) bool { return p.EntityID == largest }); data.Values[0].Int != 37 {
		t.Fatalf("the first orb Alice dropped is worth %d", data.Values[0].Int)
	}

	a.send(&packet.ClientCommand{Action: packet.ClientCommandRespawn})
	waitFor[*packet.Respawn](a, nil)

	if xp := waitFor[*packet.SetExperience](a, nil); xp.Total != 0 || xp.Level != 0 || xp.Progress != 0 {
		t.Fatalf("Alice respawned with %+v", xp)
	}
}
