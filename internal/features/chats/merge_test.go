package chats

import (
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/model"
)

// items reads a transcript written short, items split by spaces:
// u:text a user message as Nushi has it (an id of Nushi's), U:id:text as a
// replay has it (the agent's id); m:id:text an agent message; t:id:status
// a tool call (t:id:status:compact for a compaction's); s:id:parent a
// subagent's step; n:status a notice; S the summary a replay after a
// compaction starts with. Underscores in a text are spaces.
func items(s string) []model.Item {
	var out []model.Item
	for i, w := range strings.Fields(s) {
		p := strings.Split(w, ":")
		text := func(n int) string { return strings.ReplaceAll(p[n], "_", " ") }
		var it model.Item
		switch p[0] {
		case "u":
			it = model.Item{ID: "item-" + string(rune('a'+i)), Kind: model.UserMessage, Text: text(1)}
		case "U":
			it = model.Item{ID: p[1], Kind: model.UserMessage, Text: text(2)}
		case "m":
			it = model.Item{ID: p[1], Kind: model.AgentMessage, Text: text(2)}
		case "t":
			it = model.Item{ID: p[1], Kind: model.ToolCall, Title: "ls", Status: p[2]}
			if len(p) > 3 {
				it.Tool = p[3]
			}
		case "s":
			it = model.Item{ID: p[1], Kind: model.ToolCall, Title: "grep", Status: "completed", Parent: p[2]}
		case "n":
			it = model.Item{ID: "item-n" + string(rune('a'+i)), Kind: model.Notice, Status: p[1]}
		case "S":
			it = model.Item{ID: "sum", Kind: model.UserMessage, Text: "This session is being continued from a previous conversation that ran out of context."}
		}
		out = append(out, it)
	}
	return out
}

// short writes a transcript as items reads it (user messages by text, a
// compaction's mark as C, a divider as D).
func short(items []model.Item) string {
	var out []string
	for _, it := range items {
		switch {
		case it.Kind == model.UserMessage:
			out = append(out, "u:"+strings.ReplaceAll(it.Text, " ", "_"))
		case it.Kind == model.Notice && it.Status == model.NoticeCompacted:
			out = append(out, "C")
		case it.Kind == model.Notice && it.Status == model.NoticeHistoryDiffers:
			out = append(out, "D")
		case it.Kind == model.Notice:
			out = append(out, "n:"+it.Status)
		case it.Kind == model.ToolCall:
			out = append(out, "t:"+it.ID+":"+it.Status)
		default:
			out = append(out, "m:"+it.ID)
		}
	}
	return strings.Join(out, " ")
}

