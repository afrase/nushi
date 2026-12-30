//go:build unix

package deshi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	acp "github.com/afrase/acp-go/unstable"
	harness "github.com/afrase/deshi"

	"github.com/afrase/nushi/internal/model"
)

// stopLimit bounds a Stop. The library gives a command two seconds to end
// and then kills it.
const stopLimit = 30 * time.Second

// session is one open chat of the library's. One goroutine (follow) reads
// its events, in order, and tells the chat of them.
type session struct {
	host *Host
	lib  *harness.Harness
	chat *harness.Session
	dir  string // its folder of the library's
	log  *slog.Logger
	tell func(model.AgentEvent)
	asks chan string // has the id of a call to ask's row while it is shown and no question came of it yet
	menu menu

	// view is what is shown, under show: its timers show output too. It is
	// never taken while mu is held, nor by what the chat calls with its own
	// lock held (stop).
	show    sync.Mutex
	view    *view
	jiraKey string // linked issue, not the issue text
	last    int64  // the highest event the view has
	other   bool   // another program's turn runs: what it did is read once it is over
	closed  bool   // no timer shows anything now

	// turns holds back a Stop and a new turn of Nushi's from each other, so
	// a Stop never ends a turn that began after it was asked for.
	turns sync.Mutex

	mu        sync.Mutex
	running   int                      // the turn that runs; 0: none
	own       bool                     // it is one that deshi began by itself
	used      harness.Usage            // of its requests
	processes map[string]model.Process // live commands of this session, by call
	answers   []*answer                // that wait for the end of a turn
	over      bool                     // no event comes any more
}

// answer is a message of Nushi's, or a Continue, that waits for the end of
// the turn that takes it.
type answer struct {
	id      string // the message's
	steered bool   // it went into a turn that ran: its Input says which
	turn    int    // the one; 0: not known yet
	stopped bool   // a Stop came before its turn was known
	end     chan ending
}

// ending is how a turn ended.
type ending struct {
	how  string
	why  *harness.Error
	used harness.Usage
	long bool // it failed, and the chat may be too long for the model
	gone bool // the chat was closed first
}

// history reads the whole chat as it stands and tells Nushi's chat of it, in
// place of what that one shows. The view goes on from there. Called with
// show held.
func (s *session) history(ctx context.Context) error {
	h, err := s.read(ctx)
	if err != nil {
		return err
	}
	told := model.HistoryTold{Items: h.items, Before: h.before, Images: func(id string) []model.Image { return images(s.dir, h.files[id]) }}
	if h.rewound {
		if told.Gone, err = s.gone(ctx, h.items, h.last); err != nil {
			return err
		}
	}
	s.goOn(h)
	s.tell(told)
	if h.usage != nil {
		s.tell(*h.usage)
	}
	return nil
}

// read reads the whole chat as it stands.
func (s *session) read(ctx context.Context) (*collector, error) {
	h := &collector{at: map[string]int{}, files: map[string][]harness.InputImage{}}
	v := newView(h.take)
	v.pictures = func(item string, files []harness.InputImage) []model.Image {
		h.files[item] = files // read only when the chat hasn't them (HistoryTold.Images)
		return nil
	}
	h.view = v
	var from int64 // the last event of the chat that this one was forked from
	for e, err := range s.chat.History(ctx) {
		if err != nil {
			return nil, err
		}
		h.last = max(h.last, e.N) // a command that outlived a rewind comes after it
		switch b := e.Body.(type) {
		case harness.Started:
			from = b.At
		case harness.Input:
			if len(b.Images) > 0 {
				h.files[v.messageID(e.N, b)] = b.Images
			}
		case harness.Rewound:
			h.rewound = true
		default:
		}
		v.take(e)
		if e.N <= from {
			h.before = len(h.items)
		}
		if v.end == e.N { // the last turn's, so far
			h.end = len(h.items)
		}
	}
	// History includes the parent's replies in a fork and omits rewound
	// replies. Resume the meter at the same record as the transcript.
	if from > 0 || h.rewound {
		a, err := s.chat.AccountingAt(ctx, h.last)
		if err != nil {
			return nil, err
		}
		u := a.Total
		v.cost, v.costed = u.Cost, u.Requests > u.Unpriced+u.Estimated
		v.estimate = nil
		if u.Estimated > 0 {
			v.estimate = new(u.Estimate)
		}
		v.before = v.cost
		v.meter(v.used)
	}
	v.elsewhere(s.chat.Running())
	if n, ok := endNotice(v); ok {
		h.items = slices.Insert(h.items, h.end, n)
		if h.end < h.before {
			h.before++
		}
	}
	return h, nil
}

