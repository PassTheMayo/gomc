package damage

import "main/src/text"

// Source is what dealt some damage. Every source the server has so far is
// environmental, with no entity behind it; attacks will add their attacker.
type Source struct {
	Type *Type
}

// Of returns a source of environmental damage of a type, such as a fall.
func Of(t *Type) Source {
	return Source{Type: t}
}

// Is reports whether the source's type is in a damage type tag.
func (s Source) Is(tag string) bool {
	return s.Type.Is(tag)
}

// ScalesWithDifficulty reports whether the damage grows on harder
// difficulties. Types that scale only when a living non-player causes them
// never do without an attacker.
func (s Source) ScalesWithDifficulty() bool {
	return s.Type.Scaling == ScalingAlways
}

// DeathMessage returns the message announcing that the source killed victim,
// like "Steve fell out of the world".
func (s Source) DeathMessage(victim text.Component) text.Component {
	return text.Translatable("death.attack."+s.Type.MessageID, victim)
}
