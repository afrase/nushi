package homebrew

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// A release whose Mac app no arm64 Mac took to build has an Intel one build
// it, and nothing else does: not a build that failed, a run that was
// cancelled, or a record of the job that leaves any doubt.

// GitHub's annotations on a job, and the time the attempt below began.
const (
	notAcquired = "The job was not acquired by Runner of type hosted even after multiple attempts"
	capacity    = "Due to capacity constraints, jobs targeting macOS arm64 runners may experience longer queue times."
	attemptAt   = "2030-01-02T10:00:00Z"
)

// object is a JSON object of GitHub's REST API.
type object = map[string]any

// lostJob is the record of attempt 2's app job that no runner took, with
// changes over it.
func lostJob(changes object) object {
	job := object{
		"id": 555, "run_id": 77, "run_attempt": 2, "head_sha": "c0ffee", "name": "Build the app (macOS)",
		"labels": []string{"macos-26"}, "status": "completed", "conclusion": "cancelled",
		"runner_id": 0, "runner_name": "", "steps": []object{},
		"created_at": "2030-01-02T10:00:09Z", "started_at": "2030-01-02T10:00:09Z", "completed_at": "2030-01-02T10:15:10Z",
	}
	maps.Copy(job, changes)
	return job
}

// attemptGH answers the check's three questions from the files beside it,
// the annotations from late.json until they are asked for again.
const attemptGH = `#!/bin/sh
dir=$(dirname "$0")
case "$2" in
repos/afrase/nushi/actions/runs/77/attempts/2) file=attempt ;;
"repos/afrase/nushi/actions/runs/77/attempts/2/jobs?per_page=100") file=jobs ;;
"repos/afrase/nushi/check-runs/555/annotations?per_page=100")
  file=annotations
  if [ -f "$dir/late.json" ]; then mv "$dir/late.json" "$dir/now.json"; file=now; fi ;;
*) echo "fake gh: $*" >&2; exit 1 ;;
esac
[ "$1 $3" = "api --jq" ] && exec jq -r "$4" "$dir/$file.json"
`

