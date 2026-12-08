package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"go/build"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// A tree is the repository's files at one side of a change: a commit, or
// the working tree. Paths are slash-separated and relative to the root.
type tree interface {
	// read is a file's bytes, fs.ErrNotExist when it isn't there.
	read(name string) ([]byte, error)
	// list is a folder's entries, fs.ErrNotExist when it isn't there.
	list(dir string) ([]fs.FileInfo, error)
}

// diskTree is the working tree, as the tests will build it.
type diskTree struct{ root string }

func (d diskTree) read(name string) ([]byte, error) {
	return os.ReadFile(filepath.Join(d.root, filepath.FromSlash(name)))
}

func (d diskTree) list(dir string) ([]fs.FileInfo, error) {
	entries, err := os.ReadDir(filepath.Join(d.root, filepath.FromSlash(dir)))
	if err != nil {
		return nil, err
	}
	infos := make([]fs.FileInfo, 0, len(entries))
	for _, e := range entries {
		if info, err := e.Info(); err == nil {
			infos = append(infos, info)
		}
	}
	return infos, nil
}

// gitTree is a commit's files, read through git, so a partial clone
// fetches only the few it needs.
type gitTree struct {
	repo repo
	rev  string
}

func (g gitTree) read(name string) ([]byte, error) {
	out, err := g.repo.git("cat-file", "blob", g.rev+":"+name)
	if err != nil {
		return nil, fmt.Errorf("%s at %.12s: %w", name, g.rev, fs.ErrNotExist)
	}
	return out, nil
}

func (g gitTree) list(dir string) ([]fs.FileInfo, error) {
	spec := g.rev + ":" + dir
	if dir == "." || dir == "" {
		spec = g.rev + ":"
	}
	out, err := g.repo.git("ls-tree", "-z", spec)
	if err != nil {
		return nil, fmt.Errorf("%s at %.12s: %w", dir, g.rev, fs.ErrNotExist)
	}
	var infos []fs.FileInfo
	for entry := range strings.SplitSeq(strings.TrimSuffix(string(out), "\x00"), "\x00") {
		// <mode> SP <type> SP <object> TAB <name>
		meta, name, ok := strings.Cut(entry, "\t")
		if !ok {
			continue
		}
		infos = append(infos, fileInfo{name: name, dir: strings.Contains(meta, " tree ")})
	}
	return infos, nil
}

// fileInfo is a tree's entry as go/build reads it: a name and whether
// it's a folder.
type fileInfo struct {
	name string
	dir  bool
}

func (f fileInfo) Name() string { return f.name }
func (f fileInfo) Size() int64  { return 0 }
func (f fileInfo) Mode() fs.FileMode {
	if f.dir {
		return fs.ModeDir
	}
	return 0
}
func (f fileInfo) ModTime() time.Time { return time.Time{} }
func (f fileInfo) IsDir() bool        { return f.dir }
func (f fileInfo) Sys() any           { return nil }

// repo runs git in the repository's root.
type repo struct{ root string }

//
//nolint:contextcheck // a git read is short, and an interrupt ends the whole command
func (r repo) git(args ...string) ([]byte, error) {
	cmd := exec.CommandContext(context.Background(), "git", append([]string{"-C", r.root}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, bytes.TrimSpace(stderr.Bytes()))
	}
	return out, nil
}

// lines is git's NUL-separated output as a list.
func lines(out []byte) []string {
	var list []string
	for s := range strings.SplitSeq(string(out), "\x00") {
		if s = strings.TrimSpace(s); s != "" {
			list = append(list, s)
		}
	}
	return list
}

// packages reads a tree's Go packages folder by folder, as go build would
// for this system (GOOS, GOARCH and cgo as go env has them), each once.
type packages struct {
	tree  tree
	ctx   build.Context
	mu    sync.Mutex
	found map[string]*build.Package
}

// root stands for the repository's root in the paths go/build is given,
// which it wants absolute.
const root = "/repo"

func newPackages(t tree, ctx build.Context) *packages {
	ctx.GOPATH = ""
	ctx.Dir = root
	ctx.JoinPath = path.Join
	ctx.IsAbsPath = path.IsAbs
	ctx.SplitPathList = func(string) []string { return nil }
	ctx.HasSubdir = func(string, string) (string, bool) { return "", false }
	ctx.IsDir = func(p string) bool {
		_, err := t.list(rel(p))
		return err == nil
	}
	ctx.ReadDir = func(p string) ([]fs.FileInfo, error) { return t.list(rel(p)) }
	ctx.OpenFile = func(p string) (io.ReadCloser, error) {
		data, err := t.read(rel(p))
		if err != nil {
			return nil, err
		}
		return io.NopCloser(bytes.NewReader(data)), nil
	}
	return &packages{tree: t, ctx: ctx, found: map[string]*build.Package{}}
}

// rel is a go/build path back as the tree's.
func rel(p string) string {
	r := strings.TrimPrefix(strings.TrimPrefix(p, root), "/")
	if r == "" {
		return "."
	}
	return r
}

// get is the package in dir built for this system, or nil when the
// folder holds none (or isn't there).
func (p *packages) get(dir string) *build.Package {
	p.mu.Lock()
	defer p.mu.Unlock()
	if pkg, ok := p.found[dir]; ok {
		return pkg
	}
	// Another error (two package names, a file that doesn't parse) still
	// names the files: the build will say what's wrong.
	pkg, err := p.ctx.ImportDir(path.Join(root, dir), 0)
	if noGo := (*build.NoGoError)(nil); errors.As(err, &noGo) {
		pkg = nil
	}
	if pkg != nil && len(pkg.GoFiles)+len(pkg.CgoFiles)+len(pkg.TestGoFiles)+len(pkg.XTestGoFiles) == 0 {
		pkg = nil
	}
	p.found[dir] = pkg
	return pkg
}

// builds says whether name, a file in pkg's folder, is built here, as
// code or as a test.
func builds(pkg *build.Package, name string) (built, test bool) {
	if pkg == nil {
		return false, false
	}
	if slices.Contains(pkg.GoFiles, name) || slices.Contains(pkg.CgoFiles, name) {
		return true, false
	}
	if slices.Contains(pkg.TestGoFiles, name) || slices.Contains(pkg.XTestGoFiles, name) {
		return true, true
	}
	return false, strings.HasSuffix(name, "_test.go")
}

// hasTests says whether pkg has tests built here.
func hasTests(pkg *build.Package) bool {
	return pkg != nil && len(pkg.TestGoFiles)+len(pkg.XTestGoFiles) > 0
}
