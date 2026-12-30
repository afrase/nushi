package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
)

// Keep the tools on a contributor's PATH at the versions Make and CI use.
// gopls is only a development tool, so mise alone pins it.
func TestMiseGoVersions(t *testing.T) {
	var config struct {
		Tools map[string]string `toml:"tools"`
	}
	if _, err := toml.DecodeFile(filepath.Join(repoRoot, "mise.toml"), &config); err != nil {
		t.Fatal(err)
	}
	for _, pin := range []struct{ tool, file, key string }{
		{"go", "go.mod", "go"},
		{"go:github.com/golangci/golangci-lint/v2/cmd/golangci-lint", "tools/lint/go.mod", "github.com/golangci/golangci-lint/v2"},
		{"go:golang.org/x/vuln/cmd/govulncheck", "tools/lint/go.mod", "golang.org/x/vuln"},
	} {
		var want string
		for _, line := range lines(t, pin.file) {
			if f := strings.Fields(line); len(f) >= 2 && f[0] == pin.key {
				want = strings.TrimPrefix(f[1], "v")
				break
			}
		}
		if want == "" {
			t.Fatalf("no version for %s in %s", pin.key, pin.file)
		}
		if got := config.Tools[pin.tool]; got != want {
			t.Errorf("mise.toml pins %s to %q, want %q from %s", pin.tool, got, want, pin.file)
		}
	}
}