// goOn has the view go on from what was read. Called with show held.
func (s *session) goOn(h *collector) {
	if s.view != nil {
		s.view.quiet()
	}
	v := h.view
	v.tell, v.later, v.pictures = s.tell, s.later, s.pictures
	s.view, s.last = v, h.last
	s.other = v.turn != 0 && !v.over && v.program != program
}

// pictures reads those that a call gave.
func (s *session) pictures(_ string, files []harness.InputImage) []model.Image {
	return images(s.dir, files)
}

// later runs a step of the view's after d, unless the chat was closed.
func (s *session) later(d time.Duration, step func()) *time.Timer {
	return time.AfterFunc(d, func() {
		s.show.Lock()
		defer s.show.Unlock()
		if !s.closed {
			step()
		}
	})
}

// follow tells the chat of everything that comes after event from, until
// the library's chat is closed. Every message that waited for a turn's end
// has its answer then.
func (s *session) follow(from int64) {
	for e, err := range s.chat.Events(context.Background(), from+1) {
		if err != nil {
			s.log.Error("deshi's events can't be read", "err", err)
			break
		}
		s.took(e)
	}
	s.show.Lock()
	s.closed = true
	s.view.quiet()
	s.show.Unlock()
	s.mu.Lock()
	s.over = true
	waiting := s.answers
	s.answers = nil
	s.mu.Unlock()
	for _, a := range waiting {
		a.end <- ending{gone: true}
	}
}

// took takes one live event: what it shows goes to the chat before a turn's
// end does.
func (s *session) took(e harness.Event) {
	began, foreign := s.began(e)
	s.shown(e, began, foreign)
	switch b := e.Body.(type) {
	case harness.TurnStarted:
		s.listCommands(true)
	case harness.TurnEnded:
		s.show.Lock()
		long := s.view.tooLong()
		s.show.Unlock()
		s.endTurn(b, long)
		s.listCommands(false) // it may have written a skill
	case harness.OptionsChanged:
		if b.Refused != "" || b.Moved != "" { // which counts for the other chats too
			s.host.relist()
			return
		}
		s.listOptions()
	case harness.CommandStarted:
		if b.Server != "" && b.Tool == askTool.Name {
			s.show.Lock()
			row := b.Call + s.view.mark
			s.show.Unlock()
			select {
			case s.asks <- row:
			default:
			}
		}
	case harness.CommandResult: // of a call that ended before its question was put
		select {
		case <-s.asks:
		default:
		}
	default:
	}
}

// listOptions tells the chat its options as they are now. Under show, so
// that the last ones told are the newest.
func (s *session) listOptions() {
	s.show.Lock()
	defer s.show.Unlock()
	if !s.closed {
		s.tell(model.OptionsListed{Options: s.options()})
	}
}

