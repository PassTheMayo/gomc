package entity

const (
	// hitCooldown is how many ticks a full hit protects an entity for. In its
	// second half only damage beyond the last hit gets through.
	hitCooldown = 20

	// DeathAnimationTicks is how long a dead entity lies in the world before
	// it disappears in a puff of smoke.
	DeathAnimationTicks = 20
)

// Health is a living entity's health, the cooldown after each hit and its
// death animation, like vanilla's LivingEntity. It isn't safe for concurrent
// use.
type Health struct {
	Current, Max float32

	lastHit    float32
	cooldown   int32
	deathTicks int32
}

// NewHealth returns full health of max points.
func NewHealth(max float32) Health {
	return Health{Current: max, Max: max}
}

// Dead reports whether the entity's health ran out.
func (h *Health) Dead() bool {
	return h.Current <= 0
}

// Injured reports whether the entity is alive but below full health.
func (h *Health) Injured() bool {
	return h.Current > 0 && h.Current < h.Max
}

// Strike passes damage through the cooldown that follows a hit. A full hit
// starts the cooldown; while more than half of it is left, only damage beyond
// the last hit gets through, unless the damage bypasses the cooldown. It
// returns the damage to take, whether it was a full hit, and false if
// nothing gets through.
func (h *Health) Strike(amount float32, bypassesCooldown bool) (taken float32, full, ok bool) {
	if h.cooldown > hitCooldown/2 && !bypassesCooldown {
		if amount <= h.lastHit {
			return 0, false, false
		}

		taken = amount - h.lastHit
		h.lastHit = amount

		return taken, false, true
	}

	h.lastHit = amount
	h.cooldown = hitCooldown

	return amount, true, true
}

// Damage takes health away, down to zero.
func (h *Health) Damage(amount float32) {
	h.Current = max(0, min(h.Current-amount, h.Max))
}

// Heal adds health, up to the maximum. The dead don't heal.
func (h *Health) Heal(amount float32) {
	if h.Current > 0 {
		h.Current = max(0, min(h.Current+amount, h.Max))
	}
}

// Tick advances the hit cooldown and the death animation by a game tick. It
// reports whether the death animation just ended.
func (h *Health) Tick() bool {
	if h.cooldown > 0 {
		h.cooldown--
	}

	if !h.Dead() {
		return false
	}

	h.deathTicks++

	return h.deathTicks == DeathAnimationTicks
}

// Gone reports whether the entity died and its death animation is over, so
// it is no longer shown.
func (h *Health) Gone() bool {
	return h.Dead() && h.deathTicks >= DeathAnimationTicks
}
