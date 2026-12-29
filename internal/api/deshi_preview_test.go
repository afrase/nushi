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
