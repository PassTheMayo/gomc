package item

import (
	"slices"

	"main/src/attribute"
	"main/src/nbt"
	"main/src/protocol"
)

// AttributeModifier is a modifier an item applies to an attribute of the
// entity holding or wearing it, while it is in one of a group's slots.
type AttributeModifier struct {
	Attribute *attribute.Attribute
	Modifier  attribute.Modifier
	Slot      SlotGroup
}

// overrideDisplay is the attribute modifier display type that carries the
// text shown in place of the modifier.
const overrideDisplay = 2

var attributeModifiersComponent = components.MustID("minecraft:attribute_modifiers")

// AttributeModifiers returns the modifiers the stack applies, honouring a
// changed or removed attribute_modifiers component. Modifiers of unknown
// attributes are left out.
func (s Stack) AttributeModifiers() []AttributeModifier {
	if slices.Contains(s.Removed, attributeModifiersComponent) {
		return nil
	}

	data, ok := s.component(attributeModifiersComponent)

	if !ok {
		return PropertiesOf(s.Item).AttributeModifiers
	}

	r := protocol.NewReader(data)
	var out []AttributeModifier

	for range r.Length(len(data)) {
		id := r.VarInt()
		m := attribute.Modifier{ID: r.String(32767), Amount: r.Double(), Operation: attribute.Operation(r.VarInt())}
		slot := SlotGroup(r.VarInt())

		if r.VarInt() == overrideDisplay {
			if _, n, err := nbt.Decode(r.Unread()); err != nil {
				r.Fail(err)
			} else {
				r.Skip(n)
			}
		}

		if a, ok := attribute.ByID(id); ok && r.Err() == nil {
			out = append(out, AttributeModifier{Attribute: a, Modifier: m, Slot: slot})
		}
	}

	if r.Err() != nil {
		return nil
	}

	return out
}
