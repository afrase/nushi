package e2e

import (
	"testing"

	"connectrpc.com/connect"

	"github.com/afrase/nushi/internal/acptest"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// Each agent's models are known for a draft in a folder where a chat of its is
// awake, by the values that agent lists and with the efforts of the one it is on.
// What the chat is on is no default, also where Ante lists no other, but what the
// user picks is remembered. Nothing is known without a list (the fake claude has
// none), elsewhere, or once the chat sleeps.
func TestDraftByAnAwakeChat(t *testing.T) {
	d := startDaemon(t, t.TempDir(), &acptest.History{})
	a := open(t, d)
	for agent, models := range map[string]int{"claude": 0, "ante": 1, "codex": 2, "opencode": 2, "antigravity": 2, "pi": 2} { // at least so many
		t.Run(agent, func(t *testing.T) {
			folder := t.TempDir()
			ask := func(in string) model.DraftChoices {
				t.Helper()
				out, err := d.chats.Draft(model.ChatDraft{Agent: agent, Folder: in})
				testcheck.NoErr(t, err)
				return out
			}
			unknown := func(when, in string) {
				t.Helper()
				if got := ask(in); got.State != model.SavedUnsupported || got.Models != nil {
					t.Errorf("%s: %+v", when, got)
				}
			}
			unknown("before a chat", folder)
			id := a.start(&nushiv1.StartChatRequest{Agent: agent, Folder: folder})
			option := func(category string) *nushiv1.ConfigOption {
				for _, o := range a.get(id).Config {
					if o.Category == category {
						return o
					}
				}
				return &nushiv1.ConfigOption{}
			}
			llm := option("model")
			if n := len(llm.Values); n < models || models == 0 && n > 0 {
				t.Fatalf("it lists %v", llm)
			}
			if models == 0 {
				unknown("with no list", folder)
				return
			}
			sameAsListed(t, ask(folder), llm, option("thought_level"), model.DraftPick{})
			if models > 1 {
				next := llm.Values[len(llm.Values)-1].Value
				if next == llm.Current {
					next = llm.Values[0].Value
				}
				a.pick(id, llm.Id, next)
				sameAsListed(t, ask(folder), option("model"), option("thought_level"), model.DraftPick{Value: next, From: model.DraftRemembered})
			}
			unknown("in another folder", t.TempDir())
			must(a.c.SleepChat(t.Context(), connect.NewRequest(&nushiv1.SleepChatRequest{ChatId: id})))
			unknown("once it sleeps", folder)
			if !a.get(id).Status.Asleep {
				t.Error("the chat was woken")
			}
		})
	}
}

// sameAsListed checks that got has the models of a chat's option llm, its efforts
// on the one that chat is on alone, and is on want.
func sameAsListed(t *testing.T, got model.DraftChoices, llm, effort *nushiv1.ConfigOption, want model.DraftPick) {
	t.Helper()
	if got.State != model.SavedKnown || len(got.Models) != len(llm.Values) || got.Model != want {
		t.Fatalf("%+v, want on %+v of %v", got, want, llm)
	}
	for i, v := range llm.Values {
		m := got.Models[i]
		if m.Value != v.Value || m.Name != v.Name || m.Group != v.Group {
			t.Errorf("model %+v, want %v", m, v)
		}
		id, efforts, known := "", 0, model.EffortsUnknown
		if v.Value == llm.Current && len(effort.Values) > 0 {
			id, efforts, known = effort.Id, len(effort.Values), model.EffortsUnconfirmed
		}
		if m.Efforts != known || m.Effort.ID != id || len(m.Effort.Values) != efforts || m.Effort.Current != "" {
			t.Errorf("%s has the efforts %+v, want %v", m.Value, m.Effort, effort)
		}
	}
}
