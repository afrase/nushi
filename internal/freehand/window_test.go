package freehand

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// A model pick writes the model's context window as Freehand's own pick
// does: the user's for the model, the connection's, models.json's, then
// Freehand's own tables; null, never the last model's, for one nobody
// knows. Freehand's tables are asked once a model.
func TestAPickWritesTheModelsWindow(t *testing.T) {
	const cache = `{"models":{"meadow-2":{"context_window":300000}}}`
	for _, c := range []struct {
		what, config, cache, pick string
		want                      int
		asked                     int
	}{
		{"the user's for the model", `"model_defaults":{"context_window":200000},"model_options":{"meadow-2":{"context_window":64000}}`, cache, "meadow-2", 64000, 0},
		{"the connection's", `"model_defaults":{"context_window":200000}`, cache, "meadow-2", 200000, 0},
		{"models.json's", `"model_defaults":{"context_window":null}`, cache, "meadow-2", 300000, 0},
		{"Freehand's own", `"model_defaults":{"context_window":null}`, cache, "meadow-3", 90000, 1},
		{"Freehand's own, with no models.json or defaults", `"workdir":"/work/otters"`, "", "meadow-3", 90000, 1},
		{"nobody's", `"model_defaults":{"context_window":null}`, cache, "meadow-4", 0, 1},
		{"Copilot's own pick of a model", `"provider":"copilot"`, cache, "auto", 0, 0},
	} {
		t.Run(c.what, func(t *testing.T) {
			home := t.TempDir()
			sid := "20261223-000001-a1b2c3"
			testcheck.Write(t, filepath.Join(home, "sessions", sid, "config.json"), `{"model":"meadow-1","context_window":128000,`+c.config+`}`)
			if c.cache != "" {
				testcheck.Write(t, filepath.Join(home, "models.json"), c.cache)
			}
			asked := 0
			b := &bridge{ctx: t.Context(), cfg: Config{Home: home, AskWindow: func(_ context.Context, name string) (int, error) {
				asked++
				if name == "meadow-3" {
					return 90000, nil
				}
				return 0, nil
			}}}
			for range 2 {
				file, _, next, err := b.prepareSessionConfig(sid, "model", c.pick)
				testcheck.NoErr(t, err)
				testcheck.NoErr(t, file.write(next))
				file.close()
				cfg := b.readSessionConfig(sid)
				if v, there := cfg.value("context_window"); cfg.tokens("context_window") != c.want || !there || c.want == 0 && v != nil {
					t.Errorf("wrote %v, want %d", v, c.want)
				}
			}
			if asked != c.asked {
				t.Errorf("asked Freehand %d times, want %d", asked, c.asked)
			}
		})
	}
}

// A session whose config.json has no window, as picks in Nushi left it,
// shows how full it is by what Freehand knows of its model, and one
// Freehand can't be asked about shows nothing.
func TestASessionWithoutAWindowShowsItsModels(t *testing.T) {
	home := t.TempDir()
	sid := "20261223-000002-d4e5f6"
	dir := filepath.Join(home, "sessions", sid)
	testcheck.Write(t, filepath.Join(dir, "config.json"), `{"model":"meadow-3","context_window":null}`)
	testcheck.Write(t, filepath.Join(dir, ".state", "meta.json"), `{"last_context_tokens":900,"cost_known":false}`)
	for _, c := range []struct {
		says int
		err  error
		want sessionUsage
	}{
		{90000, nil, sessionUsage{used: 900, size: 90000}},
		{0, nil, sessionUsage{}},
		{0, errors.New("no freehand"), sessionUsage{}},
	} {
		b := &bridge{ctx: t.Context(), cfg: Config{Home: home, AskWindow: func(context.Context, string) (int, error) { return c.says, c.err }}}
		if got, _, ok := b.readUsage(sid); !ok || got != c.want {
			t.Errorf("Freehand says %d, %v: usage %+v (%v), want %+v", c.says, c.err, got, ok, c.want)
		}
	}
}
