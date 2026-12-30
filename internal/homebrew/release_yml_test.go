package homebrew

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/afrase/nushi/internal/testcheck"
)

// The steps of release.yml that decide a release's state and its casks
// (ADR 0055) run once a release is published, never before: these run them
// with bash, as a runner does, against a fake gh that answers from the
// repository's releases as GitHub would, applying each call's --jq with jq.

// releaseStep is the run block of a step of release.yml, found by its id.
func releaseStep(t *testing.T, job, id string) string {
	t.Helper()
	data, err := os.ReadFile("../../.github/workflows/release.yml")
	testcheck.NoErr(t, err)
	var wf struct {
		Jobs map[string]struct {
			Steps []struct {
				ID  string `yaml:"id"`
				Run string `yaml:"run"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	testcheck.NoErr(t, yaml.Unmarshal(data, &wf))
	for _, s := range wf.Jobs[job].Steps {
		if s.ID == id {
			return s.Run
		}
	}
	t.Fatalf("release.yml has no step %s in job %s", id, job)
	return ""
}

// fakeGH is the gh a step sees: the release the event names (the REST
// API's fields), the latest release's tag ("" when there is none) and the
// list of releases, newest first, drafts among them.
type fakeGH struct {
	release string
	latest  string
	list    []listed
}

// listed is a release as gh release list's --json gives it.
type listed struct {
	Tag   string `json:"tagName"`
	Pre   bool   `json:"isPrerelease"`
	Draft bool   `json:"isDraft"`
}

// ghScript answers gh's calls from the files beside it: the release by its
// id, the latest release, the list (drafts left out on --exclude-drafts),
// and records each PATCH.
const ghScript = `#!/bin/sh
dir=$(dirname "$0")
expr= prev= drafts=yes
for a in "$@"; do
  [ "$prev" = --jq ] && expr=$a
  [ "$a" = --exclude-drafts ] && drafts=no
  prev=$a
done
case "$1 $2" in
"api -X") echo "$*" >> "$dir/calls" ;;
"api repos/"*) jq -r "$expr" "$dir/release.json" ;;
"release view")
  [ -s "$dir/latest" ] || { echo "release not found" >&2; exit 1; }
  printf '{"tagName":"%s"}' "$(cat "$dir/latest")" | jq -r "$expr" ;;
"release list")
  if [ $drafts = no ]; then jq '[.[] | select(.isDraft | not)]' "$dir/list.json"; else cat "$dir/list.json"; fi | jq -r "$expr" ;;
