//go:build unix

package deshi

import (
	"io/fs"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	harness "github.com/afrase/deshi"
	"github.com/afrase/deshi/fake"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// connect adds a connection to another fake server with these models, which is
// asked for them once if there are any.
func (g *garden) connect(name string, models ...fake.Model) *fake.Server {
	g.t.Helper()
	server := fake.New()
	server.SetModels(models...)
	web := httptest.NewServer(server)
	g.t.Cleanup(web.Close)
	lib, err := g.host.harness()
	testcheck.NoErr(g.t, err)
	testcheck.NoErr(g.t, lib.SaveConnection(harness.Connection{Name: name, API: harness.APIMessages, BaseURL: web.URL, KeyEnv: "GARDEN_KEY"}))
	if len(models) > 0 {
		_, err = lib.Refresh(g.t.Context(), name)
		testcheck.NoErr(g.t, err)
	}
	return server
}

// files are all files and folders below dir, each with what it holds.
func files(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	testcheck.NoErr(t, filepath.WalkDir(dir, func(path string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			out[path] = ""
			return err
		}
		data, err := os.ReadFile(path) //nolint:gosec // a file of the test's
		out[path] = string(data)
		return err
	}))
	return out
}

// saved is a line a model: what picks it, its provider, id, name and efforts.
func saved(s model.SavedModels) []string {
	known := map[model.EffortsKnown]string{model.EffortsUnknown: "unknown", model.EffortsNone: "none", model.EffortsUnconfirmed: "unconfirmed", model.EffortsConfirmed: "confirmed"}
	var out []string
	for _, m := range s.Models {
		line := []string{m.Value, m.Provider, m.ID, m.Name, known[m.Efforts]}
		for _, v := range m.Effort.Values {
			line = append(line, v.Value)
		}
		out = append(out, strings.Join(line, "|"))
	}
	return out
}

func wantSaved(t *testing.T, h *Host, state model.SavedState, providers string, models ...string) {
	t.Helper()
	s, err := h.SavedModels()
	testcheck.NoErr(t, err)
	if got := strings.Join(s.Providers, " "); s.State != state || got != providers || s.Partial {
		t.Errorf("state %d of %q, partial %v; want %d of %q", s.State, got, s.Partial, state, providers)
	}
	if got := saved(s); !slices.Equal(got, models) {
		t.Errorf("the models are\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(models, "\n"))
	}
}

// Every connection's models come from the files, each once by connection and
// id, with those the user typed. No server is asked and nothing is written.
func TestSavedModels(t *testing.T) {
	g := newGarden(t)
	twice := fake.Model{ID: "hill/rose/1", Name: "Later rose", Adaptive: true, Efforts: []string{"low", "high"}}
	g.server.SetModels(twice, twice, fake.Model{ID: "fern-1"})
	g.change(func(c *harness.Connection) {
		c.Limits = map[string]harness.Limits{"typed/moss": {Window: 9000}}
		c.Models = map[string]harness.Said{"fern-1": {NoEffort: true}, "ivy-1": {Efforts: []string{"medium"}}}
	})
	_, err := g.host.TestConnection(t.Context(), "shed")
	testcheck.NoErr(t, err)
	pond := g.connect("pond", fake.Model{ID: "hill/rose/1", Name: "Water rose", Adaptive: true, Efforts: []string{"medium"}})
	bare := g.connect("bare")
	requests := func() int { return len(g.server.Requests()) + len(pond.Requests()) + len(bare.Requests()) }

	home := os.Getenv("DESHI_HOME")
	lists := filepath.Join(home, "models.json")
	kept, err := os.ReadFile(lists)
	testcheck.NoErr(t, err)
	if n := strings.Count(string(kept), "Later rose"); n != 2 {
		t.Fatalf("the rose is listed %d times", n)
	}
	testcheck.Write(t, lists, strings.Replace(string(kept), "Later rose", "Rose", 1))
	before, asked := files(t, home), requests()
	wantSaved(t, &Host{}, model.SavedKnown, "shed pond bare",
		"shed/hill/rose/1|shed|hill/rose/1|Rose|confirmed|default|low|high",
		"shed/fern-1|shed|fern-1|fern-1|none",
		"shed/ivy-1|shed|ivy-1|ivy-1|confirmed|default|medium",
		"shed/typed/moss|shed|typed/moss|typed/moss|unknown",
		"pond/hill/rose/1|pond|hill/rose/1|Water rose|confirmed|default|medium")
	if n := requests() - asked; n != 0 {
		t.Errorf("%d requests", n)
	}
	if after := files(t, home); !reflect.DeepEqual(after, before) {
		t.Errorf("deshi's folder had %d files and folders and has %d, or they changed", len(before), len(after))
	}
	if _, err := os.Stat(filepath.Join(home, "sessions")); !os.IsNotExist(err) {
		t.Errorf("there is a folder of chats: %v", err)
	}
}

// The model of an open chat stays in the chat's own options when its server
// drops it, and isn't offered to a new one.
func TestSavedModelsHaveNoneOfAChats(t *testing.T) {
	g := newGarden(t)
	sid := g.chat()
	g.pick(sid, effortOption, "high")
	g.server.SetModels(fake.Model{ID: "fern-1"})
	_, err := g.host.TestConnection(t.Context(), "shed")
	testcheck.NoErr(t, err)
	s, err := g.session(sid)
	testcheck.NoErr(t, err)
	options := s.options()
	if !slices.ContainsFunc(options[0].Values, func(v model.ConfigValue) bool { return v.Value == "shed/rose-1" }) || len(options) != 2 || options[1].Current != "high" {
		t.Errorf("the chat's options are %+v", options)
	}
	wantSaved(t, g.host, model.SavedKnown, "shed", "shed/fern-1|shed|fern-1|fern-1|none")
}

// Without a connection, or with one that has no model, there is something to
// set up. Looking makes no folder.
func TestSavedModelsBeforeSetup(t *testing.T) {
	home := filepath.Join(t.TempDir(), "deshi")
	t.Setenv("DESHI_HOME", home)
	wantSaved(t, &Host{}, model.SavedNeedsSetup, "")
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Errorf("deshi's folder is there: %v", err)
	}
	(&garden{t: t, host: &Host{}}).connect("bare")
	wantSaved(t, &Host{}, model.SavedNeedsSetup, "bare")
}