func TestMerge(t *testing.T) {
	for name, tc := range map[string]struct{ copied, replay, want string }{
		// The copy has what the replay doesn't (a notice, a subagent's
		// steps); the agent went on in a terminal: its turn follows.
		"no compaction": {
			"u:one m:m1:hi t:t1:completed s:x1:t1 n:cancelled u:two m:m2:ok",
			"U:r1:one m:m1:hi t:t1:completed U:r2:two m:m2:ok U:r3:three m:m3:sure",
			"u:one m:m1 t:t1:completed t:x1:completed n:cancelled u:two m:m2 u:three m:m3",
		},
		"the same": {"u:one m:m1:hi", "U:r1:one m:m1:hi", "u:one m:m1"},
		// As Claude replays after /compact: the summary, the last messages
		// before it kept as they were, then what came after; never the
		// command or its call.
		"after a compaction": {
			"u:one t:t1:completed m:m1:a u:two m:m2:b u:/compact t:c1:completed:compact u:three m:m3:c",
			"S m:m2:b U:r3:three m:m3:c",
			"u:one t:t1:completed m:m1 u:two C m:m2 u:/compact t:c1:completed u:three m:m3",
		},
		"compacted, then on in a terminal": {
			"u:one m:m1:a u:/compact t:c1:completed:compact",
			"S m:m1:a U:r5:four m:m4:d",
			"u:one C m:m1 u:/compact t:c1:completed u:four m:m4",
		},
		"compacted in a terminal, the copy older": {
			"u:one m:m1:a",
			"S U:r5:four m:m4:d",
			"u:one m:m1 C u:four m:m4",
		},
		"no copy, compacted": {"", "S U:r5:four m:m4:d", "C u:four m:m4"},
		"no copy":            {"", "U:r1:one m:m1:a", "u:one m:m1"},
		"no replay":          {"u:one m:m1:a", "", "u:one m:m1"},
		// Rewound in a terminal and gone on: the agent's from where it
		// differs, after a divider.
		"a rewind elsewhere": {
			"u:one m:m1:a u:two m:m2:b u:three m:m3:c",
			"U:r1:one m:m1:a U:r2:two m:m2:b U:rx:other m:mx:x",
			"u:one m:m1 u:two m:m2 D u:other m:mx",
		},
		"a rewind elsewhere, after a compaction": {
			"u:one m:m1:a u:two m:m2:b u:three m:m3:c",
			"S m:m1:a U:rx:other m:mx:x",
			"u:one C m:m1 D u:other m:mx",
		},
		// A rewind in Nushi cut the copy as the agent forked: they agree.
		"a rewind here": {"u:one m:m1:a u:again m:m4:d", "U:r1:one m:m1:a U:r4:again m:m4:d", "u:one m:m1 u:again m:m4"},
		// The agent ends before the copy does: the copy stands.
		"the agent behind":  {"u:one m:m1:a u:two m:m2:b", "U:r1:one m:m1:a", "u:one m:m1 u:two m:m2"},
		"nothing in common": {"u:one m:m1:a", "U:r9:nine m:m9:z", "u:one m:m1 D u:nine m:m9"},
		// A tool call the copy has running (a crash) is the agent's; one
		// it missed is put where the agent has it.
		"the copy behind a crash": {
			"u:one t:t1:in_progress m:m2:b",
			"U:r1:one t:t1:completed t:t2:failed m:m2:b",
			"u:one t:t1:completed t:t2:failed m:m2",
		},
		// A copy cleared, then written again: the agent's earlier part first.
		"the copy cleared": {"u:three m:m3:c", "U:r1:one m:m1:a U:r3:three m:m3:c", "u:one m:m1 u:three m:m3"},
		// An agent whose replay gives messages new ids (omp): their text.
		"new ids": {"u:one m:m1:hello_there", "U:r1:one m:z1:hello_there U:r2:two m:z2:bye", "u:one m:m1 u:two m:z2"},
		// The same short text many times aligns in order, nothing twice.
		"repeats": {
			"u:go m:m1:ok u:go m:m2:ok u:go m:m3:ok",
			"U:r1:go m:m1:ok U:r2:go m:m2:ok U:r3:go m:m3:ok U:r4:go m:m4:ok",
			"u:go m:m1 u:go m:m2 u:go m:m3 u:go m:m4",
		},
	} {
		t.Run(name, func(t *testing.T) {
			got := merge(items(tc.copied), items(tc.replay), claudeHarness)
			if s := short(got); s != tc.want {
				t.Errorf("got  %s\nwant %s", s, tc.want)
			}
			seen := map[string]bool{}
			for _, it := range got {
				if it.ID != "" && seen[it.ID] {
					t.Errorf("%s twice", it.ID)
				}
				seen[it.ID] = true
			}
		})
	}
}

// The compaction's mark holds the summary.
func TestMergeKeepsTheSummary(t *testing.T) {
	got := merge(items("u:one m:m1:a"), items("S m:m1:a"), claudeHarness)
	if got[1].Status != model.NoticeCompacted || !strings.HasPrefix(got[1].Text, "This session is being continued") {
		t.Fatalf("%+v", got)
	}
}

