package packet

import (
	"errors"
	"math"

	"main/src/protocol"
)

// Sound categories, which players set volumes for.
const (
	SoundSourceBlocks  int32 = 4
	SoundSourceNeutral int32 = 6
	SoundSourcePlayers int32 = 7
)

var (
	errInlineSoundOnly = errors.New("packet: sounds by registry ID are not supported")
	errSoundRange      = errors.New("packet: sounds with a fixed range are not supported")
)

// Sound plays a sound at a position. Sounds are sent by name rather than
// sound_event registry ID, which the client accepts for any sound. Seed
// picks among a sound's variants.
type Sound struct {
	Name    string
	Source  int32
	X, Y, Z float64
	Volume  float32
	Pitch   float32
	Seed    int64
}

func (p *Sound) Encode(w *protocol.Writer) {
	// An inline sound event, written as ID 0, whose range follows from its
	// volume.
	w.VarInt(0)
	w.String(p.Name)
	w.Bool(false)
	w.VarInt(p.Source)
	w.Int(int32(p.X * 8))
	w.Int(int32(p.Y * 8))
	w.Int(int32(p.Z * 8))
	w.Float(p.Volume)
	w.Float(p.Pitch)
	w.Long(p.Seed)
}

func (p *Sound) Decode(r *protocol.Reader) {
	if r.VarInt() != 0 {
		r.Fail(errInlineSoundOnly)
		return
	}

	p.Name = r.String(math.MaxInt16)

	if r.Bool() {
		r.Fail(errSoundRange)
		return
	}

	p.Source = r.VarInt()
	p.X = float64(r.Int()) / 8
	p.Y = float64(r.Int()) / 8
	p.Z = float64(r.Int()) / 8
	p.Volume = r.Float()
	p.Pitch = r.Float()
	p.Seed = r.Long()
}
