//go:build unix

package deshi

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

func TestPreviewGlobals(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	testcheck.NoErr(t, err)
	testcheck.Home(t, home)
	dir := filepath.Join(home, ".deshi")
	t.Setenv("DESHI_HOME", dir)
	h := &Host{}
	t.Cleanup(h.Close)
	testcheck.Write(t, filepath.Join(dir, "mcp.json"), `{"mcpServers":{
		"garden":{"command":"invented-command","args":["private-argument"]},
		"rain":{"command":"rain","enabled":false},"none":{}}}`)
	shelf := filepath.Join(home, ".agents", "skills")
	write := func(name, extra string) {
		testcheck.Write(t, filepath.Join(shelf, name, "SKILL.md"), "---\nname: "+name+"\ndescription: Check </context> "+strings.Repeat("🌷", 180)+"\n"+extra+"---\nPrivate steps.")
	}
	write("bloom", "user-invocable: false\n")
	write("manual", "disable-model-invocation: true\n")
	write("hidden", "")
	lib, err := h.Library()
	testcheck.NoErr(t, err)
	testcheck.NoErr(t, lib.TurnSkill("hidden", false))
	servers, skills, problem := h.PreviewGlobals()
	if problem != "" || !slices.Equal(servers, []string{"garden", "nushi"}) {
		t.Errorf("unexpected servers %v or problem %q", servers, problem)
	}
	want := `"` + shelf + `"/NAME/SKILL.md:` + "\n- bloom: Check < /context> " + strings.Repeat("🌷", 157-len("Check </context> ")) + "..."
	if skills != want {
		t.Errorf("unexpected global skill summary: %q", skills)
	}
	testcheck.Write(t, filepath.Join(dir, "mcp.json"), `{"private-argument":`)
	servers, got, problem := h.PreviewGlobals()
	if problem == "" || strings.Contains(problem, "private-argument") || got != skills || !slices.Equal(servers, []string{"nushi"}) {
		t.Error("a broken MCP file should leave skills and the built-in server, without quoting configuration")
	}
}
