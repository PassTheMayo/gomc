package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestServerLinksFromEnvironment(t *testing.T) {
	t.Setenv("SERVER_LINKS", "website=https://example.com/?a=b, Live map=http://example.com:8100")

	c := New()
	c.readEnvVars()

	want := []ServerLink{
		{Label: "website", URL: "https://example.com/?a=b"},
		{Label: "Live map", URL: "http://example.com:8100"},
	}

	if !reflect.DeepEqual(c.ServerLinks, want) {
		t.Fatalf("SERVER_LINKS parsed as %+v, want %+v", c.ServerLinks, want)
	}
}

func TestOperators(t *testing.T) {
	file := filepath.Join(t.TempDir(), "config.yml")
	data := "operators:\n  - Alice\n  - name: Bob\n    level: 2\n"

	if err := os.WriteFile(file, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}

	c := New()

	if err := c.ReadFile(file); err != nil {
		t.Fatal(err)
	}

	want := []Operator{{Name: "Alice"}, {Name: "Bob", Level: 2}}

	if !reflect.DeepEqual(c.Operators, want) {
		t.Fatalf("operators read as %+v, want %+v", c.Operators, want)
	}

	t.Setenv("OPERATORS", "Carol, Dave=3")
	c.readEnvVars()

	want = []Operator{{Name: "Carol"}, {Name: "Dave", Level: 3}}

	if !reflect.DeepEqual(c.Operators, want) {
		t.Fatalf("OPERATORS parsed as %+v, want %+v", c.Operators, want)
	}
}

// Settings missing from older files keep their vanilla defaults.
func TestDefaults(t *testing.T) {
	file := filepath.Join(t.TempDir(), "config.yml")

	if err := os.WriteFile(file, []byte("port: 25566\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	c := New()

	if err := c.ReadFile(file); err != nil {
		t.Fatal(err)
	}

	if c.Port != 25566 || c.Difficulty != "easy" || c.SpawnProtection != 16 || c.OpPermissionLevel != 4 ||
		c.MaxTickTime != 60000 || c.Query.Port != 25565 || c.Rcon.Port != 25575 || !c.Rcon.BroadcastToOps || !c.BroadcastConsoleToOps {
		t.Fatalf("unexpected settings %+v", c)
	}
}

func TestPersist(t *testing.T) {
	file := filepath.Join(t.TempDir(), "config.yml")
	data := "# Server settings\ndifficulty: easy # how hard the game is\nworld:\n  difficulty: nested\n"

	if err := os.WriteFile(file, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}

	c := New()

	if err := c.ReadFile(file); err != nil {
		t.Fatal(err)
	}

	if err := c.Persist("difficulty", "hard"); err != nil {
		t.Fatal(err)
	}

	if err := c.Persist("player_idle_timeout", "5"); err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(file)

	if err != nil {
		t.Fatal(err)
	}

	want := "# Server settings\ndifficulty: hard # how hard the game is\nworld:\n  difficulty: nested\nplayer_idle_timeout: 5\n"

	if string(got) != want {
		t.Fatalf("file became %q, want %q", got, want)
	}

	if info, err := os.Stat(file); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("file mode changed to %v (%v)", info.Mode(), err)
	}

	// A configuration that wasn't read from a file has nothing to update.
	if err := New().Persist("difficulty", "hard"); err != nil {
		t.Fatal(err)
	}
}

func TestReportDetailsAndVelocityFromEnvironment(t *testing.T) {
	t.Setenv("REPORT_DETAILS", "Server=Lobby, Contact=admin@example.com")
	t.Setenv("VELOCITY_ENABLED", "true")
	t.Setenv("VELOCITY_SECRET", "s3cret")

	c := New()
	c.readEnvVars()

	want := map[string]string{"Server": "Lobby", "Contact": "admin@example.com"}

	if !reflect.DeepEqual(c.ReportDetails, want) || !c.Velocity.Enabled || c.Velocity.Secret != "s3cret" {
		t.Fatalf("read report details %v and velocity %+v", c.ReportDetails, c.Velocity)
	}
}

// Lists like the ban lists are kept beside the configuration file.
func TestFilePath(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "config.yml")

	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	c := New()

	if got := c.FilePath("whitelist.json"); got != "" {
		t.Fatalf("a configuration without a file put the whitelist at %q", got)
	}

	if err := c.ReadFile(file); err != nil {
		t.Fatal(err)
	}

	if got, want := c.FilePath("whitelist.json"), filepath.Join(dir, "whitelist.json"); got != want {
		t.Fatalf("whitelist at %q, want %q", got, want)
	}
}
