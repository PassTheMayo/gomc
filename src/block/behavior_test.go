package block

import (
	"reflect"
	"testing"
)

func TestEveryHookIsResolved(t *testing.T) {
	if got, want := len(hookFields), reflect.TypeFor[hooks]().NumField(); got != want {
		t.Fatalf("hookFields lists %d hooks, hooks has %d", got, want)
	}

	// Every tag a behaviour uses must exist.
	for _, tag := range tags {
		tag.Has(Air)
	}
}

func TestClasses(t *testing.T) {
	door, _ := ByName("copper_door")

	if door.Class != "WeatheringCopperDoorBlock" || !door.Is("DoorBlock") || door.Is("TrapDoorBlock") {
		t.Errorf("copper door has class %s", door.Class)
	}

	if waxed, _ := ByName("waxed_copper_door"); waxed.Class != "DoorBlock" {
		t.Errorf("waxed copper door has class %s", waxed.Class)
	}

	if button, _ := ByName("oak_button"); button.TicksPressed != 30 || button.SetType == nil || !button.SetType.CanOpenByHand {
		t.Error("oak buttons stay pressed for 30 ticks and are wooden")
	}

	if iron, _ := ByName("iron_door"); iron.SetType.CanOpenByHand || iron.SetType.DoorOpen != "minecraft:block.iron_door.open" {
		t.Error("iron doors don't open by hand")
	}
}

// TestEveryStateBehaves runs the hooks of every state of every block in a
// small world, which catches rules that name a property a block lacks.
func TestEveryStateBehaves(t *testing.T) {
	stone := MustParse("stone")
	user := &testUser{hungry: true}

	for _, b := range blocks {
		for s := b.FirstState; s < b.FirstState+StateID(b.StateCount); s++ {
			w := newTestWorld()
			pos := Pos{0, 1, 0}
			w.blocks[pos] = s
			level := w.level()

			CanSurvive(s, w, pos)
			CollisionShape(s)
			IndirectNeighbors(s, w, pos)

			for d := Down; d <= East; d++ {
				UpdateShape(s, w, pos, d, Air)
				UpdateShape(s, w, pos, d, stone)
				IsFaceSturdy(s, d, SupportFull)
			}

			CanBeReplaced(s, &PlaceContext{World: w, Hit: Hit{Pos: pos, Face: Up}, Item: blockItems[b.ID], Pos: pos, ReplacingClicked: true})
			NeighborChanged(s, level, pos)
			Placed(s, level, pos, Air)
			Tick(s, level, pos)
			Breaking(s, level, pos, true, true)
			Broken(s, level, pos)
			Punched(s, level, pos)
			Landed(s, level, pos, Air)
			Shattered(s, level, pos)

			w.blocks[pos] = s
			Use(s, level, pos, user, Hit{Pos: pos, Face: Up, X: 0.5, Y: 2, Z: 0.5}, true)
		}
	}
}

// TestEveryItemPlaces places every block item in a few ways.
func TestEveryItemPlaces(t *testing.T) {
	for item := range itemBlocks {
		for _, c := range []click{
			{face: Up, pitch: 60},
			{y: 1, face: East, yaw: lookWest, height: 0.7},
			{y: 1, face: Down, pitch: -60},
			{y: 1, face: North, yaw: lookSouth, height: 0.2, sneaking: true},
		} {
			w := pillarWorld()
			w.set(0, 0, 0, "grass_block")
			w.place(t, item[len("minecraft:"):], c)
			w.runTicks()
		}
	}
}
