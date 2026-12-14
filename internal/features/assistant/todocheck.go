package assistant

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"

	"github.com/afrase/nushi/internal/model"
)

// The To do page lists the list again on TodoChanged, which Nushi's own
// writes send at once, and the checks send when the file changed
// otherwise (the agent, an editor) or the day turned at 04:00, which
// moves items between groups.

func init() { //nolint:gochecknoinits // adds the list's check to the home's checks through onCheck, the seam assistant.go keeps for it
	onCheck = append(onCheck, func(ctx context.Context, s *Service) { s.checkTodo(ctx) })
}

// checkTodo picks the day's three when the day has none, then publishes
// TodoChanged once when TODO.md changed since it was last seen, or the
// day turned. It runs at each tick and each turn's end of the
// assistant's chat, while it is on.
func (s *Service) checkTodo(_ context.Context) {
	day := s.todoDay()
	s.todo.mu.Lock()
	turned := s.todo.day != "" && s.todo.day != day
	s.todo.day = day
	s.todo.mu.Unlock()
	if s.pickToday() {
		return // the pick told of itself, and so of the day
	}
	if s.todoMoved() || turned {
		s.publish(model.Event{TodoChanged: true})
	}
}

// todoMoved says TODO.md holds other bytes than when last seen. Its size
// and change time are looked at each time; it is read and hashed only
// when they moved. The first look only keeps what it sees.
func (s *Service) todoMoved() bool {
	s.homeMu.Lock()
	defer s.homeMu.Unlock()
	root, err := s.openHome()
	if err != nil {
		return false
	}
	defer root.Close() //nolint:errcheck // read-only
	var now todoSeen
	switch fi, err := root.Stat(todoFile); {
	case errors.Is(err, fs.ErrNotExist):
		now.hash = todoVersion(nil)
	case err != nil:
		slog.Debug("the assistant's TODO.md wasn't looked at", "err", err)
		return false
	default:
		now.size, now.mtime = fi.Size(), fi.ModTime()
	}
	s.todo.mu.Lock()
	was := s.todo.seen
	s.todo.mu.Unlock()
	if was.hash != "" && now.size == was.size && now.mtime.Equal(was.mtime) {
		return false
	}
	if now.hash == "" {
		data, err := s.readHome(todoFile)
		if err != nil {
			return false
		}
		now.hash = todoVersion(data)
	}
	s.todo.mu.Lock()
	s.todo.seen = now
	s.todo.mu.Unlock()
	return was.hash != "" && now.hash != was.hash
}

// sawTodoLocked keeps data as TODO.md seen, just written by Nushi, so
// the next check doesn't tell of it again. Under the home lock.
func (s *Service) sawTodoLocked(data []byte) {
	now := todoSeen{hash: todoVersion(data)}
	if root, err := s.openHome(); err == nil {
		if fi, err := root.Stat(todoFile); err == nil {
			now.size, now.mtime = fi.Size(), fi.ModTime()
		}
		_ = root.Close() // read-only
	}
	s.todo.mu.Lock()
	s.todo.seen = now
	s.todo.mu.Unlock()
}
