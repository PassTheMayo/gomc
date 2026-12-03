package server

import (
	"testing"

	"main/src/block"
	"main/src/blockentity"
	"main/src/item"
	"main/src/nbt"
	"main/src/packet"
	"main/src/registry"
	"main/src/world"
	"main/src/worldgen"
)

// signUpdate waits for the text of the sign at a position to change.
func (c *testClient) signUpdate(pos packet.BlockPos) blockentity.Sign {
	c.t.Helper()

	update := waitFor[*packet.BlockEntityData](c, func(p *packet.BlockEntityData) bool { return p.Pos == pos })

	return blockentity.Load("minecraft:sign", update.Data).(blockentity.Sign)
}

// decodeCompound decodes the network NBT of a block entity in a chunk.
func decodeCompound(t *testing.T, data []byte) nbt.Compound {
	t.Helper()

	tag, _, err := nbt.Decode(data)
	c, ok := tag.(nbt.Compound)

	if err != nil || !ok {
		t.Fatalf("block entity data %v is no compound: %v", data, err)
	}

	return c
}

// useOn right clicks a block face with the item in a hotbar slot.
func (c *testClient) useOn(slot int16, pos packet.BlockPos, face block.Direction, seq int32) {
	c.send(&packet.SetCarriedItem{Slot: slot})
	c.send(&packet.UseItemOn{Pos: pos, Face: int32(face), CursorX: 0.5, CursorY: 0.5, CursorZ: 0.5, Sequence: seq})
}

func TestSignEditing(t *testing.T) {
	dir := t.TempDir()
	conf := testConfig(dir)
	conf.World.Generator = worldgen.NameFlat
	srv, addr := startServer(t, conf)
	items := registry.MustGet(registry.Item)

	a, alice := joinLoaded(t, addr, "Alice")
	b := watch(t, addr, alice)
	x, z := a.waitForNearbyChunks()

	for slot, name := range []string{"oak_sign", "lime_dye", "honeycomb"} {
		a.send(&packet.SetCreativeModeSlot{Slot: int16(36 + slot), Stack: item.Stack{Count: 1, Item: items.MustID("minecraft:" + name)}})
	}

	// Alice faces east, so the sign she places east of her faces her, and
	// she gets to write its front.
	a.send(&packet.MovePlayerRot{Yaw: -90})
	pos := a.placeOnGround(0, x+2, z, 1)

	if editor := waitFor[*packet.OpenSignEditor](a, nil); editor.Pos != pos || !editor.Front {
		t.Fatalf("placing a sign at %v opened %+v", pos, editor)
	}

	// Bob may not write on it; Alice may, without formatting codes.
	b.send(&packet.SignUpdate{Pos: pos, Lines: [4]string{"Bob was here"}, Front: true})
	a.send(&packet.SignUpdate{Pos: pos, Lines: [4]string{"§cHello", "world"}, Front: true})

	for _, c := range []*testClient{a, b} {
		if sign := c.signUpdate(pos); sign.Front.Lines[0].Text != "Hello" || sign.Front.Lines[1].Text != "world" {
			t.Fatalf("the sign reads %+v", sign.Front)
		}
	}

	// Dye colors the side Alice faces, and honeycomb waxes the sign.
	a.useOn(1, pos, block.West, 2)

	for _, c := range []*testClient{a, b} {
		if sign := c.signUpdate(pos); sign.Front.Color != "lime" {
			t.Fatalf("the dyed sign is %s", sign.Front.Color)
		}
	}

	a.useOn(2, pos, block.West, 3)

	for _, c := range []*testClient{a, b} {
		if sign := c.signUpdate(pos); !sign.Waxed {
			t.Fatal("the sign wasn't waxed")
		}
	}

	// Clicking a waxed sign only makes a sound.
	a.useOn(3, pos, block.West, 4)
	waitFor[*packet.Sound](a, func(p *packet.Sound) bool { return p.Name == "minecraft:block.sign.waxed_interact_fail" })

	a.conn.Close()
	b.conn.Close()
	stopWhenEmpty(t, srv)

	// The text is saved with the chunk and sent with it.
	_, addr = startServer(t, conf)
	c := dial(t, addr)
	c.login("Alice")
	waitFor[*packet.ChunkBatchFinished](c, func(*packet.ChunkBatchFinished) bool { return len(c.chunks) >= 9 })

	for _, be := range c.chunks[world.ChunkPosAt(float64(pos.X), float64(pos.Z))].BlockEntities {
		if be.Y != int16(pos.Y) || be.PackedXZ != uint8(pos.X&15)<<4|uint8(pos.Z&15) {
			continue
		}

		sign := blockentity.Load("minecraft:sign", decodeCompound(t, be.Data)).(blockentity.Sign)

		if sign.Front.Lines[0].Text != "Hello" || sign.Front.Color != "lime" || !sign.Waxed {
			t.Fatalf("after a restart the sign is %+v", sign)
		}

		return
	}

	t.Fatal("the sign's chunk has no sign")
}
