package homebrew

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// Mac runners are scarce, so no push or pull request takes one, whatever it
// changes: only Mac CI, nightly and by hand, runs CI's Mac job.
func TestOnlyMacCIUsesAMac(t *testing.T) {
	files, err := filepath.Glob("../../.github/workflows/*.yml")
	testcheck.NoErr(t, err)
	if len(files) == 0 {
		t.Fatal("no workflows")
	}
	for _, path := range files {
		file := filepath.Base(path)
		wf := readWorkflow(t, file)
		if len(wf.On) == 0 {
			t.Errorf("%s: no triggers read", file)
		}
		_, push := wf.On["push"]
		_, pull := wf.On["pull_request"]
		if !push && !pull {
			continue
		}
		for name, job := range wf.Jobs {
			if job.Uses != "" {
				t.Errorf("%s's %s calls %s, whose runners this test doesn't check", file, name, job.Uses)
			}
			mac := strings.Contains(fmt.Sprint(job.RunsOn, job.Strategy), "macos")
			if mac && (file != "ci.yml" || name != "mac") {
				t.Errorf("%s's %s uses a Mac on a push or a pull request", file, name)
			}
		}
	}

	// A push and a pull request have no inputs. The condition reads nothing
	// else (evaluate fails on what it isn't given), and the job waits for
	// nothing that Mac CI skips.
	mac := readWorkflow(t, "ci.yml").Jobs["mac"]
	if evaluate(t, mac.If, map[string]any{"inputs.mac_only": nil}) {
		t.Error("the Mac job runs on a push or a pull request")
	}
	if !evaluate(t, mac.If, map[string]any{"inputs.mac_only": true}) || len(mac.Needs) > 0 {
		t.Errorf("Mac CI's Mac job runs if %q, after %q", mac.If, mac.Needs)
	}

	macCI := readWorkflow(t, "mac.yml")
	if on := slices.Sorted(maps.Keys(macCI.On)); !slices.Equal(on, []string{"schedule", "workflow_dispatch"}) {
		t.Errorf("Mac CI runs on %q", on)
	}
	call := macCI.Jobs["mac"]
	if call.Uses != "./.github/workflows/ci.yml" || call.With["mac_only"] != "true" || call.With["ref"] != "${{ github.sha }}" {
		t.Errorf("Mac CI calls %q with %q", call.Uses, call.With)
	}
	for _, tc := range []struct {
		event, repo string
		want        bool
	}{
		{"schedule", "afrase/nushi", true},
		{"schedule", "fork/nushi", false},
		{"workflow_dispatch", "afrase/nushi", true},
		{"workflow_dispatch", "fork/nushi", true},
	} {
		if got := evaluate(t, call.If, map[string]any{"github.event_name": tc.event, "github.repository": tc.repo}); got != tc.want {
			t.Errorf("Mac CI is %v for %+v", got, tc)
		}
	}
}
