// Package food implements player hunger like vanilla's FoodData: the food
// level, saturation and exhaustion, and the healing and starving they cause.
package food

import "main/src/difficulty"

const (
	// MaxLevel is a full food bar.
	MaxLevel = 20

	startSaturation = 5

	// exhaustionDrop is how much exhaustion costs a point of saturation, or
	// of food once saturation is gone. Exhaustion never exceeds
	// maxExhaustion.
	exhaustionDrop = 4
	maxExhaustion  = 40

	// Players heal while their food level is at least healLevel, one point
	// every healTicks; with a full bar and saturation left they heal every
	// saturatedHealTicks, spending saturation instead.
	healLevel          = 18
	healTicks          = 80
	saturatedHealTicks = 10
	healExhaustion     = 6

	// starveTicks is how often an empty food bar hurts.
	starveTicks = 80
)

// Exhaustion added by player actions, from vanilla's FoodConstants. Sprinting
// and swimming cost their amount per block.
const (
	ExhaustionJump       float32 = 0.05
	ExhaustionSprintJump float32 = 0.2
	ExhaustionMine       float32 = 0.005
	ExhaustionSprint     float32 = 0.1
	ExhaustionSwim       float32 = 0.01
)

// Data is a player's hunger. It isn't safe for concurrent use.
type Data struct {
	Level      int32
	Saturation float32
	Exhaustion float32
	TickTimer  int32
}

// New returns the hunger of a new player: a full bar with a little
// saturation.
func New() Data {
	return Data{Level: MaxLevel, Saturation: startSaturation}
}

// Eat adds a food's nutrition and saturation. Saturation never exceeds the
// food level.
func (d *Data) Eat(nutrition int32, saturation float32) {
	d.Level = max(0, min(nutrition+d.Level, MaxLevel))
	d.Saturation = max(0, min(saturation+d.Saturation, float32(d.Level)))
}

// AddExhaustion records effort that will cost saturation and then food.
func (d *Data) AddExhaustion(amount float32) {
	d.Exhaustion = min(d.Exhaustion+amount, maxExhaustion)
}

// NeedsFood reports whether the food bar isn't full.
func (d *Data) NeedsFood() bool {
	return d.Level < MaxLevel
}

// Tick advances hunger by a game tick for a player with the given health. It
// spends exhaustion, and returns how much the player heals if regenerate,
// natural regeneration, is on, and whether it starves for a point of damage.
// Starving stops at half health on easy and at half a heart on normal, and
// food is never lost on peaceful.
func (d *Data) Tick(diff difficulty.Difficulty, regenerate bool, health, maxHealth float32) (heal float32, starve bool) {
	if d.Exhaustion > exhaustionDrop {
		d.Exhaustion -= exhaustionDrop

		if d.Saturation > 0 {
			d.Saturation = max(d.Saturation-1, 0)
		} else if diff != difficulty.Peaceful {
			d.Level = max(d.Level-1, 0)
		}
	}

	hurt := health > 0 && health < maxHealth

	switch {
	case regenerate && d.Saturation > 0 && hurt && d.Level >= MaxLevel:
		if d.TickTimer++; d.TickTimer >= saturatedHealTicks {
			spent := min(d.Saturation, healExhaustion)
			d.AddExhaustion(spent)
			d.TickTimer = 0

			return spent / healExhaustion, false
		}
	case regenerate && d.Level >= healLevel && hurt:
		if d.TickTimer++; d.TickTimer >= healTicks {
			d.AddExhaustion(healExhaustion)
			d.TickTimer = 0

			return 1, false
		}
	case d.Level <= 0:
		if d.TickTimer++; d.TickTimer >= starveTicks {
			d.TickTimer = 0

			return 0, health > 10 || diff == difficulty.Hard || (health > 1 && diff == difficulty.Normal)
		}
	default:
		d.TickTimer = 0
	}

	return 0, false
}
