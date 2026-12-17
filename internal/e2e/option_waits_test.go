package e2e

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	"github.com/afrase/nushi/internal/acptest"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
)

// The effort changed while a Freehand turn runs (its bridge refuses it
// then) waits, shown to every window as the option's pending value; as
// the turn ends it is set, and the message queued after it runs with it.
func TestAnEffortChangedMidTurnWaitsForTheTurn(t *testing.T) {
	ctx := context.Background()
	history := &acptest.History{}
	d := startDaemon(t, t.TempDir(), history)
	a, other := open(t, d), open(t, d)
	id := a.start(&nushiv1.StartChatRequest{Agent: "freehand", Folder: t.TempDir()})

	a.send(id, "ask permission to slice the bread")
	perm := a.waitFor("the permission prompt", pendingPermission).GetItem().GetItem()
	must(a.c.SetConfigOption(ctx, connect.NewRequest(&nushiv1.SetConfigOptionRequest{ChatId: id, ConfigId: "reasoning_effort", Value: "low"})))
	other.waitFor("the waiting effort", func(e *nushiv1.EventsResponse) bool {
		return e.ChatId == id && pendingOf(e.GetConfig().GetOptions(), "reasoning_effort") == "low"
	})
	for _, w := range []*app{a, other} {
		opts := w.get(id).Config
		if got, now := pendingOf(opts, "reasoning_effort"), configValue(opts, "reasoning_effort"); got != "low" || now != "high" {
			t.Errorf("a window's snapshot: pending %q, current %q", got, now)
		}
	}
	must(a.c.SendPrompt(ctx, connect.NewRequest(&nushiv1.SendPromptRequest{ChatId: id, Text: "bake the rye", Queue: true})))
	must(a.c.AnswerPermission(ctx, connect.NewRequest(&nushiv1.AnswerPermissionRequest{ChatId: id, ItemId: perm.Id, OptionId: "allow"})))

	a.waitFor("the queued message", func(e *nushiv1.EventsResponse) bool {
		it := e.GetItem().GetItem()
		return e.ChatId == id && it.GetKind() == nushiv1.ItemKind_ITEM_KIND_USER_MESSAGE && it.GetText() == "bake the rye"
	})
	a.waitFor("its turn's end", turnEnded(id))
	snap := a.get(id)
	at := history.PromptOptions(snap.Chat.SessionId)
	if len(at) != 2 || at[0]["reasoning_effort"] != "high" || at[1]["reasoning_effort"] != "low" {
		t.Errorf("efforts at each prompt: %v, want high then low", at)
	}
	if got, now := pendingOf(snap.Config, "reasoning_effort"), configValue(snap.Config, "reasoning_effort"); got != "" || now != "low" {
		t.Errorf("after: pending %q, current %q", got, now)
	}
}

func pendingOf(opts []*nushiv1.ConfigOption, id string) string {
	for _, o := range opts {
		if o.Id == id {
			return o.Pending
		}
	}
	return ""
}
