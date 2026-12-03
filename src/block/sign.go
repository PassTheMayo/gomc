package block

import (
	"math"
	"slices"
	"strings"

	"main/src/blockentity"
	"main/src/uuid"
)

// Signs and hanging signs hold text on both sides, which players write in
// the sign editor. Placing a sign opens the editor of its front; clicking one
// opens the editor of the side the player stands at, unless the player uses
// dye, ink or honeycomb on that side instead. Waxed signs can't change any
// more. Like vanilla's SignBlock and its subclasses.

// Sounds of signs and of the items used on them.
const (
	soundSignWaxedFail        = "minecraft:block.sign.waxed_interact_fail"
	soundHangingSignWaxedFail = "minecraft:block.hanging_sign.waxed_interact_fail"
	soundDyeUse               = "minecraft:item.dye.use"
	soundGlowInkSacUse        = "minecraft:item.glow_ink_sac.use"
	soundInkSacUse            = "minecraft:item.ink_sac.use"
	soundHoneycombWaxOn       = "minecraft:item.honeycomb.wax_on"
)

// EventWaxOn is the world event that shows wax particles on a block's faces,
// with their sound.
const EventWaxOn = 3003

var _ = register(
	behavior{class: "SignBlock", hooks: hooks{
		useItem: signUseItem,

		// An empty hand opens the editor of the side the player stands at.
		// Waxed signs only make a sound.
		use: func(b *Block, s StateID, w World, pos Pos, u User, _ Hit) Result {
			sign, ok := w.BlockEntity(pos).(blockentity.Sign)

			if !ok {
				return Pass
			}

			if sign.Waxed {
				w.PlaySound(pos, waxedFailSound(s), 1, 1, nil)

				return Success
			}

			front := facesFront(b, s, pos, u)

			if editedByOther(sign, u) || !u.MayBuild() || !sign.Side(front).Editable() {
				return Pass
			}

			openSignEditor(w, pos, sign, u, front)

			return Success
		},

		// Whoever places a sign writes its front at once.
		placedBy: func(_ *Block, _ StateID, w World, pos Pos, u User) {
			if sign, ok := w.BlockEntity(pos).(blockentity.Sign); ok && u != nil && !sign.Waxed && sign.Front.Editable() {
				openSignEditor(w, pos, sign, u, true)
			}
		},
	}},

	// A hanging sign clicked from below with another hanging sign hangs the
	// new one under it rather than taking the click.
	behavior{class: "CeilingHangingSignBlock", hooks: hooks{
		useItem: func(b *Block, s StateID, w World, pos Pos, u User, hit Hit) Result {
			if isHangingSign(u.HeldItem()) && hit.Face == Down {
				return Pass
			}

			return signUseItem(b, s, w, pos, u, hit)
		},
	}},

	// So does a hanging sign on a wall clicked anywhere but its two faces.
	behavior{class: "WallHangingSignBlock", hooks: hooks{
		useItem: func(b *Block, s StateID, w World, pos Pos, u User, hit Hit) Result {
			if isHangingSign(u.HeldItem()) && hit.Face.Axis() != directionNamed(b.Value(s, "facing")).Axis() {
				return Pass
			}

			return signUseItem(b, s, w, pos, u, hit)
		},
	}},
)

// signUseItem applies dye, ink or honeycomb to the side of a sign the user
// stands at, like vanilla's SignBlock.useItemOn. Any other item, or one
// that changes nothing, is used as if the hand were empty.
func signUseItem(b *Block, s StateID, w World, pos Pos, u User, _ Hit) Result {
	sign, ok := w.BlockEntity(pos).(blockentity.Sign)

	if !ok {
		return Pass
	}

	item := u.HeldItem()

	if !appliesToSigns(item) || !u.MayBuild() || sign.Waxed || editedByOther(sign, u) {
		return TryEmptyHand
	}

	changed, sound, ok := applyToSign(item, sign, facesFront(b, s, pos, u))

	if !ok {
		return TryEmptyHand
	}

	w.SetBlockEntity(pos, changed)

	if changed.Waxed {
		w.LevelEvent(pos, EventWaxOn, 0)
	}

	w.PlaySound(pos, sound, 1, 1, nil)
	u.ConsumeHeld()

	return Success
}

// appliesToSigns reports whether an item changes signs it is used on, like
// vanilla's SignApplicator items.
func appliesToSigns(item string) bool {
	_, isDye := dyeColor(item)

	return isDye || item == "minecraft:glow_ink_sac" || item == "minecraft:ink_sac" || item == "minecraft:honeycomb"
}

