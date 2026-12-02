package text

import (
	"encoding/binary"
	"encoding/json"

	"main/src/nbt"
	"main/src/uuid"
)

// Event actions.
const (
	actionSuggestCommand = "suggest_command"
	actionShowEntity     = "show_entity"
)

// ClickEvent runs when a component is clicked. Suggesting a command, which
// puts it in the chat box, is the only action supported.
type ClickEvent struct {
	Command string
}

// HoverEvent shows an entity's tooltip when a component is hovered over: its
// type, UUID and name.
type HoverEvent struct {
	EntityType string
	EntityID   uuid.UUID
	Name       Component
}

func (e *ClickEvent) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]string{"action": actionSuggestCommand, "command": e.Command})
}

func (e *ClickEvent) nbt() nbt.Compound {
	var out nbt.Compound
	out.Set("action", nbt.String(actionSuggestCommand))
	out.Set("command", nbt.String(e.Command))

	return out
}

func (e *HoverEvent) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]any{"action": actionShowEntity, "id": e.EntityType, "uuid": uuidInts(e.EntityID), "name": e.Name})
}

func (e *HoverEvent) nbt() nbt.Compound {
	var out nbt.Compound
	out.Set("action", nbt.String(actionShowEntity))
	out.Set("id", nbt.String(e.EntityType))
	out.Set("uuid", nbt.IntArray(uuidInts(e.EntityID)))
	out.Set("name", e.Name.NBT())

	return out
}

// uuidInts splits a UUID into the four integers vanilla's codecs write it as.
func uuidInts(id uuid.UUID) []int32 {
	out := make([]int32, 4)

	for i := range out {
		out[i] = int32(binary.BigEndian.Uint32(id[i*4:]))
	}

	return out
}

// uuidFromInts joins the four integers of an encoded UUID.
func uuidFromInts(ints []int32) (uuid.UUID, bool) {
	var id uuid.UUID

	if len(ints) != 4 {
		return id, false
	}

	for i, v := range ints {
		binary.BigEndian.PutUint32(id[i*4:], uint32(v))
	}

	return id, true
}

// rawEvent is a click or hover event in JSON, before its action is checked.
type rawEvent struct {
	Action  string     `json:"action"`
	Command string     `json:"command"`
	ID      string     `json:"id"`
	UUID    []int32    `json:"uuid"`
	Name    *Component `json:"name"`
}

func (r *rawEvent) click() *ClickEvent {
	if r == nil || r.Action != actionSuggestCommand {
		return nil
	}

	return &ClickEvent{Command: r.Command}
}

func (r *rawEvent) hover() *HoverEvent {
	if r == nil || r.Action != actionShowEntity {
		return nil
	}

	id, ok := uuidFromInts(r.UUID)

	if !ok {
		return nil
	}

	e := &HoverEvent{EntityType: r.ID, EntityID: id}

	if r.Name != nil {
		e.Name = *r.Name
	}

	return e
}

// clickFromNBT decodes a suggest_command click event, or returns nil.
func clickFromNBT(tag nbt.Tag) *ClickEvent {
	c, _ := tag.(nbt.Compound)

	if stringEntry(c, "action") != actionSuggestCommand {
		return nil
	}

	return &ClickEvent{Command: stringEntry(c, "command")}
}

// hoverFromNBT decodes a show_entity hover event, or returns nil.
func hoverFromNBT(tag nbt.Tag) *HoverEvent {
	c, _ := tag.(nbt.Compound)

	if stringEntry(c, "action") != actionShowEntity {
		return nil
	}

	e := &HoverEvent{EntityType: stringEntry(c, "id")}
	ok := false

	for _, entry := range c {
		switch entry.Name {
		case "uuid":
			ints, _ := entry.Value.(nbt.IntArray)
			e.EntityID, ok = uuidFromInts(ints)
		case "name":
			e.Name = FromNBT(entry.Value)
		}
	}

	if !ok {
		return nil
	}

	return e
}

// stringEntry returns a string entry of a compound, or "".
func stringEntry(c nbt.Compound, name string) string {
	for _, e := range c {
		if e.Name == name {
			s, _ := e.Value.(nbt.String)

			return string(s)
		}
	}

	return ""
}
