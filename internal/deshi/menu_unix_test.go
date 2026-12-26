//go:build unix

package deshi

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	acp "github.com/afrase/acp-go/unstable"
	"github.com/afrase/deshi/fake"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// skill writes a skill of the garden's project, with more lines of front matter
// if it needs them.
func (g *garden) skill(name, text string, more ...string) {
	g.t.Helper()
	file := filepath.Join(g.folder, ".agents", "skills", name, "SKILL.md")
	lines := append([]string{"---", "name: " + name, "description: About " + name + "."}, more...)
	testcheck.Write(g.t, file, strings.Join(lines, "\n")+"\n---\n"+text+"\n")
}

// turnSkill turns a skill on or off, as its page does.
func (g *garden) turnSkill(name string, on bool) {
	g.t.Helper()
	lib, err := g.host.Library()
	testcheck.NoErr(g.t, err)
	testcheck.NoErr(g.t, lib.TurnSkill(name, on))
	g.host.SkillsChanged()
}

// menus are the lists of commands that were told, each as its names.
func (g *garden) menus() []string {
	var out []string
	for _, e := range g.all() {
		if l, ok := e.(model.CommandsListed); ok {
			var names []string
			for _, c := range l.Commands {
				names = append(names, c.Name)
			}
			out = append(out, strings.Join(names, " "))
		}
	}
	return out
}

func (g *garden) untilMenu(want string) {
	g.t.Helper()
	testcheck.Wait(g.t, "the commands "+want, func() bool {
		all := g.menus()
		return len(all) > 0 && all[len(all)-1] == want
	})
}

// A chat is told the commands as it is made, opened or forked, as a turn begins
// or ends, and after a switch.
func TestTheSkillsAChatOffers(t *testing.T) {
	g := newGarden(t, fake.Reply{fake.Text("Raked.")},
		fake.Reply{fake.Command{Command: "mkdir -p .agents/skills/mulch && printf -- '---\nname: mulch\ndescription: Lays mulch.\n---\nLay it.\n' >.agents/skills/mulch/SKILL.md"}},
		fake.Reply{fake.Text("Written.")})
	g.skill("prune", "Cut above a bud.", "argument-hint: '[the bed]'")
	g.skill("weigh", "Weigh it.", "user-invocable: false")
	g.skill("water", "Water it.", "disable-model-invocation: true")
	sid := g.chat()
	listed, _ := g.all()[0].(model.CommandsListed)
	if len(listed.Commands) != 2 || listed.Commands[0] != (model.Command{Name: "prune", Description: "About prune.", Hint: "[the bed]"}) || listed.Commands[1].Name != "water" {
		t.Fatalf("a new chat was told %+v", g.all()[0])
	}

	g.clear()
	_, err := g.ask(sid, "m-1", "Rake the leaves")
	testcheck.NoErr(t, err)
	g.untilMenu("prune water") // again: whoever was told before may have had another session

	g.clear()
	g.turnSkill("prune", false)
	g.untilMenu("water")
	g.turnSkill("prune", true)
	g.untilMenu("prune water")

	g.clear()
	_, err = g.ask(sid, "m-2", "Write a skill for the mulch")
	testcheck.NoErr(t, err)
	g.untilMenu("mulch prune water")
	if all := g.menus(); len(all) != 1 {
		t.Errorf("a turn that wrote one skill told %q", all)
	}

	g.clear()
	if _, err := g.ForkSession(t.Context(), &acp.ForkSessionRequest{SessionID: sid, Cwd: g.folder}); err != nil {
		t.Fatal(err)
	}
	if all := g.menus(); len(all) != 1 || all[0] != "mulch prune water" {
		t.Errorf("a fork was told %q", all)
	}
	testcheck.NoErr(t, g.Stop(30*time.Second))
	g.clear()
	g.open()
	if _, err := g.LoadSession(t.Context(), &acp.LoadSessionRequest{SessionID: sid}); err != nil {
		t.Fatal(err)
	}
	if all := g.menus(); len(all) != 1 || all[0] != "mulch prune water" {
		t.Errorf("a chat opened again was told %q", all)
	}
}

// Each session is told its own commands: also one that the assistant's chat goes on
// in, which drops what is told before it has the session.
func TestANextSessionIsToldTheCommandsAgain(t *testing.T) {
	g := newGarden(t, fake.Reply{fake.Text("Raked.")}, fake.Reply{fake.Text("Raked again.")})
	g.skill("prune", "Cut above a bud.")
	_, err := g.ask(g.chat(), "m-1", "Rake the leaves")
	testcheck.NoErr(t, err)
	next := g.chat()
	g.follow(next)
	_, err = g.ask(next, "m-2", "Rake them again")
	testcheck.NoErr(t, err)
	g.untilMenu("prune")
}

// A message that is refused over its skill shows that the files are others than the
// menu says, so the menu is told again.
func TestARefusedSkillLeavesTheMenu(t *testing.T) {
	g := newGarden(t)
	g.skill("prune", "Cut above a bud.")
	sid := g.chat()
	g.untilMenu("prune")
	testcheck.Write(t, filepath.Join(g.folder, ".agents", "skills", "prune", "SKILL.md"), "---\nname: prune\n")
	if _, err := g.StartPrompt(t.Context(), &acp.PromptRequest{SessionID: sid, Prompt: words("m-1", "/prune the roses")}); err == nil {
		t.Error("it was sent")
	}
	g.untilMenu("")
}