// applyToSign returns a sign changed by an item used on one of its sides,
// with the sound that makes: dye colors the side's text, glow ink makes it
// glow, ink stops it glowing and honeycomb waxes the whole sign. It reports
// false if the item would change nothing, as dye of the text's color does,
// and only honeycomb works on a side without text.
func applyToSign(item string, sign blockentity.Sign, front bool) (_ blockentity.Sign, sound string, ok bool) {
	if item == "minecraft:honeycomb" {
		sign.Waxed = true

		return sign, soundHoneycombWaxOn, true
	}

	side := sign.Side(front)

	if !side.HasMessage() {
		return sign, "", false
	}

	switch color, isDye := dyeColor(item); {
	case isDye && side.Color != color:
		side.Color, sound = color, soundDyeUse
	case item == "minecraft:glow_ink_sac" && !side.Glowing:
		side.Glowing, sound = true, soundGlowInkSacUse
	case item == "minecraft:ink_sac" && side.Glowing:
		side.Glowing, sound = false, soundInkSacUse
	default:
		return sign, "", false
	}

	return sign.WithSide(front, side), sound, true
}

// dyeColor returns the color of a dye item.
func dyeColor(item string) (string, bool) {
	color, isDye := strings.CutSuffix(strings.TrimPrefix(item, "minecraft:"), "_dye")

	return color, isDye && slices.Contains(blockentity.DyeColors, color)
}

// isHangingSign reports whether an item places hanging signs.
func isHangingSign(item string) bool {
	b, ok := ForItem(item)

	return ok && b.Is("CeilingHangingSignBlock")
}

// openSignEditor lets a user, and only that user, edit one side of a sign,
// like vanilla's SignBlock.openTextEdit.
func openSignEditor(w World, pos Pos, sign blockentity.Sign, u User, front bool) {
	sign.Editor = u.ID()
	w.SetBlockEntity(pos, sign)
	u.OpenSignEditor(pos, front)
}

// editedByOther reports whether another player has a sign's editor open,
// like vanilla's otherPlayerIsEditingSign.
func editedByOther(sign blockentity.Sign, u User) bool {
	return sign.Editor != uuid.UUID{} && sign.Editor != u.ID()
}

// waxedFailSound returns the sound a waxed sign makes when clicked.
func waxedFailSound(s StateID) string {
	if typ, _ := EntityType(s); typ == "minecraft:hanging_sign" {
		return soundHangingSignWaxedFail
	}

	return soundSignWaxedFail
}

// facesFront reports whether a user stands in front of a sign rather than
// behind it: within 90 degrees of the way the sign faces, seen from the
// middle of its hitbox, like vanilla's getSlotPlayerIsFacing.
func facesFront(b *Block, s StateID, pos Pos, u User) bool {
	cx, cz := signCenter(b, s)
	x, _, z := u.Position()
	toward := float32(math.Atan2(z-(float64(pos.Z)+cz), x-(float64(pos.X)+cx))*57.2957763671875) - 90

	return degreesDifferenceAbs(signRotation(b, s), toward) <= 90
}

// signRotation returns the yaw a sign faces, like vanilla's
// getYRotationDegrees: standing and ceiling signs turn in sixteenths of a
// circle, wall signs face away from their wall.
func signRotation(b *Block, s StateID) float32 {
	if hasProperty(b, "rotation") {
		return float32(atoi(b.Value(s, "rotation"))) * 22.5
	}

	switch directionNamed(b.Value(s, "facing")) {
	case West:
		return 90
	case North:
		return 180
	case East:
		return 270
	}

	return 0
}

// signCenter returns the middle of a sign's hitbox within its block, which
// is off-center only for signs on walls, like vanilla's
// getSignHitboxCenterPosition.
func signCenter(b *Block, s StateID) (x, z float64) {
	if !b.Is("WallSignBlock") {
		return 0.5, 0.5
	}

	dx, _, dz := directionNamed(b.Value(s, "facing")).Offset()

	return 0.5 - 0.4375*float64(dx), 0.5 - 0.4375*float64(dz)
}

// degreesDifferenceAbs returns how far apart two angles are, in degrees
// from 0 to 180, like vanilla's Mth.degreesDifferenceAbs.
func degreesDifferenceAbs(a, b float32) float32 {
	d := float32(math.Mod(float64(b-a), 360))

	switch {
	case d >= 180:
		d -= 360
	case d < -180:
		d += 360
	}

	return abs32(d)
}
