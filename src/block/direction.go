package block

import (
	"math"
	"slices"
)

// Direction is a block face, numbered like the protocol.
type Direction int32

// Directions.
const (
	Down Direction = iota
	Up
	North
	South
	West
	East
)

var directionNames = [...]string{"down", "up", "north", "south", "west", "east"}

// horizontals lists the horizontal directions in vanilla's order.
var horizontals = [...]Direction{North, East, South, West}

// shapeUpdateOrder is the order in which the blocks around a changed block
// update their shape, and neighborUpdateOrder the order in which they are
// told their neighbour changed, like vanilla.
var (
	shapeUpdateOrder    = [...]Direction{West, East, North, South, Down, Up}
	neighborUpdateOrder = [...]Direction{West, East, Down, Up, North, South}
)

// Name returns the direction as used in block state properties.
func (d Direction) Name() string {
	return directionNames[d]
}

// Offset returns the unit vector the direction points along.
func (d Direction) Offset() (x, y, z int) {
	switch d {
	case Down:
		return 0, -1, 0
	case Up:
		return 0, 1, 0
	case North:
		return 0, 0, -1
	case South:
		return 0, 0, 1
	case West:
		return -1, 0, 0
	}

	return 1, 0, 0
}

// Opposite returns the direction pointing the other way.
func (d Direction) Opposite() Direction {
	return d ^ 1
}

// Clockwise returns the horizontal direction a quarter turn to the right.
func (d Direction) Clockwise() Direction {
	switch d {
	case North:
		return East
	case East:
		return South
	case South:
		return West
	}

	return North
}

// CounterClockwise returns the horizontal direction a quarter turn to the left.
func (d Direction) CounterClockwise() Direction {
	return d.Clockwise().Opposite()
}

// Horizontal reports whether the direction is neither up nor down.
func (d Direction) Horizontal() bool {
	return d >= North
}

// Axis returns the axis the direction lies on: "x", "y" or "z".
func (d Direction) Axis() string {
	switch d {
	case Down, Up:
		return "y"
	case North, South:
		return "z"
	}

	return "x"
}

// directionNamed returns the direction with a property value's name.
func directionNamed(name string) Direction {
	return Direction(slices.Index(directionNames[:], name))
}

// HorizontalFacing returns the horizontal direction a player with yaw looks.
func HorizontalFacing(yaw float32) Direction {
	switch int(math.Floor(float64(yaw)/90+0.5)) & 3 {
	case 0:
		return South
	case 1:
		return West
	case 2:
		return North
	}

	return East
}

// orderedByNearest returns the six directions from the one a player looks
// most along to the one it looks least along, like vanilla's
// Direction.orderedByNearest.
func orderedByNearest(yaw, pitch float32) [6]Direction {
	const toRadians = 0.017453292

	p, y := float64(pitch*toRadians), float64(-yaw*toRadians)
	sinP, cosP := float32(math.Sin(p)), float32(math.Cos(p))
	sinY, cosY := float32(math.Sin(y)), float32(math.Cos(y))

	east, up, south := sinY > 0, sinP < 0, cosY > 0
	x, vertical, z := abs32(sinY), abs32(sinP), abs32(cosY)
	xFlat, zFlat := x*cosP, z*cosP

	onX, onY, onZ := West, Down, North

	if east {
		onX = East
	}

	if up {
		onY = Up
	}

	if south {
		onZ = South
	}

	order := func(a, b, c Direction) [6]Direction {
		return [6]Direction{a, b, c, c.Opposite(), b.Opposite(), a.Opposite()}
	}

	switch {
	case x > z && vertical > xFlat:
		return order(onY, onX, onZ)
	case x > z && zFlat > vertical:
		return order(onX, onZ, onY)
	case x > z:
		return order(onX, onY, onZ)
	case vertical > zFlat:
		return order(onY, onZ, onX)
	case xFlat > vertical:
		return order(onZ, onX, onY)
	}

	return order(onZ, onY, onX)
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}

	return v
}
