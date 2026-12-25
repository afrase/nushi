package model

import (
	"encoding/json"
	"maps"
	"time"
)

// Meta is an ACP _meta object. acp-go's Meta fields are map[string]any,
// the library's own type, and _meta is open by the protocol: any agent
// may put any key in it, and objects in it decode as this same type. A
// key is written and read through one typed pair of functions: Nushi's
// own keys here (ListedMeta and MessageCount, SentAtMeta and SentAt, MessageIDMeta and MessageID,
// ForkAfterMeta, ForkNextMeta and NextOfFork, OptionNoteMeta and
// NoteOfOption), a harness's own key through Keyed and ReadKeyed, an
// agent's keys through its harness's readers (claude's readClaudeCode,
// codex's readTerminal), two joined by Merged, never by indexing at the
// call site (tools/go-rules holds it). An alias, so
// it is acp's type itself and goes into the library's fields as it is.
type Meta = map[string]any

// SentMeta is the _meta key of a replayed message's first chunk that says
// when it was sent (RFC 3339), from a bridge of Nushi's that can tell
// (SentAtMeta, SentAt).
const SentMeta = "nushi.sent"

// spentBeforeKey is the _meta key of a usage_update at a turn's end that
// says what its session had cost before that turn, in USD, from a bridge of
// Nushi's that can tell (SpentBeforeMeta, SpentBefore).
const spentBeforeKey = "nushi.spentBefore"

// SpentBeforeMeta is that _meta.
func SpentBeforeMeta(cost float64) Meta {
	return Meta{spentBeforeKey: cost}
}

// SpentBefore is the cost a usage_update says its session had before the
// turn; ok is false when it says none, or not as a number of 0 or more.
func SpentBefore(m Meta) (cost float64, ok bool) {
	cost, ok = m[spentBeforeKey].(float64)
	return cost, ok && cost >= 0
}

// messageIDKey is the _meta key of a prompt's text block that is the user's
// own message, not a note of Nushi's: the message's id in the chat, which
// an agent in the daemon's own process keeps with it (MessageIDMeta,
// MessageID).
const messageIDKey = "nushi.messageId"

// MessageIDMeta is that _meta.
func MessageIDMeta(id string) Meta { return Meta{messageIDKey: id} }

// MessageID is the id a text block says; ok is false for a note.
func MessageID(m Meta) (id string, ok bool) {
	id, ok = m[messageIDKey].(string)
	return id, ok
}

// messageCountKey is the _meta key of a listed session that says how many
// messages it has (ListedMeta, MessageCount).
const messageCountKey = "messageCount"

// ListedMeta is a listed session's _meta: how many messages it has.
func ListedMeta(messages int) Meta {
	return Meta{messageCountKey: messages}
}

// MessageCount is how many messages a listed session's _meta says it
// has; 0 when it says none, or not as a positive number.
func MessageCount(m Meta) int {
	switch n := m[messageCountKey].(type) {
	case float64: // off the wire
		if n > 0 {
			return int(n)
		}
	case int: // written in the same process
		return max(n, 0)
	}
	return 0
}

// SentAtMeta is a replayed message's _meta: when it was sent.
func SentAtMeta(at time.Time) Meta {
	return Meta{SentMeta: at.UTC().Format(time.RFC3339Nano)}
}

// SentAt is when a replayed message's _meta says it was sent; the zero
// time when it says nothing, or not as an RFC 3339 time.
func SentAt(m Meta) time.Time {
	s, _ := m[SentMeta].(string)
	at, _ := time.Parse(time.RFC3339Nano, s)
	return at
}

// forkAfter is session/fork's _meta that cuts the fork after the turn of
// an agent message: `_meta.jetbrains.air.fork`, version 1, the extension
// claude-acp-go and codex-acp-go both read (their harnesses' ForkAt).
type forkAfter struct {
	JetBrains struct {
		AIR struct {
			Fork struct {
				MessageID string `json:"messageId"`
				Version   int    `json:"version"`
			} `json:"fork"`
		} `json:"air"`
	} `json:"jetbrains"`
}

// ForkAfterMeta is the fork _meta of messageID, as the agent reads it
// (Decoded).
func ForkAfterMeta(messageID string) Meta {
	var v forkAfter
	v.JetBrains.AIR.Fork.MessageID, v.JetBrains.AIR.Fork.Version = messageID, 1
	return Decoded(v)
}

// ForkAfter is the message that a fork's _meta names (ForkAfterMeta); "" for
// none.
func ForkAfter(m Meta) string {
	var v forkAfter
	if b, err := json.Marshal(m); err != nil || json.Unmarshal(b, &v) != nil {
		return ""
	}
	return v.JetBrains.AIR.Fork.MessageID
}

