package ante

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

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/regularfile"
)

// goneFolder is the folder session id was saved in when that folder is no
// longer there (a removed worktree): Ante refuses to resume such a
// session ("session cwd does not exist"), so it can't fork it either
// (docs/facts/ante.md's Moving a session).
func (b *bridge) goneFolder(id string) (string, bool) {
	root, err := os.OpenRoot(filepath.Join(b.home, "sessions"))
	if err != nil {
		return "", false
	}
	defer root.Close() //nolint:errcheck // only read
	_, dir, _, err := readSessionMeta(root, id)
	if err != nil {
		return "", false
	}
	_, err = os.Stat(dir)
	return dir, errors.Is(err, fs.ErrNotExist)
}

// moveGone moves session from, whose folder is gone, into folder cwd: as
// Ante can't resume it to fork it, the bridge copies it as Ante's fork
// does (copySession), its "dir" cwd, and opens the copy there. The copy
// must open in cwd with every turn it was copied with, or it is removed
// and the move fails; the original is only read.
func (b *bridge) moveGone(ctx context.Context, from acp.SessionID, cwd string) (*acp.ForkSessionResponse, error) {
	id := acp.SessionID("ses_" + ulid())
	turns, err := b.copySession(string(from), string(id), cwd)
	if err != nil {
		return nil, fmt.Errorf("couldn't copy the session to %s: %w", cwd, err)
	}
	s, opts, err := b.open(ctx, cwd, resume(id), fresh)
	if err != nil {
		_ = b.delete(id)
		return nil, err
	}
	s.mu.Lock()
	got := len(s.turns)
	s.mu.Unlock()
	switch {
	case moving(s.cwd, cwd):
		_ = b.delete(id)
		return nil, fmt.Errorf("Ante opened the moved session in %s, not %s, so nothing was moved", s.cwd, cwd)
	case got != turns:
		_ = b.delete(id)
		return nil, fmt.Errorf("Ante opened the moved session with %d of its %d turns, so nothing was moved", got, turns)
	}
	return &acp.ForkSessionResponse{SessionID: id, ConfigOptions: opts}, nil
}

// copySession copies session from as session to, run in folder cwd, as
// Ante 0.4.1's fork copies one: dialog.json byte for byte, events.jsonl
// without its SessionEnd events (they name the session they ended), and
// meta.json with its "id", "dir" and "forked_from" set, its other keys as
// Ante wrote them; not its subagents' logs. It returns the turns the copy
// holds. Everything is read and written inside an os.Root of the sessions
// folder, never through a link, each file with its own mode; the copy is
// made in a folder of its own, removed on failure, and renamed to its id
// whole, so Ante never lists half of one.
func (b *bridge) copySession(from, to, cwd string) (int, error) {
	if !isSessionID(from) || !isSessionID(to) {
		return 0, fmt.Errorf("%q or %q isn't one of Ante's sessions", from, to)
	}
	if !filepath.IsAbs(cwd) {
		return 0, fmt.Errorf("folder %q isn't an absolute path", cwd)
	}
	root, err := os.OpenRoot(filepath.Join(b.home, "sessions"))
	if err != nil {
		return 0, err
	}
	defer root.Close() //nolint:errcheck // each file has synced
	m, _, metaInfo, err := readSessionMeta(root, from)
	if err != nil {
		return 0, err
	}
	m["id"], _ = json.Marshal(to)
	m["dir"], _ = json.Marshal(cwd)
	m["forked_from"], _ = json.Marshal(from)
	meta, err := metaJSON(m)
	if err != nil {
		return 0, err
	}
	dirInfo, err := root.Lstat(from)
	if err != nil {
		return 0, err
	}
	tmp := ".nushi-move-" + to
	if err := root.Mkdir(tmp, dirInfo.Mode().Perm()); err != nil {
		return 0, err
	}
	turns, err := fillCopy(root, from, tmp, meta, metaInfo.Mode().Perm())
	if err == nil {
		err = root.Rename(tmp, to)
	}
	if err != nil {
		_ = root.RemoveAll(tmp)
		return 0, err
	}
	return turns, nil
}

// fillCopy writes the copy of session folder from into folder tmp: its
// dialog.json and events.jsonl (copyEvents), then meta (of mode mode).
// It returns the turns the copy holds.
func fillCopy(root *os.Root, from, tmp string, meta []byte, mode os.FileMode) (turns int, err error) {
	if err := copyFile(root, from, tmp, "dialog.json", func(r *bufio.Reader, w io.Writer) error {
		_, err := io.Copy(w, r)
		return err
	}); err != nil {
		return 0, err
	}
	if err := copyFile(root, from, tmp, "events.jsonl", func(r *bufio.Reader, w io.Writer) (err error) {
		turns, err = copyEvents(r, w)
		return err
	}); err != nil {
		return 0, err
	}
	return turns, writeNew(root, filepath.Join(tmp, "meta.json"), mode, func(w io.Writer) error {
		_, err := w.Write(meta)
		return err
	})
}

// copyFile copies file name of session folder from into folder to, with
// its mode, through write; never through a link.
func copyFile(root *os.Root, from, to, name string, write func(*bufio.Reader, io.Writer) error) error {
	f, fi, err := regularfile.OpenIn(root, filepath.Join(from, name), false)
	if err != nil {
		return err
	}
	defer f.Close() //nolint:errcheck // only read
	return writeNew(root, filepath.Join(to, name), fi.Mode().Perm(), func(w io.Writer) error {
		return write(bufio.NewReader(f), w)
	})
}

// writeNew writes a new file name with mode through write, synced.
func writeNew(root *os.Root, name string, mode os.FileMode, write func(io.Writer) error) error {
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	w := bufio.NewWriter(f)
	err = write(w)
	if err == nil {
		err = w.Flush()
	}
	if err == nil {
		err = f.Sync()
	}
	return errors.Join(err, f.Close())
}

// copyEvents copies an events.jsonl, each line as it is but those of a
// SessionEnd event, and counts its turns (TurnStart events, which a
// resume replays as the session's turns).
func copyEvents(r *bufio.Reader, w io.Writer) (turns int, err error) {
	for {
		line, err := r.ReadBytes('\n')
		if len(line) > 0 {
			ev, _ := readEvent(line) // a line it can't read is copied as it is
			if ev.Name == "TurnStart" {
				turns++
			}
			if ev.Name != "SessionEnd" {
				if _, werr := w.Write(line); werr != nil {
					return 0, werr
				}
			}
		}
		if errors.Is(err, io.EOF) {
			return turns, nil
		}
		if err != nil {
			return 0, err
		}
	}
}
