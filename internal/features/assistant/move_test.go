package assistant

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// seedTime is when the seeded home's files were last changed.
var seedTime = time.Date(2026, 11, 3, 8, 30, 0, 0, time.UTC)

// seedHome writes a home of invented content at dir, as beta 2 left one:
// the starters, a day file, a note, a schedule, the MCP configs of the
// servers added for the assistant alone (0600), and a link inside it.
func seedHome(t *testing.T, dir string) {
	t.Helper()
	files := map[string]string{
		"SOUL.md":            "# About me\n\nI grow tomatoes on a balcony.\n",
		"MEMORY.md":          "# Memory\n\n- The watering can leaks.\n",
		"TODO.md":            "# To do\n\n- [ ] Buy twine\n\n## Done\n",
		"AGENTS.md":          "# Instructions\n",
		"CLAUDE.md":          "@AGENTS.md\n",
		"chat/2026-12-13.md": "## 09:00 You\n\nShould the seedlings go out today?\n\n",
		"schedules/dream.md": defaultDream,
		"memory/balcony.md":  "Pots 1 to 6 face south.\n",
		".mcp.json":          `{"mcpServers":{"weather":{"command":"wx"}}}`,
		".pig/mcp.json":      "{}\n",
	}
	for name, text := range files {
		testcheck.Write(t, filepath.Join(dir, name), text)
		testcheck.NoErr(t, os.Chtimes(filepath.Join(dir, name), seedTime, seedTime))
	}
	testcheck.NoErr(t, os.Chmod(filepath.Join(dir, "memory", "balcony.md"), 0o640))
	if linksLeftBehind {
		testcheck.NoErr(t, os.Symlink(filepath.Join("chat", "2026-12-13.md"), filepath.Join(dir, "latest.md")))
	}
}

// treeOf describes the home at dir, one line an entry: its path, kind,
// permission bits, and a file's size, content hash and time, or a link's
// target. AGENTS.md and the rules files are left out: the move writes
// them again for the chat's fresh session.
func treeOf(t *testing.T, dir string) string {
	t.Helper()
	var lines []string
	testcheck.NoErr(t, filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		if rel == "." || rel == agentsFile {
			return nil
		}
		if rel == rulesDir || strings.HasPrefix(filepath.ToSlash(rel), rulesDir+"/") {
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		line := fmt.Sprintf("%s %v", filepath.ToSlash(rel), fi.Mode())
		switch {
		case fi.Mode()&fs.ModeSymlink != 0:
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			line += " -> " + target
		case fi.Mode().IsRegular():
			data, err := os.ReadFile(path) //nolint:gosec // the test's own temp tree
			if err != nil {
				return err
			}
			line += fmt.Sprintf(" %d %x %s", fi.Size(), sha256.Sum256(data), fi.ModTime().UTC().Format(time.RFC3339))
		}
		lines = append(lines, line)
		return nil
	}))
	return strings.Join(lines, "\n")
}

// moveRig is a beta 2 data folder with a home at O, the assistant on in
// its chat, and a user's home folder with no ~/.nushi: services on it
// are daemon starts.
type moveRig struct {
	data, user string
	o, n, p    string
	chats      *fakeChats
	git        *fakeGit
	clock      *clock
	// last is the last start's service, closed at the next start, as a
	// daemon's end lets go of ~/.nushi's lock.
	last *Service
}

func newMoveRig(t *testing.T) *moveRig {
	t.Helper()
	data, user := t.TempDir(), t.TempDir()
	r := &moveRig{data: data, user: user, o: filepath.Join(data, "assistant", homeDir), p: filepath.Join(user, nushiDir),
		n: HomeFolder(data, user, false), git: &fakeGit{}, clock: &clock{t: time.Date(2026, 12, 14, 9, 0, 0, 0, zone)}}
	r.chats = &fakeChats{nextID: "chat-a1", folder: r.o, session: "s0"}
	seedHome(t, r.o)
	testcheck.NoErr(t, writeState(filepath.Join(data, "assistant", stateFile), state{On: true, Chat: "chat-a1", Agent: "claude", Written: fromStart}))
	return r
}

// service is a daemon's start on the rig, with hooks.
func (r *moveRig) service(t *testing.T, hooks moveHooks) *Service {
	t.Helper()
	s, err := New(Deps{Dir: filepath.Join(r.data, "assistant"), Home: r.n, DataPath: r.data, Chats: r.chats, Git: r.git,
		Now: r.clock.now, Zone: func() *time.Location { return zone }})
	testcheck.NoErr(t, err)
	s.hooks = hooks
	t.Cleanup(s.Close)
	if r.last != nil {
		r.last.Close()
	}
	r.last = s
	return s
}

// moved is a start that moves the home, failing the test on an error.
func (r *moveRig) moved(t *testing.T, hooks moveHooks) *Service {
	t.Helper()
	s := r.service(t, hooks)
	testcheck.NoErr(t, s.MoveHome(t.Context()))
	return s
}

// lines are the chat's notices of the home that hold text.
func (r *moveRig) lines(text string) int {
	r.chats.mu.Lock()
	defer r.chats.mu.Unlock()
	n := 0
	for _, l := range r.chats.notices {
		if strings.Contains(l, text) {
			n++
		}
	}
	return n
}

// journal is the move's journal as it stands.
func (r *moveRig) journal(t *testing.T) moveState {
	t.Helper()
	ms, err := readMove(filepath.Join(r.data, "assistant", moveFile))
	testcheck.NoErr(t, err)
	return ms
}

// crossVolume renames as across two volumes: O to N fails as EXDEV.
func (r *moveRig) crossVolume(from, to string) error {
	if from == r.o && to == r.n {
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: syscall.EXDEV}
	}
	return os.Rename(from, to)
}

// isMoved checks the home is whole at N as it was at O (want), O left
// as a link to N, nothing of the move left over, the record at N with
// its session in Earlier, and the line said once.
func (r *moveRig) isMoved(t *testing.T, s *Service, want string) {
	t.Helper()
	if got := treeOf(t, r.n); got != want {
		t.Fatalf("the home at N:\n%s\nwant:\n%s", got, want)
	}
	if s.homePath() != r.n || s.held() {
		t.Errorf("the home in effect: %q, held %v", s.homePath(), s.held())
	}
	if linksLeftBehind && !linksTo(r.o, r.n) {
		t.Error("O isn't a link to N")
	}
	for _, left := range []string{r.o + asideSuffix, filepath.Join(r.p, partialHome)} {
		if exists(left) {
			t.Errorf("%s is left", left)
		}
	}
	if ms := r.journal(t); ms.Move != nil || ms.Moved != nil {
		t.Errorf("the journal: %+v", ms)
	}
	rec, _ := r.chats.Session("chat-a1")
	if rec.Folder != r.n || rec.SessionID != "" || !slices.Equal(rec.Earlier, []model.AgentSession{{ID: "s0", Folder: r.o}}) {
		t.Errorf("the record: %+v", rec)
	}
	if n := r.lines("moved to ~/.nushi/assistant"); n != 1 {
		t.Errorf("the line was said %d times: %q", n, r.chats.notices)
	}
	if _, err := os.Lstat(filepath.Join(r.n, agentsFile)); err != nil {
		t.Errorf("AGENTS.md: %v", err)
	}
}

// faultAt is a fault hook that crashes at its nth step, and says whether
// it did.
func faultAt(n int) (func(string) error, *bool) {
	hit, i := new(bool), 0
	return func(string) error {
		i++
		if i == n {
			*hit = true
			return errors.New("crash")
		}
		return nil
	}, hit
}