func TestOnlyAJobWithNoRunnerIsUnassigned(t *testing.T) {
	if _, err := exec.LookPath("jq"); err != nil {
		testcheck.Lacks(t, "jq, to stand in for gh's --jq")
	}
	script := releaseStep(t, "unassigned", "check")
	note := func(level, message string) object { return object{"annotation_level": level, "message": message} }
	lost, busy := note("failure", notAcquired), note("notice", capacity)
	running := object{"status": "in_progress", "conclusion": nil, "run_started_at": attemptAt}
	other := object{"id": 1, "name": "Build the Linux app (arm64)", "conclusion": "success"}
	const broken = "{"
	for _, tc := range []struct {
		name string
		// The answers, a string as it is; nil for the ones of a job no runner took.
		attempt, jobs, annotations, late any
		want                             bool
	}{
		{name: "no runner took it", want: true},
		{name: "without the capacity notice", annotations: []object{lost}, want: true},
		{name: "its annotations a moment late", late: []object{}, want: true},

		{name: "a runner had it", jobs: []object{lostJob(object{"runner_id": 9})}},
		{name: "a named runner had it", jobs: []object{lostJob(object{"runner_name": "GitHub Actions 9"})}},
		{name: "no word of a runner", jobs: []object{lostJob(object{"runner_id": nil, "runner_name": nil})}},
		{name: "it began a step", jobs: []object{lostJob(object{"steps": []object{{"name": "Set up job"}}})}},
		{name: "no word of its steps", jobs: []object{lostJob(object{"steps": nil})}},
		{name: "it failed", jobs: []object{lostJob(object{"conclusion": "failure"})}},
		{name: "it succeeded", jobs: []object{lostJob(object{"conclusion": "success"})}},
		{name: "it was skipped", jobs: []object{lostJob(object{"conclusion": "skipped"})}},
		{name: "it still waits", jobs: []object{lostJob(object{"status": "queued", "conclusion": nil})}},
		{name: "it isn't over", jobs: []object{lostJob(object{"status": "in_progress"})}},
		{name: "another kind of runner", jobs: []object{lostJob(object{"labels": []string{"macos-26-intel"}})}},
		{name: "another commit", jobs: []object{lostJob(object{"head_sha": "bad"})}},
		{name: "another run", jobs: []object{lostJob(object{"run_id": 78})}},
		{name: "another attempt's number", jobs: []object{lostJob(object{"run_attempt": 1})}},
		{name: "kept from an earlier attempt", jobs: []object{lostJob(object{
			"started_at": "2030-01-02T09:00:09Z", "completed_at": "2030-01-02T09:15:10Z",
		})}},
		{name: "no times", jobs: []object{lostJob(object{"started_at": nil, "completed_at": nil})}},
		{name: "another job", jobs: []object{lostJob(object{"name": "Sign the app (macOS) / Sign"})}},
		{name: "two of its name", jobs: []object{lostJob(nil), lostJob(nil)}},
		{name: "no jobs", jobs: []object{}},

		{name: "the run was cancelled", attempt: object{"conclusion": "cancelled", "run_started_at": attemptAt}},
		{name: "the attempt has no time", attempt: object{"conclusion": nil}},

		{name: "cancelled in the queue", annotations: []object{note("failure", "The run was canceled by @someone."), busy}},
		{name: "cancelled as well", annotations: []object{lost, note("failure", "The operation was canceled.")}},
		{name: "timed out", annotations: []object{note("failure", "The job has exceeded the maximum execution time of 20m0s")}},
		{name: "a message like it", annotations: []object{note("failure", notAcquired+".")}},
		{name: "a mere notice", annotations: []object{note("notice", notAcquired)}},
		{name: "no annotations", annotations: []object{}},

		{name: "no answer on the attempt", attempt: broken},
		{name: "no answer on the jobs", jobs: broken},
		{name: "no answer on the annotations", annotations: broken},
		{name: "empty answers", attempt: " ", jobs: " ", annotations: " "},
	} {
		bin := t.TempDir()
		testcheck.NoErr(t, os.WriteFile(filepath.Join(bin, "gh"), []byte(attemptGH), 0o700))
		testcheck.NoErr(t, os.WriteFile(filepath.Join(bin, "sleep"), []byte("#!/bin/sh\n"), 0o700))
		put := func(file string, answer, usual any) {
			if answer == nil {
				answer = usual
			}
			if text, ok := answer.(string); ok {
				testcheck.Write(t, filepath.Join(bin, file), text)
			} else {
				testcheck.Write(t, filepath.Join(bin, file), testcheck.JSON(t, answer))
			}
		}
		if jobs, ok := tc.jobs.([]object); ok {
			tc.jobs = object{"jobs": append([]object{other}, jobs...)}
		}
		put("attempt.json", tc.attempt, running)
		put("jobs.json", tc.jobs, object{"jobs": []object{other, lostJob(nil)}})
		put("annotations.json", tc.annotations, []object{lost, busy})
		if tc.late != nil {
			put("late.json", tc.late, nil)
		}
		out := filepath.Join(t.TempDir(), "output")
		testcheck.Write(t, out, "")
		cmd := exec.Command("bash", "-e", "-c", script)
		cmd.Env = []string{"PATH=" + bin + ":" + os.Getenv("PATH"), "GITHUB_REPOSITORY=afrase/nushi", "GITHUB_OUTPUT=" + out,
			"RUN=77", "ATTEMPT=2", "SHA=c0ffee"}
		for name, v := range readWorkflow(t, "release.yml").Jobs["unassigned"].Steps[0].Env {
			if !strings.Contains(v, "${{") {
				cmd.Env = append(cmd.Env, name+"="+v)
			}
		}
		printed, err := cmd.CombinedOutput()
		if err != nil {
			t.Errorf("%s: %v\n%s", tc.name, err, printed)
		}
		got, err := os.ReadFile(out)
		testcheck.NoErr(t, err)
		if want := map[bool]string{true: "app=unassigned\n"}[tc.want]; string(got) != want {
			t.Errorf("%s: gave %q, want %q\n%s", tc.name, got, want, printed)
		}
	}
}

