package homebrew

import (
	"go/ast"
	"go/parser"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/afrase/nushi/internal/testcheck"
)

// Which jobs and steps run, by the conditions the workflow files give them.

// workflow is a workflow file's jobs, as far as these tests read them.
type workflow struct {
	On          map[string]any    `yaml:"on"`
	Permissions map[string]string `yaml:"permissions"`
	Jobs        map[string]struct {
		Name        string            `yaml:"name"`
		Needs       names             `yaml:"needs"`
		If          string            `yaml:"if"`
		RunsOn      string            `yaml:"runs-on"`
		Strategy    any               `yaml:"strategy"`
		Uses        string            `yaml:"uses"`
		With        map[string]string `yaml:"with"`
		Permissions map[string]string `yaml:"permissions"`
		Env         map[string]string `yaml:"env"`
		Steps       []struct {
			Name string            `yaml:"name"`
			If   string            `yaml:"if"`
			Uses string            `yaml:"uses"`
			Run  string            `yaml:"run"`
			With map[string]string `yaml:"with"`
			Env  map[string]string `yaml:"env"`
		} `yaml:"steps"`
	} `yaml:"jobs"`
}

// names is one name or a list of them.
type names []string

func (n *names) UnmarshalYAML(v *yaml.Node) error {
	if v.Kind == yaml.ScalarNode {
		*n = names{v.Value}
		return nil
	}
	return v.Decode((*[]string)(n))
}

func readWorkflow(t *testing.T, file string) workflow {
	t.Helper()
	data, err := os.ReadFile("../../.github/workflows/" + file)
	testcheck.NoErr(t, err)
	var wf workflow
	testcheck.NoErr(t, yaml.Unmarshal(data, &wf))
	return wf
}

// evaluate gives a workflow's condition its value, with values by name
// ("needs.app.result") for its contexts and functions. What it doesn't
// know fails the test. GitHub's operators are Go's, its strings aside.
func evaluate(t *testing.T, cond string, values map[string]any) bool {
	t.Helper()
	cond = strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(cond), "${{"), "}}")
	cond = strings.NewReplacer("'", `"`, "needs.*.result", "results").Replace(cond)
	tree, err := parser.ParseExpr(strings.Join(strings.Fields(cond), " "))
	testcheck.NoErr(t, err)
	var eval func(ast.Expr) any
	is := func(e ast.Expr) bool { b, _ := eval(e).(bool); return b }
	name := func(e ast.Expr) any {
		var b strings.Builder
		ast.Inspect(e, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok {
				b.WriteString("." + id.Name)
			}
			return true
		})
		v, ok := values[b.String()[1:]]
		if !ok {
			t.Fatalf("%s: nothing gives %s", cond, b.String()[1:])
		}
		return v
	}
	eval = func(e ast.Expr) any {
		switch e := e.(type) {
		case *ast.ParenExpr:
			return eval(e.X)
		case *ast.UnaryExpr:
			return !is(e.X)
		case *ast.BinaryExpr:
			switch e.Op.String() {
			case "&&":
				return is(e.X) && is(e.Y)
			case "||":
				return is(e.X) || is(e.Y)
			case "==":
				return eval(e.X) == eval(e.Y)
			case "!=":
				return eval(e.X) != eval(e.Y)
			}
		case *ast.BasicLit:
			return strings.Trim(e.Value, `"`)
		case *ast.CallExpr:
			if len(e.Args) == 2 {
				return slices.Contains(eval(e.Args[0]).([]string), eval(e.Args[1]).(string))
			}
			return name(e.Fun)
		case *ast.Ident, *ast.SelectorExpr:
			return name(e)
		}
		t.Fatalf("%s: can't read %T", cond, e)
		return nil
	}
	return is(tree)
}

// Mac CI keeps an app from main only, made before its lint and tests run
// anything, on the release's own kind of runner, under the names
// release-mac-package.sh looks for.
func TestCIKeepsAnAppOnlyFromMain(t *testing.T) {
	mac, app := readWorkflow(t, "ci.yml").Jobs["mac"], readWorkflow(t, "release.yml").Jobs["app"]
	if mac.Name != "Mac checks" {
		t.Errorf("CI's Mac job is %q; the script looks for Mac checks", mac.Name)
	}
	if mac.RunsOn != "macos-26" || app.RunsOn != mac.RunsOn {
		t.Errorf("CI packages on %s and the release on %s; the script looks for macos-26", mac.RunsOn, app.RunsOn)
	}
	for ref, want := range map[string]bool{
		"refs/heads/main":    true,
		"refs/heads/feature": false,
		"refs/pull/7/merge":  false,
		"refs/tags/v1.2.3":   false,
	} {
		if got := evaluate(t, mac.Env["KEEP_PACKAGE"], map[string]any{"github.ref": ref}); got != want {
			t.Errorf("KEEP_PACKAGE is %v on %s", got, ref)
		}
	}
	const only = "env.KEEP_PACKAGE == 'true'"
	kept := false
	for i, s := range mac.Steps {
		if s.With["name"] == "mac-app" {
			made := mac.Steps[i-1]
			kept = s.Name == "Keep the Mac app for a release" && s.If == only &&
				made.If == only && made.Run == "tools/release.sh 0.0.0-ci app"
			break
		}
		if strings.Contains(s.Run, "make ") || strings.Contains(s.Run, "go test") {
			t.Errorf("%q runs before the app is kept", s.Run)
		}
	}
	if !kept {
		t.Error("no step keeps the app right after it is packaged, on main only")
	}
}