// What can't be read isn't taken for what isn't there.
func TestSavedModelsThatCannotBeRead(t *testing.T) {
	g := newGarden(t)
	home := os.Getenv("DESHI_HOME")
	lists := filepath.Join(home, "models.json")
	good, err := os.ReadFile(lists)
	testcheck.NoErr(t, err)

	g.connect("pond", fake.Model{ID: "lily-1"})
	both, err := os.ReadFile(lists)
	testcheck.NoErr(t, err)
	testcheck.Write(t, lists, strings.Replace(string(both), `"pond": {`, `"pond": 7, "gone": {`, 1))
	s, err := g.host.SavedModels()
	if err != nil || !s.Partial || s.State != model.SavedKnown || len(s.Models) != 2 || !slices.Equal(s.Providers, []string{"shed", "pond"}) {
		t.Errorf("with one list broken: %+v, %v", s, err)
	}

	testcheck.Write(t, lists, "{")
	if s, err := g.host.SavedModels(); err == nil {
		t.Errorf("with every list broken: %+v", s)
	}
	testcheck.Write(t, lists, string(good))
	testcheck.Write(t, filepath.Join(home, "connections.json"), "{")
	if s, err := g.host.SavedModels(); err == nil {
		t.Errorf("with the connections broken: %+v", s)
	}
	t.Setenv("DESHI_HOME", "deshi")
	if s, err := g.host.SavedModels(); err == nil {
		t.Errorf("with no absolute folder: %+v", s)
	}
}

// A listed model without an id, as in a file that somebody broke, can't be picked.
// It is left out as one that can't be read, and isn't the only choice.
func TestSavedModelsWithoutAnID(t *testing.T) {
	g := newGarden(t)
	g.server.SetModels(fake.Model{ID: "rose-1"}, fake.Model{ID: "fern-1"})
	_, err := g.host.TestConnection(t.Context(), "shed")
	testcheck.NoErr(t, err)
	lists := filepath.Join(os.Getenv("DESHI_HOME"), "models.json")
	drop := func(id string) {
		t.Helper()
		kept, err := os.ReadFile(lists)
		testcheck.NoErr(t, err)
		without := strings.Replace(string(kept), `"id": "`+id+`"`, `"id": ""`, 1)
		if without == string(kept) {
			t.Fatalf("%s isn't in the file", id)
		}
		testcheck.Write(t, lists, without)
	}
	drop("rose-1")
	s, err := g.host.SavedModels()
	if err != nil || !s.Partial || s.State != model.SavedKnown || len(s.Models) != 1 || s.Models[0].Value != "shed/fern-1" {
		t.Errorf("with one of two: %+v, %v", s, err)
	}
	drop("fern-1")
	if s, err := g.host.SavedModels(); err == nil {
		t.Errorf("with none that has an id: %+v", s)
	}
}

// Levels that only most other models take are marked so, with the note that a
// chat's menu has.
func TestSavedEffortsThatNobodyConfirmed(t *testing.T) {
	m := savedModel("shed", harness.Model{ID: "ivy-1", Efforts: []string{"low"}, EffortsFrom: harness.FromOthers})
	if m.Efforts != model.EffortsUnconfirmed || m.Effort.Note != noteOn(harness.FromOthers) || m.Effort.Current != noEffort {
		t.Errorf("it is %+v", m)
	}
}
