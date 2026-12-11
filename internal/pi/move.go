package pi

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/realpath"
)

// move forks the session in file into folder cwd, another than its own
// (a chat moved, ADR 0014): pi started there with `--fork <file>` copies
// every entry under a new id, its header naming cwd, and holds the copy;
// the original is left as it was (docs/facts/pi.md). It takes the whole
// session, never a fork at a message. The copy must hold the entry that
// was last when the move began, and be in cwd: else it is removed and the
// move fails, the chat staying where it was. pi writes the copy before it
// answers anything, so a pi that ends or hangs then (the new folder's
// extensions failing at start) leaves one too, which is removed as well.
func (b *bridge) move(ctx context.Context, file, cwd, after string) (*acp.ForkSessionResponse, error) {
	if after != "" {
		return nil, errors.New("a fork into another folder takes the whole session")
	}
	if !filepath.IsAbs(file) { // never a flag to pi
		return nil, fmt.Errorf("session file %q isn't an absolute path", file)
	}
	last, err := lastEntry(file)
	if err != nil {
		return nil, err
	}
	before := b.dirs.files()
	p, err := startProc(b.spawn, b.log, cwd, "--fork", file)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, openTimeout)
	defer cancel()
	s, opts, err := func() (*session, []acp.SessionConfigOption, error) {
		var st state
		if err := p.call(ctx, getState, &st); err != nil {
			return nil, nil, err
		}
		if err := copied(st, file, cwd, last); err != nil {
			return nil, nil, err
		}
		return b.start(ctx, p, cwd, fresh)
	}()
	if err != nil {
		p.abandon()
		b.dirs.dropCopies(file, before)
		return nil, err
	}
	return &acp.ForkSessionResponse{SessionID: acp.SessionID(s.id), ConfigOptions: opts}, nil
}

// copied checks the session pi forked from source: its file says it is
// that session, in folder cwd, and holds the entry last.
func copied(st state, source, cwd, last string) error {
	h, ok := read(st.SessionFile)
	switch {
	case !ok || h.ID != st.SessionID || sameFile(st.SessionFile, source):
		return fmt.Errorf("the agent didn't copy the session (%s)", st.SessionFile)
	case realpath.Of(h.Cwd) != realpath.Of(cwd):
		return fmt.Errorf("the agent copied the session into %s, not %s", h.Cwd, cwd)
	}
	if !holds(st.SessionFile, last) {
		return errors.New("the session changed while it was copied; try again")
	}
	return nil
}

// files are the paths of the session files in the sessions folder now,
// by name alone: what a move's pi writes is the one not among them.
func (d Dirs) files() map[string]bool {
	out := map[string]bool{}
	_ = filepath.WalkDir(d.Sessions, func(path string, _ fs.DirEntry, err error) error {
		if err == nil && strings.HasSuffix(path, ".jsonl") {
			out[path] = true
		}
		return nil // what can't be read isn't a copy to look for
	})
	return out
}

// dropCopies removes what a move that failed copied of source: a session
// file in the sessions folder that wasn't among before and names source
// as its parent, as the same file whatever its spelling. Never source
// itself, and nothing outside the sessions folder. A copy left would be
// one more fork in Pi's /resume, never the chat's.
func (d Dirs) dropCopies(source string, before map[string]bool) {
	for path := range d.files() {
		if before[path] || sameFile(path, source) {
			continue
		}
		if h, ok := read(path); ok && h.Parent != "" && sameFile(h.Parent, source) {
			_ = os.Remove(path)
		}
	}
}

// sameFile says whether a and b are one file, by either spelling (a
// link to the agent's folder, macOS's /tmp): no when either can't be
// looked at.
func sameFile(a, b string) bool {
	if a == b {
		return true
	}
	fa, err := os.Stat(a)
	if err != nil {
		return false
	}
	fb, err := os.Stat(b)
	return err == nil && os.SameFile(fa, fb)
}

// lastEntry is the id of the last entry of a session's file that reads,
// as Pi reads it: a line that isn't JSON (a last line torn as it was
// written) is passed over.
func lastEntry(file string) (string, error) {
	last := ""
	err := entries(file, func(id string) bool { last = id; return true })
	if err == nil && last == "" {
		err = fmt.Errorf("the session in %s has no entries", file)
	}
	return last, err
}

// holds says whether a session's file has the entry id.
func holds(file, id string) bool {
	found := false
	_ = entries(file, func(e string) bool { found = e == id; return !found })
	return found
}

// entries calls each with the id of each entry of a session's file, in
// order, until it answers false.
func entries(file string, each func(id string) bool) error {
	f, err := os.Open(file) //nolint:gosec // a session file found in Pi's sessions folder, read only
	if err != nil {
		return err
	}
	defer f.Close() //nolint:errcheck // read-only
	r := bufio.NewReader(f)
	for {
		line, err := r.ReadBytes('\n')
		var e struct {
			Type string `json:"type"`
			ID   string `json:"id"`
		}
		if json.Unmarshal(line, &e) == nil && e.Type != "session" && e.ID != "" && !each(e.ID) {
			return nil
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}
