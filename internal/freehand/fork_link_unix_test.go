//go:build unix

package freehand

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/freehand/freehandtest"
	"github.com/afrase/nushi/internal/realpath"
	"github.com/afrase/nushi/internal/testcheck"
)

// A link where a copied file or folder of the session should be fails
// the fork, nothing read through it: no copy is left, nor the temp
// folder, and the original and the link's target are as they were
// (docs/security/running-agents.md's Freehand bridge).
func TestForkRefusesLinks(t *testing.T) {
	for _, c := range []struct {
		name, link, want string
		target           func(home, outside string) string
	}{
		{"journal", "log/journal.jsonl", "isn't a plain file", func(_, o string) string { return filepath.Join(o, "secret.txt") }},
		{"config", "config.json", "isn't a plain file", func(_, o string) string { return filepath.Join(o, "secret.txt") }},
		{"an image", "images/0002.png", "isn't a plain file", func(_, o string) string { return filepath.Join(o, "secret.txt") }},
		{"an image as sent", "image-blobs/7c1e", "isn't a plain file", func(_, o string) string { return filepath.Join(o, "secret.txt") }},
		{"images as sent", "image-blobs", "image-blobs is a link", func(_, o string) string { return o }},
		{"log folder", "log", "log is a link", func(_, o string) string { return o }},
		{"state folder", ".state", ".state is a link", func(_, o string) string { return o }},
		{"session folder", "", "Session not found", func(h, _ string) string {
			return filepath.Join(h, "sessions", "20261211-091000-ab12cd")
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			home, from, to, outside := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
			testcheck.Write(t, filepath.Join(outside, "secret.txt"), "not Freehand's")
			sid := inventSession(t, home, realpath.Of(from))
			at := filepath.Join(home, "sessions", sid)
			if c.link != "" {
				at = filepath.Join(at, filepath.FromSlash(c.link))
			} else { // the session's folder itself, a link to a real session's
				testcheck.NoErr(t, os.Rename(at, c.target(home, outside)))
			}
			target := c.target(home, outside)
			testcheck.NoErr(t, os.RemoveAll(at))
			testcheck.NoErr(t, os.Symlink(target, at))
			before := files(t, filepath.Join(home, "sessions"))
			kept := files(t, outside)

			p := storeBridge(t, freehandtest.New(home))
			_, err := p.ForkSession(context.Background(), &acp.ForkSessionRequest{SessionID: acp.SessionID(sid), Cwd: to})
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("fork = %v, want %q", err, c.want)
			}
			if now := files(t, filepath.Join(home, "sessions")); !maps.Equal(now, before) {
				t.Errorf("the sessions folder changed: %v", slices.Sorted(maps.Keys(now)))
			}
			if _, inHome := sessions(t, home); !slices.Equal(inHome, []string{"sessions"}) {
				t.Errorf("left in home: %v", inHome)
			}
			if now := files(t, outside); !maps.Equal(now, kept) {
				t.Error("the link's target changed")
			}
		})
	}
}
