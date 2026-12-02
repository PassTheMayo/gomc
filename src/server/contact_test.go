package server

import (
	"reflect"
	"testing"

	"main/src/physics"
)

func TestEachBlockOnSegment(t *testing.T) {
	cases := []struct {
		from, to physics.Vec3
		want     [][3]int
	}{
		{physics.Vec3{X: 0.5, Y: 0.5, Z: 0.5}, physics.Vec3{X: 0.7, Y: 0.2, Z: 0.9}, [][3]int{{0, 0, 0}}},
		{physics.Vec3{X: 0.5, Y: 0.5, Z: 0.5}, physics.Vec3{X: 3.5, Y: 0.5, Z: 0.5}, [][3]int{{0, 0, 0}, {1, 0, 0}, {2, 0, 0}, {3, 0, 0}}},
		{physics.Vec3{X: 0.5, Y: 70.5, Z: -0.5}, physics.Vec3{X: 0.5, Y: 67.9, Z: -0.5}, [][3]int{{0, 70, -1}, {0, 69, -1}, {0, 68, -1}, {0, 67, -1}}},
		// The segment reaches y=1 before x=1.
		{physics.Vec3{X: 0.2, Y: 0.5, Z: 0.5}, physics.Vec3{X: 1.4, Y: 1.7, Z: 0.5}, [][3]int{{0, 0, 0}, {0, 1, 0}, {1, 1, 0}}},
	}

	for _, c := range cases {
		var got [][3]int

		eachBlockOnSegment(c.from, c.to, func(x, y, z int) bool {
			got = append(got, [3]int{x, y, z})
			return true
		})

		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("segment %v to %v visits %v, want %v", c.from, c.to, got, c.want)
		}
	}
}