*) echo "fake gh: $*" >&2; exit 1 ;;
esac
`

// stepRun is what a step left: its outputs, the PATCHes it sent, what it
// printed and wrote on the run's summary page, and how it ended.
type stepRun struct {
	outputs map[string]string
	calls   []string
	printed string
	summary string
	err     error
}

// runStep is tryStep for a step that has to succeed.
func runStep(t *testing.T, script string, gh fakeGH, env map[string]string) stepRun {
	t.Helper()
	run := tryStep(t, script, gh, env)
	if run.err != nil {
		t.Fatalf("the step failed: %v\n%s", run.err, run.printed)
	}
	return run
}

// tryStep runs a step's script with bash -e (a runner's default shell), with
// env as its environment's own values beside TAG and GITHUB_REPOSITORY.
func tryStep(t *testing.T, script string, gh fakeGH, env map[string]string) stepRun {
	t.Helper()
	if _, err := exec.LookPath("jq"); err != nil {
		testcheck.Lacks(t, "jq, to stand in for gh's --jq")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	testcheck.NoErr(t, os.Mkdir(bin, 0o700))
	testcheck.NoErr(t, os.WriteFile(filepath.Join(bin, "gh"), []byte(ghScript), 0o700))
	testcheck.Write(t, filepath.Join(bin, "release.json"), gh.release)
	testcheck.Write(t, filepath.Join(bin, "latest"), gh.latest)
	list := gh.list
	if list == nil {
		list = []listed{}
	}
	testcheck.Write(t, filepath.Join(bin, "list.json"), testcheck.JSON(t, list))
	out := filepath.Join(dir, "output")
	testcheck.Write(t, out, "")
	summary := filepath.Join(dir, "summary")
	testcheck.Write(t, summary, "")
	cmd := exec.Command("bash", "-e", "-c", script)
	cmd.Env = []string{"PATH=" + bin + ":" + os.Getenv("PATH"), "GITHUB_REPOSITORY=afrase/nushi", "GITHUB_OUTPUT=" + out,
		"GITHUB_STEP_SUMMARY=" + summary}
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	printed, err := cmd.CombinedOutput()
	run := stepRun{outputs: map[string]string{}, printed: string(printed), err: err}
	data, err := os.ReadFile(out)
	testcheck.NoErr(t, err)
	said, err := os.ReadFile(summary)
	testcheck.NoErr(t, err)
	run.summary = string(said)
	for line := range strings.Lines(string(data)) {
		k, v, _ := strings.Cut(strings.TrimSuffix(line, "\n"), "=")
		run.outputs[k] = v
	}
	if calls, err := os.ReadFile(filepath.Join(bin, "calls")); err == nil {
		run.calls = strings.Split(strings.TrimSpace(string(calls)), "\n")
	}
	return run
}

// release is the REST API's release: its state and its files' names.
func release(t *testing.T, tag string, draft, pre bool, files ...string) string {
	t.Helper()
	type asset struct {
		Name string `json:"name"`
	}
	assets := []asset{}
	for _, f := range files {
		assets = append(assets, asset{f})
	}
	return testcheck.JSON(t, struct {
		Tag    string  `json:"tag_name"`
		Draft  bool    `json:"draft"`
		Pre    bool    `json:"prerelease"`
		Assets []asset `json:"assets"`
	}{tag, draft, pre, assets})
}

// unreadable are answers about a release that say nothing: none at all, part
// of one, and ones without its files or its state.
var unreadable = []string{"", "{", `{"draft":false}`, `{"assets":[]}`}

// patchDraft is the one call that makes a release a draft. It names the
// tag: GitHub renames a draft's tag to "untagged-…" when a PATCH marks it
// a draft again without one (seen on v0.54.0-beta.2's run: draft made it
// a draft, a later job failed, withdraw marked it again, and re-running
// the failed jobs then found no release by its tag).
const patchDraft = "api -X PATCH repos/afrase/nushi/releases/7 -F draft=true -f tag_name=v0.54.0 --silent"

// A release just published, without its files, is made a draft; one that is
// public with its files already (Re-run all jobs on a green run, or a second
// run queued behind the first after publishing by hand) stays so: rebuilding
// it leaves it public, as a run by hand does, since the tap already names it.
// So does one GitHub gives no whole answer about, and the step fails.
func TestReleaseDraftLeavesALiveReleasePublic(t *testing.T) {
	script := releaseStep(t, "draft", "draft")
	env := map[string]string{"TAG": "v0.54.0", "ID": "7"}
	list := []listed{{Tag: "v0.54.0"}, {Tag: "v0.54.0-beta.2", Pre: true}}

	fresh := runStep(t, script, fakeGH{release: release(t, "v0.54.0", false, false), latest: "v0.54.0", list: list}, env)
	if !slices.Equal(fresh.calls, []string{patchDraft}) {
		t.Errorf("just published: %q; want it made a draft", fresh.calls)
	}

	live := runStep(t, script, fakeGH{release: release(t, "v0.54.0", false, false, "Nushi-0.54.0.zip", "Nushi-0.54.0.zip.sha256"), latest: "v0.54.0", list: list}, env)
	if len(live.calls) != 0 {
		t.Errorf("public with its files: %q; want it left public", live.calls)
	}
	if live.outputs["latest"] != "v0.54.0" || live.outputs["beta"] != "v0.54.0-beta.2" {
		t.Errorf("public with its files: %v", live.outputs)
	}

	for _, answer := range unreadable {
		if run := tryStep(t, script, fakeGH{release: answer, latest: "v0.54.0", list: list}, env); run.err == nil || len(run.calls) != 0 {
			t.Errorf("GitHub answers %q: %q, ended with %v; want it to fail and hide nothing", answer, run.calls, run.err)
		}
	}
}

// withdraw makes a release a draft only when draft didn't and it is public
// without its app's zip: one a run finished stays public, whichever jobs were
// run again, and so does one GitHub says nothing clear about.
func TestReleaseWithdrawHidesOnlyAnUnfinishedRelease(t *testing.T) {
	script := releaseStep(t, "withdraw", "withdraw")
	const zip = "Nushi-0.54.0.zip"
	for _, tc := range []struct {
		name, draft, release string
		hidden, fails        bool
		says                 string
	}{
		{"a failed build", "success", release(t, "v0.54.0", true, false), false, false, "it stays a draft"},
		{"not attached whole", "success", release(t, "v0.54.0", true, false, zip), false, false, "it stays a draft"},
		{"draft failed", "failure", release(t, "v0.54.0", false, false), true, false, "it stays a draft"},
		{"draft cancelled", "cancelled", release(t, "v0.54.0", false, false, "notes.pdf"), true, false, "it stays a draft"},
		{"a finished one run again in part", "success", release(t, "v0.54.0", false, false, zip), false, false, "stays public"},
		{"a finished one with its zip half replaced", "success", release(t, "v0.54.0", false, false), false, false, "stays public"},
		{"a finished one draft couldn't read", "failure", release(t, "v0.54.0", false, false, zip), false, false, "stays public"},
		{"no answer", "failure", unreadable[0], false, true, "left as it is"},
		{"part of an answer", "failure", unreadable[1], false, true, "left as it is"},
		{"no files", "failure", unreadable[2], false, true, "left as it is"},
		{"no state", "failure", unreadable[3], false, true, "left as it is"},
	} {
		run := tryStep(t, script, fakeGH{release: tc.release}, map[string]string{"TAG": "v0.54.0", "ID": "7", "DRAFT": tc.draft})
		var want []string
		if tc.hidden {
			want = []string{patchDraft}
		}
		if !slices.Equal(run.calls, want) || (run.err != nil) != tc.fails || !strings.Contains(run.printed, tc.says) {
			t.Errorf("%s: %q, ended with %v, want %q\n%s", tc.name, run.calls, run.err, want, run.printed)
		}
	}
}

// undraft publishes a draft, leaves a public release be, and fails when
// GitHub doesn't say which it is: the tap job after it would name files
// nobody can fetch.
func TestReleaseUndraftNeedsAnAnswer(t *testing.T) {
	script := releaseStep(t, "undraft", "undraft")
	env := map[string]string{"TAG": "v0.54.0", "ID": "7", "LATEST": "v0.54.0"}
	const publish = "api -X PATCH repos/afrase/nushi/releases/7 -F draft=false -f make_latest=true --silent"
	if run := runStep(t, script, fakeGH{release: release(t, "v0.54.0", true, false)}, env); !slices.Equal(run.calls, []string{publish}) {
		t.Errorf("a draft: %q, want it published", run.calls)
	}
	if run := runStep(t, script, fakeGH{release: release(t, "v0.54.0", false, false)}, env); len(run.calls) != 0 {
		t.Errorf("a public release: %q", run.calls)
	}
	for _, answer := range []string{unreadable[0], unreadable[1], unreadable[3]} {
		if run := tryStep(t, script, fakeGH{release: answer}, env); run.err == nil || len(run.calls) != 0 {
			t.Errorf("GitHub answers %q: %q, ended with %v; want it to fail", answer, run.calls, run.err)
		}
	}
}

// The run's summary page says whether the release is public, from what
// GitHub shows and never from the builds, and whether anything is left to do.
func TestReleaseReportSaysWhatIsPublic(t *testing.T) {
	script := releaseStep(t, "report", "report")
	const zip, sum = "Nushi-0.54.0.zip", "Nushi-0.54.0.zip.sha256"
	const ok, none = "success", "skipped"
	for _, tc := range []struct {
		name, release, files, casks, names, tap string
		want                                    string
	}{
		{"finished", release(t, "v0.54.0", false, false, zip, sum), ok, ok, "nushi", ok, "There is nothing to re-run"},
		{"finished, in no cask", release(t, "v0.54.0", false, false, zip, sum), ok, ok, "", none, "There is nothing to re-run"},
		{"the tap failed", release(t, "v0.54.0", false, false, zip, sum), ok, ok, "nushi", "failure", "but this run didn't finish"},
		{"a rebuild failed", release(t, "v0.54.0", false, false, zip, sum), none, none, "", none, "but this run didn't finish"},
		{"no zip", release(t, "v0.54.0", false, false, sum), ok, ok, "nushi", ok, "doesn't show v0.54.0 as public"},
		{"no checksum", release(t, "v0.54.0", false, false, zip), ok, ok, "nushi", ok, "doesn't show v0.54.0 as public"},
		{"a draft", release(t, "v0.54.0", true, false, zip, sum), ok, ok, "nushi", ok, "doesn't show v0.54.0 as public"},
		{"no answer", unreadable[0], ok, ok, "nushi", ok, "doesn't show v0.54.0 as public"},
		{"part of an answer", unreadable[1], ok, ok, "nushi", ok, "doesn't show v0.54.0 as public"},
	} {
		run := runStep(t, script, fakeGH{release: tc.release}, map[string]string{
			"TAG": "v0.54.0", "FILES": tc.files, "CASKS": tc.casks, "NAMES": tc.names, "TAP": tc.tap,
		})
		if !strings.Contains(run.summary, tc.want) || len(run.calls) != 0 {
			t.Errorf("%s: the summary is %q, want it to say %q", tc.name, run.summary, tc.want)
		}
	}
}

// A release that is a draft already when draft runs (Re-run all jobs, or
// re-running a draft job that failed) is in neither GitHub's latest nor
// its list without drafts, so draft places it as publishing it will: the
// latest if it is a release newer than the latest, the newest beta if it
// is a pre-release newer than the newest beta.
func TestReleaseDraftPlacesADraftAsPublishingWill(t *testing.T) {
	script := releaseStep(t, "draft", "draft")
	for _, tc := range []struct {
		name, tag  string
		pre        bool
		latest     string
		list       []listed
		wantLatest string
		wantBeta   string
	}{
		{"a newer release", "v0.54.0", false, "v0.53.2",
			[]listed{{Tag: "v0.54.0", Draft: true}, {Tag: "v0.54.0-beta.2", Pre: true}, {Tag: "v0.53.2"}},
			"v0.54.0", "v0.54.0-beta.2"},
		{"an older release", "v0.53.3", false, "v0.54.0",
			[]listed{{Tag: "v0.53.3", Draft: true}, {Tag: "v0.54.0"}, {Tag: "v0.54.0-beta.2", Pre: true}},
			"v0.54.0", "v0.54.0-beta.2"},
		{"a newer beta", "v0.55.0-beta.10", true, "v0.54.0",
			[]listed{{Tag: "v0.55.0-beta.10", Pre: true, Draft: true}, {Tag: "v0.55.0-beta.9", Pre: true}, {Tag: "v0.54.0"}},
			"v0.54.0", "v0.55.0-beta.10"},
		{"the first beta", "v0.55.0-beta.1", true, "v0.54.0",
			[]listed{{Tag: "v0.55.0-beta.1", Pre: true, Draft: true}, {Tag: "v0.54.0"}},
			"v0.54.0", "v0.55.0-beta.1"},
		{"an older beta", "v0.54.0-beta.3", true, "v0.54.0",
			[]listed{{Tag: "v0.54.0-beta.3", Pre: true, Draft: true}, {Tag: "v0.55.0-beta.1", Pre: true}, {Tag: "v0.54.0"}},
			"v0.54.0", "v0.55.0-beta.1"},
	} {
		gh := fakeGH{release: release(t, tc.tag, true, tc.pre, "Nushi-"+tc.tag[1:]+".zip"), latest: tc.latest, list: tc.list}
		run := runStep(t, script, gh, map[string]string{"TAG": tc.tag, "ID": "7"})
		if run.outputs["latest"] != tc.wantLatest || run.outputs["beta"] != tc.wantBeta {
			t.Errorf("%s: latest %q, beta %q; want %q, %q", tc.name, run.outputs["latest"], run.outputs["beta"], tc.wantLatest, tc.wantBeta)
		}
		if !slices.Equal(run.calls, []string{strings.Replace(patchDraft, "v0.54.0", tc.tag, 1)}) {
			t.Errorf("%s: %q; want it kept a draft", tc.name, run.calls)
		}
	}
}

// casks takes draft's answer for this release, which is a draft by then and
// in neither, unless a newer release or beta went public while it built (two
// runs overlapping): then that one's, so the older run moves no cask and
// undraft doesn't make it the latest. On a run by hand draft gave nothing:
// GitHub's own.
func TestReleaseCasksYieldToANewerOne(t *testing.T) {
	script := releaseStep(t, "casks", "releases")
	for _, tc := range []struct {
		name, tag, draftLatest, draftBeta string
		latest                            string
		list                              []listed
		wantLatest, wantBeta              string
	}{
		{"the latest", "v0.54.0", "v0.54.0", "v0.54.0-beta.2", "v0.53.2",
			[]listed{{Tag: "v0.54.0", Draft: true}, {Tag: "v0.54.0-beta.2", Pre: true}, {Tag: "v0.53.2"}},
			"v0.54.0", "v0.54.0-beta.2"},
		{"a newer release out", "v0.54.0", "v0.54.0", "", "v0.55.0",
			[]listed{{Tag: "v0.55.0"}, {Tag: "v0.54.0", Draft: true}},
			"v0.55.0", ""},
		{"the newest beta", "v0.55.0-beta.1", "v0.54.0", "v0.55.0-beta.1", "v0.54.0",
			[]listed{{Tag: "v0.55.0-beta.1", Pre: true, Draft: true}, {Tag: "v0.54.0"}},
			"v0.54.0", "v0.55.0-beta.1"},
		{"a newer beta out", "v0.55.0-beta.1", "v0.54.0", "v0.55.0-beta.1", "v0.54.0",
			[]listed{{Tag: "v0.55.0-beta.2", Pre: true}, {Tag: "v0.55.0-beta.1", Pre: true, Draft: true}, {Tag: "v0.54.0"}},
			"v0.54.0", "v0.55.0-beta.2"},
		{"by hand", "v0.53.2", "", "", "v0.54.0",
			[]listed{{Tag: "v0.54.0"}, {Tag: "v0.54.0-beta.2", Pre: true}, {Tag: "v0.53.2"}},
			"v0.54.0", "v0.54.0-beta.2"},
	} {
		gh := fakeGH{latest: tc.latest, list: tc.list}
		run := runStep(t, script, gh, map[string]string{"TAG": tc.tag, "DRAFT_LATEST": tc.draftLatest, "DRAFT_BETA": tc.draftBeta})
		if run.outputs["latest"] != tc.wantLatest || run.outputs["beta"] != tc.wantBeta {
			t.Errorf("%s: latest %q, beta %q; want %q, %q", tc.name, run.outputs["latest"], run.outputs["beta"], tc.wantLatest, tc.wantBeta)
		}
	}
}

// undraft makes the release the latest by what casks found at the end of the
// run, not by what draft found at its start.
func TestReleaseUndraftTakesCasksLatest(t *testing.T) {
	data, err := os.ReadFile("../../.github/workflows/release.yml")
	testcheck.NoErr(t, err)
	var wf struct {
		Jobs map[string]struct {
			Outputs map[string]string `yaml:"outputs"`
			Steps   []struct {
				Env map[string]string `yaml:"env"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	testcheck.NoErr(t, yaml.Unmarshal(data, &wf))
	if got := wf.Jobs["undraft"].Steps[0].Env["LATEST"]; got != "${{ needs.casks.outputs.latest }}" {
		t.Errorf("undraft's LATEST is %q", got)
	}
	if got := wf.Jobs["casks"].Outputs["latest"]; got != "${{ steps.releases.outputs.latest }}" {
		t.Errorf("casks' latest output is %q", got)
	}
}
