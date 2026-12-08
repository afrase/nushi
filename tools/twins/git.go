package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
)

// repo runs git in the repository's root. Every argument is passed as
// one, never through a shell: a branch's name or a commit's message is
// someone else's text.
type repo struct {
	root string
	cat  *catFile
}

//nolint:contextcheck // a git read is short, and an interrupt ends the whole command
func (r *repo) git(args ...string) ([]byte, error) {
	cmd := exec.CommandContext(context.Background(), "git", append([]string{"-C", r.root, "-c", "core.quotePath=false"}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, bytes.TrimSpace(stderr.Bytes()))
	}
	return out, nil
}

// commit is one commit of a change: its id, its parents' and its message.
type commit struct {
	id      string
	parents []string
	message string
}

// merge says the commit joins two lines of work: it is never judged.
func (c commit) merge() bool { return len(c.parents) > 1 }

// rev is a revision's commit id.
func (r *repo) rev(name string) (string, error) {
	out, err := r.git("rev-parse", "--verify", "--quiet", "--end-of-options", name+"^{commit}")
	if err != nil {
		return "", fmt.Errorf("no commit %q (fetch it?)", name)
	}
	return strings.TrimSpace(string(out)), nil
}

// commits are the commits of base..head, oldest first.
func (r *repo) commits(base, head string) ([]commit, error) {
	out, err := r.git("log", "-z", "--reverse", "--format=%H%n%P%n%B", base+".."+head)
	if err != nil {
		return nil, err
	}
	var list []commit
	for rec := range strings.SplitSeq(string(out), "\x00") {
		if strings.TrimSpace(rec) == "" {
			continue
		}
		id, rest, _ := strings.Cut(strings.TrimLeft(rec, "\n"), "\n")
		parents, message, _ := strings.Cut(rest, "\n")
		list = append(list, commit{id: id, parents: strings.Fields(parents), message: message})
	}
	return list, nil
}

// one is the commit at rev alone.
func (r *repo) one(rev string) (commit, error) {
	out, err := r.git("log", "-1", "--format=%H%n%P%n%B", "--end-of-options", rev)
	if err != nil {
		return commit{}, err
	}
	id, rest, _ := strings.Cut(string(out), "\n")
	parents, message, _ := strings.Cut(rest, "\n")
	return commit{id: id, parents: strings.Fields(parents), message: message}, nil
}

// file is a changed file: its path before and after (the same unless
// git saw a rename), and its blob on each side ("" when it isn't there).
type file struct {
	oldPath, newPath string
	oldBlob, newBlob string
}

// changed are the files a commit changed against its first parent (the
// empty tree for a first commit), with renames found.
func (r *repo) changed(c commit) ([]file, error) {
	args := []string{"diff-tree", "-r", "-z", "-M", "--raw", "--no-commit-id", "--no-ext-diff"}
	if len(c.parents) == 0 {
		args = append(args, "--root", c.id)
	} else {
		args = append(args, c.parents[0], c.id)
	}
	out, err := r.git(args...)
	if err != nil {
		return nil, err
	}
	return parseRaw(string(out))
}

// parseRaw reads diff-tree's -z --raw output: the modes, the blobs
// before and after and the status, then one path, or two for a rename
// or a copy.
func parseRaw(out string) ([]file, error) {
	fields := strings.Split(out, "\x00")
	var files []file
	for i := 0; i < len(fields); i++ {
		head := fields[i]
		if head == "" {
			continue
		}
		meta := strings.Fields(strings.TrimPrefix(head, ":"))
		if len(meta) != 5 || i+1 >= len(fields) {
			return nil, fmt.Errorf("diff-tree: can't read %q", head)
		}
		f := file{oldBlob: blobOrNone(meta[2]), newBlob: blobOrNone(meta[3])}
		f.oldPath, f.newPath = fields[i+1], fields[i+1]
		i++
		if s := meta[4][0]; s == 'R' || s == 'C' {
			if i+1 >= len(fields) {
				return nil, fmt.Errorf("diff-tree: a rename without its new path: %q", head)
			}
			f.newPath = fields[i+1]
			i++
			if s == 'C' {
				f.oldBlob = "" // a copy leaves its source as it was
				f.oldPath = f.newPath
			}
		}
		if meta[4][0] == 'A' {
			f.oldPath = ""
		}
		if meta[4][0] == 'D' {
			f.newPath = ""
		}
		files = append(files, f)
	}
	return files, nil
}

func blobOrNone(id string) string {
	if strings.Trim(id, "0") == "" {
		return ""
	}
	return id
}

// blob is a blob's bytes, nil for "" (no file).
func (r *repo) blob(id string) ([]byte, error) {
	if id == "" {
		return nil, nil
	}
	if r.cat == nil {
		c, err := startCat(r.root)
		if err != nil {
			return nil, err
		}
		r.cat = c
	}
	return r.cat.read(id)
}

// show is the file at rev:file, nil when it isn't there.
func (r *repo) show(rev, name string) ([]byte, error) {
	out, err := r.git("ls-tree", "-z", "--end-of-options", rev, "--", name)
	if err != nil {
		return nil, err
	}
	meta, _, ok := strings.Cut(string(out), "\t")
	if !ok {
		return nil, nil
	}
	f := strings.Fields(meta)
	if len(f) != 3 || f[1] != "blob" {
		return nil, nil
	}
	return r.blob(f[2])
}

// files are every file at rev.
func (r *repo) files(rev string) ([]string, error) {
	out, err := r.git("ls-tree", "-r", "-z", "--name-only", "--end-of-options", rev)
	if err != nil {
		return nil, err
	}
	var list []string
	for s := range strings.SplitSeq(string(out), "\x00") {
		if s != "" {
			list = append(list, s)
		}
	}
	return list, nil
}

// close ends the blob reader, if one started.
func (r *repo) close() {
	if r.cat != nil {
		r.cat.close()
		r.cat = nil
	}
}

// catFile reads blobs through one git cat-file --batch: a history of
// hundreds of commits reads in seconds.
type catFile struct {
	cmd *exec.Cmd
	in  io.WriteCloser
	out *bufio.Reader
}

//nolint:contextcheck // the reader lives as long as the command
func startCat(root string) (*catFile, error) {
	cmd := exec.CommandContext(context.Background(), "git", "-C", root, "cat-file", "--batch")
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &catFile{cmd: cmd, in: in, out: bufio.NewReader(out)}, nil
}

func (c *catFile) read(id string) ([]byte, error) {
	if _, err := io.WriteString(c.in, id+"\n"); err != nil {
		return nil, err
	}
	head, err := c.out.ReadString('\n')
	if err != nil {
		return nil, err
	}
	f := strings.Fields(head)
	if len(f) != 3 {
		return nil, fmt.Errorf("cat-file: no blob %s: %s", id, strings.TrimSpace(head))
	}
	size, err := strconv.Atoi(f[2])
	if err != nil {
		return nil, err
	}
	b := make([]byte, size+1) // the blob, then a line break
	if _, err := io.ReadFull(c.out, b); err != nil {
		return nil, err
	}
	if f[1] != "blob" {
		return nil, errors.New("cat-file: " + id + " is a " + f[1])
	}
	return b[:size], nil
}

func (c *catFile) close() {
	_ = c.in.Close()
	_ = c.cmd.Wait()
}
