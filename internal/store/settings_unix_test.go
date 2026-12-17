//go:build unix

package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/testcheck"
	"github.com/afrase/nushi/internal/usersettings"
)

// state is how one of the move's three files is found: fine, missing,
// unreadable (mode 000), damaged (cut short) or empty.
type state int

const (
	fine state = iota
	missing
	unreadable
	damaged
	empty
)

func (s state) String() string {
	return [...]string{"fine", "missing", "unreadable", "damaged", "empty"}[s]
}

// The matrix's files, fine (invented values): the stable release's
// settings.json, changed since the settings file last copied into it; the
// move's mark; the user's settings file.
const (
	matrixOld  = `{"sleepAfterMinutes": 60, "debugLog": true, "transcriptDays": 7}`
	matrixMark = `{"movedTo": "User/settings.json"}`
	matrixUser = "{\n  // mine\n  \"chats.sleepAfterMinutes\": 15,\n  \"history.keepTranscripts\": false,\n  \"vim.enable\": true\n}\n"
)

// mineInUser is matrixUser's values; added is what the move may add to
// the file, the old file's changed values: never a default.
var (
	mineInUser = map[string]string{"chats.sleepAfterMinutes": "15", "history.keepTranscripts": "false", "vim.enable": "true"}
	added      = map[string]string{"chats.sleepAfterMinutes": "60", "logs.debugLines": "true", "history.deleteCopiesAfterDays": "7"}
)

// put makes path the way st says, from text when fine.
func put(t *testing.T, path, text string, st state) {
	t.Helper()
	switch st {
	case fine:
		testcheck.Write(t, path, text)
	case unreadable:
		testcheck.Write(t, path, text)
		testcheck.NoErr(t, os.Chmod(path, 0))
	case damaged:
		testcheck.Write(t, path, text[:len(text)/2])
	case empty:
		testcheck.Write(t, path, "")
	case missing:
	}
}

// repair makes a file found unreadable, damaged or empty fine again; a
// missing one stays missing.
func repair(t *testing.T, path, text string, st state) {
	t.Helper()
	switch st {
	case unreadable:
		testcheck.NoErr(t, os.Chmod(path, 0o600))
	case damaged, empty:
		testcheck.Write(t, path, text)
	case fine, missing:
	}
}

// snapshot is each file in dir and its User folder: its mode, size,
// time and text.
func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	for _, d := range []string{dir, filepath.Join(dir, "User")} {
		entries, err := os.ReadDir(d)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		testcheck.NoErr(t, err)
		for _, e := range entries {
			fi, err := e.Info()
			testcheck.NoErr(t, err)
			if fi.IsDir() {
				continue
			}
			path := filepath.Join(d, e.Name())
			b, _ := os.ReadFile(path)
			files[path] = fmt.Sprintf("%v %d %v %q", fi.Mode(), fi.Size(), fi.ModTime().UnixNano(), b)
		}
	}
	return files
}

// userValues is the settings file's values, by id as JSON text; false
// when it can't be read or doesn't parse.
func userValues(path string) (map[string]string, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return map[string]string{}, os.IsNotExist(err)
	}
	text := usersettings.Parse(b)
	if text.Broken {
		return nil, false
	}
	values := map[string]string{}
	for id, v := range text.Values {
		values[id] = string(v)
	}
	return values, true
}

// inForce is the daemon's six settings f applies, by id as JSON text.
func inForce(f interface {
	SleepAfter() time.Duration
	DebugLog() bool
	KeepTranscripts() bool
	TranscriptDays() int
	CheckUpdates() bool
	AgentsMessageChats() bool
}) map[string]string {
	j := func(v any) string { b, _ := json.Marshal(v); return string(b) }
	return map[string]string{
		"chats.sleepAfterMinutes":       j(int(f.SleepAfter() / time.Minute)),
		"logs.debugLines":               j(f.DebugLog()),
		"history.keepTranscripts":       j(f.KeepTranscripts()),
		"history.deleteCopiesAfterDays": j(f.TranscriptDays()),
		"updates.checkForUpdates":       j(f.CheckUpdates()),
		"chats.agentsMessageChats":      j(f.AgentsMessageChats()),
	}
}

// withDefaults is values' settings of the daemon's own old file, each
// missing one its default.
func withDefaults(values map[string]string) map[string]string {
	out := map[string]string{}
	for _, s := range usersettings.List() {
		if !s.OwnOld() {
			continue
		}
		out[s.ID] = string(s.Default)
		if v, ok := values[s.ID]; ok {
			out[s.ID] = v
		}
	}
	return out
}

// The old settings.json, the move's mark and User/settings.json, each
// fine, missing, unreadable, damaged or empty, across a start, a restart
// and a start after the bad ones are repaired: a value in the user's file
// is never replaced, by a default or by the old file's older value; the
// move adds only the old file's changed values, only where the file has
// no key, and only when the mark was missing; a broken file is never
// written; a good file's values are the ones in force, and the old file
// gets their copy; a restart, with nothing changed, writes nothing.
func TestTheMoveMatrix(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a file of mode 000")
	}
	states := []state{fine, missing, unreadable, damaged, empty}
	for _, oldSt := range states {
		for _, markSt := range states {
			for _, userSt := range states {
				t.Run(fmt.Sprintf("old %v, mark %v, user %v", oldSt, markSt, userSt), func(t *testing.T) {
					matrixCase(t, oldSt, markSt, userSt)
				})
			}
		}
	}
}

