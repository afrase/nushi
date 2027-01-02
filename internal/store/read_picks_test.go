package store

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// ReadPicks gives all of an agent's picks or an error that tells nothing of the
// file, and leaves the file as it is, where Picks gives what it can and sets one
// that doesn't parse aside.
func TestReadPicksChangesNothing(t *testing.T) {
	good := map[string]string{"model": "north/rye", "heat": "high"}
	const own = `"oven": {"mode": "plan", "picks": {"model": "north/rye", "heat": "high"}}`
	for name, tc := range map[string]struct {
		body  string
		want  map[string]string
		fails bool
	}{
		"valid":                       {body: `{` + own + `}`, want: good},
		"no picks":                    {body: `{"oven": {"mode": "plan"}}`},
		"another agent's":             {body: `{"kiln": {"picks": {"model": "clay"}}}`},
		"null":                        {body: `null`},
		"a newer build's other agent": {body: `{"kiln": 5, ` + own + `}`, want: good},
		"cut off":                     {body: `{` + own, fails: true},
		"empty":                       {fails: true},
		"a typo":                      {body: `{"oven": {"picks": {"model": hush}}}`, fails: true},
		"a list":                      {body: `["hush"]`, fails: true},
		"an entry of another shape":   {body: `{"oven": "hush"}`, fails: true},
		"picks of another shape":      {body: `{"oven": {"picks": ["hush"]}}`, fails: true},
		"a mode of another shape":     {body: `{"oven": {"mode": ["hush"], "picks": {"model": "north/rye"}}}`, fails: true},
		"a model of null":             {body: `{"oven": {"picks": {"model": null, "heat": "high"}}}`, fails: true},
		"an effort of null":           {body: `{"oven": {"picks": {"model": "north/rye", "heat": null}}}`, fails: true},
		"one pick of another shape":   {body: `{"oven": {"picks": {"model": "north/rye", "hush": 5}}}`, fails: true},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "agents.json")
			testcheck.Write(t, path, tc.body)
			got, err := New(dir).ReadPicks("oven")
			if (err != nil) != tc.fails || !maps.Equal(got, tc.want) {
				t.Errorf("%v, %v; want %v, an error %v", got, err, tc.want, tc.fails)
			}
			if err != nil && (strings.Contains(err.Error(), "hush") || strings.Contains(err.Error(), dir)) {
				t.Errorf("the error tells of the file: %v", err)
			}
			if b, err := os.ReadFile(path); err != nil || string(b) != tc.body {
				t.Errorf("the file has %q, %v", b, err)
			}
			if left, err := os.ReadDir(dir); err != nil || len(left) != 1 {
				t.Errorf("the folder has %v, %v", left, err)
			}
		})
	}
}

// With no file nothing was picked, and none is made. One that can't be read is an
// error without its path.
func TestReadPicksWithNoFileToRead(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	if got, err := s.ReadPicks("oven"); err != nil || len(got) != 0 {
		t.Errorf("with no file: %v, %v", got, err)
	}
	if left, err := os.ReadDir(dir); err != nil || len(left) != 0 {
		t.Errorf("the folder has %v, %v", left, err)
	}
	testcheck.NoErr(t, os.Mkdir(filepath.Join(dir, "agents.json"), 0o700))
	if got, err := s.ReadPicks("oven"); err == nil || got != nil || strings.Contains(err.Error(), dir) {
		t.Errorf("with a folder in its place: %v, %v", got, err)
	}
}

// The ordinary read still sets a broken file aside after ReadPicks refused it, and
// the next pick is kept.
func TestPicksStillRecoversAfterReadPicks(t *testing.T) {
	dir := t.TempDir()
	testcheck.Write(t, filepath.Join(dir, "agents.json"), broken)
	s := New(dir)
	if _, err := s.ReadPicks("oven"); err == nil || len(asideOf(t, dir, "agents.json")) != 0 {
		t.Errorf("ReadPicks: %v, set aside %v", err, asideOf(t, dir, "agents.json"))
	}
	if got := s.Picks("oven"); len(got) != 0 || len(asideOf(t, dir, "agents.json")) != 1 {
		t.Errorf("Picks: %v, set aside %v", got, asideOf(t, dir, "agents.json"))
	}
	testcheck.NoErr(t, s.SetPick("oven", "model", "north/rye"))
	if got, err := s.ReadPicks("oven"); err != nil || got["model"] != "north/rye" {
		t.Errorf("after a pick: %v, %v", got, err)
	}
}

// Picks are read whole while others are made, and each reader has its own.
func TestReadPicksWhileOthersPick(t *testing.T) {
	s := New(t.TempDir())
	testcheck.NoErr(t, s.SetPick("oven", "model", "north/rye"))
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 10 {
				if err := s.SetPick("oven", "heat", "high"); err != nil {
					t.Error(err)
				}
			}
		})
		wg.Go(func() {
			for range 10 {
				got, err := s.ReadPicks("oven")
				if err != nil || got["model"] != "north/rye" {
					t.Errorf("%v, %v", got, err)
					return
				}
				got["model"] = "the reader's own"
			}
		})
	}
	wg.Wait()
}
