//go:build unix

package deshi

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	acp "github.com/afrase/acp-go/unstable"
	"github.com/afrase/deshi/fake"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// shown is the last history told, as kind letters with the texts.
func (g *garden) shown() string {
	letters := map[model.ItemKind]string{model.UserMessage: "U ", model.AgentMessage: "A ", model.ToolCall: "C ", model.Notice: "N "}
	var out []string
	for _, it := range g.items() {
		text := it.Text
		if it.Kind == model.ToolCall || it.Status == model.NoticeSummary {
			text = it.Title
		}
		out = append(out, letters[it.Kind]+text)
	}
	return strings.Join(out, "|")
}

func (g *garden) want(want string) {
	g.t.Helper()
	if got := g.shown(); got != want {
		g.t.Errorf("shown %q, want %q", got, want)
	}
}

func (g *garden) back(sid acp.SessionID, item string) {
	g.t.Helper()
	testcheck.NoErr(g.t, g.Rewind(g.t.Context(), sid, item))
}

// find is the id of the last item that has text.
func (g *garden) find(text string) string {
	g.t.Helper()
	for _, it := range slices.Backward(g.items()) {
		if strings.Contains(it.Text+it.Title, text) {
			return it.ID
		}
	}
	g.t.Fatalf("no item has %q", text)
	return ""
}

// A rewind goes to before a message or to after a step with its commands,
// and a rewind to its line undoes it. The chat opened again tells the same.
func TestRewind(t *testing.T) {
	g := newGarden(t,
		fake.Reply{fake.Text("I dig."), fake.Command{Command: "echo soil"}},
		fake.Reply{fake.Text("Dug.")},
		fake.Reply{fake.Text("Planted.")})
	sid := g.chat()
	for _, m := range [][2]string{{"m-1", "Dig"}, {"m-2", "Plant"}} {
		if _, err := g.ask(sid, m[0], m[1]); err != nil {
			t.Fatal(err)
		}
	}
	const line = "N Rewound. Files are not changed back"
	unfinished := func(want bool) {
		t.Helper()
		if items := g.items(); items[len(items)-1].Unfinished != want {
			t.Errorf("it is unfinished: %v", !want)
		}
	}
	g.back(sid, "m-2") // a message sent now, which only the chat shows so far
	g.want("U Dig|A I dig.|C echo soil|A Dug.|" + line)
	unfinished(false)
	g.back(sid, g.find("echo soil"))
	g.want("U Dig|A I dig.|C echo soil|" + line)
	unfinished(true)
	told, _ := g.all()[slices.IndexFunc(g.all(), func(e model.AgentEvent) bool { _, ok := e.(model.HistoryTold); return ok })].(model.HistoryTold)
	if !slices.Contains(told.Gone, "m-2") || slices.Contains(told.Gone, "m-1") {
		t.Errorf("gone are %v", told.Gone)
	}
	g.back(sid, g.find("Rewound"))
	g.want("U Dig|A I dig.|C echo soil|A Dug.|" + line + "|N Rewind undone")
	unfinished(false)
	if err := g.Rewind(t.Context(), sid, "r99-gone"); !errors.Is(err, errPoint) {
		t.Errorf("to an item that isn't there: %v", err)
	}
	was := g.items()
	testcheck.NoErr(t, g.Stop(30*time.Second))
	g.clear()
	g.open()
	_, err := g.LoadSession(t.Context(), &acp.LoadSessionRequest{SessionID: sid})
	testcheck.NoErr(t, err)
	if got := testcheck.JSON(t, g.items()); got != testcheck.JSON(t, was) {
		t.Errorf("opened again it shows %s, showed %s", got, testcheck.JSON(t, was))
	}
	g.back(sid, g.find("Dug.")) // a step too
	unfinished(true)
	g.back(sid, "m-1")
	g.want(line)
	unfinished(false)
	if used, ok := last[model.UsageTold](g); !ok || used.Used != 0 {
		t.Errorf("the meter was told %+v, %v", used, ok)
	}
}

// A command that runs on after a rewind keeps its row, just below the line,
// and its end still comes.
func TestACommandOutlivesARewind(t *testing.T) {
	g := newGarden(t,
		fake.Reply{fake.Command{Command: "echo watering; for i in $(seq 200); do test -e stop && exit 0; sleep 0.1; done", Wait: 1}},
		fake.Reply{fake.Text("It waters on.")})
	sid := g.chat()
	if _, err := g.ask(sid, "m-1", "Water the garden"); err != nil {
		t.Fatal(err)
	}
	id := g.find("echo watering")
	g.back(sid, "m-1")
	items := g.items()
	if len(items) != 2 || items[0].Status != model.NoticeRewound || items[1].ID != id || items[1].Rewindable || items[1].BackgroundCommand.State != model.RunRunning {
		t.Fatalf("got %+v", items)
	}
	g.clear()
	testcheck.Write(t, filepath.Join(g.folder, "stop"), "")
	g.until("its end", func(e model.AgentEvent) bool {
		bg := call(e).BackgroundCommand
		return call(e).ID == id && bg != nil && bg.State == model.RunDone
	})
}

