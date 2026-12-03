package block

import (
	"slices"
	"testing"

	"main/src/blockentity"
	"main/src/uuid"
)

// signAt returns the sign at a position.
func (w *testWorld) signAt(t *testing.T, pos Pos) blockentity.Sign {
	t.Helper()

	sign, ok := w.BlockEntity(pos).(blockentity.Sign)

	if !ok {
		t.Fatalf("no sign at %v: %#v", pos, w.BlockEntity(pos))
	}

	return sign
}

// write finishes a user's edit of one side of a sign.
func (w *testWorld) write(t *testing.T, pos Pos, u *testUser, front bool, lines ...string) {
	t.Helper()

	var all [blockentity.SignLines]string
	copy(all[:], lines)
	edited, ok := w.signAt(t, pos).Edited(u.id, front, all)

	if !ok {
		t.Fatalf("%v may not edit the sign at %v", u.id, pos)
	}

	w.SetBlockEntity(pos, edited)
}

// TestSigns follows a sign from being placed through editing, dyeing and
// waxing.
func TestSigns(t *testing.T) {
	w := newTestWorld()
	w.floor()

	// Alice stands north of the sign she places, looking south at it, and
	// Bob behind it.
	alice := &testUser{id: uuid.OfflinePlayer("Alice"), x: 0.5, z: -3}
	bob := &testUser{id: uuid.OfflinePlayer("Bob"), x: 0.5, z: 4}
	pos := Pos{0, 1, 0}

	w.place(t, "oak_sign", click{face: Up, yaw: lookSouth, user: alice})

	if !slices.Equal(alice.editors, []signEditor{{pos, true}}) || w.signAt(t, pos).Editor != alice.id {
		t.Fatalf("placing a sign showed editors %v, editor %v", alice.editors, w.signAt(t, pos).Editor)
	}

	// Nobody else may edit the sign while Alice does.
	if result := w.use(0, 1, 0, bob); result != Pass || len(bob.editors) > 0 {
		t.Fatalf("clicking a sign someone edits gave %v and editors %v", result, bob.editors)
	}

	w.write(t, pos, alice, true, "Hello")

	if _, ok := w.signAt(t, pos).Edited(alice.id, true, [4]string{"again"}); ok {
		t.Fatal("a sign was edited after its editor closed")
	}

	// Bob, behind the sign, edits its back.
	if result := w.use(0, 1, 0, bob); result != Success || !slices.Equal(bob.editors, []signEditor{{pos, false}}) {
		t.Fatalf("clicking the back of a sign gave %v and editors %v", result, bob.editors)
	}

	w.write(t, pos, bob, false, "", "Back")

	if sign := w.signAt(t, pos); sign.Front.Lines[0].Text != "Hello" || sign.Back.Lines[1].Text != "Back" {
		t.Fatalf("sign reads %+v", sign)
	}

	// Dye colors the side the player faces, once.
	alice.held = "minecraft:red_dye"

	if result := w.use(0, 1, 0, alice); result != Success || alice.consumed != 1 || w.signAt(t, pos).Front.Color != "red" ||
		w.signAt(t, pos).Back.Color != "black" || !slices.Contains(w.sounds, soundDyeUse) {
		t.Fatalf("dyeing gave %v, consumed %d, sign %+v, sounds %v", result, alice.consumed, w.signAt(t, pos), w.sounds)
	}

	// Dye of the same color opens the editor instead.
	if w.use(0, 1, 0, alice); alice.consumed != 1 || len(alice.editors) != 2 {
		t.Fatalf("dyeing again consumed %d and showed editors %v", alice.consumed, alice.editors)
	}

	w.write(t, pos, alice, true, "Hello")

	alice.held = "minecraft:glow_ink_sac"
	w.use(0, 1, 0, alice)

	if !w.signAt(t, pos).Front.Glowing || alice.consumed != 2 {
		t.Fatalf("glow ink left the sign %+v and consumed %d", w.signAt(t, pos), alice.consumed)
	}

	alice.held = "minecraft:ink_sac"
	w.use(0, 1, 0, alice)

	if w.signAt(t, pos).Front.Glowing || alice.consumed != 3 {
		t.Fatalf("ink left the sign %+v and consumed %d", w.signAt(t, pos), alice.consumed)
	}

	// Honeycomb waxes the sign, which then only makes a sound.
	alice.held = "minecraft:honeycomb"
	w.use(0, 1, 0, alice)

	if !w.signAt(t, pos).Waxed || alice.consumed != 4 || !slices.Contains(w.events, EventWaxOn) {
		t.Fatalf("honeycomb left the sign %+v, consumed %d and showed events %v", w.signAt(t, pos), alice.consumed, w.events)
	}

	alice.held, w.sounds = "", nil

	if result := w.use(0, 1, 0, alice); result != Success || len(alice.editors) != 2 || !slices.Equal(w.sounds, []string{soundSignWaxedFail}) {
		t.Fatalf("clicking a waxed sign gave %v, editors %v and sounds %v", result, alice.editors, w.sounds)
	}

	alice.held = "minecraft:blue_dye"

	if w.use(0, 1, 0, alice); alice.consumed != 4 || w.signAt(t, pos).Front.Color != "red" {
		t.Fatalf("dyeing a waxed sign consumed %d and left it %+v", alice.consumed, w.signAt(t, pos))
	}

	// The sign's text goes with it.
	w.level().SetBlock(pos, Air, UpdateAll)
	w.set(0, 1, 0, "oak_sign")

	if sign := w.signAt(t, pos); sign.Front.Lines[0].Text != "" || sign.Waxed {
		t.Fatalf("a new sign reads %+v", sign)
	}
}

// TestSignSides checks which side of a sign players face: wall signs face
// away from their wall and hang off-center.
func TestSignSides(t *testing.T) {
	w := newTestWorld()
	w.set(0, 1, 0, "oak_wall_sign[facing=north]")
	b := ByState(w.Block(Pos{0, 1, 0}))

	for _, c := range []struct {
		x, z  float64
		front bool
	}{
		{0.5, -3, true},
		{0.5, 3, false},
		{-3, 0.5, true},
		{0.5, 0.8, true},
		{0.5, 1, false},
	} {
		if front := facesFront(b, w.Block(Pos{0, 1, 0}), Pos{0, 1, 0}, &testUser{x: c.x, z: c.z}); front != c.front {
			t.Errorf("a player at %v, %v faces the front of a north wall sign: %v, want %v", c.x, c.z, front, c.front)
		}
	}
}

// TestHangingSignChains checks that a hanging sign clicked with another one
// lets it hang below or beside it.
func TestHangingSignChains(t *testing.T) {
	w := newTestWorld()
	w.set(0, 3, 0, "oak_hanging_sign")
	w.set(2, 3, 0, "oak_wall_hanging_sign[facing=north]")
	u := &testUser{held: "minecraft:spruce_hanging_sign"}

	for _, c := range []struct {
		x    int
		face Direction
		want Result
	}{
		{0, Down, Pass},
		{0, North, Success},
		{2, Up, Pass},
		{2, South, Success},
	} {
		pos := Pos{c.x, 3, 0}

		if got := Use(w.Block(pos), w.level(), pos, u, Hit{Pos: pos, Face: c.face}, true); got != c.want {
			t.Errorf("clicking the %s face of %s with a hanging sign gave %v, want %v", c.face.Name(), w.Block(pos), got, c.want)
		}
	}
}
