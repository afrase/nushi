//go:build unix

package freehand

import (
	"os"
	"path/filepath"
	"testing"

	acp "github.com/afrase/acp-go/unstable"
)

// No link is followed to the numbers: not the session's folder, its .state
// folder or either file.
func TestReadUsageFollowsNoLink(t *testing.T) {
	const sid = "20261208-000001-a1b2c3"
	for _, link := range []string{"", sid, sid + "/.state", sid + "/.state/meta.json", sid + "/config.json"} {
		t.Run(link, func(t *testing.T) {
			home := t.TempDir()
			sessions := filepath.Join(home, "sessions")
			writeFillFile(t, filepath.Join(sessions, sid, "config.json"), map[string]any{})
			writeFill(t, home, acp.SessionID(sid), 100, 1000)
			if link != "" {
				// Inside sessions/, where os.Root alone would follow it.
				at, moved := filepath.Join(sessions, link), filepath.Join(sessions, "moved")
				if err := os.Rename(at, moved); err != nil {
					t.Fatal(err)
				}
				target, err := filepath.Rel(filepath.Dir(at), moved)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(target, at); err != nil {
					t.Fatal(err)
				}
			}
			b := &bridge{cfg: Config{Home: home}}
			if u, _, ok := b.readUsage(sid); ok != (link == "") {
				t.Errorf("readUsage = %+v, %v", u, ok)
			}
		})
	}
}
