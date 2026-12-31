package chats

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// titleRequest is what a Completer was asked.
type titleRequest struct{ model, instructions, text string }

// fakeCompleter makes chats' titles: asked gets each request, then it answers
// title or err, once gate (if any) is closed. It doesn't heed its context, the
// worst a provider's client can do.
type fakeCompleter struct {
	title string
	err   error
	asked chan titleRequest
	gate  chan struct{}
}

func (f *fakeCompleter) Complete(_ context.Context, llm, instructions, text string) (string, error) {
	f.asked <- titleRequest{llm, instructions, text}
	if f.gate != nil {
		<-f.gate
	}
	return f.title, f.err
}

func newCompleter(title string) *fakeCompleter {
	return &fakeCompleter{title: title, asked: make(chan titleRequest, 10)}
}

// titlesFrom has svc's titles made by maker, of the agent "deshi".
func titlesFrom(svc *Service, maker Completer) {
	svc.UseTitles(Titles{From: func() (string, string) { return "deshi", "oven/rye-1" }, Completers: map[string]Completer{"deshi": maker}})
}

// titledService is a service of one fake agent whose chats maker titles.
func titledService(t *testing.T, maker Completer, h Harness, o Options) (*Service, *fakeAgent) {
	t.Helper()
	agent := &fakeAgent{}
	if o.Scratch == "" {
		o.Scratch = t.TempDir()
	}
	svc := newService(t, []Kind{{Harness: h, Launch: agent.launch}}, o)
	t.Cleanup(svc.Close)
	titlesFrom(svc, maker)
	return svc, agent
}

func titledChat(t *testing.T, maker Completer) (*Service, *fakeAgent, *chat) {
	t.Helper()
	svc, agent := titledService(t, maker, testHarness{Name: "claude"}, Options{})
	return svc, agent, startChat(t, svc, t.TempDir())
}

// recordOf is c's record.
func recordOf(c *chat) model.ChatRecord {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.record
}

// titleSettled waits for every title being made, and returns c's record.
func titleSettled(svc *Service, c *chat) model.ChatRecord {
	svc.work.Wait()
	return recordOf(c)
}

// The model that titles a chat gets the fixed instructions and what the user
// typed: none of the message's cards, commands, files or images. The agent
// gets the message as ever, and the chat keeps its own title beside the
// generated one.
func TestATitleIsMadeOfTheTypedTextAlone(t *testing.T) {
	maker := newCompleter("Fix the oven timer")
	svc, agent, c := titledChat(t, maker)
	const typed = "The oven timer rings twice.\nMake it ring once."
	sent := "<!-- reply 1 -->\n\n> a quoted secret\n\nWhat is this?\n\n<!-- end of replies -->\n\n" + typed +
		"\n\n<bash-input>cat recipe</bash-input>\n<bash-stdout>flour</bash-stdout><bash-stderr></bash-stderr>"
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: sent, Files: []string{"/tmp/private-recipe.txt"}}, SendIdle))
	idle(t, c)
	r := titleSettled(svc, c)
	if got := <-maker.asked; got != (titleRequest{"oven/rye-1", chatTitleAsk, typed}) {
		t.Errorf("asked %+v", got)
	}
	if r.GeneratedTitle != "Fix the oven timer" || r.Title == "" || r.Title == r.GeneratedTitle || r.DisplayTitle() != r.GeneratedTitle || r.WrittenTitle() != r.Title {
		t.Errorf("titles: generated %q, own %q", r.GeneratedTitle, r.Title)
	}
	if prompts, _ := agent.texts(); len(prompts) != 1 || strings.Contains(strings.Join(prompts, ""), r.GeneratedTitle) {
		t.Errorf("the agent got %q", prompts)
	}

	turn(t, svc, c, "And the light?")
	if titleSettled(svc, c); len(maker.asked) != 0 {
		t.Error("a later message asked for a title")
	}
	testcheck.NoErr(t, svc.Rename(c.id, "Timers"))
	if got := recordOf(c); got.DisplayTitle() != "Timers" {
		t.Errorf("renamed, it shows %q", got.DisplayTitle())
	}
}

