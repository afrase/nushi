package e2e

import (
	"context"
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"

	"github.com/afrase/nushi/internal/acptest"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
)

// An Antigravity chat, on the fake shaped like agy 1.5.25 as it ran on a
// fake model: it is listed last; it shows agy's model, thinking level and
// mode; a file call is titled by what it does with the path the chat
// shows, not agy's "File" and a path relative to the folder agy runs in;
// a question's Other fields are
// notes on the pick, one choice or several, and go back as agy reads
// them; a permission offers Allow and Deny alone, and a denial ends the
// turn as agy ends it, with no stop; agy titles the chat; and after a
// daemon restart the chat comes back through session/load with its
// options put back, which agy itself resets, and its title.
func TestAnAntigravityChat(t *testing.T) {
	ctx := context.Background()
	d := startDaemon(t, t.TempDir(), &acptest.History{})
	a := open(t, d)
	agents := must(a.c.ListAgents(ctx, connect.NewRequest(&nushiv1.ListAgentsRequest{}))).Agents
	if ag := agents[9]; agents[8].Name != "freehand" || ag.Name != "antigravity" || ag.Title != "Antigravity" || ag.Resume != "agy --resume" || ag.DeleteArchives || ag.Mcp {
		t.Fatalf("agents = %v", agents)
	}
	id := a.start(&nushiv1.StartChatRequest{Agent: "antigravity", Folder: t.TempDir()})
	if got := config(a.get(id).Config); got != "model/model=gemini-fake-pro thought_level/thought_level=low mode/mode=default" {
		t.Errorf("options = %s", got)
	}
	if got := a.commandNames(id); got != "goal compact plan" {
		t.Errorf("commands = %q", got)
	}

	a.say(id, "read the notes")
	if c := a.get(id).Items[1]; c.Title != "Read notes.txt" || !slices.Equal(c.Paths, []string{"notes.txt"}) {
		t.Errorf("the read: %q %v", c.Title, c.Paths)
	}
	until(t, "agy's title", func() bool { return a.get(id).Chat.Title == "read the notes" })

	// A command's output is in a fence, its lines apart.
	a.say(id, "count the lines")
	if c := a.get(id).Items; c[len(c)-2].Text != "Command exited with code 0.\n\n```\nout-line\n       3\n```" {
		t.Errorf("the command: %q", c[len(c)-2].Text)
	}

	// An edit's prompt is titled as its call is, though agy titles both
	// "File" and relative to its own folder.
	a.send(id, "edit the notes")
	edit := a.waitFor("the edit's prompt", pendingPermission).GetItem().Item
	if edit.Title != "Edit notes.txt" || len(edit.Diffs) != 1 || edit.Diffs[0].NewText != "ALPHA" {
		t.Errorf("the edit's prompt: %q %v", edit.Title, edit.Diffs)
	}
	must(a.c.AnswerPermission(ctx, connect.NewRequest(&nushiv1.AnswerPermissionRequest{ChatId: id, ItemId: edit.Id, OptionId: "allow"})))
	a.waitFor("the edit's end", turnEnded(id))
	if c := a.get(id).Items; c[len(c)-3].Title != "Edit notes.txt" || c[len(c)-3].Status != "completed" {
		t.Errorf("the edit: %v", c[len(c)-3])
	}

	a.send(id, "a question")
	q := a.waitFor("the question", questionPending).GetItem().Item
	var fields []string
	for _, f := range q.Fields {
		fields = append(fields, f.Id+"/"+f.OtherFor+"/"+map[bool]string{true: "note"}[f.Note])
	}
	if got := strings.Join(fields, " "); got != "q1// q1_other/q1/note q2// q2_other/q2/note" {
		t.Fatalf("question fields %s", got)
	}
	must(a.c.AnswerQuestion(ctx, connect.NewRequest(&nushiv1.AnswerQuestionRequest{ChatId: id, ItemId: q.Id,
		Answers: []*nushiv1.FieldAnswer{{FieldId: "q1", Values: []string{"1"}}, {FieldId: "q1_other", Values: []string{"warm"}}, {FieldId: "q2", Values: []string{"1", "2"}}}})))
	a.waitFor("the answer", turnEnded(id))
	if last := lastItem(a.get(id)); last.Text != "A1: (Recommended) Red, warm\nA2: Small, Large" {
		t.Errorf("agy got %q", last.Text)
	}

	for _, pick := range []string{"allow", "deny"} {
		a.send(id, "ask permission")
		perm := a.waitFor("the permission prompt", pendingPermission).GetItem().Item
		var opts []string
		for _, o := range perm.Options {
			opts = append(opts, o.Id+"/"+o.Kind)
		}
		if got := strings.Join(opts, " "); got != "allow/allow_once deny/reject_once" {
			t.Errorf("permission options = %s", got)
		}
		must(a.c.AnswerPermission(ctx, connect.NewRequest(&nushiv1.AnswerPermissionRequest{ChatId: id, ItemId: perm.Id, OptionId: pick})))
		ended := a.waitFor("the turn's end", turnEnded(id)).GetStatus().GetEnded()
		want := "TOOL_CALL:Command exited with code 0.\n\nNo output from the command.:completed\nPERMISSION::answered\nAGENT_MESSAGE:Permission: allow:"
		if pick == "deny" {
			// agy's whole text, its words to the model included, is the call's.
			want = "TOOL_CALL:permission check failed for command \"touch made.txt\": user denied permission to run command:\ntouch made.txt\n" +
				"Do not attempt to circumvent this denial by running the command another way, or by asking for it in a different form. " +
				"Proceed without performing this action.:failed\nPERMISSION::answered"
		}
		if got := transcript(a.get(id).Items); !strings.HasSuffix(got, want) || ended != nushiv1.TurnEnd_TURN_END_DONE {
			t.Errorf("after %s the turn ended %v:\n%s\nwant it to end done with %q", pick, ended, got, want)
		}
	}

	// A model with other levels: agy's answer is the chat's options.
	for _, pick := range []struct{ option, value, want string }{
		{"model", "gemini-fake-flash", "model/model=gemini-fake-flash thought_level/thought_level=low mode/mode=default"},
		{"thought_level", "medium", "model/model=gemini-fake-flash thought_level/thought_level=medium mode/mode=default"},
		{"mode", "plan", "model/model=gemini-fake-flash thought_level/thought_level=medium mode/mode=plan"},
	} {
		must(a.c.SetConfigOption(ctx, connect.NewRequest(&nushiv1.SetConfigOptionRequest{ChatId: id, ConfigId: pick.option, Value: pick.value})))
		if got := config(a.get(id).Config); got != pick.want {
			t.Errorf("after the %s: %s, want %s", pick.option, got, pick.want)
		}
	}
	want := transcript(a.get(id).Items)

	a = d.reopen(t)
	snap := a.get(id)
	if got := transcript(a.follow(id, snap)); got != want {
		t.Errorf("replayed:\n%s\nwant:\n%s", got, want)
	}
	until(t, "the chat to settle", func() bool { return !a.get(id).Status.Busy })
	if got := config(a.get(id).Config); got != "model/model=gemini-fake-flash thought_level/thought_level=medium mode/mode=plan" {
		t.Errorf("reopened with %s: the chat's picks aren't back on agy's session", got)
	}
	// agy's load says its title again: the chat keeps it.
	if got := a.get(id).Chat.Title; got != "read the notes" {
		t.Errorf("reopened titled %q", got)
	}
}

// A session agy no longer has (ACP's resource not found, "Session not
// found") reads as gone when the chat reopens.
func TestAnAntigravitySessionThatIsGone(t *testing.T) {
	dataDir := t.TempDir()
	d := startDaemon(t, dataDir, &acptest.History{})
	a := open(t, d)
	id := a.start(&nushiv1.StartChatRequest{Agent: "antigravity", Folder: t.TempDir()})
	a.say(id, "hello")

	d.stop()
	d = startDaemon(t, dataDir, &acptest.History{}) // agy's conversations without it
	a = open(t, d)
	a.get(id) // opens it
	until(t, "the session to read as gone", func() bool { return a.get(id).Status.SessionGone })
	if got := lastItem(a.get(id)); got.Text != "Antigravity no longer has this session." {
		t.Errorf("reopened: %q", got.Text)
	}
}
