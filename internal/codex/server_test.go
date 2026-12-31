package codex

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/afrase/codex-acp-go/appserver"
	"github.com/afrase/codex-acp-go/appserver/appservertest"

	"github.com/afrase/nushi/internal/testcheck"
)

// An app-server is ready once initialize has its answer, which names
// Codex's version, and Close ends it.
func TestAServerOfItsOwn(t *testing.T) {
	f := appservertest.New()
	f.Codex()
	s, err := StartServer(t.Context(), appserver.Spec{Path: "/fake/codex", Args: []string{"app-server"}, Dir: t.TempDir()}, f.Spawn)
	testcheck.NoErr(t, err)
	if n := len(f.Calls("initialize")); n != 1 {
		t.Errorf("%d initializes", n)
	}
	s.Close()
	select {
	case <-f.Exited():
	default:
		t.Error("the app-server still runs")
	}
}

func TestAServersVersion(t *testing.T) {
	for ua, want := range map[string]string{"nushi/0.172.0 (Mac OS 26.1.0; arm64) unknown": "0.172.0", "Codex": "", "": ""} {
		if got := versionOf(ua); got != want {
			t.Errorf("%q: version %q, want %q", ua, got, want)
		}
	}
}

// A program that ends before it answers says why on stderr. That line can
// quote a secret of config.toml, so the error's words leave it out.
func TestAServerThatEndsAtOnce(t *testing.T) {
	self, gorace := testcheck.Self(t)
	dir := t.TempDir()
	_, err := StartServer(t.Context(), appserver.Spec{Path: self, Dir: dir, Env: append(os.Environ(), gorace, fakeQuits+"=bad key: OVEN_TOKEN=rye")}, nil)
	e, ok := errors.AsType[*StartError](err)
	if !ok || e.Said != "bad key: OVEN_TOKEN=rye" {
		t.Fatalf("err %v, said %+v", err, e)
	}
	if strings.Contains(err.Error(), "rye") {
		t.Errorf("the error quotes what Codex said: %v", err)
	}
	if _, err := StartServer(t.Context(), appserver.Spec{Path: filepath.Join(dir, "none"), Dir: dir}, nil); err == nil || !strings.HasPrefix(err.Error(), "Codex didn't start: ") {
		t.Errorf("no program: %v", err)
	}
}

// All that a program said has come only once it has ended, which Kill waits
// for: its output can end before that.
func TestWhatAServerSaidLast(t *testing.T) {
	said := ""
	r, w := io.Pipe()
	testcheck.NoErr(t, r.Close()) // it reads nothing more
	_, err := StartServer(t.Context(), appserver.Spec{}, func(appserver.Spec) (appserver.Proc, error) {
		return appserver.Proc{In: w, Out: strings.NewReader(""), Kill: func() { said = "bad key" }, Said: func() string { return said }}, nil
	})
	if e, ok := errors.AsType[*StartError](err); !ok || e.Said != "bad key" {
		t.Errorf("err %v, said %+v", err, e)
	}
}
