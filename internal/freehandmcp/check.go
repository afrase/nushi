package freehandmcp

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/afrase/nushi/internal/model"
)

// checkEach is the longest Nushi waits for one server's check, and
// toolsTimeout the seconds freehand waits for each of its answers
// (`--timeout`; it bounds each wait, not the run, which asks at least
// twice: docs/facts/freehand.md). checkAtOnce servers are checked at
// once.
var (
	checkEach    = 45 * time.Second
	toolsTimeout = "15"
	checkAtOnce  = 4
)

// Check has Freehand reach each of your servers as a chat's `freehand
// mcp tools` would (`freehand mcp tools NAME --json`: it starts a
// command's server or posts to a URL, lists its tools, and stops it;
// no model, no sign-in) and returns each one's state by name:
// "connected", or "failed" with Freehand's words (they may quote the
// command and the server's stderr: cleared of its env and header values,
// and masked again by features/mcp). An entry Freehand skips fails,
// saying so. A persistent server isn't checked ("unknown"): its first
// check would start a background process of Freehand's, outside the
// check's process group, which a chat's next call would reuse; nor is a
// name freehand would read as an option.
func (f Freehand) Check(ctx context.Context, _ string) ([]model.MCPServer, error) {
	servers, err := read()
	if err != nil || len(servers) == 0 {
		return nil, err
	}
	if f.Run == nil {
		return nil, errors.New("Freehand isn't set up")
	}
	if _, err := f.Run(); err != nil {
		return nil, err
	}
	names := slices.Sorted(maps.Keys(servers))
	out := make([]model.MCPServer, len(names))
	at := make(chan struct{}, checkAtOnce)
	var wg sync.WaitGroup
	for i, name := range names {
		e := parse(servers[name])
		out[i] = model.MCPServer{Name: name, State: "unknown"}
		switch {
		case !e.counted:
			out[i].State, out[i].Detail = "failed", "Freehand skips it: it has no command or URL"
		case e.persistent && !e.url:
			out[i].Detail = "Persistent: Nushi doesn't start Freehand's background process to check it"
		case name == "" || strings.HasPrefix(name, "-") || strings.ContainsFunc(name, unicode.IsControl):
			out[i].Detail = "Nushi doesn't check a server of this name"
		default:
			wg.Go(func() {
				at <- struct{}{}
				defer func() { <-at }()
				out[i].State, out[i].Detail = f.checkOne(ctx, name, e)
			})
		}
	}
	wg.Wait()
	return out, nil
}

// checkOne runs `freehand mcp tools NAME --json` for checkEach at most:
// exit 0 is connected; else failed, in Freehand's words without the
// leading "NAME: ".
func (f Freehand) checkOne(ctx context.Context, name string, e entry) (state, detail string) {
	ctx, cancel := context.WithTimeout(ctx, checkEach)
	defer cancel()
	ran, said, err := f.freehand(ctx, "mcp", "tools", name, "--json", "--timeout", toolsTimeout)
	if err == nil {
		return "connected", ""
	}
	if ran && ctx.Err() != nil {
		return "failed", fmt.Sprintf("Freehand didn't finish checking it in %s", checkEach)
	}
	said = strings.TrimSpace(said)
	if _, isExit := errors.AsType[*exec.ExitError](err); !isExit || said == "" {
		return "failed", err.Error()
	}
	said = strings.TrimPrefix(said, name+": ")
	return "failed", hide(cmp.Or(said, err.Error()), e.secrets)
}
