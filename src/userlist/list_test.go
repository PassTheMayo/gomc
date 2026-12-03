package userlist

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"main/src/uuid"
)

// A file written by vanilla reads like vanilla reads it: entries without a
// UUID and name are skipped and missing details are filled in.
func TestReadVanillaFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "banned-players.json")
	data := `[
  {
    "uuid": "b50ad385-829d-3141-a216-7e7d7539ba7f",
    "name": "Notch",
    "created": "2024-05-01 12:00:00 +0200",
    "source": "Server",
    "expires": "forever",
    "reason": "Griefing"
  },
  {"uuid": "not a uuid", "name": "Broken"},
  {"name": "NoUUID"},
  {"uuid": "069a79f444e94726a5befca90e38aaf5", "name": "jeb_", "created": "yesterday"}
]`

	if err := os.WriteFile(file, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}

	l, err := Open[UserBan](file)

	if err != nil {
		t.Fatal(err)
	}

	entries := l.Entries()

	if len(entries) != 2 {
		t.Fatalf("read %d entries, want 2: %+v", len(entries), entries)
	}

	notch := entries[0]
	created := time.Date(2024, 5, 1, 10, 0, 0, 0, time.UTC)

	if notch.Name != "Notch" || notch.Source != "Server" || notch.Reason != "Griefing" || !notch.Created.Equal(created) || !notch.Expires.IsZero() {
		t.Fatalf("unexpected entry %+v", notch)
	}

	if jeb := entries[1]; jeb.Source != unknownSource || jeb.Created.IsZero() || jeb.ReasonMessage().Translate != "multiplayer.disconnect.banned.reason.default" {
		t.Fatalf("missing details weren't filled in: %+v", jeb)
	}
}

// Lists are saved in vanilla's format, which vanilla servers read back.
func TestSaveFormat(t *testing.T) {
	file := filepath.Join(t.TempDir(), "whitelist.json")
	l, err := Open[WhitelistEntry](file)

	if err != nil {
		t.Fatal(err)
	}

	if data, _ := os.ReadFile(file); string(data) != "[]" {
		t.Fatalf("a new list was saved as %q", data)
	}

	id, _ := uuid.Parse("b50ad385829d3141a2167e7d7539ba7f")

	if err = l.Add(WhitelistEntry{UUID: id, Name: "Notch"}); err != nil {
		t.Fatal(err)
	}

	want := "[\n  {\n    \"uuid\": \"b50ad385-829d-3141-a216-7e7d7539ba7f\",\n    \"name\": \"Notch\"\n  }\n]"

	if data, _ := os.ReadFile(file); string(data) != want {
		t.Fatalf("saved as %q, want %q", data, want)
	}

	ban := IPBan{IP: "127.0.0.1", Ban: Ban{Created: Time{time.Date(2024, 5, 1, 12, 0, 0, 0, time.Local)}, Source: "Alice"}}
	bans, err := Open[IPBan](filepath.Join(t.TempDir(), "banned-ips.json"))

	if err != nil {
		t.Fatal(err)
	}

	if err = bans.Add(ban); err != nil {
		t.Fatal(err)
	}

	data, _ := os.ReadFile(bans.file)
	want = "[\n  {\n    \"ip\": \"127.0.0.1\",\n    \"created\": \"2024-05-01 12:00:00 " + ban.Created.Format("-0700") +
		"\",\n    \"source\": \"Alice\",\n    \"expires\": \"forever\"\n  }\n]"

	if string(data) != want {
		t.Fatalf("saved as %q, want %q", data, want)
	}
}

func TestExpiryAndRemoval(t *testing.T) {
	l, err := Open[IPBan]("")

	if err != nil {
		t.Fatal(err)
	}

	expired := IPBan{IP: "10.0.0.1", Ban: NewBan("Server", "")}
	expired.Expires = Time{time.Now().Add(-time.Minute)}

	for _, b := range []IPBan{expired, {IP: "10.0.0.2", Ban: NewBan("Server", "spam")}} {
		if err = l.Add(b); err != nil {
			t.Fatal(err)
		}
	}

	if !l.Contains("10.0.0.1") {
		t.Fatal("an expired ban is gone before anything looked it up")
	}

	if _, ok := l.Get("10.0.0.1"); ok {
		t.Fatal("an expired ban still applies")
	}

	if b, ok := l.Get("10.0.0.2"); !ok || b.Reason != "spam" {
		t.Fatalf("lost a ban: %+v", b)
	}

	if removed, err := l.Remove("10.0.0.2"); !removed || err != nil || len(l.Entries()) != 0 {
		t.Fatalf("Remove = %v, %v, left %+v", removed, err, l.Entries())
	}

	if removed, _ := l.Remove("10.0.0.2"); removed {
		t.Fatal("removed a ban twice")
	}
}

// Reloading keeps the list when its file is missing or broken.
func TestReload(t *testing.T) {
	file := filepath.Join(t.TempDir(), "whitelist.json")
	l, err := Open[WhitelistEntry](file)

	if err != nil {
		t.Fatal(err)
	}

	if err = l.Add(WhitelistEntry{UUID: uuid.New(), Name: "Alice"}); err != nil {
		t.Fatal(err)
	}

	if err = os.WriteFile(file, []byte("[{"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err = l.Reload(); err == nil || len(l.Entries()) != 1 {
		t.Fatalf("reloading a broken file gave %v and left %+v", err, l.Entries())
	}

	if err = os.WriteFile(file, []byte(`[{"uuid": "069a79f444e94726a5befca90e38aaf5", "name": "jeb_"}]`), 0o644); err != nil {
		t.Fatal(err)
	}

	if err = l.Reload(); err != nil || len(l.Entries()) != 1 || l.Entries()[0].Name != "jeb_" {
		t.Fatalf("reload gave %v and %+v", err, l.Entries())
	}

	if err = os.Remove(file); err != nil {
		t.Fatal(err)
	}

	if err = l.Reload(); err != nil || len(l.Entries()) != 1 {
		t.Fatalf("reloading a missing file gave %v and left %+v", err, l.Entries())
	}

	// A broken file stops the server from starting rather than being
	// overwritten.
	if err = os.WriteFile(file, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err = Open[WhitelistEntry](file); err == nil {
		t.Fatal("opened a broken list")
	}
}
