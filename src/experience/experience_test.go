package experience

import (
	"math"
	"testing"
)

func TestNeededForNextLevel(t *testing.T) {
	for level, want := range map[int32]int32{0: 7, 14: 35, 15: 37, 29: 107, 30: 112, 40: 202} {
		if got := NeededForNextLevel(level); got != want {
			t.Errorf("level %d needs %d points, want %d", level, got, want)
		}
	}
}

func TestGive(t *testing.T) {
	var d Data

	// Seven points fill the first level; three more are a fifth of the next.
	d.Give(7)

	if d.Level != 1 || d.Progress != 0 || d.Total != 7 {
		t.Fatalf("after 7 points: %+v", d)
	}

	d.Give(3)

	if d.Level != 1 || math.Abs(float64(d.Progress)-1.0/3) > 1e-6 || d.Total != 10 {
		t.Fatalf("after 10 points: %+v", d)
	}

	// Many points at once wrap over several levels: 7 + 9 + 11 + 13 = 40
	// points reach level 4.
	d = Data{}
	d.Give(40)

	if d.Level != 4 || d.Progress > 1e-6 {
		t.Fatalf("after 40 points: %+v", d)
	}

	// Losing points empties the bar into the level before.
	d.Give(-5)

	if d.Level != 3 || math.Abs(float64(d.Progress)-8.0/13) > 1e-5 || d.Total != 35 {
		t.Fatalf("after losing 5 points: %+v", d)
	}

	d.Give(-1000)

	if d != (Data{}) {
		t.Fatalf("after losing everything: %+v", d)
	}
}

func TestDeathReward(t *testing.T) {
	for level, want := range map[int32]int32{0: 0, 3: 21, 14: 98, 15: 100, 300: 100} {
		if got := (Data{Level: level}).DeathReward(); got != want {
			t.Errorf("level %d drops %d points, want %d", level, got, want)
		}
	}
}
