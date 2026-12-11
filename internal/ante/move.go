package ante

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/afrase/nushi/internal/atomicfile"
	"github.com/afrase/nushi/internal/realpath"
	"github.com/afrase/nushi/internal/regularfile"
)

// metaLimit is the most of a session's meta.json read: a few hundred
// bytes as Ante writes it.
const metaLimit = 1 << 20

// moving says a fork asked for in cwd of a session in folder from moves
// it to another folder (a chat moved, ADR 0014): by real path, so a link
// to the same folder, or macOS's /tmp, isn't one.
func moving(from, cwd string) bool {
	return realpath.Of(cwd) != realpath.Of(from)
}

// setDir has the fork Ante saved as id run in folder cwd: Ante's fork
// keeps the source's folder, and a resume runs a session in the folder
// its meta.json's "dir" names, whatever the host's own (docs/facts/ante.md's
// Moving a session). Only "dir" changes, set to cwd as given (as Ante keeps
// a new session's); every other key stays as Ante wrote it. The file is
// read and replaced inside an os.Root of the sessions folder, never
// through a link, and keeps its mode. Nobody has the fork open yet: Ante
// saves a fork without starting it.
func (b *bridge) setDir(id, cwd string) error {
	if !isSessionID(id) {
		return fmt.Errorf("%q isn't one of Ante's sessions", id)
	}
	if !filepath.IsAbs(cwd) {
		return fmt.Errorf("folder %q isn't an absolute path", cwd)
	}
	root, err := os.OpenRoot(filepath.Join(b.home, "sessions"))
	if err != nil {
		return err
	}
	defer root.Close() //nolint:errcheck // the replace has synced
	if fi, err := root.Lstat(id); err != nil || !fi.IsDir() {
		return fmt.Errorf("Ante saved no session %s", id)
	}
	name := filepath.Join(id, "meta.json")
	f, fi, err := regularfile.OpenIn(root, name, false)
	if err != nil {
		return err
	}
	raw, err := regularfile.ReadAll(f, fi, metaLimit)
	_ = f.Close()
	if err != nil {
		return err
	}
	var m map[string]json.RawMessage
	var dir string
	if json.Unmarshal(raw, &m) != nil || m == nil {
		return fmt.Errorf("Ante's %s isn't JSON", name)
	}
	if json.Unmarshal(m["dir"], &dir) != nil || dir == "" {
		return fmt.Errorf("Ante's %s names no folder", name) // a layout this bridge doesn't know
	}
	m["dir"], _ = json.Marshal(cwd)
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false) // the messages' "<" stay as Ante wrote them
	enc.SetIndent("", "  ")  // as Ante writes it
	if err := enc.Encode(m); err != nil {
		return err
	}
	return atomicfile.ReplaceIn(root, name, out.Bytes(), fi.Mode().Perm())
}
