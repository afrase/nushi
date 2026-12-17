// Package chattext is a chat's transcript as text, for an agent to read:
// which items count, and each as text under a heading that says whose it
// is, a tool call as one line, its title alone. The agent's chat_read
// (otherchats, ADR 0158) and the assistant's chat/ day files (ADR 0168)
// both write it, so the two read alike.
package chattext

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/afrase/nushi/internal/model"
)

// maxTitle is how many characters of a tool call's title its line keeps.
const maxTitle = 200

// Readable says an item is part of a transcript as text: the user's and
// the agent's messages, another chat's (ADR 0170), and the agent's own
// tool calls, not a subagent's steps (Parent), thoughts, plans, prompts,
// questions, notices or the labels of another chat's ended turns.
func Readable(it model.Item) bool {
	if it.FromChat != nil && it.FromChat.Ended != "" {
		return false
	}
	return it.Parent == "" && (it.Kind == model.UserMessage || it.Kind == model.AgentMessage || it.Kind == model.ToolCall)
}

// Entry is an item as text, as the chat shows it (nothing masked: the
// reading agent could read the transcript's file anyway): a message under
// a heading that says whose it is (who, "User" for the user's, or the
// chat it came from: FromWho) and when it was sent, in loc; a tool call
// as its ToolLine.
func Entry(it model.Item, who string, loc *time.Location) string {
	if it.Kind == model.ToolCall {
		return ToolLine(it) + "\n"
	}
	if it.Kind == model.UserMessage {
		who = "User"
		if it.FromChat != nil {
			who = FromWho(*it.FromChat)
		}
	}
	head := "## " + who
	if !it.Sent.IsZero() {
		head += " (" + it.Sent.In(loc).Format(time.DateOnly+" 15:04") + ")"
	}
	return head + "\n" + strings.TrimSpace(it.Text) + "\n"
}

// FromWho heads a message another chat's agent sent: From chat "<its
// title>", so a reader never takes those words for the user's.
func FromWho(f model.FromChat) string {
	return `From chat "` + oneLine(firstOf(f.Title, "untitled")) + `"`
}

// ToolLine is a tool call as one line: its title alone (or its tool's
// name), cut at maxTitle characters, and whether it failed. Never its
// input or output.
func ToolLine(it model.Item) string {
	title := oneLine(firstOf(it.Title, it.Tool, "a tool"))
	if utf8.RuneCountInString(title) > maxTitle {
		title = string([]rune(title)[:maxTitle]) + "…"
	}
	line := "- Tool call: " + title
	if it.Status == "failed" {
		line += " (failed)"
	}
	return line
}

// oneLine is s with its line breaks and tabs as spaces.
func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// firstOf is the first of ss that isn't empty after trimming.
func firstOf(ss ...string) string {
	for _, s := range ss {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}
