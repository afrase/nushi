package homebrew

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// A release signs the Mac app CI packaged on main at its commit, when there
// is one, and builds it otherwise (release_jobs_test.go). This runs what
// looks for it, tools/release-mac-package.sh, against a fake GitHub.

// What GitHub answers about one passing run on main that kept the app, as
// far as the script reads. SHA and DIGEST stand for the commit's and the
// artifact's.
const (
	ciRun = `{"id": 7, "head_sha": "SHA", "head_branch": "main", "event": "push", "conclusion": "success",
		"repository": {"full_name": "example/project"}, "head_repository": {"full_name": "example/project"}}`
	ciMacJob = `{"name": "Mac checks", "conclusion": "success", "labels": ["macos-26"], "steps": [
		{"name": "Package the Mac app for a release", "conclusion": "success", "started_at": "2026-01-02T03:00:00Z", "completed_at": "2026-01-02T03:04:00Z"},
		{"name": "Keep the Mac app for a release", "conclusion": "success", "started_at": "2026-01-02T03:04:00Z", "completed_at": "2026-01-02T03:04:10Z"}]}`
	ciArtifact = `{"id": 107, "name": "mac-app", "expired": false, "digest": "sha256:DIGEST", "created_at": "2026-01-02T03:04:07Z",
		"workflow_run": {"id": 7, "head_sha": "SHA"}}`

	ciZip   = "Nushi-0.0.0-ci.zip"
	flutter = "9.9.9"
)

// zipped is a zip of files, by name and content in turn.
func zipped(t *testing.T, files ...string) string {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for file := range slices.Chunk(files, 2) {
		f, err := w.CreateHeader(&zip.FileHeader{Name: file[0]})
		testcheck.NoErr(t, err)
		_, err = f.Write([]byte(file[1]))
		testcheck.NoErr(t, err)
	}
	testcheck.NoErr(t, w.Close())
	return b.String()
}

