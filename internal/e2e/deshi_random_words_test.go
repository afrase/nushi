//go:build unix

package e2e

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/testcheck"
)

// What the random chats (deshi_random_test.go) are held to.

// check compares what the events gave with what the daemon has.
func (p *baker) check() {
	p.t.Helper()
	for _, id := range p.chats {
		c := p.get(id)
		for p.at[id] < c.Seq {
			e := p.watch.waitFor("an event", func(*nushiv1.EventsResponse) bool { return true })
			if at, ok := p.at[e.ChatId]; ok && e.Seq > at {
				p.at[e.ChatId], p.seen[e.ChatId] = e.Seq, apply(p.seen[e.ChatId], 0, e)
			}
		}
		if got, want := allItems(p.seen[id]), allItems(c.Items); got != want {
			p.t.Errorf("the app shows chat %d as\n%s\nthe daemon has\n%s", slices.Index(p.chats, id), got, want)
		}
	}
}

func allItems(items []*nushiv1.Item) string {
	var out []string
	for _, it := range items {
		out = append(out, it.String())
	}
	return strings.ReplaceAll(strings.Join(out, "\n"), "  ", " ")
}

// settledItems is all of chat id's items without how a command in the
// background goes, which a restart ends. In a chat that moved, one that ran on
// through a rewind isn't there any more once the chat is opened again.
func (p *baker) settledItems(id string) string {
	var out []*nushiv1.Item
	outlived := false
	for _, it := range asTaken(p.get(id).Items) {
		if it.Kind != nushiv1.ItemKind_ITEM_KIND_TOOL_CALL {
			outlived = it.Status == "rewound"
		}
		if it.Status == "tasks_unfinished" || outlived && p.moved[id] && it.Status != "rewound" {
			continue
		}
		if it.Kind == nushiv1.ItemKind_ITEM_KIND_THOUGHT {
			it = proto.Clone(it).(*nushiv1.Item)
			it.Sent = 0 // the log's, a moment later
		}
		if it.BackgroundCommand != nil {
			it = proto.Clone(it).(*nushiv1.Item)
			it.BackgroundCommand, it.Ended, it.Status = nil, 0, ""
		}
		out = append(out, it)
	}
	return allItems(out)
}

// toStep is items up to the step of its item i: a reply and its commands.
func toStep(items []*nushiv1.Item, i int) []*nushiv1.Item {
	id, items := items[i].Id, asTaken(items)
	i = 1 + slices.IndexFunc(items, func(it *nushiv1.Item) bool { return it.Id == id })
	for i < len(items) && items[i].Kind == nushiv1.ItemKind_ITEM_KIND_TOOL_CALL {
		i++
	}
	return items[:i]
}

// asTaken has each message that was steered into a turn where deshi took it:
// after the commands that it shows after it, until the chat is opened again.
func asTaken(items []*nushiv1.Item) []*nushiv1.Item {
	items = slices.Clone(items)
	for i := len(items) - 2; i >= 0; i-- {
		for j := i; j+1 < len(items) && items[j].Steered && items[j+1].Kind == nushiv1.ItemKind_ITEM_KIND_TOOL_CALL; j++ {
			items[j], items[j+1] = items[j+1], items[j]
		}
	}
	return items
}

var wordForm = regexp.MustCompile(`\b[mrok]\d+\b`)

// words are those that the model should be sent: of all from the last summary
// on, but for notices, what deshi never got, and a command that only stands
// there as it ran on through a rewind. A plain compaction has no summary: it
// is sent the user's messages.
func (p *baker) words(items []*nushiv1.Item) []string {
	words, asked := []string{}, []string{}
	outlived := false
	for _, it := range asTaken(items) {
		switch it.Kind {
		case nushiv1.ItemKind_ITEM_KIND_NOTICE:
			outlived = it.Status == "rewound"
			if it.Status != "summary" {
				continue
			}
			words = words[:0]
			if strings.HasPrefix(it.Title, "Compacted here without the model") {
				words = append(words, asked...)
			}
		case nushiv1.ItemKind_ITEM_KIND_TOOL_CALL:
			if outlived {
				continue
			}
		default:
			outlived = false
		}
		for _, w := range wordForm.FindAllString(it.Text, -1) {
			if p.untaken[w] {
				continue
			}
			words = append(words, w)
			if it.Kind == nushiv1.ItemKind_ITEM_KIND_USER_MESSAGE {
				asked = append(asked, w)
			}
		}
	}
	return words
}

// These chats use the current format. Keep summary text, but ignore
// job notices and folders that may happen to contain a generated word.
var contextForm = regexp.MustCompile(`(?s)<job .*?</job>|<environment>.*?</environment>|<cwd>.*?</cwd>`)

// sentWords are those of a request: of messages, replies, results and the
// summary, not of other notes and of the commands themselves.
func sentWords(t *testing.T, body []byte) []string {
	t.Helper()
	var req struct {
		Messages []struct {
			Content json.RawMessage `json:"content"`
		} `json:"messages"`
	}
	testcheck.NoErr(t, json.Unmarshal(body, &req))
	words := []string{}
	add := func(text string) {
		words = append(words, wordForm.FindAllString(contextForm.ReplaceAllString(text, ""), -1)...)
	}
	var in func(raw json.RawMessage)
	in = func(raw json.RawMessage) {
		var text string
		if json.Unmarshal(raw, &text) == nil {
			add(text)
			return
		}
		var blocks []struct {
			Type    string          `json:"type"`
			Text    string          `json:"text"`
			Content json.RawMessage `json:"content"`
		}
		testcheck.NoErr(t, json.Unmarshal(raw, &blocks))
		for _, b := range blocks {
			if b.Type == "tool_result" && len(b.Content) > 0 {
				in(b.Content)
			} else {
				add(b.Text)
			}
		}
	}
	for _, m := range req.Messages {
		in(m.Content)
	}
	return words
}