func TestTypedText(t *testing.T) {
	const from, reply, end = "<!-- from -->\nThe plan\n\n", "<!-- reply 1 -->\n\n> quoted\n\nMy note.\n\n", "<!-- end of replies -->"
	issue := &model.ChatIssue{Site: "bakery.example.com", Key: "OVEN-12"}
	for name, tc := range map[string]struct {
		text  string
		issue *model.ChatIssue
		want  string
	}{
		"typed":                    {text: "  Bake bread.\n\nThen cake. ", want: "Bake bread.\n\nThen cake."},
		"after a card":             {text: reply + end + "\n\nBake bread.", want: "Bake bread."},
		"after a card with a lead": {text: from + reply + end + "\n\nBake bread.", want: "Bake bread."},
		"cards alone":              {text: from + reply},
		"cards alone, ended":       {text: reply + end},
		"no end after a card":      {text: reply + "Bake bread."},
		"two ends":                 {text: reply + end + "\n\n" + end + "\n\nBake bread."},
		"an end alone":             {text: end + "\n\nBake bread."},
		"a mark after the end":     {text: reply + end + "\n\n<!-- reply 2 -->\n\nBake bread."},
		"a mark after some words":  {text: "Bake bread.\n\n" + reply + end},
		"a mark within a line":     {text: "Bake <!-- reply 1 --> bread."},
		"marks with CRLF":          {text: strings.ReplaceAll(reply+end+"\n\nBake bread.", "\n", "\r\n")},
		"before a command":         {text: "Bake bread.\n\n<bash-input>ls</bash-input>\n<bash-stdout>flour</bash-stdout>", want: "Bake bread."},
		"commands alone":           {text: "<bash-input>ls</bash-input>\n<bash-stdout>flour</bash-stdout>"},
		"output alone":             {text: "<bash-stdout>flour</bash-stdout><bash-stderr>burnt</bash-stderr>"},
		"words after a command":    {text: "Bake.\n\n<bash-input>ls</bash-input>\n\nsalt", want: "Bake."},
		"a command in a card":      {text: "<!-- reply 1 -->\n\n> <bash-stdout>flour</bash-stdout>\n\n" + end + "\n\nBake bread."},
		"a note's tag":             {text: `<nushi-from-chat id="k" title="Seeds"/> Bake bread.`},
		"an issue's link":          {text: "https://bakery.example.com/browse/OVEN-12\n\nMend it.", issue: issue, want: "Mend it."},
		"an issue's link alone":    {text: "https://bakery.example.com/browse/OVEN-12", issue: issue},
		"another link":             {text: "https://bakery.example.com/browse/OVEN-9", issue: issue, want: "https://bakery.example.com/browse/OVEN-9"},
	} {
		if got := typedText(tc.text, tc.issue); got != tc.want {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
}

// What is sent of a long message is cut, whole in its characters, and a huge
// one is left alone.
func TestALongOpeningIsCut(t *testing.T) {
	maker := newCompleter("Bread")
	svc, _, c := titledChat(t, maker)
	turn(t, svc, c, strings.Repeat("é ", titleTextRunes))
	titleSettled(svc, c)
	if got := (<-maker.asked).text; utf8.RuneCountInString(got) != titleTextRunes || !utf8.ValidString(got) {
		t.Errorf("%d runes sent", utf8.RuneCountInString(got))
	}
	big := startChat(t, svc, t.TempDir())
	turn(t, svc, big, strings.Repeat("word ", maxOpening/5+1))
	if r := titleSettled(svc, big); len(maker.asked) != 0 || r.GeneratedTitle != "" {
		t.Errorf("a huge message was sent, titled %q", r.GeneratedTitle)
	}
}

func TestGeneratedTitle(t *testing.T) {
	for answer, want := range map[string]string{
		"Fix the oven timer":                       "Fix the oven timer",
		"  \"Fix the oven timer.\"\n":              "Fix the oven timer",
		"**Fix** the `oven` timer":                 "Fix the oven timer",
		"# Fix the oven timer":                     "Fix the oven timer",
		"Title: Fix the oven timer":                "Fix the oven timer",
		"«Réparer le minuteur du four»":            "Réparer le minuteur du four",
		"オーブンのタイマーをなおす。":                           "オーブンのタイマーをなおす",
		"One two three four five six":              "One two three four five six",
		"One two three four five six seven":        "",
		"Fix the timer\nIt rings twice.":           "",
		"Fix\u2028the timer":                       "",
		"Fix \x1b[31mthe\x07 timer":                "Fix [31mthe timer",
		"":                                         "",
		"\"\"":                                     "",
		"\xff\xfe":                                 "",
		strings.Repeat("a", chatTitleRunes+1):      "",
		strings.Repeat("a", maxTitleAnswer) + " b": "",
	} {
		if got := generatedTitle(answer); got != want {
			t.Errorf("%.40q: %q, want %q", answer, got, want)
		}
	}
}

// A title that can't be made leaves the chat its own, and says nothing of
// either text in the log.
func TestAChatKeepsItsTitleWithoutAGeneratedOne(t *testing.T) {
	for name, tc := range map[string]struct {
		answer string
		err    error
	}{
		"failed":      {err: errors.New("refused: Bake a secret loaf")},
		"empty":       {},
		"explanation": {answer: "Sure! Here is a title for your secret loaf"},
	} {
		t.Run(name, func(t *testing.T) {
			maker := newCompleter(tc.answer)
			maker.err = tc.err
			log := logged(t)
			svc, _, c := titledChat(t, maker)
			turn(t, svc, c, "Bake a secret loaf")
			r := titleSettled(svc, c)
			if len(maker.asked) != 1 || r.GeneratedTitle != "" || r.DisplayTitle() != "Bake a secret loaf" {
				t.Errorf("%d asked, shown %q", len(maker.asked), r.DisplayTitle())
			}
			if said := log.String(); !strings.Contains(said, "no title generated") || strings.Contains(said, "secret") {
				t.Errorf("logged %s", said)
			}
		})
	}
}

// Only a new chat the user started and hasn't named gets a title made, by
// its opening message, while a model is picked; nothing is sent for others.
func TestWhichChatsGetATitle(t *testing.T) {
	from := func(agent, llm string) func(*Service, *fakeCompleter) {
		return func(svc *Service, maker *fakeCompleter) {
			svc.UseTitles(Titles{From: func() (string, string) { return agent, llm }, Completers: map[string]Completer{"deshi": maker}})
		}
	}
	for name, tc := range map[string]struct {
		opts   StartOptions
		use    func(*Service, *fakeCompleter)
		before func(*Service, *chat) error
		text   string
		asks   int
	}{
		"a new chat":               {asks: 1},
		"off":                      {use: from("", "")},
		"no model":                 {use: from("deshi", "")},
		"an agent that can't":      {use: from("codex", "rye-1")},
		"never set up":             {use: func(s *Service, _ *fakeCompleter) { s.UseTitles(Titles{}) }},
		"the assistant's":          {opts: StartOptions{Assistant: true}},
		"started by another chat":  {opts: StartOptions{StartedBy: "k"}},
		"titled by its starter":    {opts: StartOptions{StartedBy: "k", Title: "Bread"}},
		"named before its message": {before: func(s *Service, c *chat) error { return s.Rename(c.id, "Bread") }},
		"a command's output alone": {text: "<bash-stdout>flour</bash-stdout>"},
		"a card alone":             {text: "<!-- reply 1 -->\n\n> flour"},
	} {
		t.Run(name, func(t *testing.T) {
			maker := newCompleter("Bread")
			svc, _ := titledService(t, maker, testHarness{Name: "claude"}, Options{Sessions: &liveSessions{}})
			if tc.use != nil {
				tc.use(svc, maker)
			}
			id, err := svc.StartOn(t.Context(), "", t.TempDir(), tc.opts)
			testcheck.NoErr(t, err)
			c := svc.opened(id)
			if tc.before != nil {
				testcheck.NoErr(t, tc.before(svc, c))
			}
			text := tc.text
			if text == "" {
				text = "Bake bread"
			}
			turn(t, svc, c, text)
			if r := titleSettled(svc, c); len(maker.asked) != tc.asks || (r.GeneratedTitle != "") != (tc.asks > 0) {
				t.Errorf("%d asked, generated %q", len(maker.asked), r.GeneratedTitle)
			}
		})
	}
	t.Run("turned on after a message", func(t *testing.T) {
		maker := newCompleter("Bread")
		svc, _, c := titledChat(t, maker)
		on := svc.titles
		svc.UseTitles(Titles{})
		turn(t, svc, c, "Bake bread")
		svc.UseTitles(on)
		turn(t, svc, c, "And cake")
		if titleSettled(svc, c); len(maker.asked) != 0 {
			t.Error("asked")
		}
	})
	t.Run("an agent with titles of its own", func(t *testing.T) {
		maker := newCompleter("Bread")
		svc, _ := titledService(t, maker, model.HarnessInfo{Name: "claude", OwnTitles: true}, Options{})
		c := startChat(t, svc, t.TempDir())
		turn(t, svc, c, "Bake bread")
		if titleSettled(svc, c); len(maker.asked) != 0 {
			t.Error("asked")
		}
	})
	t.Run("a side chat", func(t *testing.T) {
		maker := newCompleter("Bread")
		svc, _, c := titledChat(t, maker)
		id, err := svc.Fork(t.Context(), c.id)
		testcheck.NoErr(t, err)
		turn(t, svc, svc.opened(id), "Bake bread")
		if titleSettled(svc, c); len(maker.asked) != 0 {
			t.Error("asked")
		}
	})
	t.Run("another chat's message", func(t *testing.T) {
		maker := newCompleter("Bread")
		svc, _, c := titledChat(t, maker)
		_, err := svc.PromptFrom(t.Context(), c.id, model.ChatRun{From: model.FromChat{ID: "k", Title: "Seeds"}, Hop: 1, Budget: &model.ChatBudget{}}, "Bake bread")
		testcheck.NoErr(t, err)
		idle(t, c)
		if titleSettled(svc, c); len(maker.asked) != 0 {
			t.Error("asked")
		}
	})
}

// A generated title stays out of the branch's name, which the chat's own
// title gives, and out of the note another chat gets.
func TestAGeneratedTitleStaysInNushi(t *testing.T) {
	maker := newCompleter("Oven timer")
	svc, _, c := titledChat(t, maker)
	wts := &usedWorktrees{use: model.BranchUse{OnIt: true}}
	c.mu.Lock()
	c.worktrees = wts
	c.record.Worktree = &model.Worktree{Repo: "/r", Path: "/r/.worktrees/brave-otter", Branch: "nushi/brave-otter", AutoName: true}
	c.mu.Unlock()
	turn(t, svc, c, "fix the login")
	if r := titleSettled(svc, c); r.GeneratedTitle != "Oven timer" {
		t.Fatalf("generated %q", r.GeneratedTitle)
	}
	testcheck.Wait(t, "the branch's new name", func() bool {
		wts.mu.Lock()
		defer wts.mu.Unlock()
		return len(wts.renames) > 0
	})
	wts.mu.Lock()
	defer wts.mu.Unlock()
	c.mu.Lock()
	defer c.mu.Unlock()
	if !slices.Equal(wts.renames, []string{"nushi/fix-the-login"}) || c.nameLocked() != "fix the login" {
		t.Errorf("the branch is %q, the chat %q to others", wts.renames, c.nameLocked())
	}
}
