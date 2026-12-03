package server

import (
	"math/rand/v2"
	"sync"

	"main/src/entity"
	"main/src/packet"
	"main/src/physics"
)

// orbPickupDelay is how many ticks a player waits after collecting an
// experience orb before it can collect the next.
const orbPickupDelay = 2

// experienceOrbs holds the experience orbs in the world. Experience may be
// awarded from any goroutine; the game loop turns it into orbs and simulates
// them.
type experienceOrbs struct {
	mu      sync.Mutex
	pending []experienceAward

	orbs []*entity.ExperienceOrb
	rand *rand.Rand
}

// experienceAward is experience to drop as orbs at a position.
type experienceAward struct {
	pos    physics.Vec3
	points int32
}

// registerExperienceOrbs simulates experience orbs every tick: they fall,
// drift towards players, merge and despawn, and players they touch collect
// them. Orbs only move while the game runs and they are loaded and near
// enough to a player; players collect them even while the game is frozen.
func (s *Server) registerExperienceOrbs() {
	s.orbs.rand = rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64()))

	s.ticks.every(1, func(t *tick) {
		targets := orbTargets(t.players)

		for _, o := range s.orbs.orbs {
			if s.simulates(t, o.Position()) && o.Tick(s.world, s.orbs.rand, targets) {
				o.MergeNearby(s.orbs.orbs)
			}
		}

		s.collectOrbs(t.players)

		// New orbs appear after this tick's are collected, so players see
		// every orb before they collect it.
		s.orbs.mu.Lock()
		awards := s.orbs.pending
		s.orbs.pending = nil
		s.orbs.mu.Unlock()

		for _, a := range awards {
			s.spawnOrbs(a)
		}

		live := s.orbs.orbs[:0]

		for _, o := range s.orbs.orbs {
			if !o.Removed {
				live = append(live, o)
			}
		}

		clear(s.orbs.orbs[len(live):])
		s.orbs.orbs = live
	})

	s.trackEntities(func() []entity.Entity {
		out := make([]entity.Entity, len(s.orbs.orbs))

		for i, o := range s.orbs.orbs {
			out[i] = o
		}

		return out
	})
}

// awardExperience drops experience points as orbs at a position, like
// vanilla's ExperienceOrb.award. They appear at the end of the next tick's
// orb updates.
func (s *Server) awardExperience(pos physics.Vec3, points int32) {
	if points <= 0 {
		return
	}

	s.orbs.mu.Lock()
	s.orbs.pending = append(s.orbs.pending, experienceAward{pos: pos, points: points})
	s.orbs.mu.Unlock()
}

// spawnOrbs splits awarded experience into orbs as large as it allows, each
// joining an orb of its worth already there if one takes it, like vanilla's
// awardWithDirection.
func (s *Server) spawnOrbs(a experienceAward) {
	for points := a.points; points > 0; {
		value := entity.OrbValue(points)
		points -= value

		if !s.joinOrb(a.pos, value) {
			s.orbs.orbs = append(s.orbs.orbs, entity.NewExperienceOrb(s.nextEntityID.Add(1), value, a.pos, s.orbs.rand))
		}
	}
}

// joinOrb adds an orb's worth of experience to an orb of that worth within
// half a block of a position, and reports whether one took it. Like
// vanilla's tryMergeToExisting, only a random fortieth of the orbs may.
func (s *Server) joinOrb(pos physics.Vec3, value int32) bool {
	area := physics.AABB{Min: pos.Sub(physics.Vec3{X: 0.5, Y: 0.5, Z: 0.5}), Max: pos.Add(physics.Vec3{X: 0.5, Y: 0.5, Z: 0.5})}
	id := s.orbs.rand.Int32N(40)

	for _, o := range s.orbs.orbs {
		if o.MergesInto(id, value) && area.Intersects(o.Box()) {
			o.Absorb()
			return true
		}
	}

	return false
}

// orbTargets returns the players experience orbs drift towards: those alive
// and not spectating.
func orbTargets(players []*Player) []entity.OrbTarget {
	var out []entity.OrbTarget

	for _, p := range players {
		if snap := p.snapshot(); p.GameMode() != packet.GameModeSpectator && snap.Health > 0 {
			out = append(out, entity.OrbTarget{ID: p.EntityID, Pos: physics.Vec3{X: snap.X, Y: snap.Y, Z: snap.Z}, EyeHeight: snap.eyeHeight()})
		}
	}

	return out
}

// collectOrbs lets every player touch one of the experience orbs within a
// block of it horizontally and half a block vertically, picked at random,
// like vanilla's Player.aiStep. Spectators and the dead collect nothing.
func (s *Server) collectOrbs(players []*Player) {
	for _, p := range players {
		p.mu.Lock()
		p.orbDelay = max(0, p.orbDelay-1)
		p.mu.Unlock()

		snap := p.snapshot()

		if p.GameMode() == packet.GameModeSpectator || snap.Health <= 0 {
			continue
		}

		reach := snap.box().Inflate(1, 0.5, 1)

		var touched []*entity.ExperienceOrb

		for _, o := range s.orbs.orbs {
			if !o.Removed && reach.Intersects(o.Box()) {
				touched = append(touched, o)
			}
		}

		if len(touched) > 0 {
			s.touchOrb(p, touched[s.orbs.rand.IntN(len(touched))])
		}
	}
}

// touchOrb collects one of the orbs merged into an experience orb for a
// player that may collect one yet, like vanilla's ExperienceOrb.playerTouch:
// everyone who sees the orb sees it fly to the player, whose items that mend
// with experience take it first, and the player gets the rest.
func (s *Server) touchOrb(p *Player, o *entity.ExperienceOrb) {
	p.mu.Lock()
	ready := p.orbDelay == 0

	if ready {
		p.orbDelay = orbPickupDelay
	}

	p.mu.Unlock()

	if !ready {
		return
	}

	s.entities.SendToViewers(o.ID(), &packet.TakeItemEntity{ItemID: o.ID(), CollectorID: p.EntityID, Amount: 1})

	if rest := s.repairWithExperience(p, o.Value); rest > 0 {
		s.giveExperience(p, rest)
	}

	o.Count--
	o.Removed = o.Count <= 0
}