// A failed turn reopened (the daemon restarted) keeps what the app's
// Continue and Try again go by: its work before its notice, the notice
// last, and a steered message's mark, which only the copy has.
func TestMergeKeepsAFailedTurn(t *testing.T) {
	copied := items("u:one t:t1:completed u:two n:turn_failed")
	copied[2].Steered = true
	got := merge(copied, items("U:r1:one t:t1:completed U:r2:two"), claudeHarness)
	if s := short(got); s != "u:one t:t1:completed u:two n:turn_failed" {
		t.Fatalf("merged %s", s)
	}
	if !got[2].Steered || got[0].Steered {
		t.Errorf("steered marks %v, %v: want only two's", got[0].Steered, got[2].Steered)
	}
}

// An ended turn's label, a user message with no text, pairs with its
// replay by the chat it names and how that turn ended: shown once after
// a reload, each label of several its own.
func TestMergeKeepsEachEndedLabelOnce(t *testing.T) {
	label := func(it model.Item, chat, end string) model.Item {
		it.Text, it.FromChat = "", &model.FromChat{ID: chat, Title: "Seeds", Ended: end}
		return it
	}
	copied := items("u:one m:m1:ok u:x m:m2:read u:x m:m3:read")
	replay := items("U:r1:one m:m1:ok U:r2:x m:m2:read U:r3:x m:m3:read")
	copied[2], replay[2] = label(copied[2], "seeds", model.ChatEndedDone), label(replay[2], "seeds", model.ChatEndedDone)
	copied[4], replay[4] = label(copied[4], "seeds", model.ChatEndedFailed), label(replay[4], "seeds", model.ChatEndedFailed)
	got := merge(copied, replay, claudeHarness)
	if s := short(got); len(got) != 6 {
		t.Fatalf("merged %s", s)
	}
	if got[2].FromChat == nil || got[2].FromChat.Ended != model.ChatEndedDone || got[4].FromChat == nil || got[4].FromChat.Ended != model.ChatEndedFailed {
		t.Errorf("labels %+v, %+v", got[2].FromChat, got[4].FromChat)
	}
}

// A message with files is the copy's, chips and all, whichever way the
// agent wrote the files' links into the text it replays, at the end and
// mid-transcript (where the replay's message has an id of its own).
func TestMergeMessagesWithFiles(t *testing.T) {
	const up = "/Users/x/Library/Application Support/Nushi/uploads/c/r/IMG 1.pdf"
	for name, replayed := range map[string]string{
		"Claude":  "read this[@IMG 1.pdf](file:///Users/x/Library/Application%20Support/Nushi/uploads/c/r/IMG%201.pdf)[@a.md](file:///w/docs/a.md)",
		"Codex":   "read this [@" + up + "](file:///Users/x/Library/Application%20Support/Nushi/uploads/c/r/IMG%201.pdf) [@docs/a.md](file:///w/docs/a.md)",
		"Pi":      `read this @"` + up + `" @/w/docs/a.md`,
		"Ante":    `read this @/Users/x/Library/Application\ Support/Nushi/uploads/c/r/IMG\ 1.pdf @/w/docs/a.md`,
		"omp":     "read this\n\n" + up + "\n\ndocs/a.md",
		"mention": "read this @docs/a.md[@a.md](file:///w/docs/a.md)",
	} {
		t.Run(name, func(t *testing.T) {
			text := "read this"
			if name == "mention" {
				text = "read this @docs/a.md"
			}
			msg := model.Item{ID: "item-z", Kind: model.UserMessage, Text: text, Files: []string{up, "docs/a.md"}}
			copied := append([]model.Item{msg}, items("m:m1:ok u:more m:m2:done")...)
			replay := append([]model.Item{{ID: "r1", Kind: model.UserMessage, Text: replayed}}, items("m:m1:ok U:r2:more m:m2:done")...)
			got := merge(copied, replay, claudeHarness)
			if s := short(got); s != "u:"+strings.ReplaceAll(text, " ", "_")+" m:m1 u:more m:m2" {
				t.Fatalf("got %s", s)
			}
			if len(got[0].Files) != 2 {
				t.Errorf("the copy's files went: %+v", got[0])
			}
			// The same message mid-transcript, both before and after it.
			copied = append(items("u:hi m:m0:hey"), copied...)
			replay = append(items("U:r0:hi m:m0:hey"), replay...)
			if s := short(merge(copied, replay, claudeHarness)); s != "u:hi m:m0 u:"+strings.ReplaceAll(text, " ", "_")+" m:m1 u:more m:m2" {
				t.Errorf("mid-transcript: %s", s)
			}
		})
	}
	// Mentions apart, different messages stay different.
	if userText("look at @a.go") != userText("look at @b.go") || userText("look at this") == userText("look at that") {
		t.Error("userText")
	}
}