func sum(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// ciAPI is a GitHub whose run kept artifact: its answers by their path
// under actions/. One it lacks is an error.
func ciAPI(sha, artifact string) map[string]string {
	fill := strings.NewReplacer("SHA", sha, "DIGEST", sum(artifact)).Replace
	return map[string]string{
		"workflows/ci.yml/runs":  fill(`{"workflow_runs": [` + ciRun + `]}`),
		"workflows/mac.yml/runs": `{"workflow_runs": []}`,
		"runs/7/jobs":            `{"jobs": [{"name": "Go tests (Linux)", "conclusion": "success", "labels": ["ubuntu-latest"]}, ` + ciMacJob + `]}`,
		"runs/7/artifacts":       fill(`{"artifacts": [` + ciArtifact + `]}`),
		"artifacts/107/zip":      artifact,
	}
}

// ghCI answers gh api from the files beside it, one per path, and fails
// without one.
const ghCI = `#!/bin/sh
dir=$(dirname "$0")
[ "$1" = api ] || exit 1
echo "$2" >> "$dir/calls"
path=${2%%\?*}
cat "$dir/$(echo "${path#repos/example/project/actions/}" | tr / _)"
`

// findPackage runs the script in checkout as release.yml does, and gives the
// app it fetched, "" for none, with what it asked for and printed.
func findPackage(t *testing.T, checkout, sha string, api map[string]string) (app, calls, printed string) {
	t.Helper()
	bin, out := t.TempDir(), filepath.Join(t.TempDir(), "mac-app")
	testcheck.NoErr(t, os.WriteFile(filepath.Join(bin, "gh"), []byte(ghCI), 0o700))
	for path, answer := range api {
		testcheck.Write(t, filepath.Join(bin, strings.ReplaceAll(path, "/", "_")), answer)
	}
	script, err := filepath.Abs("../../tools/release-mac-package.sh")
	testcheck.NoErr(t, err)
	cmd := exec.Command(script, sha, flutter, out)
	cmd.Dir = checkout
	cmd.Env = []string{"PATH=" + bin + ":" + os.Getenv("PATH"), "GITHUB_REPOSITORY=example/project", "TMPDIR=" + t.TempDir()}
	output, runErr := cmd.CombinedOutput()
	asked, _ := os.ReadFile(filepath.Join(bin, "calls"))
	got, err := os.ReadFile(filepath.Join(out, ciZip))
	if (runErr == nil) != (err == nil) {
		t.Errorf("the script ended with %v, but reading the app: %v\n%s", runErr, err, output)
	}
	return string(got), string(asked), string(output)
}

func TestReleaseMacPackage(t *testing.T) {
	for _, tool := range []string{"jq", "unzip", "shasum"} {
		if _, err := exec.LookPath(tool); err != nil {
			testcheck.Lacks(t, tool+", which the script runs")
		}
	}
	repo := t.TempDir()
	ciYML := filepath.Join(repo, ".github", "workflows", "ci.yml")
	testcheck.Git(t, repo, "init", "-q")
	testcheck.NoErr(t, os.MkdirAll(filepath.Dir(ciYML), 0o700))
	testcheck.Write(t, ciYML, "env:\n  NUSHI_FLUTTER_VERSION: "+flutter+"\n")
	testcheck.Git(t, repo, "add", ".")
	testcheck.Git(t, repo, "commit", "-qm", "sample")
	sha := strings.TrimSpace(testcheck.Git(t, repo, "rev-parse", "HEAD"))

	app := zipped(t, "Nushi.app/Contents/Info.plist", "sample")
	kept := func(app string, more ...string) string {
		return zipped(t, append([]string{ciZip, app, ciZip + ".sha256", sum(app) + "  " + ciZip + "\n"}, more...)...)
	}
	// edit changes text in one answer, or takes the answer away.
	type edit struct{ path, old, new string }
	const runs, macRuns, jobs, artifacts = "workflows/ci.yml/runs", "workflows/mac.yml/runs", "runs/7/jobs", "runs/7/artifacts"
	edited := func(name string, edits ...edit) map[string]string {
		api := ciAPI(sha, kept(app))
		for _, e := range edits {
			if e.old == "" {
				delete(api, e.path)
				continue
			}
			i := strings.LastIndex(api[e.path], e.old)
			if i < 0 {
				t.Fatalf("%s: %s has no %s", name, e.path, e.old)
			}
			api[e.path] = api[e.path][:i] + e.new + api[e.path][i+len(e.old):]
			if !json.Valid([]byte(api[e.path])) {
				t.Fatalf("%s: %s is no longer JSON", name, e.path)
			}
		}
		return api
	}
	fromMacCI := func(event string) []edit {
		run := strings.NewReplacer("SHA", sha, `"push"`, event).Replace(ciRun)
		return []edit{{runs, `"push"`, `"pull_request"`}, {macRuns, "[]", "[" + run + "]"}, {jobs, `"Mac checks"`, `"mac / Mac checks"`}}
	}
	empty := edited("a run that kept nothing", edit{artifacts, `"mac-app"`, `"other"`})

	for name, api := range map[string]map[string]string{
		"a push":          edited("a push"),
		"the nightly run": edited("the nightly run", fromMacCI(`"schedule"`)...),
		"a run by hand":   edited("a run by hand", fromMacCI(`"workflow_dispatch"`)...),
		"an artifact of an earlier attempt too": edited("an earlier attempt", edit{artifacts, "]}",
			`, {"id": 90, "name": "mac-app", "expired": false, "created_at": "2026-01-02T01:00:00Z", "workflow_run": {"id": 7, "head_sha": "` + sha + `"}}]}`}),
	} {
		got, calls, printed := findPackage(t, repo, sha, api)
		if got != app {
			t.Errorf("%s: not the app CI kept\n%s", name, printed)
		}
		if !strings.Contains(calls, "branch=main&status=success&head_sha="+sha) {
			t.Errorf("%s: asked for\n%s", name, calls)
		}
	}
	// A run that kept nothing doesn't end the search.
	second := edited("a second run", edit{runs, "[{", `[` + strings.NewReplacer("SHA", sha, `"id": 7`, `"id": 6`).Replace(ciRun) + `, {`})
	second["runs/6/jobs"], second["runs/6/artifacts"] = empty[jobs], empty[artifacts]
	if got, _, printed := findPackage(t, repo, sha, second); got != app {
		t.Errorf("after a run that kept nothing: not the app CI kept\n%s", printed)
	}

	elsewhere := strings.Repeat("a", 40)
	for _, tc := range []struct{ name, path, old, new string }{
		{"no run", runs, `"id": 7`, `"id": null`},
		{"no answer", runs, "", ""},
		{"a pull request's run", runs, `"push"`, `"pull_request"`},
		{"a run by hand of ci.yml", runs, `"push"`, `"workflow_dispatch"`},
		{"a fork's run", runs, `"head_repository": {"full_name": "example/`, `"head_repository": {"full_name": "fork/`},
		{"another repository's run", runs, `"repository": {"full_name": "example/`, `"repository": {"full_name": "fork/`},
		{"another branch's run", runs, `"main"`, `"feature"`},
		{"another commit's run", runs, sha, elsewhere},
		{"a failed run", runs, `"success"`, `"failure"`},
		{"no jobs", jobs, "", ""},
		{"a failed Mac job", jobs, `"Mac checks", "conclusion": "success"`, `"Mac checks", "conclusion": "failure"`},
		{"another job", jobs, `"Mac checks"`, `"Other / Mac checks"`},
		{"another runner", jobs, `"macos-26"`, `"macos-latest"`},
		{"two Mac jobs", jobs, "]}]}", "]}, " + ciMacJob + "]}"},
		{"a skipped upload", jobs, `for a release", "conclusion": "success"`, `for a release", "conclusion": "skipped"`},
		{"no artifact", artifacts, `"mac-app"`, `"other"`},
		{"an expired artifact", artifacts, "false", "true"},
		{"another run's artifact", artifacts, `{"id": 7`, `{"id": 8`},
		{"another commit's artifact", artifacts, sha, elsewhere},
		{"an artifact a later step replaced", artifacts, "T03:04:07Z", "T03:20:00Z"},
		{"two artifacts", artifacts, "]}", ", " + strings.ReplaceAll(ciArtifact, "SHA", sha) + "]}"},
		{"no digest", artifacts, "sha256:", ""},
		{"another digest", artifacts, sum(kept(app)), sum("")},
		{"no download", "artifacts/107/zip", "", ""},
	} {
		if got, _, printed := findPackage(t, repo, sha, edited(tc.name, edit{tc.path, tc.old, tc.new})); got != "" {
			t.Errorf("%s: took the app\n%s", tc.name, printed)
		}
	}
	for name, artifact := range map[string]string{
		"a file more":             kept(app, "run.sh", "x"),
		"an app that isn't a zip": kept("not a zip"),
		"a damaged app":           kept(strings.Replace(app, "sample", "s4mple", 1)),
		"another app's checksum":  zipped(t, ciZip, app, ciZip+".sha256", sum("")+"  "+ciZip+"\n"),
	} {
		if got, _, printed := findPackage(t, repo, sha, ciAPI(sha, artifact)); got != "" {
			t.Errorf("%s: took the app\n%s", name, printed)
		}
	}

	testcheck.Write(t, ciYML, "env:\n  NUSHI_FLUTTER_VERSION: 9.9.8\n")
	if got, calls, _ := findPackage(t, repo, sha, edited("another Flutter")); got != "" || calls != "" {
		t.Errorf("another Flutter: took the app, or asked for\n%s", calls)
	}
}
