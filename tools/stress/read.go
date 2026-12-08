package main

import (
	"context"
	"fmt"
	"go/build"
	"os/exec"
	"path"
	"slices"
	"strings"
)

// diffFlags make git's diff the same whatever the user's configuration.
var diffFlags = []string{"diff", "--no-renames", "--no-color", "--no-ext-diff", "--no-textconv", "--src-prefix=a/", "--dst-prefix=b/"}

// readChange reads the change from base to head, or to the working tree
// when head is "", and says which.
func readChange(r repo, base, head string) (input, string, error) {
	in := input{untracked: map[string]bool{}}
	to := "the working tree"
	var t tree = diskTree{root: r.root}
	revs := []string{base}
	if head != "" {
		t, to = gitTree{repo: r, rev: head}, fmt.Sprintf("%.12s", head)
		revs = append(revs, head)
	}
	out, err := r.git(slices.Concat(diffFlags, []string{"--name-only", "-z"}, revs)...)
	if err != nil {
		return in, "", err
	}
	in.paths = lines(out)
	diff, err := r.git(slices.Concat(diffFlags, []string{"-U0"}, revs, []string{"--", "*_test.go"})...)
	if err != nil {
		return in, "", err
	}
	in.names = diffNames(string(diff))
	var files []string
	if head != "" {
		out, err = r.git("ls-tree", "-r", "-z", "--name-only", head)
		files = lines(out)
	} else {
		out, err = r.git("ls-files", "--others", "--exclude-standard", "-z")
		for _, p := range lines(out) {
			in.paths = append(in.paths, p)
			in.untracked[p] = true
		}
		if err == nil {
			out, err = r.git("ls-files", "--cached", "--others", "--exclude-standard", "-z")
			files = lines(out)
		}
	}
	if err != nil {
		return in, "", err
	}
	slices.Sort(in.paths)
	in.paths = slices.Compact(in.paths)
	in.dirs = goDirs(files)
	ctxt, err := buildContext()
	if err != nil {
		return in, "", err
	}
	in.head = newPackages(t, ctxt)
	return in, to, nil
}

// goDirs are the folders of files that hold Go files, as go test ./...
// finds them: not under testdata, vendor, or a folder named with a dot or
// an underscore first.
func goDirs(files []string) []string {
	var dirs []string
	for _, f := range files {
		if !strings.HasSuffix(f, ".go") {
			continue
		}
		dir := path.Dir(f)
		if !slices.ContainsFunc(strings.Split(dir, "/"), func(e string) bool {
			return e == "testdata" || e == "vendor" || (e != "." && (strings.HasPrefix(e, ".") || strings.HasPrefix(e, "_")))
		}) {
			dirs = append(dirs, dir)
		}
	}
	slices.Sort(dirs)
	return slices.Compact(dirs)
}

// buildContext is this system's, as go test -race builds: the race tag
// set, and cgo as the go command has it, which go/build can't tell.
//
//nolint:contextcheck // go env is short, and an interrupt ends the whole command
func buildContext() (build.Context, error) {
	ctxt := build.Default
	ctxt.BuildTags = append(slices.Clone(ctxt.BuildTags), "race")
	out, err := exec.CommandContext(context.Background(), "go", "env", "CGO_ENABLED").Output()
	if err != nil {
		return ctxt, fmt.Errorf("go env: %w", err)
	}
	ctxt.CgoEnabled = strings.TrimSpace(string(out)) == "1"
	return ctxt, nil
}