// A file's link is found by its URI, whatever its name holds: a message
// with one is the copy's, and what was typed around it stays.
func TestUserTextTakesLinksWithBrackets(t *testing.T) {
	link := func(name string) string {
		return "[@" + name + "](" + (&url.URL{Scheme: "file", Path: "/u/" + name}).String() + ")"
	}
	for _, name := range []string{"spec.pdf", "report (1).pdf", "[DRAFT] spec.pdf", "photo [edited].jpg", "a[b.pdf", "notes[", "]x.md"} {
		if got, want := userText("read this"+link(name)+link("b.md")), userText("read this"); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
	if got, want := userText("see [@foo] then"+link("b.md")), userText("see [@foo] then"); got != want {
		t.Errorf("typed text went with the link: %q, want %q", got, want)
	}
	copied := []model.Item{{ID: "item-1", Kind: model.UserMessage, Text: "read this", Files: []string{"/u/[DRAFT] spec.pdf"}}, {ID: "m1", Kind: model.AgentMessage, Text: "ok"}}
	replay := []model.Item{{ID: "u1", Kind: model.UserMessage, Text: "read this" + link("[DRAFT] spec.pdf")}, {ID: "m1", Kind: model.AgentMessage, Text: "ok"}}
	if s := short(merge(copied, replay, claudeHarness)); s != "u:read_this m:m1" {
		t.Errorf("merged %s", s)
	}
}

// A message carrying commands and their output as tags (the app's `!` and
// ▷ runs, Claude Code's own `!` from a terminal) is the copy's: the text is
// the same both ways, only the app draws it as cards, so the replay
// matches it and nothing shows twice.
func TestMergeMessagesWithCommands(t *testing.T) {
	tags := func(cmd, out string, exit int) string {
		return "<bash-input>" + cmd + "</bash-input>\n<bash-stdout>" + out +
			"</bash-stdout><bash-stderr></bash-stderr><bash-exit-code>" + strconv.Itoa(exit) + "</bash-exit-code>"
	}
	for name, msgs := range map[string][]string{
		"with text":  {"why?\n\n" + tags("make check", "a\n\nb/c.go", 2)},
		"alone":      {tags("ls", "docs/a.md", 0) + "\n\n" + tags("pwd", "/tmp", 0)},
		"Claude's":   {"<bash-input>ls</bash-input>", "<bash-stdout>docs/a.md</bash-stdout><bash-stderr></bash-stderr>"},
		"empty":      {tags("true", "", 0)},
		"tags in it": {"see\n\n" + tags("cat x", tags("ls", "y", 0), 1)},
	} {
		t.Run(name, func(t *testing.T) {
			var copied, replay []model.Item
			for i, m := range msgs {
				copied = append(copied, model.Item{ID: "item-" + strconv.Itoa(i), Kind: model.UserMessage, Text: m})
				replay = append(replay, model.Item{ID: "r" + strconv.Itoa(i), Kind: model.UserMessage, Text: m})
			}
			copied = append(copied, items("m:m1:ok")...)
			replay = append(replay, items("m:m1:ok U:r9:more")...)
			got := merge(copied, replay, claudeHarness)
			if len(got) != len(msgs)+2 {
				t.Fatalf("got %d items, want %d: %s", len(got), len(msgs)+2, short(got))
			}
			for i, m := range msgs {
				if got[i].Text != m || got[i].ID != "item-"+strconv.Itoa(i) {
					t.Errorf("item %d: %+v", i, got[i])
				}
			}
		})
	}
}
