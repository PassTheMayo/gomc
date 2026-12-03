package server

import (
	"testing"

	"main/src/gamerule"
	"main/src/packet"
	"main/src/physics"
	"main/src/world"
)

// Entities are simulated within the simulation distance of a player, and
// blocks one chunk further, counted along the farther axis.
func TestSimulationDistance(t *testing.T) {
	tk := &tick{centers: []world.ChunkPos{{X: 0, Z: 0}, {X: 20, Z: -20}}, distance: 3}

	entities := []struct {
		pos  physics.Vec3
		want bool
	}{
		{physics.Vec3{X: 63.9, Z: -48}, true},
		{physics.Vec3{X: 64, Z: 0}, false},
		{physics.Vec3{X: -49, Z: 47.5}, false},
		{physics.Vec3{X: 320 + 50, Z: -320 - 40}, true},
	}

	for _, e := range entities {
		if got := tk.simulatesEntitiesAt(e.pos); got != e.want {
			t.Errorf("entity at %v simulated = %v", e.pos, got)
		}
	}

	if !tk.simulatesBlocksIn(world.ChunkPos{X: 4, Z: -4}) || tk.simulatesBlocksIn(world.ChunkPos{X: 5, Z: 0}) {
		t.Fatal("blocks must tick one chunk further than entities move")
	}

	if (&tick{distance: 10}).simulatesBlocksIn(world.ChunkPos{}) {
		t.Fatal("nothing is simulated without players")
	}
}

// With spectators_generate_chunks off, spectators only see chunks others
// loaded, and the game isn't simulated around them.
func TestSpectatorsGenerateChunks(t *testing.T) {
	conf := testConfig(t.TempDir())
	conf.Operators = operators("alice")
	srv, addr := startServer(t, conf)

	a, _ := joinLoaded(t, addr, "Alice")
	a.switchGameMode(packet.GameModeSpectator)
	srv.rules.Set(gamerule.SpectatorsGenerateChunks, 0)

	if centers := srv.simulationCenters(srv.joinedPlayers()); len(centers) != 0 {
		t.Fatalf("simulated around spectators at %v", centers)
	}

	far := world.ChunkPos{X: 200, Z: 200}
	a.send(&packet.MovePlayerPos{X: 3205, Y: 100, Z: 3205})
	a.waitTicks(20)

	if _, sent := a.chunks[far]; sent || srv.world.IsLoaded(far) {
		t.Fatal("a spectator generated chunks")
	}

	a.send(&packet.ChatCommand{Command: "gamerule spectators_generate_chunks true"})
	waitFor[*packet.LevelChunkWithLight](a, func(p *packet.LevelChunkWithLight) bool { return p.X == far.X && p.Z == far.Z })
}
