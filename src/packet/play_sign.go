package packet

import "main/src/protocol"

// SignLineLength is the most characters a line of a sign may have when a
// player edits it.
const SignLineLength = 384

// writeSignSide writes which side of a sign a packet is about, like vanilla's
// SignTextSlot: 1 for the front and 0 for the back.
func writeSignSide(w *protocol.Writer, front bool) {
	if front {
		w.VarInt(1)
	} else {
		w.VarInt(0)
	}
}

// readSignSide reads which side of a sign a packet is about. Unknown sides
// read as the back, like vanilla.
func readSignSide(r *protocol.Reader) bool {
	return r.VarInt() == 1
}

// OpenSignEditor opens the editor of one side of the sign at a position.
type OpenSignEditor struct {
	Pos   BlockPos
	Front bool
}

func (p *OpenSignEditor) Encode(w *protocol.Writer) {
	p.Pos.encode(w)
	writeSignSide(w, p.Front)
}

func (p *OpenSignEditor) Decode(r *protocol.Reader) {
	p.Pos.decode(r)
	p.Front = readSignSide(r)
}

// SignUpdate carries the lines a player wrote on one side of a sign when it
// closes the sign editor.
type SignUpdate struct {
	Pos   BlockPos
	Lines [4]string
	Front bool
}

func (p *SignUpdate) Encode(w *protocol.Writer) {
	p.Pos.encode(w)

	for _, line := range p.Lines {
		w.String(line)
	}

	writeSignSide(w, p.Front)
}

func (p *SignUpdate) Decode(r *protocol.Reader) {
	p.Pos.decode(r)

	for i := range p.Lines {
		p.Lines[i] = r.String(SignLineLength)
	}

	p.Front = readSignSide(r)
}
