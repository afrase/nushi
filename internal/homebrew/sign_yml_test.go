package homebrew

import (
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The release's signing job (sign.yml, ADR 0055) holds the signing key, so
// it runs on a fresh standard Intel Mac with only the signing scripts:
// GitHub's own three actions, no build tool, and the secrets in the import
// step alone.
func TestSignJobStaysIsolated(t *testing.T) {
	wf := readWorkflow(t, "sign.yml")
	job, ok := wf.Jobs["sign"]
	if !ok || len(wf.Jobs) != 1 {
		t.Fatalf("sign.yml has %d jobs, want sign alone", len(wf.Jobs))
	}
	if job.RunsOn != "macos-26-intel" {
		t.Errorf("sign runs on %q", job.RunsOn)
	}
	for _, p := range []map[string]string{wf.Permissions, job.Permissions} {
		if !maps.Equal(p, map[string]string{"contents": "read"}) {
			t.Errorf("permissions are %v, want contents: read alone", p)
		}
	}
	for k, v := range job.Env {
		if strings.Contains(v, "secrets.") && v != "${{ secrets.NUSHI_SIGN_P12 != '' }}" {
			t.Errorf("the job's env %s holds a secret: every step would get it", k)
		}
	}
	pinned := regexp.MustCompile(`^actions/(checkout|download-artifact|upload-artifact)@[0-9a-f]{40}$`)
	// stamp-mac.sh only for CI's app, which it runs nothing of.
	scripts := []string{
		"tools/check-bundle.sh", "tools/sign-app.sh", "tools/sign-keychain.sh", "tools/sign-release.sh",
		"packaging/signing-cert.sha256", "${{ inputs.build != '' && 'tools/stamp-mac.sh' || '' }}",
	}
	var checkouts int
	for _, s := range job.Steps {
		if s.Uses != "" && !pinned.MatchString(s.Uses) {
			t.Errorf("sign uses %s", s.Uses)
		}
		if strings.HasPrefix(s.Uses, "actions/checkout@") {
			checkouts++
			if got := strings.Split(strings.TrimSpace(s.With["sparse-checkout"]), "\n"); !slices.Equal(got, scripts) {
				t.Errorf("sign checks out %q, want only %q", got, scripts)
			}
			if s.With["sparse-checkout-cone-mode"] != "false" || s.With["persist-credentials"] != "false" {
				t.Errorf("checkout's settings are %v", s.With)
			}
		}
		if s.Name == "Import the signing certificate" {
			continue
		}
		values := slices.Concat([]string{s.Run}, slices.Collect(maps.Values(s.Env)), slices.Collect(maps.Values(s.With)))
		if strings.Contains(strings.Join(values, "\n"), "secrets.") {
			t.Errorf("step %q %s names a secret", s.Name, s.Uses)
		}
	}
	if checkouts != 1 {
		t.Errorf("sign has %d checkouts, want one", checkouts)
	}
}
