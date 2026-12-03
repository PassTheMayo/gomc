package entity

import (
	"testing"

	"main/src/physics"
)

func TestOrbValue(t *testing.T) {
	for points, want := range map[int32]int32{1: 1, 2: 1, 3: 3, 6: 3, 7: 7, 16: 7, 17: 17, 100: 73, 5000: 2477} {
		if got := OrbValue(points); got != want {
			t.Errorf("%d points make an orb worth %d, want %d", points, got, want)
		}
	}
}

// An orb thrown up falls, bounces once it lands fast, and comes to rest.
func TestOrbFallsAndRests(t *testing.T) {
	o := NewExperienceOrb(1, 3, physics.Vec3{X: 0.5, Y: 70, Z: 0.5}, newRand())
	bounced := false

	for range 200 {
		o.Tick(stoneFloor, newRand(), nil)
		bounced = bounced || (o.pos.Y > 64 && o.vel.Y > 0 && o.ticks > 20)
	}

	if !bounced || o.pos.Y != 64 || !o.onGround || o.vel.HorizontalLengthSqr() > 1e-6 {
		t.Fatalf("orb rested at %+v moving %+v, on ground %v, bounced %v", o.pos, o.vel, o.onGround, bounced)
	}
}

// Orbs drift towards the nearest player within 8 blocks, and ignore those
// further away.
func TestOrbFollowsPlayers(t *testing.T) {
	o := NewExperienceOrb(1, 3, physics.Vec3{X: 0.5, Y: 64, Z: 0.5}, newRand())
	o.vel = physics.Vec3{}
	far := OrbTarget{ID: 7, Pos: physics.Vec3{X: 20.5, Y: 64, Z: 0.5}, EyeHeight: 1.62}
	near := OrbTarget{ID: 8, Pos: physics.Vec3{X: 5.5, Y: 64, Z: 0.5}, EyeHeight: 1.62}

	for range 10 {
		o.Tick(stoneFloor, newRand(), []OrbTarget{far})
	}

	if o.pos.X != 0.5 {
		t.Fatalf("an orb drifted to x=%v towards a player 20 blocks away", o.pos.X)
	}

	for range 40 {
		o.Tick(stoneFloor, newRand(), []OrbTarget{far, near})
	}

	// Sliding along the floor slows it, so it covers about two blocks.
	if o.following != near.ID || o.pos.X < 2 {
		t.Fatalf("the orb follows %d and drifted to x=%v", o.following, o.pos.X)
	}
}

// Orbs of the same worth merge when their entity IDs line up, and the merged
// orb counts both.
func TestOrbsMerge(t *testing.T) {
	at := physics.Vec3{X: 0.5, Y: 64, Z: 0.5}
	a, b, c, d := NewExperienceOrb(1, 7, at, newRand()), NewExperienceOrb(41, 7, at, newRand()), NewExperienceOrb(81, 3, at, newRand()), NewExperienceOrb(2, 7, at, newRand())
	orbs := []*ExperienceOrb{a, b, c, d}

	a.MergeNearby(orbs)

	if a.Count != 2 || !b.Removed || c.Removed || d.Removed {
		t.Fatalf("merging left counts %d, %d, %d, %d", a.Count, b.Count, c.Count, d.Count)
	}

	if a.Absorb(); a.Count != 3 || a.age != 0 {
		t.Fatalf("absorbing an orb left count %d, age %d", a.Count, a.age)
	}

	for range orbDespawn {
		a.Tick(stoneFloor, newRand(), nil)
	}

	if !a.Removed {
		t.Fatal("an orb didn't despawn after five minutes")
	}
}
