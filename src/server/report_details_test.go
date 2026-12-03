package server

import (
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
)

func TestReportDetails(t *testing.T) {
	conf := testConfig(t.TempDir())
	conf.ReportDetails = map[string]string{"Contact": "admin@example.com", "Server": "Survival"}
	_, addr := startServer(t, conf)

	c := dial(t, addr)
	c.login("Alice")

	if c.details == nil || len(c.details.Details) != 2 || c.details.Details["Contact"] != "admin@example.com" {
		t.Fatalf("the client was given the report details %+v", c.details)
	}

	// Without details, none are sent.
	_, addr = startServer(t, testConfig(t.TempDir()))
	c = dial(t, addr)
	c.login("Alice")

	if c.details != nil {
		t.Fatalf("the client was given the report details %+v", c.details)
	}
}

// Details clients wouldn't accept stop the server from starting.
func TestInvalidReportDetails(t *testing.T) {
	tooMany := make(map[string]string)

	for i := range 33 {
		tooMany[fmt.Sprint(i)] = "x"
	}

	for _, details := range []map[string]string{tooMany, {strings.Repeat("k", 129): "x"}, {"Long": strings.Repeat("v", 4097)}} {
		conf := testConfig(t.TempDir())
		conf.ReportDetails = details

		if _, err := New(conf, slog.New(slog.NewTextHandler(io.Discard, nil))); err == nil {
			t.Fatalf("started with %d details", len(details))
		}
	}
}
