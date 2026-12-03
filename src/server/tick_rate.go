package server

import (
	"fmt"
	"sync"
	"time"
)

// defaultTickRate is how many ticks a second the game runs at normally, and
// defaultTickDuration how long a tick lasts then.
const (
	defaultTickRate     = 20
	defaultTickDuration = time.Second / defaultTickRate
)

// tickRate is how the game loop runs, which /tick changes, like vanilla's
// ServerTickRateManager: how many ticks a second it aims for, and whether
// the game is frozen, stepping forward while frozen, or sprinting through
// ticks as fast as it can. While frozen, only players are simulated.
type tickRate struct {
	mu sync.Mutex

	rate float32

	// frozen stops the game, except for the ticks steps asks for. running
	// reports whether the current tick runs the game.
	frozen  bool
	steps   int32
	running bool

	// A sprint runs remaining more of scheduled ticks without waiting,
	// measuring the time ticks take, and puts the game back as frozen as it
	// was afterwards.
	scheduled     int64
	remaining     int64
	tickStart     time.Time
	spent         time.Duration
	frozenStarted bool
}

func newTickRate() *tickRate {
	return &tickRate{rate: defaultTickRate, running: true}
}

// sprintReport is the result of a finished sprint: how many ticks a second
// it managed, and how long a tick took on average, as vanilla formats them.
type sprintReport struct {
	ticksPerSecond int64
	msPerTick      string
}

// tickDuration returns how long a tick lasts at the current rate.
func (r *tickRate) tickDuration() time.Duration {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.durationLocked()
}

func (r *tickRate) durationLocked() time.Duration {
	return time.Duration(float64(time.Second) / float64(r.rate))
}

// state returns the rate and whether the game is frozen, for clients.
func (r *tickRate) state() (rate float32, frozen bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.rate, r.frozen
}

// pendingSteps returns how many ticks a frozen game still steps forward.
func (r *tickRate) pendingSteps() int32 {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.steps
}

// startTick decides whether a new tick runs the game and reports it, using
// up a step if the game is frozen.
func (r *tickRate) startTick() bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.running = !r.frozen || r.steps > 0

	if r.steps > 0 {
		r.steps--
	}

	return r.running
}

// sprinting reports whether a sprint is going on.
func (r *tickRate) sprinting() bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.scheduled > 0
}

// sprintTick reports whether the next tick is part of a sprint, and so
// doesn't wait, like vanilla's checkShouldSprintThisTick. Once the sprint
// has run all its ticks it ends, returning its report.
func (r *tickRate) sprintTick() (sprint bool, report *sprintReport) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.scheduled == 0 || !r.running {
		return false, nil
	}

	if r.remaining > 0 {
		r.tickStart = time.Now()
		r.remaining--

		return true, nil
	}

	return false, r.finishSprintLocked()
}

// endSprintTick records how long a sprinted tick took.
func (r *tickRate) endSprintTick() {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.spent += time.Since(r.tickStart)
}

// finishSprintLocked ends a sprint and works out how fast it was, like
// vanilla's finishTickSprint.
func (r *tickRate) finishSprintLocked() *sprintReport {
	ticks := r.scheduled - r.remaining
	ms := max(1, float64(r.spent)) / float64(time.Millisecond)
	report := &sprintReport{ticksPerSecond: int64(float64(1000*ticks) / ms)}

	if ticks == 0 {
		report.msPerTick = fmt.Sprintf("%.2f", float64(r.durationLocked())/float64(time.Millisecond))
	} else {
		report.msPerTick = fmt.Sprintf("%.2f", ms/float64(ticks))
	}

	r.scheduled, r.remaining, r.spent = 0, 0, 0
	r.frozen = r.frozenStarted

	return report
}

// sprint starts running ticks ticks as fast as possible, unfreezing the
// game meanwhile, and reports whether that cut another sprint short.
func (r *tickRate) sprint(ticks int64) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	interrupted := r.remaining > 0
	r.spent, r.scheduled, r.remaining = 0, ticks, ticks
	r.frozenStarted = r.frozen
	r.frozen = false

	return interrupted
}

// stopSprint ends a sprint early, returning its report, or nil if none was
// going on.
func (r *tickRate) stopSprint() *sprintReport {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.remaining <= 0 {
		return nil
	}

	return r.finishSprintLocked()
}

// step makes a frozen game run ticks more ticks and reports whether it did;
// a game that isn't frozen doesn't step.
func (r *tickRate) step(ticks int32) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	if !r.frozen {
		return false
	}

	r.steps = ticks

	return true
}

// stopStepping cancels the steps left and reports whether there were any.
func (r *tickRate) stopStepping() bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.steps <= 0 {
		return false
	}

	r.steps = 0

	return true
}

// setFrozen freezes or unfreezes the game, ending any sprint and steps
// first.
func (r *tickRate) setFrozen(frozen bool) (sprint *sprintReport, stoppedSteps bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if frozen {
		if r.remaining > 0 {
			sprint = r.finishSprintLocked()
		}

		if r.steps > 0 {
			r.steps, stoppedSteps = 0, true
		}
	}

	r.frozen = frozen

	return sprint, stoppedSteps
}

// setRate changes how many ticks a second the game aims for, at least one.
func (r *tickRate) setRate(rate float32) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.rate = max(1, rate)
}
