package server

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"main/src/gamerule"
	"main/src/version"
)

// watchdog takes the server to have hung once a single tick runs longer
// than max_tick_time, like vanilla's ServerWatchdog: it logs why, writes a
// crash report with the stack of every goroutine to the crash reports
// folder and halts the process.
func (s *Server) watchdog(maxTick time.Duration) {
	defer s.wg.Done()

	timer := time.NewTimer(maxTick)
	defer timer.Stop()

	for {
		late := time.Since(time.Unix(0, s.nextTick.Load()))

		if late > maxTick {
			s.crash(late)
			return
		}

		timer.Reset(maxTick - late)

		select {
		case <-s.quit:
			return
		case <-timer.C:
		}
	}
}

// crash reports a hung tick and halts the server.
func (s *Server) crash(late time.Duration) {
	s.log.Error(fmt.Sprintf("A single server tick took %.2f seconds (should be max %.2f)", late.Seconds(), s.tickRate.tickDuration().Seconds()))
	s.log.Error("Considering it to be crashed, server will forcibly shutdown.")

	stacks := make([]byte, 1<<20)
	stacks = stacks[:runtime.Stack(stacks, true)]

	var report strings.Builder
	report.WriteString("---- Minecraft Crash Report ----\n\n")
	fmt.Fprintf(&report, "Time: %s\nDescription: Watching Server\n\n", time.Now().Format(time.DateTime))
	fmt.Fprintf(&report, "-- Goroutines --\n%s\n", stacks)
	fmt.Fprintf(&report, "-- Performance stats --\nRandom tick rate: %s\nLevel stats: minecraft:overworld: %d chunks loaded\n\n",
		s.rules.String(gamerule.RandomTickSpeed), s.world.LoadedChunks())
	fmt.Fprintf(&report, "-- System Details --\nMinecraft Version: %s\nServer brand: %s\nGo version: %s\nOperating System: %s (%s)\n",
		version.Name, Brand, runtime.Version(), runtime.GOOS, runtime.GOARCH)

	path := filepath.Join(s.crashReports, "crash-"+time.Now().Format("2006-01-02_15.04.05")+"-server.txt")

	if err := os.MkdirAll(s.crashReports, 0o755); err == nil {
		err = os.WriteFile(path, []byte(report.String()), 0o644)

		if err == nil {
			s.log.Error("This crash report has been saved to: " + path)
		}
	}

	s.halt(1)
}
