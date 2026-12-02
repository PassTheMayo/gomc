package damage

import (
	"math"
	"reflect"

	"main/src/text"
)

// Places an entity can fall from, named like the death messages
// "death.fell.accident.<location>".
const (
	FallGeneric        = "generic"
	FallLadder         = "ladder"
	FallVines          = "vines"
	FallWeepingVines   = "weeping_vines"
	FallTwistingVines  = "twisting_vines"
	FallScaffolding    = "scaffolding"
	FallOtherClimbable = "other_climbable"
	FallWater          = "water"
)

const (
	// resetTicks is how long after its last damage an entity's history is
	// forgotten, or combatResetTicks if a living attacker hurt it.
	resetTicks       = 100
	combatResetTicks = 300

	// significantFall is how far, in blocks, or how hard a fall must be to be
	// named in a death message.
	significantFall = 5
)

// entry is one hit an entity took.
type entry struct {
	source       Source
	damage       float32
	fallLocation string
	fallDistance float64
}

// CombatTracker remembers an entity's recent damage to tell how it died, like
// vanilla's CombatTracker. Damage from a living attacker puts the entity in
// combat, which keeps the history longer. It isn't safe for concurrent use.
type CombatTracker struct {
	entries      []entry
	lastDamage   int64
	takingDamage bool
	inCombat     bool
}

// Record adds damage taken at game tick now, with the place the entity fell
// from, or "" if it wasn't climbing or swimming, and how far it had fallen.
func (c *CombatTracker) Record(source Source, damage float32, fallLocation string, fallDistance float64, now int64) {
	c.Recheck(now, true)
	c.entries = append(c.entries, entry{source: source, damage: damage, fallLocation: fallLocation, fallDistance: fallDistance})
	c.lastDamage = now
	c.takingDamage = true
	c.inCombat = c.inCombat || source.Attacker != nil && source.Attacker.Living
}

// Recheck forgets the history once the entity has died or gone without
// damage for a while.
func (c *CombatTracker) Recheck(now int64, alive bool) {
	limit := int64(resetTicks)

	if c.inCombat {
		limit = combatResetTicks
	}

	if c.takingDamage && (!alive || now-c.lastDamage > limit) {
		c.takingDamage = false
		c.inCombat = false
		c.entries = nil
	}
}

// DeathMessage returns the message announcing the death of victim, the
// entity's display name, with kill credit going to killCredit if it isn't
// nil: its last damage decides, except that deaths by falling name the most
// significant fall, like "Steve fell off a ladder" or "Steve was doomed to
// fall by Alex". Messages for intentional game design, from beds and respawn
// anchors exploding, will come with those blocks.
func (c *CombatTracker) DeathMessage(victim text.Component, killCredit *Entity) text.Component {
	if len(c.entries) == 0 {
		return text.Translatable("death.attack.generic", victim)
	}

	last := c.entries[len(c.entries)-1].source

	if fall, ok := c.mostSignificantFall(); ok && last.Type.DeathMessage == DeathMessageFallVariants {
		return fallMessage(fall, last.Attacker, victim)
	}

	return last.DeathMessage(victim, killCredit)
}

// mostSignificantFall returns the hit that best explains a fall: the hardest
// one taken while climbing or swimming if it was hard enough, else the hit
// before the longest fall, or the fall itself if it came first, if that fall
// was long enough.
func (c *CombatTracker) mostSignificantFall() (entry, bool) {
	var fall, located entry
	var hasFall, hasLocated bool
	var longest, hardest float64

	for i, e := range c.entries {
		always := e.source.Is(TagAlwaysMostSignificantFall)
		distance := e.fallDistance

		if always {
			distance = math.MaxFloat32
		}

		if (e.source.Is(TagIsFall) || always) && distance > 0 && (!hasFall || distance > longest) {
			fall, hasFall, longest = e, true, distance

			if i > 0 {
				fall = c.entries[i-1]
			}
		}

		if e.fallLocation != "" && (!hasLocated || float64(e.damage) > hardest) {
			located, hasLocated, hardest = e, true, float64(e.damage)
		}
	}

	switch {
	case hardest > significantFall && hasLocated:
		return located, true
	case longest > significantFall && hasFall:
		return fall, true
	}

	return entry{}, false
}

// fallMessage announces a death by falling, like vanilla's getFallMessage.
// A fall that followed other damage names whoever dealt that damage as
// dooming the victim, or else killer, the attacker of the last damage, as
// finishing it off.
func fallMessage(fall entry, killer *Entity, victim text.Component) text.Component {
	if fall.source.Is(TagIsFall) || fall.source.Is(TagAlwaysMostSignificantFall) {
		location := fall.fallLocation

		if location == "" {
			location = FallGeneric
		}

		return text.Translatable("death.fell.accident."+location, victim)
	}

	// Like vanilla, attackers are told apart by their names.
	cause := fall.source.Attacker

	switch {
	case cause != nil && (killer == nil || !reflect.DeepEqual(cause.Name, killer.Name)):
		return assistedFall(cause, victim, "death.fell.assist")
	case killer != nil:
		return assistedFall(killer, victim, "death.fell.finish")
	}

	return text.Translatable("death.fell.killer", victim)
}

// assistedFall names the entity that doomed the victim to fall or finished
// it off, and the renamed weapon it holds, if any.
func assistedFall(attacker *Entity, victim text.Component, key string) text.Component {
	if attacker.Living {
		if weapon, ok := attacker.Weapon.NamedDisplayName(); ok {
			return text.Translatable(key+".item", victim, attacker.Name, weapon)
		}
	}

	return text.Translatable(key, victim, attacker.Name)
}
