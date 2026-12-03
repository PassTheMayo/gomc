package server

import (
	"testing"

	"main/src/block"
	"main/src/item"
	"main/src/packet"
	"main/src/registry"
	"main/src/world"
	"main/src/worldgen"
)

// Players who aren't operators can't build near the world spawn; operators
// can.
func TestSpawnProtection(t *testing.T) {
	conf := testConfig(t.TempDir())
	conf.World.Generator = worldgen.NameFlat
	conf.SpawnProtection = 16
	conf.Operators = operators("alice")
	srv, addr := startServer(t, conf)
	stone := item.Of(registry.MustGet(registry.Item).MustID("minecraft:stone"), 64)
	ground := int32(world.Overworld.MinY + 3)

	a, _ := joinLoaded(t, addr, "Alice")
	b, _ := joinLoaded(t, addr, "Bob")

	for _, c := range []*testClient{a, b} {
		c.send(&packet.SetCreativeModeSlot{Slot: 36, Stack: stone})
	}

	near := packet.BlockPos{X: 3, Y: ground, Z: -2}

	b.send(&packet.UseItemOn{Pos: near, Face: int32(block.Up), CursorX: 0.5, CursorY: 1, CursorZ: 0.5, Sequence: 1})

	refused := waitFor[*packet.SystemChat](b, isSystemChat("build.spawn_protection"))

	if !refused.Overlay || refused.Content.With[0].Text != "3, -61, -2" {
		t.Fatalf("Bob was told %+v", refused)
	}

	b.dig(packet.ActionStartDestroyBlock, near, 2)
	waitFor[*packet.SystemChat](b, isSystemChat("build.spawn_protection"))

	if state, _ := srv.world.Block(3, int(ground)+1, -2); !block.IsAir(state) {
		t.Fatalf("Bob placed %s under spawn protection", state)
	}

	if state, _ := srv.world.Block(3, int(ground), -2); block.IsAir(state) {
		t.Fatal("Bob broke a block under spawn protection")
	}

	a.send(&packet.UseItemOn{Pos: near, Face: int32(block.Up), CursorX: 0.5, CursorY: 1, CursorZ: 0.5, Sequence: 1})
	waitFor[*packet.BlockUpdate](b, isBlockUpdate(packet.BlockPos{X: 3, Y: ground + 1, Z: -2}))
}
