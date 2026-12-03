package blockentity

import (
	"slices"

	"main/src/nbt"
	"main/src/text"
	"main/src/uuid"
)

// SignLines is how many lines of text each side of a sign holds.
const SignLines = 4

// DyeColors are the colors dyes come in, which sign text takes, in vanilla's
// order.
var DyeColors = []string{
	"white", "orange", "magenta", "light_blue", "yellow", "lime", "pink", "gray",
	"light_gray", "cyan", "purple", "blue", "brown", "green", "red", "black",
}

var _ = register(loadSign, "minecraft:sign", "minecraft:hanging_sign")

// Sign is the text on both sides of a sign or hanging sign, like vanilla's
// SignBlockEntity.
type Sign struct {
	Front, Back SignText
	Waxed       bool

	// Editor is the player allowed to change the text, from when its sign
	// editor opens until it is done or walks away. It is neither saved nor
	// sent to clients.
	Editor uuid.UUID
}

// SignText is the text on one side of a sign, like vanilla's SignText: its
// lines, the dye color they are written in and whether they glow.
type SignText struct {
	Lines   [SignLines]text.Component
	Color   string
	Glowing bool
}

// emptySignText is a side without text, written in black.
var emptySignText = SignText{Color: "black"}

// Side returns the text on the front or the back.
func (s Sign) Side(front bool) SignText {
	if front {
		return s.Front
	}

	return s.Back
}

// WithSide returns the sign with the text on one side replaced.
func (s Sign) WithSide(front bool, t SignText) Sign {
	if front {
		s.Front = t
	} else {
		s.Back = t
	}

	return s
}

// Edited returns the sign with the lines a player wrote on one side when it
// closed the sign editor, and closes the editor, like vanilla's
// updateSignText. It reports false, changing nothing, if the player wasn't
// allowed to edit the sign or it is waxed.
func (s Sign) Edited(player uuid.UUID, front bool, lines [SignLines]string) (Sign, bool) {
	if s.Waxed || s.Editor != player || player == (uuid.UUID{}) {
		return s, false
	}

	s.Editor = uuid.UUID{}

	return s.WithSide(front, s.Side(front).WithLines(lines)), true
}

// HasMessage reports whether any line has text, which dyes and ink need to
// have an effect.
func (t SignText) HasMessage() bool {
	return slices.ContainsFunc(t.Lines[:], func(l text.Component) bool { return l.PlainText() != "" })
}

// Editable reports whether players may edit the text: every line is plain
// text rather than, say, a translation.
func (t SignText) Editable() bool {
	return !slices.ContainsFunc(t.Lines[:], func(l text.Component) bool { return l.Translate != "" })
}

// WithLines returns the text with the lines a player wrote, each keeping the
// style of the line it replaces, like vanilla's updateMessages.
func (t SignText) WithLines(lines [SignLines]string) SignText {
	for i, l := range lines {
		t.Lines[i] = t.Lines[i].WithText(l)
	}

	return t
}

// Save implements Entity.
func (s Sign) Save() nbt.Compound {
	var c nbt.Compound
	c.Set("front_text", s.Front.nbt())
	c.Set("back_text", s.Back.nbt())
	c.Set("is_waxed", boolTag(s.Waxed))

	return c
}

// UpdateTag implements Entity: clients get everything that is saved.
func (s Sign) UpdateTag() nbt.Compound {
	return s.Save()
}

func (t SignText) nbt() nbt.Compound {
	lines := make([]nbt.Tag, SignLines)

	for i, l := range t.Lines {
		lines[i] = l.NBT()
	}

	var c nbt.Compound
	c.Set("messages", nbt.NewList(lines...))
	c.Set("color", nbt.String(t.Color))
	c.Set("has_glowing_text", boolTag(t.Glowing))

	return c
}

func loadSign(data nbt.Compound) Entity {
	return Sign{
		Front: loadSignText(data, "front_text"),
		Back:  loadSignText(data, "back_text"),
		Waxed: boolEntry(data, "is_waxed"),
	}
}

// loadSignText reads one side of a sign. A side that is missing or doesn't
// have exactly four lines is empty, and text in an unknown color is black.
func loadSignText(data nbt.Compound, name string) SignText {
	v, _ := data.Get(name)
	c, _ := v.(nbt.Compound)
	messages, _ := c.Get("messages")
	list, _ := messages.(nbt.List)

	if len(list.Items) != SignLines {
		return emptySignText
	}

	t := emptySignText

	for i, line := range list.Items {
		t.Lines[i] = text.FromNBT(line)
	}

	if color, _ := c.Get("color"); slices.Contains(DyeColors, string(asString(color))) {
		t.Color = string(asString(color))
	}

	t.Glowing = boolEntry(c, "has_glowing_text")

	return t
}

// asString returns a tag as a string tag, or "".
func asString(tag nbt.Tag) nbt.String {
	s, _ := tag.(nbt.String)

	return s
}
