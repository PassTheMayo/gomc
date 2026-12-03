package server

import (
	"math"

	"main/src/damage"
	"main/src/food"
	"main/src/gamerule"
)

// registerHunger makes players hungry as they jump, sprint, swim, mine and
// heal, lets them heal while well fed and starves them when their food runs
// out.
func (s *Server) registerHunger() {
	s.router.onMove(s.exhaustByMoving)

	s.ticks.every(1, func(t *tick) {
		for _, p := range t.players {
			s.tickHunger(p)
		}
	})
}

// tickHunger advances a player's hunger by a tick, like vanilla's
// FoodData.tick.
func (s *Server) tickHunger(p *Player) {
	p.mu.Lock()
	heal, starve := p.food.Tick(s.currentDifficulty(), s.rules.Bool(gamerule.NaturalHealthRegeneration), p.health.Current, p.health.Max)
	p.health.Heal(heal)
	p.mu.Unlock()

	if starve {
		s.hurt(p, damage.Of(damage.Starve), 1)
	}
}

// exhaustByMoving tires a player for jumping, and for sprinting and swimming
// by the distance covered, like vanilla's jumpFromGround and
// checkMovementStatistics. Walking, crouching, climbing and flying are free.
func (s *Server) exhaustByMoving(p *Player, m playerMove) {
	d := m.to.Sub(m.from)
	snap := p.snapshot()

	var exhaustion float32

	if m.wasOnGround && !m.onGround && d.Y > 0 {
		exhaustion = food.ExhaustionJump

		if snap.Sprinting {
			exhaustion = food.ExhaustionSprintJump
		}
	}

	// Distances count in whole centimetres, like vanilla's statistics.
	distance := float32(math.Round(math.Sqrt(d.LengthSqr()) * 100))
	horizontal := float32(math.Round(math.Sqrt(d.HorizontalLengthSqr()) * 100))
	inWater := s.touchingFluid(snap.box(), false)
	_, climbing := s.climbing(snap)

	switch {
	case inWater && snap.Sprinting || s.eyesInWater(snap):
		exhaustion += food.ExhaustionSwim * distance * 0.01
	case inWater:
		exhaustion += food.ExhaustionSwim * horizontal * 0.01
	case climbing:
	case m.onGround && snap.Sprinting:
		exhaustion += food.ExhaustionSprint * horizontal * 0.01
	}

	p.exhaust(exhaustion)
}

// exhaust adds to a player's exhaustion, unless its game mode spares it from
// hunger.
func (p *Player) exhaust(amount float32) {
	if amount <= 0 || isInvulnerable(p.GameMode()) {
		return
	}

	p.mu.Lock()
	p.food.AddExhaustion(amount)
	p.mu.Unlock()
}