// ForkNext is what the client shows next, of the user's, after the message
// a fork is cut at: what the fork must not hold. Only the client can say
// it: an agent may keep the messages of a turn in another order than the
// one they were shown in.
type ForkNext string

const (
	// NextUnknown is a message the client knows from the agent's replay
	// alone, in the agent's own order.
	NextUnknown ForkNext = ""
	// NextPrompt is a message that started a turn of its own, or none.
	NextPrompt ForkNext = "prompt"
	// NextSteered is one handed into the turn the fork is cut in.
	NextSteered ForkNext = "steered"
)

// forkNextKey is the _meta key of a session/fork at a message that holds
// a ForkNext, for a bridge of Nushi's whose agent cuts only between turns
// (ForkNextMeta, NextOfFork).
const forkNextKey = "nushi.forkNext"

// ForkNextMeta is that _meta; none for NextUnknown.
func ForkNextMeta(next ForkNext) Meta {
	if next == NextUnknown {
		return nil
	}
	return Meta{forkNextKey: string(next)}
}

// NextOfFork is what a session/fork's _meta says comes next; NextUnknown
// when it says nothing, or a word it doesn't know.
func NextOfFork(m Meta) ForkNext {
	s, _ := m[forkNextKey].(string)
	if next := ForkNext(s); next == NextPrompt || next == NextSteered {
		return next
	}
	return NextUnknown
}

// previewKey is the _meta key of a question's option that has a preview, as
// Claude's Go agent writes it (claude-acp-go's questionForm); Deshi's adapter
// writes the same (PreviewMeta, OptionPreview).
const previewKey = "_claude/askUserQuestionOption"

type optionPreview struct {
	Preview string `json:"preview"`
}

// PreviewMeta is that _meta: Markdown that shows what the option means.
func PreviewMeta(markdown string) Meta { return Keyed(previewKey, optionPreview{markdown}) }

// OptionPreview is the preview an option's _meta has; "" for none.
func OptionPreview(m Meta) string { return ReadKeyed[optionPreview](m, previewKey).Preview }

// optionNoteKey is the _meta key of a session's config option that holds an
// OptionNote, from an agent of Nushi's own (OptionNoteMeta, NoteOfOption).
const optionNoteKey = "nushi.note"

// OptionNoteMeta is that _meta; none for an empty note.
func OptionNoteMeta(n OptionNote) Meta {
	if n == (OptionNote{}) {
		return nil
	}
	return Keyed(optionNoteKey, n)
}

// NoteOfOption is the note that a config option's _meta holds, or an empty one.
func NoteOfOption(m Meta) OptionNote { return ReadKeyed[OptionNote](m, optionNoteKey) }

// Decoded is v as a _meta of nested maps, as JSON decodes it: what an
// agent across the pipe reads, so a reader in the same process (a test's
// fake agent) sees the same, and chats can merge two harness _meta
// objects key by key. v is a struct of Nushi's own: one that does not
// encode is a bug, and reads as an empty _meta.
func Decoded(v any) Meta {
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var m Meta
	_ = json.Unmarshal(b, &m) // what Marshal wrote decodes
	return m
}

// Keyed is a _meta holding v under key: a harness's own key (ante's
// bridge's "ante", pi's "pi"), written from a struct of the variant.
func Keyed[T any](key string, v T) Meta {
	return Meta{key: v}
}

// ReadKeyed reads key of a _meta into the variant T the caller expects:
// a map as it comes off the wire, or a T when it was written in this
// process (Keyed). A key missing or not an object reads as T's zero, and
// a field of another type is left empty, the rest read.
func ReadKeyed[T any](m Meta, key string) T {
	var out T
	v, ok := m[key]
	if !ok {
		return out
	}
	if raw, err := json.Marshal(v); err == nil {
		_ = json.Unmarshal(raw, &out) // a field of another shape is left empty
	}
	return out
}

// Merged is a and b in a new map, objects in both (as Meta, which a
// harness's SessionMeta and UltracodeMeta nest, Decoded) merged key by
// key, b's values winning otherwise: chats' one way to join two _meta
// objects it passes on.
func Merged(a, b Meta) Meta {
	out := maps.Clone(a)
	if out == nil {
		out = Meta{}
	}
	for k, v := range b {
		am, aok := out[k].(Meta)
		bm, bok := v.(Meta)
		if aok && bok {
			out[k] = Merged(am, bm)
		} else {
			out[k] = v
		}
	}
	return out
}

// Has says m holds key, whatever its value: for a key whose presence is
// the word (an auth method's client-supplied mark).
func Has(m Meta, key string) bool {
	_, ok := m[key]
	return ok
}