// releaseRun is what a run of release.yml meets: the build number reuse
// gives with CI's app, what unassigned finds, the job after which someone
// cancelled the run, and the results of jobs that run and don't succeed.
type releaseRun struct {
	event, attempt, build, unassigned string
	cancelledAfter                    string
	ends                              map[string]string
}

// runRelease walks release.yml's jobs as GitHub would: a job without a
// status function in its condition also needs every job before it, however
// far, to have succeeded.
func runRelease(t *testing.T, run releaseRun) map[string]string {
	t.Helper()
	jobs := readWorkflow(t, "release.yml").Jobs
	results := map[string]string{}
	var before func(string) []string
	before = func(job string) (all []string) {
		for _, n := range jobs[job].Needs {
			all = append(append(all, n), before(n)...)
		}
		return all
	}
	for len(results) < len(jobs) {
		for _, job := range slices.Sorted(maps.Keys(jobs)) {
			j := jobs[job]
			waits := func(n string) bool { return results[n] == "" }
			if results[job] != "" || slices.ContainsFunc(j.Needs, waits) {
				continue
			}
			values := map[string]any{
				"github.event_name": run.event, "github.run_attempt": run.attempt, "always": true, "cancelled": results[run.cancelledAfter] != "",
				"needs.reuse.outputs.build": "", "needs.casks.outputs.casks": "nushi", "needs.unassigned.outputs.app": "",
			}
			if results["reuse"] == "success" {
				values["needs.reuse.outputs.build"] = run.build
			}
			if results["unassigned"] == "success" {
				values["needs.unassigned.outputs.app"] = run.unassigned
			}
			var needed []string
			for _, n := range j.Needs {
				values["needs."+n+".result"] = results[n]
				needed = append(needed, results[n])
			}
			values["results"] = needed
			runs := j.If == "" || evaluate(t, j.If, values)
			if !strings.Contains(j.If, "always()") && !strings.Contains(j.If, "cancelled()") {
				for _, n := range before(job) {
					runs = runs && results[n] == "success"
				}
			}
			switch {
			case !runs:
				results[job] = "skipped"
			case run.ends[job] != "":
				results[job] = run.ends[job]
			default:
				results[job] = "success"
			}
		}
	}
	return results
}

// What runs when CI's app is found and when it isn't: one of the two makes
// the app, the release is finished either way, and a failed one is
// withdrawn. The last job says how it went, whatever happened.
func TestReleaseSkipsTheMacBuildOnlyWithCIsApp(t *testing.T) {
	const finished = "publish casks undraft tap"
	for _, tc := range []struct {
		name, event, attempt, build string
		fail                        []string
		ran, skipped                string
	}{
		{"CI's app", "release", "1", "4321", nil, "reuse sign report " + finished, "app withdraw"},
		{"no app of CI's", "release", "1", "", nil, "reuse app sign " + finished, "withdraw"},
		{"a failed look for one", "release", "1", "4321", []string{"reuse"}, "app sign " + finished, "withdraw"},
		{"run again from the start", "release", "2", "4321", nil, "app sign " + finished, "reuse withdraw"},
		{"by hand", "workflow_dispatch", "1", "4321", nil, "app sign publish casks tap report", "draft reuse undraft withdraw"},
		{"CI's app, not signed", "release", "1", "4321", []string{"sign"}, "withdraw", "app " + finished},
		{"CI's app, no Linux", "release", "1", "4321", []string{"linux"}, "sign withdraw", "app " + finished},
		{"CI's app, not attached", "release", "1", "4321", []string{"publish"}, "sign withdraw report", "app casks undraft tap"},
		{"a failed build", "release", "1", "", []string{"app"}, "withdraw report", "sign " + finished},
		{"no tag", "release", "1", "", []string{"tag"}, "withdraw", "reuse app sign report " + finished},
		{"not made a draft", "release", "1", "4321", []string{"draft"}, "sign withdraw report", "app " + finished},
	} {
		ends := map[string]string{}
		for _, job := range tc.fail {
			ends[job] = "failure"
		}
		results := runRelease(t, releaseRun{event: tc.event, attempt: tc.attempt, build: tc.build, unassigned: "unassigned", ends: ends})
		wantJobs(t, tc.name, results, tc.ran, tc.skipped+" unassigned intel")
	}
}

// wantJobs checks that the jobs ran names succeeded and those skipped names
// didn't start.
func wantJobs(t *testing.T, name string, results map[string]string, ran, skipped string) {
	t.Helper()
	for job := range strings.FieldsSeq(ran) {
		if results[job] != "success" {
			t.Errorf("%s: %s is %s, want it run", name, job, results[job])
		}
	}
	for job := range strings.FieldsSeq(skipped) {
		if results[job] != "skipped" {
			t.Errorf("%s: %s is %s, want it skipped", name, job, results[job])
		}
	}
}

