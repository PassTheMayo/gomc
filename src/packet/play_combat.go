package packet

import "main/src/protocol"

// Attack reports that the player attacked an entity, by its network ID.
type Attack struct {
	EntityID int32
}

func (p *Attack) Encode(w *protocol.Writer) { w.VarInt(p.EntityID) }
func (p *Attack) Decode(r *protocol.Reader) { p.EntityID = r.VarInt() }

// Animations played by Animate.
const (
	AnimateCriticalHit      uint8 = 1
	AnimateMagicCriticalHit uint8 = 2
)

// Animate plays an animation on an entity, like the particles of a critical
// hit on the entity that took it.
type Animate struct {
	EntityID  int32
	Animation uint8
}

func (p *Animate) Encode(w *protocol.Writer) {
	w.VarInt(p.EntityID)
	w.UByte(p.Animation)
}

func (p *Animate) Decode(r *protocol.Reader) {
	p.EntityID = r.VarInt()
	p.Animation = r.UByte()
}

// HurtAnimation tilts the player's camera away from where it was hurt from,
// at Yaw degrees relative to where it looks.
type HurtAnimation struct {
	EntityID int32
	Yaw      float32
}

func (p *HurtAnimation) Encode(w *protocol.Writer) {
	w.VarInt(p.EntityID)
	w.Float(p.Yaw)
}

func (p *HurtAnimation) Decode(r *protocol.Reader) {
	p.EntityID = r.VarInt()
	p.Yaw = r.Float()
}
