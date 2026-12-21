package codexmcp

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/afrase/nushi/internal/capped"
	"github.com/afrase/nushi/internal/procgroup"
)

// unshimmed is the codex that cli runs when cli is mise's shim (a link
// to mise itself), as `mise which codex` says it with the chats'
// environment, in dir, an empty folder; any other cli, and one mise
// can't tell, as it is. A change's copy is run on it, not on the shim:
// with the little environment a copy gets (copyEnv) mise doesn't find
// its installs, and given its folders it would add the variables its
// own config sets ([env], which may hold keys) to the copy's, beside a
// file anyone on the repository may have written.
func unshimmed(ctx context.Context, cli, dir string, env []string) string {
	mise, err := filepath.EvalSymlinks(cli)
	if err != nil || filepath.Base(mise) != "mise" || filepath.Base(cli) == "mise" {
		return cli
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, mise, "which", filepath.Base(cli)) //nolint:gosec // the mise the user's codex is a link to
	cmd.Dir, cmd.Env = dir, env
	procgroup.Bound(cmd)
	out := capped.Head{Max: maxOutput}
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return cli
	}
	path := strings.TrimSpace(out.String())
	if !filepath.IsAbs(path) || strings.ContainsAny(path, "\r\n") {
		return cli
	}
	return path
}
