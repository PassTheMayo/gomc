package packet

import (
	"errors"

	"main/src/protocol"
	"main/src/text"
)

var errDamageSourceEntity = errors.New("packet: damage events with source entities or positions are not supported")

// SetHealth updates the player's health and hunger bars.
type SetHealth struct {
	Health     float32
	Food       int32
	Saturation float32
}

func (p *SetHealth) Encode(w *protocol.Writer) {
	w.Float(p.Health)
	w.VarInt(p.Food)
	w.Float(p.Saturation)
}

func (p *SetHealth) Decode(r *protocol.Reader) {
	p.Health = r.Float()
	p.Food = r.VarInt()
	p.Saturation = r.Float()
}

// DamageEvent shows an entity getting hurt: it flinches, tints red and plays
// its hurt sound. DamageType is a damage_type registry ID. Damage dealt by
// an entity names it, and the entity that hit, by their network IDs; the
// server's damage so far has neither, nor a source position.
type DamageEvent struct {
	EntityID   int32
	DamageType int32
}

func (p *DamageEvent) Encode(w *protocol.Writer) {
	w.VarInt(p.EntityID)
	w.VarInt(p.DamageType)

	// No causing entity, no direct entity, written as ID plus one, and no
	// source position.
	w.VarInt(0)
	w.VarInt(0)
	w.Bool(false)
}

func (p *DamageEvent) Decode(r *protocol.Reader) {
	p.EntityID = r.VarInt()
	p.DamageType = r.VarInt()

	if r.VarInt() != 0 || r.VarInt() != 0 || r.Bool() {
		r.Fail(errDamageSourceEntity)
	}
}

// PlayerCombatKill tells a player it died: the client shows the death screen
// with the message.
type PlayerCombatKill struct {
	PlayerID int32
	Message  text.Component
}

func (p *PlayerCombatKill) Encode(w *protocol.Writer) {
	w.VarInt(p.PlayerID)
	writeComponent(w, p.Message)
}

func (p *PlayerCombatKill) Decode(r *protocol.Reader) {
	p.PlayerID = r.VarInt()
	p.Message = readComponent(r)
}

// Client commands sent in ClientCommand.Action.
const (
	ClientCommandRespawn int32 = 0
)

// ClientCommand asks the server to respawn the player, or for its statistics
// or game rules.
type ClientCommand struct {
	Action int32
}

func (p *ClientCommand) Encode(w *protocol.Writer) { w.VarInt(p.Action) }
func (p *ClientCommand) Decode(r *protocol.Reader) { p.Action = r.VarInt() }
