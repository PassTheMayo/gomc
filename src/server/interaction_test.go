package server

import (
	"math"
	"testing"

	"main/src/block"
	"main/src/item"
	"main/src/packet"
	"main/src/registry"
)

// Placing blocks uses them up in survival but not in creative, and a
// placement the server refuses gives the item back.
func TestItemConsumption(t *testing.T) {
	conf := testConfig(t.TempDir())
	conf.GameMode = "survival"
	conf.Operators = operators("alice")
	srv, addr := startServer(t, conf)
	stone := registry.MustGet(registry.Item).MustID("minecraft:stone")

	a, _ := joinLoaded(t, addr, "Alice")
	x, z := int(math.Floor(a.pos[0])), int(math.Floor(a.pos[2]))

	a.switchGameMode(packet.GameModeCreative)
	a.send(&packet.SetCreativeModeSlot{Slot: 36, Stack: item.Of(stone, 5)})
	a.switchGameMode(packet.GameModeSurvival)

	isHotbarSlot := func(p *packet.ContainerSetSlot) bool { return p.Slot == 36 }

	waitFor[*packet.BlockUpdate](a, isBlockUpdate(a.placeOnGround(0, x+2, z, 1)))

	if slot := waitFor[*packet.ContainerSetSlot](a, isHotbarSlot); slot.Stack.Count != 4 {
		t.Fatalf("Alice has %d stone after placing one", slot.Stack.Count)
	}

	// The client predicted a placement out of reach and is told it still has
	// its stone.
	far := packet.BlockPos{X: int32(x + 12), Y: int32(a.groundAt(x+12, z)), Z: int32(z)}
	a.send(&packet.UseItemOn{Pos: far, Face: int32(block.Up), CursorX: 0.5, CursorY: 1, CursorZ: 0.5, Sequence: 2})

	if slot := waitFor[*packet.ContainerSetSlot](a, isHotbarSlot); slot.Stack.Count != 4 {
		t.Fatalf("Alice has %d stone after a refused placement", slot.Stack.Count)
	}

	a.switchGameMode(packet.GameModeCreative)
	waitFor[*packet.BlockUpdate](a, isBlockUpdate(a.placeOnGround(0, x-2, z, 3)))
	waitFor[*packet.BlockChangedAck](a, func(p *packet.BlockChangedAck) bool { return p.Sequence == 3 })

	if held := srv.playerByName("Alice").heldStack(packet.HandMain); held.Count != 4 {
		t.Fatalf("Alice has %d stone after placing one in creative", held.Count)
	}
}