// began keeps count of the turn that runs. began says that e starts one,
// foreign that it is another program's: the library gives what that one did
// all at once, as Nushi next takes the chat.
func (s *session) began(e harness.Event) (began, foreign bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch b := e.Body.(type) {
	case harness.TurnStarted:
		i := slices.IndexFunc(s.answers, func(a *answer) bool { return a.turn == 0 && !a.steered })
		asked := b.Cause == "" || b.Cause == causeCompact // else deshi began it
		if b.Program != program || asked && i < 0 {
			return true, true
		}
		s.running, s.own, s.used = b.Turn, !asked, harness.Usage{}
		if asked {
			s.answers[i].turn = b.Turn
		}
		return true, false
	case harness.Input:
		for _, a := range s.answers {
			if a.steered && a.id == b.ID && b.ID != "" {
				a.turn = s.running
			}
		}
	case harness.CommandStarted:
		// Only live events of our own turn, never PIDs from a replay.
		if s.running != 0 && b.PID > 0 && !b.Started.IsZero() {
			if s.processes == nil {
				s.processes = map[string]model.Process{}
			}
			s.processes[b.Call] = model.Process{Pid: b.PID, Started: b.Started}
		}
	case harness.CommandResult:
		if b.How != "running" {
			delete(s.processes, b.Call)
		}
	case harness.CommandEnded:
		delete(s.processes, b.Call)
	case harness.Reply:
		s.used = add(s.used, b.Usage)
	case harness.RequestVoid:
		s.used = add(s.used, b.Usage)
	case harness.Compacted:
		s.used = add(s.used, b.Usage)
	default:
	}
	return false, false
}

// shown shows e. What another program did isn't shown piece by piece, as it
// comes after the message Nushi's chat shows already: the whole history is
// read again once that turn is over, or one of Nushi's begins.
func (s *session) shown(e harness.Event, began, foreign bool) {
	s.show.Lock()
	defer s.show.Unlock()
	_, ended := e.Body.(harness.TurnEnded)
	_, rewound := e.Body.(harness.Rewound)
	was := s.other
	if began && e.N > s.last { // else history has said it, of a later event
		s.other = foreign
	}
	switch {
	case e.N > 0 && e.N <= s.last: // the history had it
	case s.other && !ended:
		return
	case s.other || was && began || rewound:
		if s.other && ended {
			s.other = false
		}
		if err := s.history(context.Background()); err != nil {
			s.log.Error("deshi's history can't be read", "err", err)
		}
	default:
		s.last = max(s.last, e.N)
		if in, sent := e.Body.(harness.Input); sent { // the chat shows what it sent
			s.view.sent(e.N, in)
			s.view.loaded(e.N, in)
		} else {
			s.view.take(e)
		}
	}
	if began && !foreign && s.ownTurn() {
		s.tell(model.TurnStarted{Shown: true})
	}
}

func (s *session) ownTurn() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.own
}

// endTurn gives a turn's end to the messages that wait for it, and to the
// chat if it was one of deshi's own. An end that couldn't be written comes
// a second time, with a number: the first one counts.
func (s *session) endTurn(b harness.TurnEnded, long bool) {
	s.mu.Lock()
	if b.Turn != s.running {
		s.mu.Unlock()
		return
	}
	end := ending{how: b.How, why: b.Error, used: s.used, long: long}
	own := s.own
	s.running, s.own = 0, false
	var done []*answer
	s.answers = slices.DeleteFunc(s.answers, func(a *answer) bool {
		if a.turn == b.Turn {
			done = append(done, a)
		}
		return a.turn == b.Turn
	})
	s.mu.Unlock()
	if own {
		s.tell(model.TurnEnded{Went: went(end)})
	}
	for _, a := range done {
		a.end <- end
	}
}

// expect waits for the turn that message id starts, or steers.
func (s *session) expect(id string, steered bool) *answer {
	a := &answer{id: id, steered: steered, end: make(chan ending, 1)}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.over {
		a.end <- ending{gone: true}
		return a
	}
	s.answers = append(s.answers, a)
	return a
}

// forget gives up on a: the chat didn't take its message. stopped says that
// a Stop came for it.
func (s *session) forget(a *answer) (stopped bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.answers = slices.DeleteFunc(s.answers, func(o *answer) bool { return o == a })
	return a.stopped
}

