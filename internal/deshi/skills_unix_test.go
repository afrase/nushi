//go:build unix

package deshi

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	acp "github.com/afrase/acp-go/unstable"
	"github.com/afrase/deshi/fake"

	"github.com/afrase/nushi/internal/testcheck"
)

// The skill that a message names goes with it, and its row stands under the
// message, live and in the history. A rewind takes both back.
func TestAMessageNamesASkill(t *testing.T) {
	g := newGarden(t, fake.Reply{fake.Text("Pruned.")}, fake.Reply{fake.Text("Pruned the next.")})
	g.skill("prune", "Cut above a bud.")
	sid := g.chat()
	_, err := g.ask(sid, "m-1", "/prune the roses")
	testcheck.NoErr(t, err)
	if body := g.sent(); !strings.Contains(body, "Cut above a bud.") {
		t.Errorf("the model got no skill: %s", body)
	}
	live := g.items()
	if kinds(live) != "call agent" {
		t.Fatalf("got %+v", live)
	}
	row := live[0]
	if row.Title != "Load skill: prune" || row.Tool != "Skill" || row.Status != "completed" || !row.OfMessage || !strings.Contains(row.Input, "/.agents/skills/prune/SKILL.md") {
		t.Errorf("the row is %+v", row)
	}
	_, err = g.ask(sid, "m-2", "<!-- from -->\nA note on the beds:\n\n<!-- reply 1 -->\n> The tulips\n\nThese too.\n\n<!-- end of replies -->\n\n/prune the tulips")
	testcheck.NoErr(t, err)
	if n := strings.Count(g.sent(), "Cut above a bud."); n != 2 {
		t.Errorf("behind the cards, the text was sent %d times in all", n)
	}

	testcheck.NoErr(t, g.Stop(30*time.Second))
	g.clear()
	g.open()
	if _, err := g.LoadSession(t.Context(), &acp.LoadSessionRequest{SessionID: sid}); err != nil {
		t.Fatal(err)
	}
	read := g.items()
	if kinds(read) != "user call agent user call agent" {
		t.Fatalf("the history is %+v", read)
	}
	if got := read[1]; got.ID != row.ID || got.Title != row.Title || got.Input != row.Input || !got.OfMessage {
		t.Errorf("the row is %+v, was %+v", got, row)
	}
	g.back(sid, "m-2")
	if got := kinds(g.items()); got != "user call agent notice" {
		t.Errorf("after the rewind: %s", got)
	}
}

// A message that names a skill which can't be used isn't sent, and says why with
// the way out.
func TestASkillThatCannotBeNamed(t *testing.T) {
	g := newGarden(t)
	g.skill("prune", "Cut above a bud.")
	broken := filepath.Join(".agents", "skills", "glaze", "SKILL.md")
	testcheck.Write(t, filepath.Join(g.folder, broken), "---\nname: glaze\nGlaze it.\n")
	sid := g.chat()
	g.turnSkill("prune", false)
	asked := len(g.server.Requests())
	for text, want := range map[string]string{
		"/prune the roses": "the skill prune is turned off. Turn it on in Settings › Skills",
		"<!-- reply 1 -->\n> The tulips\n\n<!-- end of replies -->\n\n/prune these": "the skill prune is turned off. Turn it on in Settings › Skills",
		"/glaze the pots": "the skill glaze can't be used: its front matter has no closing ---. Its file is ",
	} {
		_, err := g.StartPrompt(t.Context(), &acp.PromptRequest{SessionID: sid, Prompt: words("m-1", text)})
		if err == nil || !strings.HasPrefix(err.Error(), want) || strings.HasPrefix(text, "/glaze") && !strings.HasSuffix(err.Error(), broken) {
			t.Errorf("%q: %v", text, err)
		}
		if _, ok := errors.AsType[messageError](err); !ok {
			t.Errorf("%q: another session would do no better, but the error is %T", text, err)
		}
	}
	if n := len(g.server.Requests()); n != asked {
		t.Errorf("%d requests", n-asked)
	}
	bad := []acp.ContentBlock{{Type: "image", Image: &acp.ImageContent{MimeType: "image/png", Data: "none"}}}
	_, err := g.StartPrompt(t.Context(), &acp.PromptRequest{SessionID: sid, Prompt: bad})
	if _, ok := errors.AsType[messageError](err); !ok {
		t.Errorf("an image that can't be read: %T, %v", err, err)
	}
}

// Nushi's own message names no skill, nor does what is only on a card.
func TestASlashThatNobodyTyped(t *testing.T) {
	g := newGarden(t, fake.Reply{fake.Text("Pruned.")}, fake.Reply{fake.Text("Noted.")})
	g.skill("prune", "Cut above a bud.")
	sid := g.chat()
	wait, err := g.StartPrompt(t.Context(), &acp.PromptRequest{SessionID: sid, Prompt: []acp.ContentBlock{{Type: "text", Text: &acp.TextContent{Text: "/prune the roses"}}}})
	testcheck.NoErr(t, err)
	_, err = wait(t.Context())
	testcheck.NoErr(t, err)
	_, err = g.ask(sid, "m-1", "<!-- reply 1 -->\n> The tulips\n\n/prune these")
	testcheck.NoErr(t, err)
	if strings.Contains(g.sent(), "Cut above a bud.") || strings.Contains(kinds(g.items()), "call") {
		t.Errorf("a skill was loaded: %+v", g.items())
	}
}

// The composer's cards come before the words that were typed (its withReplies).
func TestTheTypedWords(t *testing.T) {
	const card = "<!-- reply 1 -->\n> Rye\n\nToo dark."
	for text, want := range map[string]string{
		"/prune":                                 "/prune",
		"  /prune":                               "  /prune",
		card + "\n\n<!-- end of replies -->":     "",
		card:                                     "",
		card + "\n\n/prune":                      "", // of a card with a blank line, or an old message
		"Words <!-- reply 1 -->\n/prune":         "Words <!-- reply 1 -->\n/prune",
		"<!-- reply one -->\n/prune":             "<!-- reply one -->\n/prune",
		"<!-- end of replies -->\n/prune":        "<!-- end of replies -->\n/prune",
		"<!-- from -->\nFrom Ida:\n\n" + card:    "",
		card + "\n\n<!-- end of replies --> not": "",
		card + "\n\n<!-- end of replies -->\n\n/prune\n<!-- end of replies -->\nit": "\n\n/prune\n<!-- end of replies -->\nit",
	} {
		if got := typedWords(text); got != want {
			t.Errorf("%q has the words %q, want %q", text, got, want)
		}
	}
}

// If nobody knows which skills are turned off, the file to mend is that of the
// switches, and the skill's own isn't named.
func TestSwitchesThatCannotBeRead(t *testing.T) {
	g := newGarden(t)
	g.skill("prune", "Cut above a bud.")
	sid := g.chat()
	switches := filepath.Join(os.Getenv("DESHI_HOME"), "skills.json")
	testcheck.Write(t, switches, "{nope")
	_, err := g.StartPrompt(t.Context(), &acp.PromptRequest{SessionID: sid, Prompt: words("m-1", "/prune the roses")})
	if err == nil || !strings.Contains(err.Error(), switches) || strings.Contains(err.Error(), "SKILL.md") {
		t.Errorf("it says %v", err)
	}
}
