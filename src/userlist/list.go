// Package userlist keeps vanilla's lists of players and addresses, the ban
// lists and the whitelist, in the JSON files vanilla servers use, so the
// files work with either server.
package userlist

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

// Entry is an entry of a list.
type Entry interface {
	// Key identifies the entry: a player's UUID or an address.
	Key() string

	// Expired reports whether the entry no longer applies at now.
	Expired(now time.Time) bool

	// valid reports whether the entry names what it applies to. Entries that
	// don't are skipped when a file is read, like vanilla.
	valid() bool

	// normalized fills in what a file left out.
	normalized(now time.Time) Entry
}

// List is a list of entries in the order they were added, saved to its file
// after every change. A list without a file is kept in memory only.
type List[E Entry] struct {
	file string

	mu      sync.Mutex
	entries []E
}

// Open reads a list from its file, creating the file when it doesn't exist
// yet, like vanilla does at startup. With an empty file name the list is
// kept in memory.
func Open[E Entry](file string) (*List[E], error) {
	l := &List[E]{file: file}

	if file == "" {
		return l, nil
	}

	entries, err := read[E](file)

	if errors.Is(err, os.ErrNotExist) {
		return l, l.save()
	}

	if err != nil {
		return nil, err
	}

	l.entries = entries

	return l, nil
}

// read reads the entries of a list file, skipping entries that don't name
// what they apply to.
func read[E Entry](file string) ([]E, error) {
	data, err := os.ReadFile(file)

	if err != nil {
		return nil, err
	}

	var raw []json.RawMessage

	if err = json.Unmarshal(data, &raw); err != nil {
		return nil, &os.PathError{Op: "read", Path: file, Err: err}
	}

	now := time.Now()
	var entries []E

	for _, r := range raw {
		var e E

		if json.Unmarshal(r, &e) != nil || !e.valid() {
			continue
		}

		e = e.normalized(now).(E)

		if !slices.ContainsFunc(entries, func(other E) bool { return other.Key() == e.Key() }) {
			entries = append(entries, e)
		}
	}

	return entries, nil
}

// Reload reads the list from its file again, like /whitelist reload. A
// missing file leaves the list as it is, and a broken one is reported
// without changing it.
func (l *List[E]) Reload() error {
	if l.file == "" {
		return nil
	}

	entries, err := read[E](l.file)

	if errors.Is(err, os.ErrNotExist) {
		return nil
	}

	if err != nil {
		return err
	}

	l.mu.Lock()
	l.entries = entries
	l.mu.Unlock()

	return nil
}

// Add adds an entry as the newest, replacing one with the same key, and
// saves the list.
func (l *List[E]) Add(e E) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	if i := l.index(e.Key()); i >= 0 {
		l.entries = slices.Delete(l.entries, i, i+1)
	}

	l.entries = append(l.entries, e)

	return l.save()
}

// Remove removes the entry with a key and saves the list. It reports whether
// there was one.
func (l *List[E]) Remove(key string) (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	i := l.index(key)

	if i < 0 {
		return false, nil
	}

	l.entries = slices.Delete(l.entries, i, i+1)

	return true, l.save()
}

// Get returns the entry with a key, forgetting entries that expired first.
func (l *List[E]) Get(key string) (E, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.removeExpired()

	if i := l.index(key); i >= 0 {
		return l.entries[i], true
	}

	var zero E

	return zero, false
}

// Contains reports whether the list has an entry with a key, expired or not.
func (l *List[E]) Contains(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.index(key) >= 0
}

// Entries returns the entries in the order they were added.
func (l *List[E]) Entries() []E {
	l.mu.Lock()
	defer l.mu.Unlock()

	return slices.Clone(l.entries)
}

func (l *List[E]) index(key string) int {
	return slices.IndexFunc(l.entries, func(e E) bool { return e.Key() == key })
}

// removeExpired forgets expired entries, like vanilla does in memory only:
// the file keeps them until the list changes.
func (l *List[E]) removeExpired() {
	now := time.Now()

	l.entries = slices.DeleteFunc(l.entries, func(e E) bool { return e.Expired(now) })
}

// save writes the list as vanilla's indented JSON, replacing the file
// atomically.
func (l *List[E]) save() error {
	if l.file == "" {
		return nil
	}

	entries := l.entries

	if entries == nil {
		entries = []E{}
	}

	data, err := json.MarshalIndent(entries, "", "  ")

	if err != nil {
		return err
	}

	mode := os.FileMode(0o644)

	if info, err := os.Stat(l.file); err == nil {
		mode = info.Mode().Perm()
	}

	tmp, err := os.CreateTemp(filepath.Dir(l.file), ".userlist-*")

	if err != nil {
		return err
	}

	defer os.Remove(tmp.Name())

	if _, err = tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}

	if err = tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}

	if err = tmp.Close(); err != nil {
		return err
	}

	return os.Rename(tmp.Name(), l.file)
}