// Which releases an Intel Mac builds, and that one it built is finished as
// any other. GitHub's result for a job no runner took is neither 'failure'
// nor 'cancelled' (seen on 115 attempts up to v0.79.0), and what it is
// isn't written anywhere, so it may be anything here.
func TestReleaseBuildsOnIntelOnlyWithoutAnArm64Mac(t *testing.T) {
	const finished = "publish casks undraft tap"
	for _, result := range []string{"abandoned", "skipped", "cancelled", "unheard of"} {
		lost := map[string]string{"app": result}
		with := func(job, result string) map[string]string {
			ends := maps.Clone(lost)
			ends[job] = result
			return ends
		}
		for _, tc := range []struct {
			name         string
			run          releaseRun
			ran, skipped string
		}{
			{"no Mac", releaseRun{unassigned: "unassigned", ends: lost}, "unassigned intel sign report " + finished, "withdraw"},
			{"no Mac again", releaseRun{attempt: "2", unassigned: "unassigned", ends: lost}, "unassigned intel sign report " + finished, "reuse withdraw"},
			{"no evidence", releaseRun{ends: lost}, "unassigned withdraw report", "intel sign " + finished},
			{"a failed check", releaseRun{unassigned: "unassigned", ends: with("unassigned", "failure")}, "withdraw report", "intel sign " + finished},
			{"cancelled before the check", releaseRun{unassigned: "unassigned", ends: lost, cancelledAfter: "app"}, "withdraw report", "unassigned intel sign " + finished},
			{"cancelled after the check", releaseRun{unassigned: "unassigned", ends: lost, cancelledAfter: "unassigned"}, "unassigned withdraw report", "intel sign " + finished},
			{"cancelled after the build", releaseRun{unassigned: "unassigned", ends: lost, cancelledAfter: "intel"}, "intel withdraw report", "sign " + finished},
			{"by hand", releaseRun{event: "workflow_dispatch", unassigned: "unassigned", ends: lost}, "report", "unassigned intel sign withdraw " + finished},
			{"Intel fails", releaseRun{unassigned: "unassigned", ends: with("intel", "failure")}, "unassigned withdraw report", "sign " + finished},
			{"no Intel Mac", releaseRun{unassigned: "unassigned", ends: with("intel", result)}, "unassigned withdraw report", "sign " + finished},
			{"not signed", releaseRun{unassigned: "unassigned", ends: with("sign", "failure")}, "intel withdraw report", finished},
		} {
			if tc.run.event == "" {
				tc.run.event = "release"
			}
			if tc.run.attempt == "" {
				tc.run.attempt = "1"
			}
			if result == "skipped" && tc.name == "no Intel Mac" {
				continue // A skipped job's result is the walk's own.
			}
			wantJobs(t, tc.name+", "+result, runRelease(t, tc.run), tc.ran, tc.skipped)
		}
	}
}

// The Intel Mac builds as the arm64 one does, from the same commit, and is
// given as little: the check asks about that job, and holds no code.
func TestIntelBuildsAsTheAppJobDoes(t *testing.T) {
	jobs := readWorkflow(t, "release.yml").Jobs
	app, intel, check := jobs["app"], jobs["intel"], jobs["unassigned"]
	if !reflect.DeepEqual(app.Steps, intel.Steps) || !reflect.DeepEqual(app.Env, intel.Env) || len(app.Steps) == 0 {
		t.Error("the two builds differ")
	}
	if intel.RunsOn != "macos-26-intel" {
		t.Errorf("the Intel build runs on %s", intel.RunsOn)
	}
	for _, s := range intel.Steps {
		if strings.Contains(s.Uses, "setup-go@") || strings.Contains(s.Uses, "flutter-action@") {
			if s.With["cache"] != "${{ runner.arch == 'ARM64' }}" {
				t.Errorf("%s caches on Intel", s.Uses)
			}
		}
	}
	if want := map[string]string{"contents": "read"}; !maps.Equal(app.Permissions, want) || !maps.Equal(intel.Permissions, want) {
		t.Errorf("the builds may %v and %v", app.Permissions, intel.Permissions)
	}
	if want := map[string]string{"actions": "read", "checks": "read"}; !maps.Equal(check.Permissions, want) || len(check.Steps) != 1 || check.Steps[0].Uses != "" {
		t.Errorf("the check may %v, in %d steps", check.Permissions, len(check.Steps))
	}
	env := check.Steps[0].Env
	if env["APP"] != app.Name || env["LABEL"] != app.RunsOn || env["LOST"] != notAcquired {
		t.Errorf("the check asks about %q on %q", env["APP"], env["LABEL"])
	}
}