// The step that looks for CI's app gives the commit count to stamp on it,
// and nothing without an app or for a tag older than the scripts. A shallow
// checkout, whose count is wrong, fails it.
func TestReleaseCountsCommitsForCIsApp(t *testing.T) {
	script := releaseStep(t, "reuse", "find")
	tagged := func(files map[string]string) string {
		repo := t.TempDir()
		testcheck.Git(t, repo, "init", "-q")
		testcheck.Git(t, repo, "commit", "-q", "--allow-empty", "-m", "one")
		testcheck.NoErr(t, os.Mkdir(filepath.Join(repo, "tools"), 0o700))
		for name, text := range files {
			testcheck.NoErr(t, os.WriteFile(filepath.Join(repo, "tools", name), []byte(text), 0o700))
		}
		testcheck.Git(t, repo, "add", ".")
		testcheck.Git(t, repo, "commit", "-q", "--allow-empty", "-m", "two")
		return repo
	}
	const found, none = "#!/bin/sh\n", "#!/bin/sh\nexit 1\n"
	both := tagged(map[string]string{"release-mac-package.sh": found, "stamp-mac.sh": ""})
	shallow := filepath.Join(t.TempDir(), "shallow")
	testcheck.Git(t, both, "clone", "-q", "--depth=1", "file://"+both, shallow)
	for _, tc := range []struct {
		name, repo, want string
		fails            bool
	}{
		{"an app", both, "build=2\n", false},
		{"no app", tagged(map[string]string{"release-mac-package.sh": none, "stamp-mac.sh": ""}), "", false},
		{"a tag that can't stamp", tagged(map[string]string{"release-mac-package.sh": found}), "", false},
		{"an older tag", tagged(nil), "", false},
		{"a shallow checkout", shallow, "", true},
	} {
		out := filepath.Join(t.TempDir(), "output")
		testcheck.Write(t, out, "")
		cmd := exec.Command("bash", "-e", "-c", script)
		cmd.Dir = tc.repo
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "GITHUB_OUTPUT=" + out, "RUNNER_TEMP=" + t.TempDir(),
			"TAG=v1.2.3", "NUSHI_FLUTTER_VERSION=9.9.9", "SHA=" + testcheck.Git(t, tc.repo, "rev-parse", "HEAD")}
		printed, err := cmd.CombinedOutput()
		got, readErr := os.ReadFile(out)
		testcheck.NoErr(t, readErr)
		if string(got) != tc.want || (err != nil) != tc.fails {
			t.Errorf("%s: gave %q and ended with %v, want %q\n%s", tc.name, got, err, tc.want, printed)
		}
	}
}

// CI's app goes to the signing job under a name of its own: the app job
// still uploads one when reuse fails after its upload.
func TestCIsAppHasItsOwnArtifact(t *testing.T) {
	names := func(file, job, action string) (all []string) {
		for _, s := range readWorkflow(t, file).Jobs[job].Steps {
			if strings.HasPrefix(s.Uses, "actions/"+action+"-artifact@") {
				all = append(all, s.With["name"])
			}
		}
		return all
	}
	for _, tc := range []struct{ file, job, action, want string }{
		{"release.yml", "reuse", "upload", "unsigned-ci-app"},
		{"release.yml", "app", "upload", "unsigned-app"},
		{"release.yml", "intel", "upload", "unsigned-app"},
		{"sign.yml", "sign", "download", "${{ inputs.build != '' && 'unsigned-ci-app' || 'unsigned-app' }}"},
	} {
		if got := names(tc.file, tc.job, tc.action); !slices.Equal(got, []string{tc.want}) {
			t.Errorf("%s's %s: %s %q, want %s", tc.file, tc.job, tc.action, got, tc.want)
		}
	}
}

// The signing job stamps CI's app, which checks what it holds, before any
// step is given the key, and never runs it. If it refuses the app, it says
// which re-run builds one.
func TestSignStampsCIsAppBeforeTheKey(t *testing.T) {
	stamped := false
	for _, s := range readWorkflow(t, "sign.yml").Jobs["sign"].Steps {
		if strings.Contains(s.Run, "stamp-mac-check.sh") {
			t.Errorf("%q runs the app", s.Name)
		}
		if strings.Contains(s.Run, `tools/stamp-mac.sh "$VERSION" "$BUILD" "$(git rev-parse HEAD)" dist`) {
			stamped = s.If == "inputs.build != ''" && s.Env["BUILD"] == "${{ inputs.build }}" &&
				strings.Contains(s.Run, "Choose Re-run all jobs")
		}
		for name, v := range s.Env {
			if strings.Contains(v, "secrets.") && !stamped {
				t.Errorf("%q has %s before CI's app is stamped", s.Name, name)
			}
		}
	}
	if !stamped {
		t.Error("no step stamps CI's app")
	}
}
