package packet

import "main/src/protocol"

// World events sent in LevelEvent.Event.
const (
	// LevelEventDestroyBlock shows a block breaking, with its particles and
	// break sound. Its data is the block state.
	LevelEventDestroyBlock int32 = 2001
)

// LevelEvent shows a world event at a block: sounds and particles the client
// knows by number, like a block breaking or an anvil landing. Data depends
// on the event, and Global plays the event to everyone wherever they are.
type LevelEvent struct {
	Event  int32
	Pos    BlockPos
	Data   int32
	Global bool
}

func (p *LevelEvent) Encode(w *protocol.Writer) {
	w.Int(p.Event)
	p.Pos.encode(w)
	w.Int(p.Data)
	w.Bool(p.Global)
}

func (p *LevelEvent) Decode(r *protocol.Reader) {
	p.Event = r.Int()
	p.Pos.decode(r)
	p.Data = r.Int()
	p.Global = r.Bool()
}
