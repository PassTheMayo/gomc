package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A tick that runs too long makes the watchdog write a crash report and halt
// the server.
func TestWatchdog(t *testing.T) {
	conf := testConfig(t.TempDir())
	srv, err := New(conf, discardLogger())

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = srv.Shutdown() })

	srv.crashReports = t.TempDir()

	halted := make(chan int, 1)
	srv.halt = func(code int) { halted <- code }
	srv.nextTick.Store(srv.nextTick.Load() - int64(2e9))

	srv.wg.Add(1)
	go srv.watchdog(10 * 1e6)

	if code := <-halted; code != 1 {
		t.Fatalf("halted with code %d", code)
	}

	reports, err := os.ReadDir(srv.crashReports)

	if err != nil || len(reports) != 1 {
		t.Fatalf("crash reports: %v (%v)", reports, err)
	}

	data, _ := os.ReadFile(filepath.Join(srv.crashReports, reports[0].Name()))

	if !strings.Contains(string(data), "Description: Watching Server") || !strings.Contains(string(data), "goroutine") {
		t.Fatalf("crash report:\n%s", data)
	}
}
