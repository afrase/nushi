// Package browser shows the user a web page in their own browser.
package browser

import (
	"context"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"runtime"

	"github.com/afrase/nushi/internal/procgroup"
	"github.com/afrase/nushi/internal/shellenv"
)

// opener is the program that hands a page to the user's browser.
var opener = map[string]string{"darwin": "open", "linux": "xdg-open"}[runtime.GOOS]

// ErrNotAPage says that an address isn't a web page's. It may be a server's
// making, so it isn't quoted.
var ErrNotAPage = errors.New("the address to open isn't a web page's")

// Open shows page, an http or https address, and doesn't wait for more than the
// opener's start. The address goes to it as one argument, through no shell. It
// runs in a session of its own: a browser it starts, when none runs yet, would
// otherwise join the process group of whoever asked and die with it.
func Open(ctx context.Context, page string) error {
	u, err := url.Parse(page)
	if err != nil || u.Scheme != "https" && u.Scheme != "http" || u.Host == "" {
		return ErrNotAPage
	}
	if opener == "" {
		return errors.New("Nushi can't open a browser on this system")
	}
	cmd := exec.CommandContext(context.WithoutCancel(ctx), opener, page) //nolint:gosec // a web address, an argument, no shell
	cmd.Env = shellenv.Merge(os.Environ(), nil)                          // without Nushi's own variables
	procgroup.Session(cmd)
	if err := cmd.Start(); err != nil {
		return errors.New("the browser didn't open")
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
