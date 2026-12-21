package freehand

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/afrase/nushi/internal/realpath"
	"github.com/afrase/nushi/internal/regularfile"
)

// What a copy of a session takes from its folder, by an allow list
// (docs/facts/freehand.md's Storage): a file a later Freehand adds, which
// may name the session's folder or id, is left out rather than carried
// stale. Left out on purpose: the undo snapshots (snapshots.json,
// snapshots.git; their store is the old folder's), log/harness.log, and
// .state's locks, ACP MCP list and workbench marker. config.json,
// session.json, .state/meta.json and log/journal.jsonl are rewritten
// (sessionCopy).
var (
	copiedFiles = []string{"prompt.md", "messages.json", "transcript.json"}
	copiedState = []string{"transcript.last_good.json"}
	// image-blobs (Freehand 0.1.6): each attached image as it was sent,
	// named by its hash; the transcript names them, and a request without
	// one goes with "image not sent" in its place.
	copiedDirs = []string{"images", "image-blobs", filepath.Join("log", "outputs")}
)

// copySession copies session sid into a new session of Freehand's for
// folder, and returns its id. The copy is made in a folder of its own
// beside sessions (on the same file system, out of Freehand's lists) and
// renamed in whole, session.json written last. The original is only
// read, inside an os.Root of the sessions folder and never through a
// link: a link where a copied file or folder should be fails the copy.
// The copy runs in folder: config.json's workdir is its real path (as
// Freehand keeps it), and moved to another folder than the session's,
// its project_instructions are what Freehand decides there (trustsIn),
// as Freehand decides them once, when a session starts.
func (b *bridge) copySession(sid, folder string) (string, error) {
	home := b.cfg.Home
	if home == "" {
		return "", errors.New("Freehand's home folder isn't known")
	}
	sessions, err := os.OpenRoot(filepath.Join(home, "sessions"))
	if err != nil {
		return "", fmt.Errorf("open Freehand's sessions folder: %w", err)
	}
	defer sessions.Close() //nolint:errcheck // read, and Lstat
	src, err := openDir(sessions, sid)
	if err != nil {
		return "", errors.Join(errNoSession, err)
	}
	defer src.Close() //nolint:errcheck // read only
	id, err := freeSessionID(sessions)
	if err != nil {
		return "", err
	}
	homeRoot, err := os.OpenRoot(home)
	if err != nil {
		return "", err
	}
	defer homeRoot.Close() //nolint:errcheck // the temp folder's
	tmp := ".nushi-fork-" + rand.Text()
	if err := homeRoot.Mkdir(tmp, 0o700); err != nil {
		return "", fmt.Errorf("make the copy's folder: %w", err)
	}
	done := false
	defer func() {
		if !done {
			_ = homeRoot.RemoveAll(tmp)
		}
	}()
	dst, err := homeRoot.OpenRoot(tmp)
	if err != nil {
		return "", err
	}
	c := sessionCopy{src: src, dst: dst, from: sid, to: id, folder: realpath.Of(folder), home: home}
	err = c.make()
	_ = dst.Close() // before the rename, which Windows refuses an open folder
	if err != nil {
		return "", fmt.Errorf("couldn't copy the session: %w", err)
	}
	if err := os.Rename(filepath.Join(home, tmp), filepath.Join(home, "sessions", id)); err != nil {
		return "", fmt.Errorf("couldn't put the copy among Freehand's sessions: %w", err)
	}
	done = true
	return id, nil
}

// errNoSession is a session not there to copy.
var errNoSession = errors.New("Freehand has no such session")

// freeSessionID is a new id in Freehand's own form (a session folder's
// name: the time, then 6 hex digits) that the sessions folder hasn't.
func freeSessionID(sessions *os.Root) (string, error) {
	for range 8 {
		b := make([]byte, 3)
		_, _ = rand.Read(b) // never fails
		id := time.Now().Format("20060102-150405") + "-" + hex.EncodeToString(b)
		if _, err := sessions.Lstat(id); errors.Is(err, fs.ErrNotExist) {
			return id, nil
		}
	}
	return "", errors.New("no free session id")
}

// sessionCopy is a copy of session from (src, its folder) under way into
// dst, as session to, running in folder.
type sessionCopy struct {
	src, dst         *os.Root
	from, to, folder string
	home             string
}

func (c sessionCopy) make() error {
	for _, d := range []string{"log", filepath.Join("log", "outputs"), ".state"} {
		if err := c.dst.Mkdir(d, 0o700); err != nil {
			return err
		}
	}
	for _, f := range copiedFiles {
		if err := copyFile(c.src, f, c.dst, f); err != nil {
			return err
		}
	}
	if err := c.inDir(".state", func(state *os.Root) error {
		for _, f := range copiedState {
			if err := copyFile(state, f, c.dst, filepath.Join(".state", f)); err != nil {
				return err
			}
		}
		return c.meta(state)
	}); err != nil {
		return err
	}
	for _, d := range copiedDirs {
		if err := c.inDir(d, func(dir *os.Root) error { return copyDir(dir, c.dst, d) }); err != nil {
			return err
		}
	}
	if err := c.inDir("log", c.journal); err != nil {
		return err
	}
	if err := c.config(); err != nil {
		return err
	}
	return c.info() // last: Freehand lists a folder with a session.json
}

