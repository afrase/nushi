package chats

import (
	"slices"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// An ask's label is a line made to show, whatever the agent sent.
func TestAnAsksLabelIsOneSafeLine(t *testing.T) {
	key := "ghp_" + strings.Repeat("a1B2", 9) // a made-up key, put together here
	for name, c := range map[string]struct{ words, want string }{
		"plain":               {"Which size should exports use?", "Which size should exports use?"},
		"nothing":             {" \n\t", ""},
		"many lines":          {"Run:\n\n  make fixtures\r\n\tmake test", "Run: make fixtures make test"},
		"hidden characters":   {"Delete\u202e the\u200b crate\x1b[31m?", "Delete the crate[31m?"},
		"a key":               {"curl -H 'Authorization: Bearer " + key + "' example.com", ""},
		"a key split by none": {"echo " + key[:9] + "\u200b" + key[9:], ""},
		"a name's value":      {"LARDER_TOKEN=quince-jelly-42 make bake", ""},
	} {
		t.Run(name, func(t *testing.T) {
			got := askLabel(c.words)
			if c.want != "" && got != c.want || name == "nothing" && got != "" {
				t.Errorf("got %q, want %q", got, c.want)
			}
			if strings.Contains(got, key[9:]) || strings.Contains(got, "quince") {
				t.Errorf("a secret shows: %q", got)
			}
		})
	}
	for name, words := range map[string]string{
		"one word": strings.Repeat("é", 5000), "words": strings.Repeat("oven ", 5000), "blanks": "a" + strings.Repeat(" ", 1<<20) + "b",
	} {
		got := askLabel(words)
		if n := utf8.RuneCountInString(got); n > maxAsk || !strings.HasSuffix(got, "…") || !utf8.ValidString(got) {
			t.Errorf("%s: %d characters, %q", name, n, got)
		}
	}
}

// A label has the card's own words, and nothing of a call's input, an
// option or an answer.
func TestAnAsksWords(t *testing.T) {
	const no = "leaked"
	options := []model.Option{{ID: no, Name: no, Description: no, Preview: no}}
	field := func(title, about string) model.Field {
		return model.Field{ID: no, Title: title, Description: about, Options: options, Values: []string{no}}
	}
	for name, c := range map[string]struct {
		it   model.Item
		want string
	}{
		"a command":                  {model.Item{Kind: model.Permission, Title: "make fixtures", Input: no, Text: no, Options: options}, "make fixtures"},
		"another server's tool":      {model.Item{Kind: model.Permission, Title: "mcp__shed__order", MCPServer: "shed", MCPTool: "order", Input: no}, "order (shed)"},
		"the show tool":              {model.Item{Kind: model.Permission, Title: "x", MCPServer: ToolsServer, MCPTool: "show", Input: no}, "Show a file or page"},
		"a dev server":               {model.Item{Kind: model.Permission, Title: "x", MCPServer: ToolsServer, MCPTool: "preview_start", Input: no, ServerCommand: no}, "Start a dev server"},
		"a question":                 {model.Item{Kind: model.Question, Text: "Please answer", Fields: []model.Field{field("Size", "Which size?")}}, "Which size?"},
		"the message is it":          {model.Item{Kind: model.Question, Text: "Which size?", Fields: []model.Field{field("Size", " ")}}, "Which size?"},
		"a title alone":              {model.Item{Kind: model.Question, Fields: []model.Field{field("Size", "")}}, "Size"},
		"a note is none":             {model.Item{Kind: model.Question, Fields: []model.Field{{Title: "Other", Description: no, OtherFor: "q"}, field("Size", "Which size?")}}, "Which size?"},
		"no fields":                  {model.Item{Kind: model.Question, Text: "Go ahead?"}, "Go ahead?"},
		"a question without a word":  {model.Item{Kind: model.Question, Fields: []model.Field{field("", "")}}, ""},
		"a permission without words": {model.Item{Kind: model.Permission, Input: no}, ""},
	} {
		words := questionWords
		if c.it.Kind == model.Permission {
			words = permissionWords
		}
		if got := askLabel(words(&c.it)); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// With several asks at once the status has the oldest, tells of the next
// as that one is answered though the chat needs the user all along, and
// has none once nothing waits.
func TestTheStatusHasTheOldestAsk(t *testing.T) {
	var mu sync.Mutex
	var said []model.PendingAsk // each new one, as the clients' events have it
	agent := &fakeAgent{}
	svc := newService(t, []Kind{{Harness: testHarness{Name: "claude"}, Launch: agent.launch}}, Options{Publish: func(e model.Event) {
		mu.Lock()
		defer mu.Unlock()
		if e.Status == nil {
			return
		}
		if e.Status.Waiting != (e.Status.Pending.Kind != model.AsksNothing) {
			t.Errorf("waiting %v with %+v", e.Status.Waiting, e.Status.Pending)
		}
		if n := len(said); n == 0 || said[n-1] != e.Status.Pending {
			said = append(said, e.Status.Pending)
		}
	}})
	t.Cleanup(svc.Close)
	agent.session.SessionID = "s1"
	c := startChat(t, svc, t.TempDir())
	listed := func() model.PendingAsk { return svc.Status(model.ChatRecord{ID: c.id}).Pending }
	permission := model.PendingAsk{Kind: model.AsksPermission, Label: "rm -rf build"}
	question := model.PendingAsk{Kind: model.AsksQuestion, Label: "What is your favourite colour?"}

	if got := listed(); got != (model.PendingAsk{}) {
		t.Errorf("nothing asked: %+v", got)
	}
	asks(t, c, model.Permission)
	asks(t, c, model.Question)
	eventually(t, c, func() bool { return len(c.questions) == 1 }) // asks may take the first's card for its own
	if got := listed(); got != permission {
		t.Errorf("both wait: %+v, want the first", got)
	}
	c.mu.Lock()
	first := c.items[slices.IndexFunc(c.items, func(it model.Item) bool { return it.Kind == model.Permission })].ID
	second := c.items[slices.IndexFunc(c.items, func(it model.Item) bool { return it.Kind == model.Question })].ID
	c.mu.Unlock()
	testcheck.NoErr(t, svc.AnswerPermission(c.id, first, "yes"))
	told := func(want ...model.PendingAsk) {
		t.Helper()
		testcheck.Wait(t, "the clients told", func() bool {
			mu.Lock()
			defer mu.Unlock()
			return slices.Equal(said, want)
		})
	}
	told(model.PendingAsk{}, permission, question)
	if got := listed(); got != question {
		t.Errorf("the first answered: %+v, want the second", got)
	}
	testcheck.NoErr(t, svc.AnswerQuestion(c.id, second, nil))
	told(model.PendingAsk{}, permission, question, model.PendingAsk{})
	if got := listed(); got != (model.PendingAsk{}) {
		t.Errorf("both answered: %+v", got)
	}
}
