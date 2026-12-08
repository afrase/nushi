package main

import (
	"fmt"
	"go/build"
	"slices"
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
	if head == "" {
		out, err = r.git("ls-files", "--others", "--exclude-standard", "-z")
		if err != nil {
			return in, "", err
		}
		for _, p := range lines(out) {
			in.paths = append(in.paths, p)
			in.untracked[p] = true
		}
	}
	slices.Sort(in.paths)
	in.paths = slices.Compact(in.paths)
	in.head = newPackages(t, build.Default)
	return in, to, nil
}
