package server

import (
	"testing"
	"time"

	"main/src/block"
	"main/src/item"
	"main/src/packet"
	"main/src/worldgen"
)

// dig sends a digging action at a block's top face.
func (c *testClient) dig(action int32, pos packet.BlockPos, seq int32) {
	c.send(&packet.PlayerAction{Action: action, Pos: pos, Face: uint8(block.Up), Sequence: seq})
}

// standOnGround tells the server the client stands on the ground, which
// makes it dig five times faster than in the air.
func (c *testClient) standOnGround(srv *Server, name string) {
	c.t.Helper()

	c.send(&packet.MovePlayerStatusOnly{MoveFlags: packet.MoveFlags{OnGround: true}})
	waitUntil(c.t, func() bool { return srv.playerByName(name).snapshot().OnGround })
}

// waitUntil polls a condition on the server's state until it holds.
func waitUntil(t *testing.T, cond func() bool) {
	t.Helper()

	for deadline := time.Now().Add(5 * time.Second); !cond(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for the server")
		}
	}
}

func TestDigging(t *testing.T) {
	conf := testConfig(t.TempDir())
	conf.World.Generator = worldgen.NameFlat
	conf.GameMode = "survival"
	conf.Operators = operators("alice")
	srv, addr := startServer(t, conf)

	a, alice := joinLoaded(t, addr, "Alice")
	b := watch(t, addr, alice)
	x, z := a.waitForNearbyChunks()
	a.standOnGround(srv, "Alice")

	// Alice claims to dig through the grass beside her at once. It breaks
	// only once she could have dug it by hand, a little under a second, as
	// Bob sees it crack.
	grass := packet.BlockPos{X: int32(x + 1), Y: int32(a.groundAt(x+1, z)), Z: int32(z)}
	a.dig(packet.ActionStartDestroyBlock, grass, 1)
	a.dig(packet.ActionStopDestroyBlock, grass, 1)

	seen := make(map[int8]bool)

	for broken := false; !broken; {
		switch p := b.next().(type) {
		case *packet.BlockDestruction:
			if p.EntityID == alice && p.Pos == grass {
				seen[p.Stage] = true
			}
		case *packet.BlockUpdate:
			broken = p.Pos == grass && block.IsAir(block.StateID(p.State))
		}
	}

	for stage := range int8(10) {
		if !seen[stage] {
			t.Fatalf("the grass broke after showing crack stages %v", seen)
		}
	}

	// While she digs the dirt below, Bob sees its particles and hears the
	// hits; when she gives up, its cracks go.
	dirt := packet.BlockPos{X: grass.X, Y: grass.Y - 1, Z: grass.Z}
	a.dig(packet.ActionStartDestroyBlock, dirt, 2)
	waitFor[*packet.LevelEvent](b, func(p *packet.LevelEvent) bool {
		return p.Pos == dirt && p.Event == packet.LevelEventDestroyProgressSound && p.Data == int32(block.Up)
	})
	a.dig(packet.ActionAbortDestroyBlock, dirt, 3)
	waitFor[*packet.BlockDestruction](b, func(p *packet.BlockDestruction) bool { return p.Pos == dirt && p.Stage == -1 })

	// In creative mode a sword breaks nothing, and the client is shown the
	// block again; a pickaxe breaks it at once.
	a.switchGameMode(packet.GameModeCreative)
	a.send(&packet.SetCreativeModeSlot{Slot: 36, Stack: item.Of(itemIDs.MustID("minecraft:diamond_sword"), 1)})
	a.send(&packet.SetCreativeModeSlot{Slot: 37, Stack: item.Of(itemIDs.MustID("minecraft:diamond_pickaxe"), 1)})
	a.send(&packet.SetCarriedItem{Slot: 0})
	a.dig(packet.ActionStartDestroyBlock, dirt, 4)

	if kept := waitFor[*packet.BlockUpdate](a, isBlockUpdate(dirt)); block.IsAir(block.StateID(kept.State)) {
		t.Fatal("a sword broke a block in creative mode")
	}

	a.send(&packet.SetCarriedItem{Slot: 1})
	a.dig(packet.ActionStartDestroyBlock, dirt, 5)

	if broken := waitFor[*packet.BlockUpdate](b, isBlockUpdate(dirt)); !block.IsAir(block.StateID(broken.State)) {
		t.Fatalf("the dirt became %s", block.StateID(broken.State))
	}

	// A diamond pickaxe digs stone at 8 / 1.5 / 30 of it a tick on the
	// ground, five times slower in the air; by hand it takes 100 times its
	// hardness, as hands don't harvest stone.
	p := srv.playerByName("Alice")
	stone := block.MustParse("stone")
	waitUntil(t, func() bool { return p.heldStack(packet.HandMain).Item == itemIDs.MustID("minecraft:diamond_pickaxe") })

	if got := srv.destroyProgress(p, stone); !near(got, 8.0/1.5/30) {
		t.Errorf("a diamond pickaxe digs %v of stone a tick", got)
	}

	a.send(&packet.MovePlayerStatusOnly{})
	waitUntil(t, func() bool { return !p.snapshot().OnGround })

	if got := srv.destroyProgress(p, stone); !near(got, 8.0/1.5/30/5) {
		t.Errorf("a diamond pickaxe digs %v of stone a tick in the air", got)
	}

	a.standOnGround(srv, "Alice")
	a.send(&packet.SetCarriedItem{Slot: 2})
	waitUntil(t, func() bool { return p.heldStack(packet.HandMain).IsEmpty() })

	if got := srv.destroyProgress(p, stone); !near(got, 1.0/1.5/100) {
		t.Errorf("a hand digs %v of stone a tick", got)
	}

	if got := srv.destroyProgress(p, block.MustParse("bedrock")); got != 0 {
		t.Errorf("a hand digs %v of bedrock a tick", got)
	}
}
