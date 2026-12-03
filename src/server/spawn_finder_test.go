package server

import (
	"math"
	"testing"

	"main/src/block"
	"main/src/gamerule"
	"main/src/packet"
)

// New players and respawns land within respawn_radius blocks of the world
// spawn, on solid ground clear of blocks, or right at it in adventure mode.
func TestSpawnFinder(t *testing.T) {
	srv, err := New(testConfig(t.TempDir()), discardLogger())

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = srv.Shutdown() })

	spawnX, spawnZ := math.Floor(srv.spawn.X), math.Floor(srv.spawn.Z)

	check := func(radius float64) {
		t.Helper()

		for range 20 {
			at := srv.spawnPoint()
			pos := block.Pos{X: int(math.Floor(at.X)), Y: int(math.Floor(at.Y)), Z: int(math.Floor(at.Z))}

			if math.Abs(float64(pos.X)-spawnX) > radius || math.Abs(float64(pos.Z)-spawnZ) > radius {
				t.Fatalf("spawned at %v, more than %v blocks from %v, %v", at, radius, spawnX, spawnZ)
			}

			if !block.IsCollisionTopFull(srv.world.LoadBlock(pos.X, pos.Y-1, pos.Z)) || !srv.clearForPlayer(pos) {
				t.Fatalf("spawned at %v, which isn't free ground", at)
			}
		}
	}

	check(10)

	srv.rules.Set(gamerule.RespawnRadius, 0)
	check(1)

	srv.gameMode = packet.GameModeAdventure

	if at := srv.spawnPoint(); at.X != srv.spawn.X || at.Z != srv.spawn.Z {
		t.Fatalf("an adventure world spawned a player at %v rather than %v, %v", at, srv.spawn.X, srv.spawn.Z)
	}
}
