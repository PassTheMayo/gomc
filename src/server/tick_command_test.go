package server

import (
	"testing"

	"main/src/block"
	"main/src/packet"
	"main/src/worldgen"
)

func TestTickCommand(t *testing.T) {
	conf := testConfig(t.TempDir())
	conf.Operators = operators("alice")
	_, addr := startServer(t, conf)

	a := dial(t, addr)
	a.login("Alice")

	if state := waitFor[*packet.TickingState](a, nil); state.TickRate != 20 || state.Frozen {
		t.Fatalf("joined with ticking state %+v", state)
	}

	waitFor[*packet.TickingStep](a, nil)

	// /tick query shows that the game runs and how long ticks take.
	a.send(&packet.ChatCommand{Command: "tick query"})
	waitFor[*packet.SystemChat](a, isSystemChat("commands.tick.status.running"))

	if rate := waitFor[*packet.SystemChat](a, isSystemChat("commands.tick.query.rate.running")).Content; rate.With[0].Text != "20.0" || rate.With[2].Text != "50.0" {
		t.Fatalf("/tick query reported %+v", rate)
	}

	if p := waitFor[*packet.SystemChat](a, isSystemChat("commands.tick.query.percentiles")).Content; p.With[3].Text != "100" {
		t.Fatalf("/tick query percentiles %+v", p)
	}

	// Stepping needs a frozen game.
	a.send(&packet.ChatCommand{Command: "tick step"})
	waitFor[*packet.SystemChat](a, isSystemChat("commands.tick.step.fail"))

	// A frozen game keeps its time, until it steps forward.
	a.send(&packet.ChatCommand{Command: "tick freeze"})

	if state := waitFor[*packet.TickingState](a, nil); !state.Frozen {
		t.Fatalf("freezing sent %+v", state)
	}

	waitFor[*packet.SystemChat](a, isSystemChat("commands.tick.status.frozen"))

	frozenAt := waitFor[*packet.SetTime](a, nil).GameTime

	if again := waitFor[*packet.SetTime](a, nil).GameTime; again != frozenAt {
		t.Fatalf("time moved from %d to %d while frozen", frozenAt, again)
	}

	a.send(&packet.ChatCommand{Command: "tick step 1s"})

	if step := waitFor[*packet.TickingStep](a, nil); step.Steps != 20 {
		t.Fatalf("stepping a second sent %+v", step)
	}

	waitFor[*packet.SystemChat](a, isSystemChat("commands.tick.step.success"))

	if stepped := waitFor[*packet.SetTime](a, func(p *packet.SetTime) bool { return p.GameTime != frozenAt }).GameTime; stepped != frozenAt+20 {
		t.Fatalf("time stepped from %d to %d", frozenAt, stepped)
	}

	a.send(&packet.ChatCommand{Command: "tick step stop"})
	waitFor[*packet.SystemChat](a, isSystemChat("commands.tick.step.stop.fail"))

	a.send(&packet.ChatCommand{Command: "tick unfreeze"})
	waitFor[*packet.SystemChat](a, isSystemChat("commands.tick.status.running"))

	// The rate goes to clients.
	a.send(&packet.ChatCommand{Command: "tick rate 40"})

	if state := waitFor[*packet.TickingState](a, nil); state.TickRate != 40 || state.Frozen {
		t.Fatalf("changing the rate sent %+v", state)
	}

	waitFor[*packet.SystemChat](a, isSystemChat("commands.tick.rate.success"))

	// A sprint runs ticks back to back, then the console reports how fast,
	// which operators see.
	a.send(&packet.ChatCommand{Command: "tick sprint 200"})
	waitFor[*packet.SystemChat](a, isSystemChat("commands.tick.status.sprinting"))

	report := waitFor[*packet.SystemChat](a, isSystemChat("chat.type.admin")).Content

	if report.With[0].Text != "Server" || report.With[1].Translate != "commands.tick.sprint.report" {
		t.Fatalf("the sprint reported %+v", report)
	}

	a.send(&packet.ChatCommand{Command: "tick sprint stop"})
	waitFor[*packet.SystemChat](a, isSystemChat("commands.tick.sprint.stop.fail"))
}

// Players are simulated while the game is frozen, so digging goes on.
func TestDiggingWhileFrozen(t *testing.T) {
	conf := testConfig(t.TempDir())
	conf.World.Generator = worldgen.NameFlat
	conf.GameMode = "survival"
	conf.Operators = operators("alice")
	srv, addr := startServer(t, conf)

	a, _ := joinLoaded(t, addr, "Alice")
	x, z := a.waitForNearbyChunks()
	a.standOnGround(srv, "Alice")

	a.send(&packet.ChatCommand{Command: "tick freeze"})
	waitFor[*packet.SystemChat](a, isSystemChat("commands.tick.status.frozen"))

	grass := packet.BlockPos{X: int32(x + 1), Y: int32(a.groundAt(x+1, z)), Z: int32(z)}
	a.dig(packet.ActionStartDestroyBlock, grass, 1)
	a.dig(packet.ActionStopDestroyBlock, grass, 1)

	waitFor[*packet.BlockUpdate](a, func(p *packet.BlockUpdate) bool { return p.Pos == grass && block.IsAir(block.StateID(p.State)) })
}
