package packet

import (
	"math"

	"main/src/protocol"
)

// UseItem reports a right click with the item in a hand that didn't target
// a block, like starting to eat. Yaw and Pitch are the player's rotation and
// Sequence numbers the block changes the client predicted.
type UseItem struct {
	Hand     int32
	Sequence int32
	Yaw      float32
	Pitch    float32
}

func (p *UseItem) Encode(w *protocol.Writer) {
	w.VarInt(p.Hand)
	w.VarInt(p.Sequence)
	w.Float(p.Yaw)
	w.Float(p.Pitch)
}

func (p *UseItem) Decode(r *protocol.Reader) {
	p.Hand = r.VarInt()
	p.Sequence = r.VarInt()
	p.Yaw = r.Float()
	p.Pitch = r.Float()
}

// Cooldown puts the items of a cooldown group on cooldown for Ticks ticks,
// or takes them off it when Ticks is 0.
type Cooldown struct {
	Group string
	Ticks int32
}

func (p *Cooldown) Encode(w *protocol.Writer) {
	w.String(p.Group)
	w.VarInt(p.Ticks)
}

func (p *Cooldown) Decode(r *protocol.Reader) {
	p.Group = r.String(math.MaxInt16)
	p.Ticks = r.VarInt()
}
