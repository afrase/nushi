package api

import (
	"bytes"
	"log/slog"
	"reflect"
	"strings"
	"testing"

	"connectrpc.com/connect"

	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/testcheck"
)

func TestDeshiPreviewFields(t *testing.T) {
	c := client(t, New(Services{Connections: &fakeConnections{}}))
	list, err := c.ListConnections(t.Context(), connect.NewRequest(&nushiv1.ListConnectionsRequest{}))
	testcheck.NoErr(t, err)
	seen := map[string]bool{}
	for _, f := range list.Msg.TemplateFields {
		if seen[f.Name] || f.Description == "" {
			t.Errorf("duplicate or undocumented field %s", f.Name)
		}
		seen[f.Name] = true
		for _, plain := range []bool{false, true} {
			want := f.Git
			if plain {
				want = f.Plain
			}
			in := &nushiv1.PreviewDeshiPromptRequest{Text: "{{." + f.Name + "}}", Render: true, Plain: plain}
			out, err := c.PreviewDeshiPrompt(t.Context(), connect.NewRequest(in))
			testcheck.NoErr(t, err)
			if want == "" || want != out.Msg.Result || out.Msg.Problem != "" {
				t.Errorf("%s, plain=%t: got %v, want %s", f.Name, plain, out.Msg, want)
			}
		}
	}
	if len(seen) != reflect.TypeOf(gitExample).NumField() {
		t.Error("suggest every field of prompt.Data")
	}
}

func TestDeshiPreview(t *testing.T) {
	var log bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })
	sv := Services{Connections: &fakeConnections{}}
	c := client(t, New(sv))
	const draft = `Sample loaf: {{if .InGit}}{{.ProjectName}}{{else}}{{.OS}}{{end}} in {folder}`
	const badAtRuntime = `{{index .Folder 1000}}`
	for _, tc := range []struct {
		text                  string
		system, render, plain bool
		want, problem         string
	}{
		{draft, true, true, false, "Sample loaf: atlas in /work/atlas/web", ""},
		{draft, false, true, true, "Sample loaf: linux in {folder}", ""},
		{"{{if .InGit}}\n  Bake.\n{{end}}", false, true, false, "Bake.", ""},
		{badAtRuntime, false, false, false, "", ""},
		{badAtRuntime, false, true, false, "", "cannot evaluate"},
		{"Sample loaf: {{if .InGit}}", true, false, false, "", "syntax"},
		{"Sample loaf: {{.Env}}", false, true, false, "", "unknown field"},
		{strings.Repeat("🥖", 8001), false, false, false, "", "8000"},
		{strings.Repeat("🥖", 32001), true, true, false, "", "32000"},
	} {
		in := &nushiv1.PreviewDeshiPromptRequest{Text: tc.text, System: tc.system, Render: tc.render, Plain: tc.plain}
		r, err := c.PreviewDeshiPrompt(t.Context(), connect.NewRequest(in))
		testcheck.NoErr(t, err)
		if r.Msg.Result != tc.want || (r.Msg.Problem == "") != (tc.problem == "") || !strings.Contains(r.Msg.Problem, tc.problem) || strings.Contains(r.Msg.Problem, "Sample loaf") {
			t.Errorf("got %v, want %q, problem %q", r.Msg, tc.want, tc.problem)
		}
	}
	remote := client(t, serve(sv, "remote"))
	_, err := remote.PreviewDeshiPrompt(t.Context(), connect.NewRequest(&nushiv1.PreviewDeshiPromptRequest{Text: draft, Render: true}))
	if connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Errorf("remote preview: %v", err)
	}
	if strings.Contains(log.String(), "Sample loaf") {
		t.Error("draft or preview logged")
	}
}

func TestDeshiPreviewOverrides(t *testing.T) {
	c := client(t, New(Services{Connections: &fakeConnections{}}))
	preview := func(text string, values map[string]string) *nushiv1.PreviewDeshiPromptResponse {
		t.Helper()
		in := &nushiv1.PreviewDeshiPromptRequest{Text: text, System: true, Render: true, Overrides: values}
		out, err := c.PreviewDeshiPrompt(t.Context(), connect.NewRequest(in))
		testcheck.NoErr(t, err)
		return out.Msg
	}
	for _, field := range templateFields() {
		out := preview("{{."+field.Name+"}}", map[string]string{field.Name: field.Plain})
		if out.Problem != "" || out.Result != field.Plain {
			t.Errorf("override %s: %v", field.Name, out)
		}
	}
	const condition = `{{if and (not .InGit) (not .PruneContext) (gt .ContextWindow 128000) (not .ModelName)}}{folder}: {{.OS}}{{else}}original{{end}}`
	out := preview(condition, map[string]string{
		"InGit": "false", "PruneContext": "false", "ContextWindow": "200001",
		"Folder": "{{.Time}}", "ModelName": "",
	})
	if out.Result != "{{.Time}}: darwin" || out.Problem != "" {
		t.Errorf("expected typed conditions and literal values, got %v", out)
	}
	if got := preview(condition, nil); got.Result != "original" {
		t.Error("changed the preset for a later preview")
	}
	for _, values := range []map[string]string{
		{"InGit": "maybe"}, {"PruneContext": ""}, {"ContextWindow": "-1"}, {"ContextWindow": "1.1"},
		{"ContextWindow": "9223372036854775808"}, {"unknown": "private"}, {"Time": strings.Repeat("🍞", 1025)},
	} {
		got := preview(condition, values)
		if got.Problem == "" || got.Result != "" || strings.Contains(got.Problem, "private") {
			t.Errorf("expected a problem without the value, got %v", got)
		}
	}
}

func (*fakeConnections) PreviewGlobals() ([]string, string, string) {
	return []string{"nushi"}, "- mill: Grind flour.", ""
}

func TestDeshiPreviewGlobalsLocalOnly(t *testing.T) {
	sv := Services{Connections: &fakeConnections{}}
	in := connect.NewRequest(&nushiv1.PreviewDeshiGlobalsRequest{})
	got, err := client(t, New(sv)).PreviewDeshiGlobals(t.Context(), in)
	testcheck.NoErr(t, err)
	if len(got.Msg.Servers) != 1 || got.Msg.Servers[0] != "nushi" || got.Msg.Skills != "- mill: Grind flour." {
		t.Errorf("unexpected global preview: %v", got.Msg)
	}
	_, err = client(t, serve(sv, "remote")).PreviewDeshiGlobals(t.Context(), in)
	if connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Errorf("remote globals: %v", err)
	}
}
