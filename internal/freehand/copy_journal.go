package freehand

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/afrase/nushi/internal/realpath"
	"github.com/afrase/nushi/internal/regularfile"
)

// journal copies log/journal.jsonl from log (the original's log folder),
// each command's output file it names in the original's folder named in
// the copy's instead (which copyDir copied), so the copy's replay shows
// them from its own files.
func (c sessionCopy) journal(log *os.Root) error {
	f, fi, err := regularfile.OpenIn(log, "journal.jsonl", false)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return named("log/journal.jsonl", err)
	}
	defer f.Close() //nolint:errcheck // read only
	out, err := c.dst.OpenFile(filepath.Join("log", "journal.jsonl"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, fi.Mode().Perm())
	if err != nil {
		return err
	}
	w := bufio.NewWriter(out)
	paths := outputPaths{from: c.from, to: c.to, sessions: filepath.Join(c.home, "sessions"), seen: map[string]bool{}}
	r := bufio.NewReader(f)
	for {
		line, rerr := r.ReadBytes('\n')
		if _, err := w.Write(paths.line(line)); err != nil {
			_ = out.Close()
			return err
		}
		if errors.Is(rerr, io.EOF) {
			break
		}
		if rerr != nil {
			_ = out.Close()
			return rerr
		}
	}
	if err := w.Flush(); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// outputPaths names a journal's command outputs in session from's folder
// (sessions/<from>/log/outputs/<file>, as Freehand spelled it) in session
// to's.
type outputPaths struct {
	from, to, sessions string
	seen               map[string]bool // spellings of the sessions folder looked at, and whether they are it
}

// line is a journal line with a tool_result's output in from's folder
// named in to's; any other line as it was.
func (o outputPaths) line(line []byte) []byte {
	var rec map[string]json.RawMessage
	if json.Unmarshal(line, &rec) != nil {
		return line
	}
	var kind, output string
	if json.Unmarshal(rec["kind"], &kind) != nil || kind != "tool_result" || json.Unmarshal(rec["output"], &output) != nil {
		return line
	}
	moved, ok := o.path(output)
	if !ok {
		return line
	}
	rec["output"], _ = json.Marshal(moved) // a string
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(rec); err != nil {
		return line
	}
	if !bytes.HasSuffix(line, []byte("\n")) { // a last line without one stays so
		return bytes.TrimSuffix(buf.Bytes(), []byte("\n"))
	}
	return buf.Bytes()
}

// path is output, a file in from's log/outputs, in to's.
func (o outputPaths) path(output string) (string, bool) {
	if !filepath.IsAbs(output) {
		return "", false
	}
	outputs := filepath.Dir(output)
	session := filepath.Dir(filepath.Dir(outputs))
	if filepath.Base(outputs) != "outputs" || filepath.Base(filepath.Dir(outputs)) != "log" || filepath.Base(session) != o.from {
		return "", false
	}
	top := filepath.Dir(session)
	is, ok := o.seen[top]
	if !ok {
		is = top == o.sessions || realpath.Of(top) == realpath.Of(o.sessions)
		o.seen[top] = is
	}
	if !is {
		return "", false
	}
	return filepath.Join(top, o.to, "log", "outputs", filepath.Base(output)), true
}
