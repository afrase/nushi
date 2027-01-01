package antetest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// A reader finds meta.json whole however often it's saved, as with the real
// Ante: the bridge's list skips a file it can't parse, and a session it
// reads half way through a save would leave its list.
func TestMetaIsSavedWhole(t *testing.T) {
	st, s := &Store{Home: t.TempDir()}, &saved{cwd: "/work"}
	const id = "ses_x"
	st.save(id, s)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 30 {
			st.save(id, s)
		}
	}()
	for {
		select {
		case <-done:
			return
		default:
		}
		raw, err := os.ReadFile(filepath.Join(st.Home, "sessions", id, "meta.json"))
		testcheck.NoErr(t, err)
		if !json.Valid(raw) {
			t.Fatalf("meta.json read as %q", raw)
		}
	}
}

// The client can start another turn as soon as it sees TurnEnd. Its
// replay must already include the end of the previous turn.
func TestTurnEndIsLoggedBeforeItReachesTheClient(t *testing.T) {
	s := &saved{}
	h := &Host{store: &Store{}, s: s, w: writerFunc(func(b []byte) (int, error) {
		if len(s.log) != 1 || s.log[0]+"\n" != string(b) {
			t.Errorf("client received %s with replay log %q", b, s.log)
		}
		return len(b), nil
	})}
	h.emit("op_x", map[string]any{"TurnEnd": map[string]any{"turn_id": "op_x"}}, true)
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(b []byte) (int, error) { return f(b) }
