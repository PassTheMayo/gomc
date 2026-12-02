package packet

import (
	"errors"

	"main/src/protocol"
)

var errParticleLayout = errors.New("packet: particles with options, per-axis speeds or randomization are not supported")

// LevelParticles shows particles around a position: Count particles spread
// by up to Spread on each axis, or with no count a single particle moving
// along Spread times Speed. Only particle types without options are
// supported.
type LevelParticles struct {
	Particle        int32
	OverrideLimiter bool
	AlwaysShow      bool
	X, Y, Z         float64
	Spread          [3]float32
	Speed           float32
	Count           int32
}

// particleRandomizationDefault is the randomization of particles vanilla's
// ServerLevel.sendParticles sends.
const particleRandomizationDefault int32 = 0

func (p *LevelParticles) Encode(w *protocol.Writer) {
	w.VarInt(p.Particle)
	w.Bool(p.OverrideLimiter)
	w.Bool(p.AlwaysShow)
	w.Double(p.X)
	w.Double(p.Y)
	w.Double(p.Z)

	for _, v := range p.Spread {
		w.Float(v)
	}

	// The speed of each axis.
	for range 3 {
		w.Float(p.Speed)
	}

	w.VarInt(p.Count)
	w.VarInt(particleRandomizationDefault)
}

func (p *LevelParticles) Decode(r *protocol.Reader) {
	p.Particle = r.VarInt()
	p.OverrideLimiter = r.Bool()
	p.AlwaysShow = r.Bool()
	p.X = r.Double()
	p.Y = r.Double()
	p.Z = r.Double()

	for i := range p.Spread {
		p.Spread[i] = r.Float()
	}

	p.Speed = r.Float()

	if r.Float() != p.Speed || r.Float() != p.Speed {
		r.Fail(errParticleLayout)
	}

	p.Count = r.VarInt()

	if r.VarInt() != particleRandomizationDefault {
		r.Fail(errParticleLayout)
	}
}
