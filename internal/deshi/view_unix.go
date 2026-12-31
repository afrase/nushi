//go:build unix

package deshi

import (
	"cmp"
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
// its thinking, c<n> a call, pc<n> the plan it began, i<n> a message that came with no id of
// its own and l<n> the skill that message n named; each with the chat's mark,
// since the assistant's chat has several sessions in one transcript. A fork has the mark of the chat it came from,
// so what both have goes by the same ids.
type view struct {
	tell  func(model.AgentEvent)
	later func(time.Duration, func()) *time.Timer // runs one of its own steps then; nil: never
	mark  string
	// pictures reads those that a call gave, for its item; nil: they aren't read.
	pictures func(item string, files []harness.InputImage) []model.Image

	hasMessage bool  // a message on the current path since the last compaction
	request    int64 // the one whose reply comes in
	text       string
	thinking   string
	waiting    bool   // for the next try
	summing    string // the notice that it is for a summary; "": it isn't
	summed     bool   // the last one was for a summary, which hasn't come

	// The log puts changes to effort or API before the reply. Show these
	// lines after its text, which may already have streamed to the chat.
	lines []model.Item

	// at is the event to go back to for each item that Rewind takes.
	at map[string]int64

	commands map[string]*command

	api harness.API // over which the model is asked

	turn         int    // the last that started
	program      string // the one that runs it
	compact      bool   // it is to make the chat shorter
	over         bool   // and it has ended
	how          string // how, and why it failed
	why          *harness.Error
	end          int64 // the event that says so
	window       int64 // of the model that is asked; 0: unknown
	used         int64
	cost         float64
	estimate     *float64
	costed       bool
	before       float64  // reported cost before the current turn
	turnReported bool     // even a reported zero in this turn
	turnEstimate *float64 // this turn only, including an estimated zero
}

func newView(tell func(model.AgentEvent)) *view {
	return &view{tell: tell, commands: map[string]*command{}, at: map[string]int64{}}
}

// markedBy is the event whose time is the chat's mark. It is the first that a
// fork has from the chat it came from: the one before says which chat it is.
const markedBy = 2

func (v *view) id(kind string, n int64) string {
	return kind + strconv.FormatInt(n, 10) + v.mark
}

// messageID is the id of a message: the one it was sent with, else its
// place in the log.
func (v *view) messageID(n int64, in harness.Input) string {
	if in.ID != "" {
		return in.ID
	}
	return v.id("i", n)
}

// take reads one event.
func (v *view) take(e harness.Event) {
	if e.N == markedBy {
		v.mark = "-" + strconv.FormatInt(e.Time.UnixMilli()%(36*36*36*36), 36)
	}
	switch b := e.Body.(type) {
	case harness.OptionsChanged:
		was := v.api
		v.window, v.api = b.Limits.Window, b.API
		if b.Moved != "" && b.API != was { // else a fork repeats what the chat it came from has said
			from, _, _ := strings.Cut(b.Moved, ":")
			v.line(v.id("m", e.N), "The server doesn't take "+b.Model+" over "+apiName(from)+". The model is asked over "+apiName(string(b.API))+" from now on.")
		}
		if b.Refused != "" {
			now := cmp.Or(effortName(b.Effort), "the server's default")
			v.line(v.id("o", e.N), "The server rejected "+effortName(b.Refused)+" effort. This chat now uses "+now+".")
		}
	case harness.TurnStarted:
		v.before, v.turnEstimate, v.turnReported = v.cost, nil, false
		v.turn, v.program, v.compact, v.over = b.Turn, b.Program, b.Cause == causeCompact, false
	case harness.Input:
		v.sent(e.N, b)
		if b.ID != "" || strings.TrimSpace(b.Text) != "" || len(b.Images) > 0 { // else notes alone: nobody's message
			v.hasMessage = true
			v.tell(model.MessagePiece{Kind: model.UserMessage, ID: v.messageID(e.N, b), Text: b.Text, Sent: e.Time, Rewindable: true})
		}
		v.loaded(e.N, b)
	case harness.RequestStarted:
		v.waited(true)
		v.request, v.text, v.thinking = e.N, "", ""
		v.sums(b.For == "compact")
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
		v.started(b, e.Time)
	case harness.Output:
		v.output(b)
	case harness.CommandResult:
		v.result(b, e.Time)
	case harness.CommandEnded:
		v.ended(b, e.Time)
	case harness.Compacted:
		v.hasMessage = false
		v.compacted(e.N, b)
	case harness.Shrunk:
		v.line(v.id("s", e.N), shrunk(b))
	case harness.Rewound:
		v.rewound(e.N, b)
	case harness.TurnEnded:
		if b.Turn == v.turn && !v.over {
			v.over, v.how, v.why, v.end = true, b.How, b.Error, e.N
			v.waited(false)
			v.tellLines()
		}
	default:
	}
}

// sent keeps where message n is, for a rewind to before it.
func (v *view) sent(n int64, b harness.Input) { v.at[v.messageID(n, b)] = n }

func (v *view) say(text string, at time.Time) {
	if text != "" && v.summing == "" {
		v.text += text
		id := v.id("r", v.request)
		v.at[id] = v.request
		v.tell(model.MessagePiece{Kind: model.AgentMessage, ID: id, Text: text, Sent: at, Rewindable: true})
	}
}

func (v *view) think(text string, at time.Time) {
	if text != "" && v.summing == "" {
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
	if b.Usage != nil {
		v.meter(v.used)
	}
	v.tell(lost)
	v.text, v.thinking, v.summing = "", "", ""
}

// shown is the items of the reply that comes in.
func (v *view) shown() []string {
	var ids []string
	if v.summing != "" {
		ids = append(ids, v.summing)
	}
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
	v.tellLines()
	for _, c := range b.Calls {
		v.called(c, at)
	}
	v.count(b.Usage)
	if b.Usage != nil {
		u := *b.Usage
		v.meter(u.Input + u.CacheRead + u.CacheWrite + u.Output)
	}
}

// line keeps a line for after the reply.
func (v *view) line(id, text string) {
	v.lines = append(v.lines, model.Item{ID: id, Kind: model.Notice, Status: model.NoticeAgent, Text: text})
}

// tellLines tells the lines that waited for the reply.
func (v *view) tellLines() {
	for _, it := range v.lines {
		v.tell(model.NoticeTold{Item: it})
	}
	v.lines = nil
}

// meter tells how many tokens the chat has now.
func (v *view) meter(used int64) {
	v.used = used
	before := v.before
	v.tell(model.UsageTold{Used: used, Size: v.window, Costed: v.costed, Cost: v.cost, Estimate: v.estimate,
		TurnEstimate: v.turnEstimate, TurnReported: v.turnReported, Currency: "USD", Before: &before})
}

// count adds estimates per request. A turn can mix reported and estimated
// prices, for example when a retry reaches a different model.
func (v *view) count(u *harness.Usage) {
	if u != nil {
		v.cost += u.Cost
		if u.PriceSource != "" {
			v.estimate = model.AddEstimate(v.estimate, u.Estimate)
			v.turnEstimate = model.AddEstimate(v.turnEstimate, u.Estimate)
		}
		if u.Cost > 0 || u.Free {
			v.costed, v.turnReported = true, true
		}
	}
}
