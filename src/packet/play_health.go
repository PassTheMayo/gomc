package packet

import (
	"main/src/protocol"
	"main/src/text"
)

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
// its hurt sound, and the camera of a hurt player tilts away from the hit.
// DamageType is a damage_type registry ID. Damage dealt by an entity names
// it in CauseID, and what hit, like an arrow, in DirectID, by their network
// IDs, which start at 1; both are 0 for environmental damage. SourcePos is
// where damage came from that no entity dealt, if anywhere.
type DamageEvent struct {
	EntityID   int32
	DamageType int32
	CauseID    int32
	DirectID   int32
	SourcePos  *[3]float64
}

func (p *DamageEvent) Encode(w *protocol.Writer) {
	w.VarInt(p.EntityID)
	w.VarInt(p.DamageType)

	// Entity IDs are written plus one, so that zero means none.
	w.VarInt(optionalEntityID(p.CauseID))
	w.VarInt(optionalEntityID(p.DirectID))
	w.Bool(p.SourcePos != nil)

	if pos := p.SourcePos; pos != nil {
		w.Double(pos[0])
		w.Double(pos[1])
		w.Double(pos[2])
	}
}

func (p *DamageEvent) Decode(r *protocol.Reader) {
	p.EntityID = r.VarInt()
	p.DamageType = r.VarInt()
	p.CauseID = max(0, r.VarInt()-1)
	p.DirectID = max(0, r.VarInt()-1)

	if r.Bool() {
		p.SourcePos = &[3]float64{r.Double(), r.Double(), r.Double()}
	}
}

// optionalEntityID encodes an entity ID, or 0 for none, as vanilla's
// optional entity IDs: plus one, with zero meaning none.
func optionalEntityID(id int32) int32 {
	if id == 0 {
		return 0
	}

	return id + 1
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
	ClientCommandRespawn               int32 = 0
	ClientCommandRequestGameRuleValues int32 = 2
)

// ClientCommand asks the server to respawn the player, or for its statistics
// or game rules.
type ClientCommand struct {
	Action int32
}

func (p *ClientCommand) Encode(w *protocol.Writer) { w.VarInt(p.Action) }
func (p *ClientCommand) Decode(r *protocol.Reader) { p.Action = r.VarInt() }

// SetExperience tells a player its experience: how full its bar is, from 0
// to 1, its level and the points it collected.
type SetExperience struct {
	Progress float32
	Level    int32
	Total    int32
}

func (p *SetExperience) Encode(w *protocol.Writer) {
	w.Float(p.Progress)
	w.VarInt(p.Level)
	w.VarInt(p.Total)
}

func (p *SetExperience) Decode(r *protocol.Reader) {
	p.Progress = r.Float()
	p.Level = r.VarInt()
	p.Total = r.VarInt()
}
