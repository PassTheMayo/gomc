package block

// Pos is the position of a block.
type Pos struct {
	X, Y, Z int
}

// Offset returns the position next to p in a direction.
func (p Pos) Offset(d Direction) Pos {
	dx, dy, dz := d.Offset()

	return Pos{X: p.X + dx, Y: p.Y + dy, Z: p.Z + dz}
}

// Above returns the position over p.
func (p Pos) Above() Pos {
	return Pos{X: p.X, Y: p.Y + 1, Z: p.Z}
}

// Below returns the position under p.
func (p Pos) Below() Pos {
	return Pos{X: p.X, Y: p.Y - 1, Z: p.Z}
}
