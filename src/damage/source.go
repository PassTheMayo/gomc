package damage

import (
	"main/src/item"
	"main/src/physics"
	"main/src/text"
)

// Entity is an entity that took part in dealing damage: the attacker, or
// what hit, like an arrow.
type Entity struct {
	// ID is the entity's network ID.
	ID int32

	// Type is the entity's entity_type registry ID.
	Type int32

	// Name is how death messages name the entity.
	Name text.Component

	// Position is where the entity was when it dealt the damage.
	Position physics.Vec3

	// Living reports whether the entity is alive, like a player or a zombie
	// rather than an arrow, and Player whether it is a player.
	Living, Player bool

	// Weapon is what the entity held in its main hand, which death messages
	// name when it was renamed.
	Weapon item.Stack
}

// Source is what dealt some damage: its type and, for attacks, the attacker
// and what hit. Both are nil for environmental damage, like falling.
type Source struct {
	Type *Type

	// Attacker is the entity responsible, like the player that swung or the
	// skeleton that shot.
	Attacker *Entity

	// Direct is what hit: the attacker itself in melee, or its projectile.
	Direct *Entity
}

// Of returns a source of environmental damage of a type, such as a fall.
func Of(t *Type) Source {
	return Source{Type: t}
}

// Attack returns a source of damage an entity dealt itself, like a player's
// punch.
func Attack(t *Type, attacker *Entity) Source {
	return Source{Type: t, Attacker: attacker, Direct: attacker}
}

// Is reports whether the source's type is in a damage type tag.
func (s Source) Is(tag string) bool {
	return s.Type.Is(tag)
}

// IsDirect reports whether the attacker hit itself rather than through a
// projectile. Environmental damage counts as direct, like vanilla's.
func (s Source) IsDirect() bool {
	return s.Attacker == s.Direct
}

// Position returns where the damage came from, which knockback pushes away
// from: the position of what hit, if anything did.
func (s Source) Position() (physics.Vec3, bool) {
	if s.Direct == nil {
		return physics.Vec3{}, false
	}

	return s.Direct.Position, true
}

// ScalesWithDifficulty reports whether the damage grows on harder
// difficulties: always for some types, and for others only when a living
// entity other than a player dealt it.
func (s Source) ScalesWithDifficulty() bool {
	switch s.Type.Scaling {
	case ScalingAlways:
		return true
	case ScalingWhenCausedByLivingNonPlayer:
		return s.Attacker != nil && s.Attacker.Living && !s.Attacker.Player
	}

	return false
}

// DeathMessage returns the message announcing that the source killed victim,
// like vanilla's DamageSource.getLocalizedDeathMessage: "Steve fell out of
// the world", or "Steve was slain by Alex" naming the attacker and a renamed
// weapon it holds. Environmental damage names the entity with kill credit,
// the player that last hurt the victim, if any: "Steve didn't want to live
// in the same world as Alex".
func (s Source) DeathMessage(victim text.Component, killCredit *Entity) text.Component {
	key := "death.attack." + s.Type.MessageID

	if s.Attacker == nil && s.Direct == nil {
		if killCredit != nil {
			return text.Translatable(key+".player", victim, killCredit.Name)
		}

		return text.Translatable(key, victim)
	}

	culprit := s.Direct

	if s.Attacker != nil {
		culprit = s.Attacker
	}

	if s.Attacker != nil && s.Attacker.Living {
		if weapon, ok := s.Attacker.Weapon.NamedDisplayName(); ok {
			return text.Translatable(key+".item", victim, culprit.Name, weapon)
		}
	}

	return text.Translatable(key, victim, culprit.Name)
}
