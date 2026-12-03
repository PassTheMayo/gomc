package server

import (
	"fmt"
	"time"

	"main/src/command"
	"main/src/packet"
	"main/src/text"
)

// registerTickControl adds /tick, which shows how the game loop keeps up and
// freezes, steps, sprints and speeds up or slows down the game, like
// vanilla's TickCommand. Clients run their own simulation at the same rate,
// so they are told whenever it changes.
func (s *Server) registerTickControl() {
	s.router.onJoin(func(p *Player) {
		p.Send(s.tickingState())
		p.Send(&packet.TickingStep{Steps: s.tickRate.pendingSteps()})
	})

	s.commands.Register(command.Literal("tick",
		command.Literal("query").Executes(s.tickQuery),
		command.Literal("rate", command.Float("rate", 1, 10000).Executes(s.setTickRate)),
		command.Literal("step",
			command.Literal("stop").Executes(s.stopStepping),
			command.Time("time", 1).Executes(func(ctx *command.Context) { s.step(ctx, ctx.Int("time")) }),
		).Executes(func(ctx *command.Context) { s.step(ctx, 1) }),
		command.Literal("sprint",
			command.Literal("stop").Executes(s.stopSprinting),
			command.Time("time", 1).Executes(s.sprint),
		),
		command.Literal("unfreeze").Executes(func(ctx *command.Context) { s.setFrozen(ctx, false) }),
		command.Literal("freeze").Executes(func(ctx *command.Context) { s.setFrozen(ctx, true) }),
	), command.LevelAdmins)
}

// tickingState returns the packet telling clients the tick rate and whether
// the game is frozen.
func (s *Server) tickingState() *packet.TickingState {
	rate, frozen := s.tickRate.state()

	return &packet.TickingState{TickRate: rate, Frozen: frozen}
}

// tickQuery handles /tick query: whether the game runs, keeps up, is frozen
// or sprints, the target and average tick times, and percentiles of the
// last 100 ticks.
func (s *Server) tickQuery(ctx *command.Context) {
	avg := millis(s.tickTimes.average())
	rate, frozen := s.tickRate.state()
	rateText := fmt.Sprintf("%.1f", rate)

	switch {
	case s.tickRate.sprinting():
		ctx.Success(text.Translatable("commands.tick.status.sprinting"), false)
		ctx.Success(text.Translatable("commands.tick.query.rate.sprinting", text.Text(rateText), text.Text(avg)), false)
	default:
		switch {
		case frozen:
			ctx.Success(text.Translatable("commands.tick.status.frozen"), false)
		case s.tickRate.tickDuration() < s.tickTimes.average():
			ctx.Success(text.Translatable("commands.tick.status.lagging"), false)
		default:
			ctx.Success(text.Translatable("commands.tick.status.running"), false)
		}

		target := millis(s.tickRate.tickDuration())
		ctx.Success(text.Translatable("commands.tick.query.rate.running", text.Text(rateText), text.Text(avg), text.Text(target)), false)
	}

	times := s.tickTimes.sorted()
	ctx.Success(text.Translatable("commands.tick.query.percentiles",
		text.Text(millis(times[len(times)/2])),
		text.Text(millis(times[int(float64(len(times))*0.95)])),
		text.Text(millis(times[int(float64(len(times))*0.99)])),
		text.Text(fmt.Sprint(len(times))),
	), false)
}

// setTickRate handles /tick rate <rate>.
func (s *Server) setTickRate(ctx *command.Context) {
	rate := ctx.Float("rate")
	s.tickRate.setRate(rate)
	s.broadcast(s.tickingState())

	ctx.Success(text.Translatable("commands.tick.rate.success", text.Text(fmt.Sprintf("%.1f", rate))), true)
}

// step handles /tick step [<time>]: a frozen game runs that many ticks.
func (s *Server) step(ctx *command.Context, ticks int32) {
	if !s.tickRate.step(ticks) {
		ctx.Fail(text.Translatable("commands.tick.step.fail"))
		return
	}

	s.broadcast(&packet.TickingStep{Steps: ticks})
	ctx.Success(text.Translatable("commands.tick.step.success", text.Text(fmt.Sprint(ticks))), true)
}

// stopStepping handles /tick step stop.
func (s *Server) stopStepping(ctx *command.Context) {
	if !s.tickRate.stopStepping() {
		ctx.Fail(text.Translatable("commands.tick.step.stop.fail"))
		return
	}

	s.broadcast(&packet.TickingStep{})
	ctx.Success(text.Translatable("commands.tick.step.stop.success"), true)
}

// sprint handles /tick sprint <time>: the game runs that many ticks as fast
// as it can, then reports how fast that was.
func (s *Server) sprint(ctx *command.Context) {
	if s.tickRate.sprint(int64(ctx.Int("time"))) {
		ctx.Success(text.Translatable("commands.tick.sprint.stop.success"), true)
	}

	s.broadcast(s.tickingState())
	ctx.Success(text.Translatable("commands.tick.status.sprinting"), true)
}

// stopSprinting handles /tick sprint stop.
func (s *Server) stopSprinting(ctx *command.Context) {
	report := s.tickRate.stopSprint()

	if report == nil {
		ctx.Fail(text.Translatable("commands.tick.sprint.stop.fail"))
		return
	}

	s.finishSprint(report)
	ctx.Success(text.Translatable("commands.tick.sprint.stop.success"), true)
}

// setFrozen handles /tick freeze and /tick unfreeze. Freezing ends any
// sprint or steps first.
func (s *Server) setFrozen(ctx *command.Context, frozen bool) {
	report, stoppedSteps := s.tickRate.setFrozen(frozen)

	if report != nil {
		s.finishSprint(report)
	}

	if stoppedSteps {
		s.broadcast(&packet.TickingStep{})
	}

	s.broadcast(s.tickingState())

	if frozen {
		ctx.Success(text.Translatable("commands.tick.status.frozen"), true)
	} else {
		ctx.Success(text.Translatable("commands.tick.status.running"), true)
	}
}

// finishSprint tells clients the game is back to its rate and freezing from
// before a sprint, and reports on the console how fast the sprint was, which
// operators see too, like vanilla's finishTickSprint.
func (s *Server) finishSprint(report *sprintReport) {
	s.broadcast(s.tickingState())
	s.commands.Report(&consoleSource{s: s}, text.Translatable("commands.tick.sprint.report",
		text.Text(fmt.Sprint(report.ticksPerSecond)), text.Text(report.msPerTick)), true)
}

// millis formats a duration in milliseconds with one decimal, like vanilla's
// nanosToMilisString.
func millis(d time.Duration) string {
	return fmt.Sprintf("%.1f", float32(d)/float32(time.Millisecond))
}