// begin starts a turn with start, and returns the answer that waits for its
// end. A Stop that came for was, the wait for a turn that is over, counts for
// this one: it then doesn't start. Nor does it when start is called off (its
// context is done) while the library still looks at the skills and servers, which
// may be on a slow disk.
func (s *session) begin(id string, was *answer, start func() error) (*answer, error) {
	s.turns.Lock()
	defer s.turns.Unlock()
	a := s.expect(id, false)
	if was != nil && s.forget(was) {
		s.forget(a)
		return nil, errStopped
	}
	if err := start(); err != nil {
		stopped := s.forget(a)
		if errors.Is(err, context.Canceled) || stopped && errors.Is(err, harness.ErrRunning) { // the turn that runs isn't what was to stop
			return nil, errStopped
		}
		return nil, s.unconnected(err)
	}
	return a, nil
}

// unconnected is why a turn or a question didn't start: that the connection
// of the chat's model is gone, when it is, else err. A chat that is at work
// is waited for first.
func (s *session) unconnected(err error) error {
	if _, busy := errors.AsType[*harness.BusyError](err); busy || errors.Is(err, harness.ErrRunning) {
		return err
	}
	all, listErr := s.lib.Connections()
	name := s.chat.Options().Connection
	if listErr != nil || slices.ContainsFunc(all, func(c harness.Connection) bool { return c.Name == name }) {
		return err
	}
	return mendableError{fmt.Errorf("the connection %q is gone. Pick another model, or add it again", name), model.ToConnections()}
}

// errStopped is why a message didn't get into a turn.
var errStopped = unsentError{errors.New("the turn was stopped before the message was in it")}

// send sends p. If a turn runs that deshi began by itself, p goes into that
// one, and its end is p's answer; the wait for it is wait's, so that a Stop
// isn't held up. was is p's wait for a turn that was over first, or nil.
func (s *session) send(ctx context.Context, p harness.Prompt, was *answer) (wait func(context.Context) (ending, error), err error) {
	a, err := s.begin(p.ID, was, func() error { return s.chat.Send(ctx, p) })
	switch {
	case err == nil:
		return a.wait, nil
	case !errors.Is(err, harness.ErrRunning):
		return nil, err
	}
	a = s.expect(p.ID, true)
	return func(ctx context.Context) (ending, error) {
		taken, err := s.steer(ctx, p)
		if err != nil {
			s.forget(a)
			return ending{}, unsentError{s.refused(err)}
		}
		if taken {
			return a.wait(ctx)
		}
		next, err := s.send(ctx, p, a) // that turn is over
		if err != nil {
			return ending{}, unsentError{s.refused(err)}
		}
		return next(ctx)
	}, nil
}

// steer puts p into the turn that runs. Another chat's message is no answer to a
// question that is open there.
func (s *session) steer(ctx context.Context, p harness.Prompt) (taken bool, err error) {
	if fromAChat(p.Notes) {
		p.Cause = causeChat
	}
	return s.chat.Steer(ctx, p)
}

func (a *answer) wait(ctx context.Context) (ending, error) {
	select {
	case e := <-a.end:
		if e.gone {
			return e, acp.ErrClosed
		}
		return e, nil
	case <-ctx.Done():
		return ending{}, ctx.Err()
	}
}

// stop stops the turn that runs now, if one does or is about to. It doesn't
// wait for that: the turn's end says when. The chat calls it under its lock.
func (s *session) stop() {
	s.mu.Lock()
	turn, waiting := s.running, slices.Clone(s.answers)
	for _, a := range waiting {
		a.stopped = true
	}
	s.mu.Unlock()
	if turn == 0 && len(waiting) == 0 {
		return
	}
	go func() {
		s.turns.Lock()
		defer s.turns.Unlock()
		s.mu.Lock()
		still := turn != 0 && s.running == turn || slices.ContainsFunc(waiting, func(a *answer) bool { return slices.Contains(s.answers, a) })
		s.mu.Unlock()
		if !still {
			return // it has ended, and another may run by now
		}
		ctx, cancel := context.WithTimeout(context.Background(), stopLimit)
		defer cancel()
		if err := s.chat.Stop(ctx); err != nil {
			s.log.Warn("deshi's turn stopped, but not all of it", "err", err)
		}
	}()
}
