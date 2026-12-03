package server

import (
	"testing"

	"main/src/block"
	"main/src/gamerule"
	"main/src/packet"
	"main/src/worldgen"
)

// Leaves away from any log decay on random ticks near players, dropping
// their loot, but not while the game is frozen.
func TestRandomTicks(t *testing.T) {
	conf := testConfig(t.TempDir())
	conf.World.Generator = worldgen.NameFlat
	conf.Operators = operators("alice")
	srv, addr := startServer(t, conf)

	a, _ := joinLoaded(t, addr, "Alice")
	srv.rules.Set(gamerule.RandomTickSpeed, 4096)

	ground := srv.world.Dim.MinY + 3
	pos := block.Pos{X: 3, Y: ground + 2, Z: 3}
	leaves := block.MustParse("oak_leaves[distance=7,persistent=false]")

	a.send(&packet.ChatCommand{Command: "tick freeze"})
	waitFor[*packet.SystemChat](a, isSystemChat("commands.tick.status.frozen"))

	srv.changeBlocks(func(level block.Level) { level.SetBlock(pos, leaves, block.UpdateBlock) })
	waitFor[*packet.BlockUpdate](a, isBlockUpdate(packetPos(pos)))
	a.waitTicks(20)

	if state, _ := srv.world.Block(pos.X, pos.Y, pos.Z); state != leaves {
		t.Fatalf("leaves became %s while the game was frozen", state)
	}

	a.send(&packet.ChatCommand{Command: "tick unfreeze"})

	if update := waitFor[*packet.BlockUpdate](a, isBlockUpdate(packetPos(pos))); !block.IsAir(block.StateID(update.State)) {
		t.Fatalf("the leaves became %s", block.StateID(update.State))
	}
}
