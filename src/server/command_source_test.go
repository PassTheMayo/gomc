package server

import (
	"sync"
	"testing"

	"main/src/command"
	"main/src/text"
)

// waitJoined waits until players have finished joining, as commands that
// name players only find those: clients get the login packet first.
func waitJoined(t *testing.T, srv *Server, names ...string) {
	t.Helper()

	waitUntil(t, func() bool {
		for _, name := range names {
			if srv.playerByName(name) == nil {
				return false
			}
		}

		return true
	})
}

// recordingSource runs commands like the console, keeping what they reply.
type recordingSource struct {
	mu      sync.Mutex
	replies []text.Component
}

func (r *recordingSource) Name() text.Component { return text.Text("Server") }
func (r *recordingSource) PermissionLevel() int { return command.LevelOwners }
func (r *recordingSource) AcceptsSuccess() bool { return true }
func (r *recordingSource) InformsAdmins() bool  { return false }

func (r *recordingSource) Reply(msg text.Component) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.replies = append(r.replies, msg)
}

// run runs a command and returns its replies.
func (r *recordingSource) run(srv *Server, line string) []text.Component {
	r.mu.Lock()
	r.replies = nil
	r.mu.Unlock()

	srv.commands.Execute(r, line)

	r.mu.Lock()
	defer r.mu.Unlock()

	return r.replies
}

// expect runs a command and fails unless its first reply is the message with
// a translation key.
func (r *recordingSource) expect(t *testing.T, srv *Server, line, key string) []text.Component {
	t.Helper()

	replies := r.run(srv, line)

	if len(replies) == 0 || replies[0].Translate != key {
		t.Fatalf("/%s replied %+v, want %s", line, replies, key)
	}

	return replies
}