// compact makes chat sid shorter and gives how its turn ended.
func (g *garden) compact(sid acp.SessionID, hint string, plain bool) error {
	g.t.Helper()
	wait, err := g.Compact(g.t.Context(), sid, hint, plain)
	testcheck.NoErr(g.t, err)
	ctx, cancel := context.WithTimeout(g.t.Context(), 30*time.Second)
	defer cancel()
	_, err = wait(ctx)
	return err
}

// A compaction is a line that says how much shorter the chat is, with the
// summary. One that fails says that it may help to do without the model, and
// Continue tries it again.
func TestCompact(t *testing.T) {
	refusal := fake.HTTPError{Status: 401, Body: `{"type":"error","error":{"type":"authentication_error","message":"no such key"}}`}
	g := newGarden(t,
		fake.Reply{fake.Text("Roses.")},
		refusal, refusal, // the key goes in the other header too
		fake.Reply{fake.Text("The user grows roses.")})
	sid := g.chat()
	if _, err := g.Compact(t.Context(), sid, "", false); err == nil || !strings.Contains(err.Error(), "nothing has been said") {
		t.Errorf("an empty chat: %v", err)
	}
	if _, err := g.ask(sid, "m-1", "What grows?"); err != nil {
		t.Fatal(err)
	}
	err := g.compact(sid, "keep the beds", false)
	if _, long := errors.AsType[tooLongError](err); !long {
		t.Errorf("it failed with %v", err)
	}
	g.want("A Roses.")
	wait, err := g.Continue(t.Context(), sid)
	testcheck.NoErr(t, err)
	if _, err := wait(t.Context()); err != nil {
		t.Fatal(err)
	}
	line := g.items()[1]
	if line.Status != model.NoticeSummary || !strings.HasPrefix(line.Title, "Compacted here, ") || line.Text != "The user grows roses." {
		t.Errorf("the line is %+v", line)
	}
	if !slices.ContainsFunc(g.all(), func(e model.AgentEvent) bool {
		n, ok := e.(model.NoticeTold)
		return ok && n.Item.Status == model.NoticeCompacting && n.Item.ID == line.ID
	}) {
		t.Error("it wasn't said to be under way")
	}
	if last := g.server.Requests()[4].Body; !strings.Contains(string(last), "keep the beds") {
		t.Errorf("the hint isn't in %s", last)
	}
	testcheck.NoErr(t, g.compact(sid, "", true))
	if it := g.items(); len(it) != 3 || !strings.HasPrefix(it[2].Title, "Compacted here without the model, ") || it[2].Text != "What the user wrote last, the oldest first:\n- What grows?" {
		t.Errorf("got %+v", it)
	}
	// Live a reply has the time of its first piece, read that of its record.
	timeless := func(items []model.Item) []model.Item {
		for i := range items {
			items[i].Sent = time.Time{}
		}
		return items
	}
	was := timeless(g.items())
	_, err = g.LoadSession(t.Context(), &acp.LoadSessionRequest{SessionID: sid})
	testcheck.NoErr(t, err)
	if got, want := testcheck.JSON(t, timeless(g.items()[1:])), testcheck.JSON(t, was); got != want {
		t.Errorf("told again it is %s, was %s", got, want)
	}
}

func TestSummary(t *testing.T) {
	for _, text := range []string{
		"<summary>\n" + tellsPlain + " Dig." + tellsWhere + "\n</summary>\n<job>\nDone.\n</job>",
		`<note kind="summary">Dig.` + tellsWhere + `</note><note kind="servers">- shop</note>`,
	} {
		if got := summary(text); got != "Dig." {
			t.Errorf("summary showed %q", got)
		}
	}
}

func TestGrouped(t *testing.T) {
	for n, want := range map[int64]string{0: "0", 999: "999", 1000: "1,000", 168000: "168,000", 1234567: "1,234,567"} {
		if got := grouped(n); got != want {
			t.Errorf("%d is %q", n, got)
		}
	}
}

const withoutThinking = "The request only went through without the model's earlier thinking. The chat goes on without it."

// A request that the server refuses is made smaller, and the line that says
// so names what was left out, also when that is thinking alone. It stands
// below the reply, live and read.
func TestARefusedRequestIsMadeSmaller(t *testing.T) {
	g := newGarden(t,
		fake.Reply{fake.Thinking("Look at the beds."), fake.Text("Roses.")},
		fake.HTTPError{Status: 400, Body: `{"type":"error","error":{"type":"invalid_request_error","message":"no"}}`},
		fake.Reply{fake.Text("Two.")})
	sid := g.chat()
	for i, text := range []string{"What grows?", "How many?"} {
		if _, err := g.ask(sid, fmt.Sprint("m-", i), text); err != nil {
			t.Fatal(err)
		}
	}
	says := func() {
		t.Helper()
		if items := g.items(); items[len(items)-1].Text != withoutThinking {
			t.Errorf("it shows\n%s", g.shown())
		}
	}
	says()
	g.clear()
	if _, err := g.LoadSession(t.Context(), &acp.LoadSessionRequest{SessionID: sid}); err != nil {
		t.Fatal(err)
	}
	says()
}