// inDir calls do with folder name of the session (a path of folders, none
// of them a link), when it has one.
func (c sessionCopy) inDir(name string, do func(*os.Root) error) error {
	dir, err := openPath(c.src, name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer dir.Close() //nolint:errcheck // read only
	return do(dir)
}

// config writes the copy's config.json: the original's, every key kept,
// with workdir the copy's folder, and project_instructions decided there
// when that isn't the original's folder.
func (c sessionCopy) config() error {
	raw, mode, err := readNoLink(c.src, "config.json")
	if err != nil {
		return named("config.json", err)
	}
	var cfg sessionConfig
	if err := json.Unmarshal(raw, &cfg); err != nil || cfg == nil {
		return errors.New("config.json isn't a session's config")
	}
	if realpath.Of(cfg.text("workdir")) != c.folder {
		cfg.set("project_instructions", trustsIn(c.home, c.folder))
	}
	cfg.set("workdir", c.folder)
	out, err := json.MarshalIndent(cfg, "", " ")
	if err != nil {
		return err
	}
	return c.dst.WriteFile("config.json", append(out, '\n'), mode)
}

// infoKeys are the keys of the original's session.json a copy keeps; id,
// cwd, project and created are its own.
var infoKeys = []string{"interactive", "title"}

// info writes the copy's session.json: its id, its folder as cwd (and
// project, when the original had one: null is no project, and none at all
// is an older session's, whose project was its cwd), made now.
func (c sessionCopy) info() error {
	raw, mode, err := readNoLink(c.src, "session.json")
	if err != nil {
		return named("session.json", err)
	}
	var from map[string]json.RawMessage
	if err := json.Unmarshal(raw, &from); err != nil || from == nil {
		return errors.New("session.json isn't a session's")
	}
	info := map[string]json.RawMessage{}
	put := func(k string, v string) { info[k], _ = json.Marshal(v) } // a string
	put("id", c.to)
	put("cwd", c.folder)
	put("created", time.Now().Format("2006-01-02T15:04:05-0700"))
	for _, k := range infoKeys {
		if v, ok := from[k]; ok {
			info[k] = v
		}
	}
	if p, ok := from["project"]; ok {
		info["project"] = json.RawMessage("null")
		if string(bytes.TrimSpace(p)) != "null" {
			put("project", c.folder)
		}
	}
	out, err := json.MarshalIndent(info, "", " ")
	if err != nil {
		return err
	}
	return c.dst.WriteFile("session.json", append(out, '\n'), mode)
}

// meta writes the copy's .state/meta.json, from state (the original's
// .state): the original's, idle and with no finish summary, as
// Freehand's own fork leaves it.
func (c sessionCopy) meta(state *os.Root) error {
	raw, mode, err := readNoLink(state, "meta.json")
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return named(".state/meta.json", err)
	}
	var meta map[string]json.RawMessage
	if err := json.Unmarshal(raw, &meta); err != nil || meta == nil {
		return errors.New(".state/meta.json doesn't read")
	}
	meta["status"], meta["finish_summary"] = json.RawMessage(`"idle"`), json.RawMessage(`null`)
	out, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	return c.dst.WriteFile(filepath.Join(".state", "meta.json"), out, mode)
}

// copyFile copies the regular file name in src, when there is one, to
// dstName in dst, with its mode. A link or anything else there fails it.
func copyFile(src *os.Root, name string, dst *os.Root, dstName string) error {
	f, fi, err := regularfile.OpenIn(src, name, false)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return named(dstName, err)
	}
	defer f.Close() //nolint:errcheck // read only
	out, err := dst.OpenFile(dstName, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fi.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, f); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// named is err, from reading the session's file name, saying which: a
// link or anything but a plain file there, so.
func named(name string, err error) error {
	if errors.Is(err, regularfile.ErrNotRegular) {
		return fmt.Errorf("%s isn't a plain file", filepath.ToSlash(name))
	}
	return fmt.Errorf("%s: %w", filepath.ToSlash(name), err)
}

// copyDir copies the files of dir (a folder of the session) into the
// copy's folder name: its plain files, not its folders. A link there
// fails it.
func copyDir(dir, dst *os.Root, name string) error {
	if err := dst.MkdirAll(name, 0o700); err != nil {
		return err
	}
	d, err := dir.Open(".")
	if err != nil {
		return err
	}
	entries, err := d.ReadDir(-1)
	_ = d.Close()
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if err := copyFile(dir, e.Name(), dst, filepath.Join(name, e.Name())); err != nil {
			return err
		}
	}
	return nil
}

// openPath opens the folder name (a path of folders inside root, each
// checked by openDir) as a root of its own.
func openPath(root *os.Root, name string) (*os.Root, error) {
	dir, err := root.OpenRoot(".")
	if err != nil {
		return nil, err
	}
	for _, part := range splitPath(name) {
		next, err := openDir(dir, part)
		_ = dir.Close()
		if err != nil {
			return nil, err
		}
		dir = next
	}
	return dir, nil
}

// splitPath is name's folders, in order.
func splitPath(name string) []string {
	var parts []string
	for name != "." && name != "" {
		parts = append([]string{filepath.Base(name)}, parts...)
		name = filepath.Dir(name)
	}
	return parts
}

// openDir opens the folder name in root as a root of its own: an error
// when it is a link or not a folder, fs.ErrNotExist's when it isn't
// there.
func openDir(root *os.Root, name string) (*os.Root, error) {
	fi, err := root.Lstat(name)
	switch {
	case err != nil:
		return nil, err
	case fi.Mode()&fs.ModeSymlink != 0:
		return nil, fmt.Errorf("%s is a link", name)
	case !fi.IsDir():
		return nil, fmt.Errorf("%s isn't a folder", name)
	}
	return root.OpenRoot(name)
}
