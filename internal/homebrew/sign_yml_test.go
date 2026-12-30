package homebrew

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/afrase/nushi/internal/testcheck"
)

// The release's signing job (sign.yml, ADR 0055) holds the signing key, so
// it runs on a fresh standard Intel Mac with only the signing scripts:
// GitHub's own three actions, no build tool, and the secrets in the import
// step alone.
func TestSignJobStaysIsolated(t *testing.T) {
	data, err := os.ReadFile("../../.github/workflows/sign.yml")
	testcheck.NoErr(t, err)
	var wf struct {
		Permissions map[string]string `yaml:"permissions"`
		Jobs        map[string]struct {
			RunsOn      string            `yaml:"runs-on"`
			Permissions map[string]string `yaml:"permissions"`
			Env         map[string]string `yaml:"env"`
			Steps       []struct {
				Name string            `yaml:"name"`
				Uses string            `yaml:"uses"`
				With map[string]string `yaml:"with"`
				Env  map[string]string `yaml:"env"`
				Run  string            `yaml:"run"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	testcheck.NoErr(t, yaml.Unmarshal(data, &wf))
	job, ok := wf.Jobs["sign"]
	if !ok || len(wf.Jobs) != 1 {
		t.Fatalf("sign.yml has %d jobs, want sign alone", len(wf.Jobs))
	}
	if job.RunsOn != "macos-26-intel" {
		t.Errorf("sign runs on %q", job.RunsOn)
	}
	for _, p := range []map[string]string{wf.Permissions, job.Permissions} {
		if len(p) != 1 || p["contents"] != "read" {
			t.Errorf("permissions are %v, want contents: read alone", p)
		}
	}
	for k, v := range job.Env {
		if strings.Contains(v, "secrets.") && v != "${{ secrets.NUSHI_SIGN_P12 != '' }}" {
			t.Errorf("the job's env %s holds a secret: every step would get it", k)
		}
	}

	pinned := regexp.MustCompile(`^actions/(checkout|download-artifact|upload-artifact)@[0-9a-f]{40}$`)
	secret := regexp.MustCompile(`secrets\.`)
	var checkouts int
	for _, s := range job.Steps {
		if s.Uses != "" && !pinned.MatchString(s.Uses) {
			t.Errorf("sign uses %s", s.Uses)
		}
		if strings.HasPrefix(s.Uses, "actions/checkout@") {
			checkouts++
			want := []string{
				"tools/check-bundle.sh", "tools/sign-app.sh", "tools/sign-keychain.sh", "tools/sign-release.sh",
				"packaging/signing-cert.sha256",
			}
			if got := strings.Fields(s.With["sparse-checkout"]); !slices.Equal(got, want) {
				t.Errorf("sign checks out %q, want only %q", got, want)
			}
			if s.With["sparse-checkout-cone-mode"] != "false" || s.With["persist-credentials"] != "false" {
				t.Errorf("checkout's settings are %v", s.With)
			}
		}
		if s.Name == "Import the signing certificate" {
			continue
		}
		for _, v := range append([]string{s.Run}, values(s.Env, s.With)...) {
			if secret.MatchString(v) {
				t.Errorf("step %q %s names a secret", s.Name, s.Uses)
			}
		}
	}
	if checkouts != 1 {
		t.Errorf("sign has %d checkouts, want one", checkouts)
	}
}

// values is every value of the maps.
func values(maps ...map[string]string) []string {
	var all []string
	for _, m := range maps {
		for _, v := range m {
			all = append(all, v)
		}
	}
	return all
}
