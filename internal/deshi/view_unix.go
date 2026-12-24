//go:build unix

package deshi

import (
	"strconv"
	"strings"
	"time"

	harness "github.com/afrase/deshi"

	"github.com/afrase/nushi/internal/model"
)

// view maps a chat's events to what Nushi's chat takes of them. The same
// code reads the history of a chat that is opened and what then comes live,
// so both show the same.
//
// Items go by the numbers in the log: r<n> is the reply of request n, t<n>
// its thinking, c<n> a command and i<n> a message that came with no id of
// its own; each with the end of the session's id, since the assistant's
// chat has several sessions in one transcript.
type view struct {
	tell   func(model.AgentEvent)
	later  func(time.Duration, func()) *time.Timer // runs one of its own steps then; nil: never
	suffix string

	request  int64 // the one whose reply comes in
	text     string
	thinking string
	waiting  bool // for the next try

	commands map[string]*command

	turn    int    // the last that started
	program string // the one that runs it
	over    bool   // and it has ended
	how     string // how, and why it failed
	why     *harness.Error
	window  int64 // of the model that is asked; 0: unknown
	cost    float64
}

func newView(session string, tell func(model.AgentEvent)) *view {
	return &view{tell: tell, suffix: "-" + session[max(0, len(session)-4):], commands: map[string]*command{}}
}

func (v *view) id(kind string, n int64) string {
	return kind + strconv.FormatInt(n, 10) + v.suffix
}

// messageID is the id of a message: the one it was sent with, else its
// place in the log.
func (v *view) messageID(n int64, in harness.Input) string {
	if in.ID != "" {
		return in.ID
	}
	return v.id("i", n)
}

// take reads one event. What has no place in a transcript is left out: a
// chat's start, and what was taken out of what the model is sent.
func (v *view) take(e harness.Event) {
	switch b := e.Body.(type) {
	case harness.OptionsChanged:
		v.window = b.Limits.Window
	case harness.TurnStarted:
		v.turn, v.program, v.over = b.Turn, b.Program, false
	case harness.Input:
		if b.ID != "" || strings.TrimSpace(b.Text) != "" || len(b.Images) > 0 { // else notes alone: nobody's message
			v.tell(model.MessagePiece{Kind: model.UserMessage, ID: v.messageID(e.N, b), Text: b.Text, Sent: e.Time})
		}
	case harness.RequestStarted:
		v.waited(true)
		v.request, v.text, v.thinking = e.N, "", ""
	case harness.Thinking:
		if b.Request == v.request {
			v.think(b.Text, e.Time)
		}
	case harness.Text:
		if b.Request == v.request {
			v.say(b.Text, e.Time)
		}
	case harness.RequestVoid:
		v.void(b)
	case harness.Reply:
		v.reply(b, e.Time)
	case harness.CommandStarted:
		v.started(b)
	case harness.Output:
		v.output(b)
	case harness.CommandResult:
		v.result(b, e.Time)
	case harness.CommandEnded:
		v.ended(b, e.Time)
	case harness.TurnEnded:
		if b.Turn == v.turn && !v.over {
			v.over, v.how, v.why = true, b.How, b.Error
			v.waited(false)
		}
	default:
	}
}

func (v *view) say(text string, at time.Time) {
	if text != "" {
		v.text += text
		v.tell(model.MessagePiece{Kind: model.AgentMessage, ID: v.id("r", v.request), Text: text, Sent: at})
	}
}

func (v *view) think(text string, at time.Time) {
	if text != "" {
		v.thinking += text
		v.tell(model.MessagePiece{Kind: model.Thought, ID: v.id("t", v.request), Text: text, Sent: at})
	}
}

// waited ends the wait for the next try, if there is one.
func (v *view) waited(sent bool) {
	if v.waiting {
		v.waiting = false
		v.tell(model.RequestAgain{Sent: sent})
	}
}

// void takes back what streamed of a try that gave no reply.
func (v *view) void(b harness.RequestVoid) {
	lost := model.RequestLost{Why: shortly(b.Error.Kind), Again: b.Again}
	if b.Request == v.request {
		lost.Drop = v.shown()
	}
	v.waiting = !b.Again.IsZero()
	v.count(b.Usage)
	v.tell(lost)
	v.text, v.thinking = "", ""
}

// shown is the items of the reply that comes in.
func (v *view) shown() []string {
	var ids []string
	if v.thinking != "" {
		ids = append(ids, v.id("t", v.request))
	}
	if v.text != "" {
		ids = append(ids, v.id("r", v.request))
	}
	return ids
}

// reply takes a reply that is complete. It has all of the text; a reader
// that was slow has missed some pieces of it.
func (v *view) reply(b harness.Reply, at time.Time) {
	if b.Request != v.request { // a history with the start left out
		v.request, v.text, v.thinking = b.Request, "", ""
	}
	if !strings.HasPrefix(b.Text, v.text) || !strings.HasPrefix(b.Thinking, v.thinking) {
		v.tell(model.RequestLost{Drop: v.shown()})
		v.text, v.thinking = "", ""
	}
	v.think(b.Thinking[len(v.thinking):], at)
	v.say(b.Text[len(v.text):], at)
	for _, c := range b.Calls {
		v.called(c, at)
	}
	v.count(b.Usage)
	if b.Usage != nil {
		u := *b.Usage
		v.tell(model.UsageTold{Used: u.Input + u.CacheRead + u.CacheWrite + u.Output, Size: v.window,
			Costed: v.cost > 0, Cost: v.cost, Currency: "USD"})
	}
}

// count adds to what the chat has cost, for a server that says it.
func (v *view) count(u *harness.Usage) {
	if u != nil {
		v.cost += u.Cost
	}
}