func matrixCase(t *testing.T, oldSt, markSt, userSt state) {
	t.Helper()
	dir := t.TempDir()
	old, mark, user := filepath.Join(dir, "settings.json"), filepath.Join(dir, movedMark), filepath.Join(dir, "User", "settings.json")
	put(t, old, matrixOld, oldSt)
	put(t, mark, matrixMark, markSt)
	put(t, user, matrixUser, userSt)
	t.Cleanup(func() { // TempDir's clean-up can't remove a file of mode 000
		_ = os.Chmod(old, 0o600)
		_ = os.Chmod(mark, 0o600)
		_ = os.Chmod(user, 0o600)
	})
	brokenAtStart := userSt == unreadable || userSt == damaged
	// The move adds only when the mark was missing at the file's first
	// good read and the old file held its values then: at the start, or,
	// the file broken until then, after the repair.
	mayAdd := markSt == missing && (oldSt == fine || brokenAtStart && oldSt != missing)
	hasMine := userSt == fine || userSt == unreadable

	// check is the state after a start that read the file well: the
	// user's values kept, nothing added but the move's, and that only
	// when it may; the file's values in force and in the old file's copy;
	// the move marked.
	check := func(step string, f *usersettings.File, mustAdd, oldReadable bool) {
		t.Helper()
		values, ok := userValues(user)
		if !ok {
			t.Fatalf("%s: the settings file doesn't read", step)
		}
		for id, v := range values {
			if mine, ok := mineInUser[id]; ok && hasMine {
				if v != mine {
					t.Errorf("%s: the user's %s is %s, was %s", step, id, v, mine)
				}
			} else if a, ok := added[id]; !ok || !mayAdd || v != a {
				t.Errorf("%s: %s is %s in the file, never put there by the user or the move", step, id, v)
			}
		}
		for id, v := range mineInUser {
			if hasMine && values[id] != v {
				t.Errorf("%s: the user's %s is gone", step, id)
			}
		}
		for id, v := range added {
			if _, mine := mineInUser[id]; mustAdd && (!hasMine || !mine) && values[id] != v {
				t.Errorf("%s: the move didn't add %s", step, id)
			}
		}
		if got, want := inForce(f), withDefaults(values); !maps.Equal(got, want) {
			t.Errorf("%s: in force %v, the file's %v", step, got, want)
		}
		if got, want := inForce(New(dir)), withDefaults(values); oldReadable && !maps.Equal(got, want) {
			t.Errorf("%s: the old file %v, the file's %v", step, got, want)
		}
		if !marked(New(dir)) {
			t.Errorf("%s: the move isn't marked after a good read", step)
		}
	}

	userDir := filepath.Dir(user)
	before := snapshot(t, userDir)
	f := usersettings.Open(user, New(dir))
	if brokenAtStart {
		if after := snapshot(t, userDir); !maps.Equal(after, before) {
			t.Errorf("start: a broken file was written: %v", after)
		}
		// The old file's values are in force: its changed ones, or none.
		want := withDefaults(nil)
		if oldSt == fine {
			want = withDefaults(added)
		}
		if got := inForce(f); !maps.Equal(got, want) {
			t.Errorf("broken from the start: in force %v, want %v", got, want)
		}
	} else {
		check("start", f, mayAdd, oldSt != unreadable)
	}

	all := snapshot(t, dir)
	f = usersettings.Open(user, New(dir))
	if after := snapshot(t, dir); !maps.Equal(after, all) {
		t.Errorf("a restart wrote: before %v\nafter %v", all, after)
	}
	if !brokenAtStart {
		check("restart", f, mayAdd, oldSt != unreadable)
	}

	repair(t, old, matrixOld, oldSt)
	repair(t, mark, matrixMark, markSt)
	repair(t, user, matrixUser, userSt)
	if userSt == damaged || userSt == empty {
		hasMine = true // repaired: the user's own text again
	}
	f = usersettings.Open(user, New(dir))
	check("repaired", f, mayAdd && userSt != empty, true)
	all = snapshot(t, dir)
	usersettings.Open(user, New(dir))
	if after := snapshot(t, dir); !maps.Equal(after, all) {
		t.Errorf("a start after the repair wrote: before %v\nafter %v", all, after)
	}
}

// A plain start, every file fine and in step, writes nothing.
func TestAPlainStartWritesNothing(t *testing.T) {
	dir := t.TempDir()
	user := filepath.Join(dir, "User", "settings.json")
	testcheck.Write(t, user, matrixUser)
	testcheck.Write(t, filepath.Join(dir, movedMark), matrixMark)
	testcheck.Write(t, filepath.Join(dir, "settings.json"), `{"sleepAfterMinutes": 15, "keepTranscripts": false, "checkUpdates": true}`)
	before := snapshot(t, dir)
	f := usersettings.Open(user, New(dir))
	if after := snapshot(t, dir); !maps.Equal(after, before) {
		t.Errorf("a plain start wrote: before %v\nafter %v", before, after)
	}
	if f.SleepAfter() != 15*time.Minute || f.KeepTranscripts() {
		t.Errorf("in force: %v %v", f.SleepAfter(), f.KeepTranscripts())
	}
}
