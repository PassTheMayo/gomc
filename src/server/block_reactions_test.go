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

// TestBlockReactions checks that blocks react to the blocks around them and
// to players, in a superflat world where Alice and Bob stand at 0,-60,0: a
// torch drops when the block under it is broken, a door opens, a button pops
// back out on a scheduled tick and sand falls, while a flower isn't planted
// where it can't grow.
func TestBlockReactions(t *testing.T) {
	conf := testConfig(t.TempDir())
	conf.World.Generator = worldgen.NameFlat
	_, addr := startServer(t, conf)
	items := registry.MustGet(registry.Item)
	entityTypes := registry.MustGet(registry.EntityType)

	a, alice := joinLoaded(t, addr, "Alice")
	b := watch(t, addr, alice)
	ground := int32(world.Overworld.MinY + 3)
	at := func(x, y, z int32) packet.BlockPos { return packet.BlockPos{X: x, Y: ground + y, Z: z} }

	for slot, name := range []string{"stone", "torch", "oak_door", "stone_button", "sand", "poppy"} {
		a.send(&packet.SetCreativeModeSlot{Slot: int16(36 + slot), Stack: item.Of(items.MustID("minecraft:"+name), 1)})
	}

	// click uses the item of a hotbar slot on a face of a block and waits
	// for the server to acknowledge it.
	seq := int32(0)
	click := func(slot int16, pos packet.BlockPos, face block.Direction) {
		seq++
		a.send(&packet.SetCarriedItem{Slot: slot})
		a.send(&packet.UseItemOn{Pos: pos, Face: int32(face), CursorX: 0.5, CursorY: 0.5, CursorZ: 0.5, Sequence: seq})
		waitFor[*packet.BlockChangedAck](a, func(p *packet.BlockChangedAck) bool { return p.Sequence == seq })
	}

	updated := func(pos packet.BlockPos, spec string) func(*packet.BlockUpdate) bool {
		want := block.MustParse(spec)

		return func(p *packet.BlockUpdate) bool { return p.Pos == pos && block.StateID(p.State) == want }
	}

	brokeAt := func(pos packet.BlockPos, spec string) func(*packet.LevelEvent) bool {
		want := int32(block.MustParse(spec))

		return func(p *packet.LevelEvent) bool {
			return p.Event == packet.LevelEventDestroyBlock && p.Pos == pos && p.Data == want
		}
	}

	// A torch on a pillar of two stone blocks drops when the top one is
	// broken. Bob sees both break.
	click(0, at(2, 0, 0), block.Up)
	click(0, at(2, 1, 0), block.Up)
	click(1, at(2, 2, 0), block.Up)

	seq++
	a.send(&packet.PlayerAction{Action: packet.ActionStartDestroyBlock, Pos: at(2, 2, 0), Face: uint8(block.Up), Sequence: seq})

	waitFor[*packet.LevelEvent](b, brokeAt(at(2, 2, 0), "stone"))
	waitFor[*packet.LevelEvent](b, brokeAt(at(2, 3, 0), "torch"))
	waitFor[*packet.BlockUpdate](b, updated(at(2, 3, 0), "air"))
	waitFor[*packet.AddEntity](b, func(p *packet.AddEntity) bool { return p.Type == entityTypes.MustID("minecraft:item") })

	// A door opens when clicked, both halves at once, and Bob sees Alice's
	// arm swing.
	click(2, at(-2, 0, 0), block.Up)

	waitFor[*packet.BlockUpdate](b, func(p *packet.BlockUpdate) bool {
		return p.Pos == at(-2, 2, 0) && block.ByState(block.StateID(p.State)).Name == "minecraft:oak_door"
	})

	// The swing of placing the door must be past halfway for a new one.
	a.waitTicks(5)
	click(2, at(-2, 1, 0), block.East)

	isOpenDoor := func(pos packet.BlockPos) func(*packet.BlockUpdate) bool {
		return func(p *packet.BlockUpdate) bool {
			s := block.StateID(p.State)

			return p.Pos == pos && block.ByState(s).Name == "minecraft:oak_door" && block.ByState(s).Bool(s, "open")
		}
	}

	waitFor[*packet.BlockUpdate](b, isOpenDoor(at(-2, 1, 0)))
	waitFor[*packet.BlockUpdate](b, isOpenDoor(at(-2, 2, 0)))
	waitFor[*packet.Sound](b, func(p *packet.Sound) bool { return p.Name == "minecraft:block.wooden_door.open" })
	waitFor[*packet.SwingAnimation](b, func(p *packet.SwingAnimation) bool { return p.EntityID == alice })

	// A button on the side of the pillar pops back out a second after it is
	// pressed.
	click(3, at(2, 1, 0), block.North)
	click(3, at(2, 1, -1), block.North)

	waitFor[*packet.BlockUpdate](b, updated(at(2, 1, -1), "stone_button[face=wall,facing=north,powered=true]"))
	waitFor[*packet.BlockUpdate](b, updated(at(2, 1, -1), "stone_button[face=wall,facing=north,powered=false]"))

	// Sand placed beside the rebuilt pillar falls to the ground as an entity.
	click(0, at(2, 1, 0), block.Up)
	click(4, at(2, 2, 0), block.East)

	waitFor[*packet.BlockUpdate](b, updated(at(3, 2, 0), "sand"))
	waitFor[*packet.BlockUpdate](b, updated(at(3, 2, 0), "air"))

	falling := waitFor[*packet.AddEntity](b, func(p *packet.AddEntity) bool {
		return p.Type == entityTypes.MustID("minecraft:falling_block") && block.StateID(p.Data) == block.MustParse("sand")
	})

	waitFor[*packet.BlockUpdate](b, updated(at(3, 1, 0), "sand"))
	waitFor[*packet.RemoveEntities](b, func(p *packet.RemoveEntities) bool {
		for _, id := range p.EntityIDs {
			if id == falling.EntityID {
				return true
			}
		}

		return false
	})

	// A poppy can't be planted on the sand.
	seq++
	a.send(&packet.SetCarriedItem{Slot: 5})
	a.send(&packet.UseItemOn{Pos: at(3, 1, 0), Face: int32(block.Up), CursorX: 0.5, CursorY: 1, CursorZ: 0.5, Sequence: seq})

	for {
		switch p := a.next().(type) {
		case *packet.BlockUpdate:
			if p.Pos == at(3, 2, 0) && block.ByState(block.StateID(p.State)).Name == "minecraft:poppy" {
				t.Fatal("a poppy was planted on sand")
			}
		case *packet.BlockChangedAck:
			if p.Sequence == seq {
				return
			}
		}
	}
}
