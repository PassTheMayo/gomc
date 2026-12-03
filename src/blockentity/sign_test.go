package blockentity

import (
	"reflect"
	"testing"

	"main/src/nbt"
	"main/src/text"
	"main/src/uuid"
)

func TestSignRoundTrip(t *testing.T) {
	sign := New("minecraft:sign").(Sign)
	sign.Front = sign.Front.WithLines([SignLines]string{"one", "", "three", "four"})
	sign.Front.Color, sign.Front.Glowing = "lime", true
	sign.Back.Lines[2] = text.Text("styled").Colored(text.Red)
	sign.Waxed = true
	sign.Editor = uuid.OfflinePlayer("Alice")

	loaded := Load("minecraft:hanging_sign", sign.Save()).(Sign)

	// Who edits the sign is forgotten.
	sign.Editor = uuid.UUID{}

	if !reflect.DeepEqual(loaded, sign) {
		t.Fatalf("loaded %+v, want %+v", loaded, sign)
	}
}

func TestSignDefaults(t *testing.T) {
	if New("minecraft:chest") != nil {
		t.Fatal("a chest keeps data")
	}

	broken := nbt.Compound{{Name: "front_text", Value: nbt.Compound{
		{Name: "messages", Value: nbt.NewList(nbt.String("only one"))},
		{Name: "color", Value: nbt.String("red")},
	}}, {Name: "back_text", Value: nbt.Compound{
		{Name: "messages", Value: nbt.NewList(nbt.String("a"), nbt.String("b"), nbt.String("c"), nbt.String("d"))},
		{Name: "color", Value: nbt.String("plaid")},
	}}}

	sign := Load("minecraft:sign", broken).(Sign)

	if !reflect.DeepEqual(sign.Front, emptySignText) || sign.Back.Color != "black" || sign.Back.Lines[3].Text != "d" {
		t.Fatalf("broken sign loaded as %+v", sign)
	}
}

func TestSignEditing(t *testing.T) {
	alice, bob := uuid.OfflinePlayer("Alice"), uuid.OfflinePlayer("Bob")
	sign := New("minecraft:sign").(Sign)
	sign.Back.Lines[0] = text.Text("old").Colored(text.Red)
	sign.Editor = alice

	if _, ok := sign.Edited(bob, true, [SignLines]string{"no"}); ok {
		t.Fatal("a player edited a sign someone else opened")
	}

	edited, ok := sign.Edited(alice, false, [SignLines]string{"new"})

	if !ok || edited.Editor != (uuid.UUID{}) || !reflect.DeepEqual(edited.Back.Lines[0], text.Text("new").Colored(text.Red)) {
		t.Fatalf("edited sign is %+v", edited)
	}

	if !edited.Back.HasMessage() || edited.Front.HasMessage() || !edited.Back.Editable() {
		t.Fatal("wrong message checks")
	}

	edited.Front.Lines[1] = text.Translatable("block.minecraft.stone")

	if edited.Front.Editable() {
		t.Fatal("a sign with translated text is editable")
	}

	edited.Waxed, edited.Editor = true, alice

	if _, ok := edited.Edited(alice, true, [SignLines]string{}); ok {
		t.Fatal("a waxed sign was edited")
	}
}
