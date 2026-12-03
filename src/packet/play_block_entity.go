package packet

import (
	"main/src/nbt"
	"main/src/protocol"
)

// BlockEntityData sends the data clients see of a block entity, like the
// text of a sign, after it changed.
type BlockEntityData struct {
	Pos  BlockPos
	Type int32
	Data nbt.Compound
}

func (p *BlockEntityData) Encode(w *protocol.Writer) {
	p.Pos.encode(w)
	w.VarInt(p.Type)
	writeNBT(w, p.Data)
}

func (p *BlockEntityData) Decode(r *protocol.Reader) {
	p.Pos.decode(r)
	p.Type = r.VarInt()
	p.Data, _ = readNBT(r).(nbt.Compound)
}
