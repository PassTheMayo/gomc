package server

import (
	"slices"
	"sync"
	"time"
)

// The game loop warns that it can't keep up once it falls this far behind,
// on top of 20 ticks, at most once per overloadWarningInterval, on top of
// 100 ticks, like vanilla.
const (
	overloadThreshold       = time.Second
	overloadWarningInterval = 10 * time.Second
)

// tickLoop runs the features' scheduled tasks at the tick rate, like
// vanilla's runServer: a tick that runs late is followed at once by the
// next, a sprint runs ticks back to back, and a loop that falls far behind
// warns and skips ahead.
func (s *Server) tickLoop() {
	defer s.wg.Done()

	timer := time.NewTimer(time.Hour)
	defer timer.Stop()

	next := time.Now()
	lastWarning, lastEnd := next, next

	var number int64

	for {
		sprint, report := s.tickRate.sprintTick()

		if report != nil {
			s.finishSprint(report)
		}

		duration := s.tickRate.tickDuration()

		if sprint {
			duration = 0
			next = time.Now()
			lastWarning = next
		} else if behind := time.Since(next); behind > overloadThreshold+20*duration && next.Sub(lastWarning) >= overloadWarningInterval+100*duration {
			ticks := behind / duration
			s.log.Warn("Can't keep up! Is the server overloaded?", "behind_ms", behind.Milliseconds(), "ticks_behind", int64(ticks))
			next = next.Add(ticks * duration)
			lastWarning = next
		}

		next = next.Add(duration)
		s.nextTick.Store(next.UnixNano())

		start := time.Now()
		number++
		s.runTick(number, start)
		work := time.Since(start)
		s.tickTimes.record(work)

		idleStart := time.Now()

		if wait := time.Until(next); wait > 0 {
			timer.Reset(wait)

			select {
			case <-s.quit:
				return
			case <-timer.C:
			}
		} else {
			select {
			case <-s.quit:
				return
			default:
			}
		}

		if sprint {
			s.tickRate.endSprintTick()
		}

		end := time.Now()
		s.sendTickSample(end.Sub(lastEnd), work, end.Sub(idleStart))
		lastEnd = end
	}
}

// runTick runs one tick of the features' tasks.
func (s *Server) runTick(number int64, now time.Time) {
	s.tickCount.Store(number)
	players := s.joinedPlayers()

	s.ticks.run(&tick{
		number:   number,
		now:      now,
		players:  players,
		running:  s.tickRate.startTick(),
		centers:  s.simulationCenters(players),
		distance: s.conf.SimulationDistance,
	})
}

// tickTimesKept is how many recent tick times are kept for /tick query.
const tickTimesKept = 100

// tickTimes holds how long recent ticks took to run, like vanilla's
// tickTimesNanos.
type tickTimes struct {
	mu    sync.Mutex
	times [tickTimesKept]time.Duration
	count int64
	total time.Duration
}

// record adds the time a tick took.
func (t *tickTimes) record(d time.Duration) {
	t.mu.Lock()
	defer t.mu.Unlock()

	i := t.count % tickTimesKept
	t.total += d - t.times[i]
	t.times[i] = d
	t.count++
}

// average returns how long the recent ticks took on average.
func (t *tickTimes) average() time.Duration {
	t.mu.Lock()
	defer t.mu.Unlock()

	return t.total / time.Duration(min(tickTimesKept, max(t.count, 1)))
}

// sorted returns the times of the last ticks from fastest to slowest, with
// ticks that haven't run yet counting as no time, like vanilla.
func (t *tickTimes) sorted() []time.Duration {
	t.mu.Lock()
	times := slices.Clone(t.times[:])
	t.mu.Unlock()

	slices.Sort(times)

	return times
}

// joinedPlayers returns the players that finished joining.
func (s *Server) joinedPlayers() []*Player {
	players := s.onlinePlayers()
	out := players[:0]

	for _, p := range players {
		if p.joined.Load() {
			out = append(out, p)
		}
	}

	return out
}

// playerCount returns the number of players in the world.
func (s *Server) playerCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return len(s.players)
}
