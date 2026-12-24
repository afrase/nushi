//go:build unix

package e2e

import (
	"flag"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/afrase/deshi"
	"github.com/afrase/deshi/fake"

	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/testcheck"
)

var (
	bakeryFirst = flag.Uint64("bakery.first", 1, "the seed of the first random chat")
	bakerySeeds = flag.Int("bakery.seeds", 2, "how many random chats are played, each with the next seed")
	bakerySteps = flag.Int("bakery.steps", 25, "how many things are done in each")
)

// Random chats with deshi: messages, commands, own turns, Stops, steers,
// compactions, rewinds, undos, forks, side chats, moves and restarts. What an
// app that follows the events shows is what the daemon has, also after it
// started again, and the model is sent what is shown. The seed is in the name
// of a test that fails: -bakery.first and -bakery.seeds=1 play it again.
func TestDeshiRandomChats(t *testing.T) {
	for i := range *bakerySeeds {
		seed := *bakeryFirst + uint64(i)
		t.Run(fmt.Sprintf("seed=%d", seed), func(t *testing.T) {
			p := newBaker(t, seed)
			for p.step = range *bakerySteps {
				p.act()
				p.check()
				if t.Failed() {
					t.Fatalf("did\n%s", strings.Join(p.did, "\n"))
				}
			}
			p.restart()
			if t.Failed() {
				t.Fatalf("did\n%s", strings.Join(p.did, "\n"))
			}
		})
	}
}

const maxChats = 5

// baker does random things in the chats of a bakery. Every text has a word of
// its own, by which it is found again: m a message, r a reply, o a command's
// output, k a summary.
type baker struct {
	*bakery
	rng   *rand.Rand
	model *scripted
	watch *app // follows the events, as the app does
	seen  map[string][]*nushiv1.Item
	at    map[string]int64 // the last event it has, by chat

	n       int
	step    int
	chats   []string
	files   string
	proving []string            // files that background commands wait for
	untaken map[string]bool     // messages that deshi never got
	before  map[string][]string // the words before each rewind, by its chat and line
	moved   map[string]bool     // chats
	did     []string
}

func newBaker(t *testing.T, seed uint64) *baker {
	t.Helper()
	b := newBakery(t)
	p := &baker{bakery: b, model: &scripted{server: b.server}, files: t.TempDir(),
		rng:     rand.New(rand.NewPCG(seed, 0)), //nolint:gosec // it has to give the same again
		untaken: map[string]bool{}, moved: map[string]bool{}, before: map[string][]string{}}
	web := httptest.NewServer(p.model)
	t.Cleanup(web.Close)
	p.model.url = web.URL
	lib := value(deshi.New(deshi.Config{Home: os.Getenv("DESHI_HOME"), Env: func(string) []string { return deshiEnv() }, Program: "tests"}))
	testcheck.NoErr(t, lib.SaveConnection(deshi.Connection{Name: "oven", API: deshi.APIMessages, BaseURL: web.URL, KeyEnv: "BAKERY_KEY"}))
	_ = value(lib.Refresh(t.Context(), "oven"))
	p.chats = []string{b.id}
	p.follow()
	return p
}

func value[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// scripted is the fake server with an answer to every request: the next of
// plan, else a plain reply.
type scripted struct {
	server *fake.Server
	url    string
	mu     sync.Mutex
	plan   []fake.Step
	n      int
}

func (s *scripted) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		s.mu.Lock()
		if len(s.plan) > 0 {
			s.server.Add(s.plan[0])
			s.plan = s.plan[1:]
		} else {
			s.n++
			s.server.Add(fake.Reply{fake.Text(fmt.Sprintf("Fine r9%d.", s.n))})
		}
		s.mu.Unlock()
	}
	s.server.ServeHTTP(w, r)
}

func (s *scripted) next(steps ...fake.Step) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.plan = steps
}

func (p *baker) word(kind string) string {
	p.n++
	return fmt.Sprintf("%s%d", kind, p.n)
}

func (p *baker) notef(format string, args ...any) {
	p.did = append(p.did, fmt.Sprintf("%2d [chat %d] ", p.step, slices.Index(p.chats, p.id))+fmt.Sprintf(format, args...))
}

// follow has a new app watch the chats, from what they show now.
func (p *baker) follow() {
	p.watch = open(p.t, p.d)
	p.seen, p.at = map[string][]*nushiv1.Item{}, map[string]int64{}
	for _, id := range p.chats {
		c := p.get(id)
		p.seen[id], p.at[id] = c.Items, c.Seq
	}
}

// quiet waits until no chat works and the model isn't asked any more.
func (p *baker) quiet() {
	p.t.Helper()
	for asked := -1; asked != len(modelRequests(p.server)); {
		asked = len(modelRequests(p.server))
		for _, id := range p.chats {
			until(p.t, "the chat to be quiet", func() bool { return !p.get(id).Status.Busy })
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func (p *baker) act() {
	p.id = p.chats[p.rng.IntN(len(p.chats))]
	for !p.try(p.rng.IntN(100)) { //nolint:revive // until one can be done
	}
	p.model.next()
	p.quiet()
}

// try does the thing with the number n, or says that it can't be done now.
func (p *baker) try(n int) bool {
	switch {
	case n < 10:
		p.message()
	case n < 13:
		p.fails()
	case n < 17:
		return p.goesOn()
	case n < 24:
		p.command()
	case n < 30:
		p.prove()
	case n < 36:
		return p.proven()
	case n < 46:
		p.stopEarly()
	case n < 52:
		p.stopLate()
	case n < 58:
		p.steers()
	case n < 64:
		return p.compacts()
	case n < 78:
		return p.goBack(false)
	case n < 84:
		return p.goBack(true)
	case n < 90:
		return p.forks()
	case n < 92:
		return p.aside()
	case n < 94:
		p.moves()
	case n < 97:
		p.unsent()
	default:
		p.restart()
	}
	return true
}

func (p *baker) message() {
	m, r := p.word("m"), p.word("r")
	p.notef("message %s", m)
	p.model.next(fake.Reply{fake.Thinking("Hm. "), fake.Text("Yes " + r + ".")})
	p.asks(m)
}

// asks sends m, and compares what the model gets with what is shown.
func (p *baker) asks(m string) {
	p.t.Helper()
	want := append(p.words(p.get(p.id).Items), m)
	was := len(modelRequests(p.server))
	p.say(p.id, "Bake "+m)
	all := modelRequests(p.server)
	if len(all) == was {
		p.t.Errorf("the model wasn't asked")
		return
	}
	if got := sentWords(p.t, all[was].Body); !slices.Equal(got, want) {
		p.t.Errorf("the model got\n%v\nwant\n%v\nit shows\n%s", got, want, transcript(p.get(p.id).Items))
	}
}

// fails sends a message that the server answers with an error.
func (p *baker) fails() {
	m := p.word("m")
	p.notef("message %s, which fails", m)
	p.model.next(fake.HTTPError{Status: http.StatusForbidden, Body: `{"type":"error","error":{"type":"permission_error","message":"no"}}`})
	p.asks(m)
}

// goesOn goes on after a turn that failed or was stopped. A message that
// deshi never got is sent then.
func (p *baker) goesOn() bool {
	items := p.get(p.id).Items
	if len(items) == 0 || len(p.words(items)) == 0 || items[len(items)-1].Status != "turn_failed" && items[len(items)-1].Status != "cancelled" {
		return false
	}
	p.notef("go on")
	i := len(items) - 1
	for i > 0 && items[i].Kind != nushiv1.ItemKind_ITEM_KIND_USER_MESSAGE {
		i--
	}
	delete(p.untaken, wordForm.FindString(items[i].Text))
	want := p.words(items)
	was := len(modelRequests(p.server))
	must(p.c.ContinueTurn(p.t.Context(), connect.NewRequest(&nushiv1.ContinueTurnRequest{ChatId: p.id})))
	until(p.t, "the request", func() bool { return len(modelRequests(p.server)) > was })
	if got := sentWords(p.t, modelRequests(p.server)[was].Body); !slices.Equal(got, want) {
		p.t.Errorf("going on, the model got\n%v\nwant\n%v\nit shows\n%s", got, want, transcript(items))
	}
	return true
}

func (p *baker) command() {
	m, r, o, last := p.word("m"), p.word("r"), p.word("o"), p.word("r")
	p.notef("command %s", m)
	p.model.next(fake.Reply{fake.Text("I look " + r + "."), fake.Command{Command: "echo " + o}}, fake.Reply{fake.Text("So " + last + ".")})
	p.asks(m)
}

// prove leaves a command running.
func (p *baker) prove() {
	m, o, r := p.word("m"), p.word("o"), p.word("r")
	p.notef("background command %s", m)
	file := filepath.Join(p.files, o)
	p.model.next(fake.Reply{fake.Command{Command: "echo " + o + "; " + untilFile(file), Wait: 1}}, fake.Reply{fake.Text("It rises " + r + ".")})
	p.asks(m)
	p.proving = append(p.proving, file)
}

func (p *baker) proven() bool {
	if len(p.proving) == 0 {
		return false
	}
	p.notef("background command %s ends", filepath.Base(p.proving[0]))
	testcheck.Write(p.t, p.proving[0], "")
	p.proving = p.proving[1:]
	time.Sleep(400 * time.Millisecond)
	return true
}

// stopEarly stops a turn before there is a reply.
func (p *baker) stopEarly() {
	m := p.word("m")
	back := p.rng.IntN(2) == 0
	p.notef("stop before a reply %s, take back %v", m, back)
	hold := make(chan struct{})
	defer close(hold)
	p.model.next(fake.Reply{fake.Silence(hold), fake.Text("never")})
	was := len(modelRequests(p.server))
	p.send(p.id, "Burn "+m)
	until(p.t, "the request", func() bool { return len(modelRequests(p.server)) > was })
	p.stops(back)
}

func (p *baker) stops(back bool) {
	was := p.get(p.id).Items
	must(p.c.CancelTurn(p.t.Context(), connect.NewRequest(&nushiv1.CancelTurnRequest{ChatId: p.id, TakeBack: back})))
	until(p.t, "the end of the turn", func() bool { return !p.get(p.id).Status.Busy })
	if back {
		p.rewound(was)
	}
}

// rewound keeps the words that the chat had with items, if it has a new line
// of a rewind since.
func (p *baker) rewound(items []*nushiv1.Item) {
	now := lines(p.get(p.id).Items)
	if n := len(now); n > 0 && !slices.Contains(lines(items), now[n-1]) {
		p.before[p.id+" "+now[n-1]] = p.words(items)
	}
}

// stopLate stops a turn in a reply or in a command.
func (p *baker) stopLate() {
	m, r, o := p.word("m"), p.word("r"), p.word("o")
	reply := p.rng.IntN(2) == 0
	p.notef("stop in a reply (%v) or a command %s", reply, m)
	hold := make(chan struct{})
	defer close(hold)
	if reply {
		p.model.next(fake.Reply{fake.Text("Well " + r + " "), fake.Silence(hold), fake.Text("never")})
	} else {
		p.model.next(fake.Reply{fake.Text("Well " + r + "."), fake.Command{Command: "echo " + o + "; sleep 50", Wait: 60}})
	}
	before := p.get(p.id).Items
	p.send(p.id, "Burn "+m)
	if reply {
		p.sees("Well " + r + " ")
	} else {
		p.sees("\n" + o + "\n")
	}
	if has := p.words(before); p.rng.IntN(3) == 0 && len(p.chats) < maxChats && len(has) > 0 {
		p.notef("fork in the turn as chat %d", len(p.chats))
		p.forked("", before)
	}
	p.stops(p.rng.IntN(2) == 0)
}

func (p *baker) steers() {
	m, r, o, more := p.word("m"), p.word("r"), p.word("o"), p.word("m")
	p.notef("steer %s into %s", more, m)
	hold := make(chan struct{})
	p.model.next(fake.Reply{fake.Text("Well " + r + "."), fake.Silence(hold), fake.Command{Command: "echo " + o}})
	p.send(p.id, "Bake "+m)
	p.sees("Well " + r + ".")
	p.steer("Add " + more)
	close(hold)
	p.quiet()
}

func (p *baker) compacts() bool {
	if !p.get(p.id).Status.CanRewind || len(p.words(p.get(p.id).Items)) == 0 {
		return false
	}
	plain := p.rng.IntN(3) == 0
	k := p.word("k")
	p.notef("compact %s, plain %v", k, plain)
	n := p.summaries()
	if plain {
		_, err := p.c.CompactWithoutModel(p.t.Context(), connect.NewRequest(&nushiv1.CompactWithoutModelRequest{ChatId: p.id}))
		if err != nil {
			p.notef("refused: %v", err)
			return true
		}
	} else {
		p.model.next(fake.Reply{fake.Text("In short " + k + ".")})
		p.send(p.id, "/compact")
	}
	until(p.t, "the summary", func() bool { return p.summaries() == n+1 && !p.get(p.id).Status.Busy })
	return true
}

func (p *baker) summaries() int {
	n := 0
	for _, it := range p.get(p.id).Items {
		if it.Status == "summary" {
			n++
		}
	}
	return n
}

// goBack rewinds to a message or a step, or undoes a rewind.
func (p *baker) goBack(undo bool) bool {
	items := p.get(p.id).Items
	var to []int
	for i, it := range items {
		if it.Rewindable && (it.Status == "rewound") == undo {
			to = append(to, i)
		}
	}
	if len(to) == 0 {
		return false
	}
	i := to[p.rng.IntN(len(to))]
	it := items[i]
	taken := asTaken(items)
	p.notef("rewind to %s %q", it.Kind, it.Text)
	if _, err := p.c.RewindChat(p.t.Context(), connect.NewRequest(&nushiv1.RewindChatRequest{ChatId: p.id, ItemId: it.Id})); err != nil {
		p.t.Errorf("rewind to %v: %v", it, err)
		return true
	}
	now := p.get(p.id).Items
	got, want := p.words(now), p.words(taken[:slices.Index(taken, it)])
	switch {
	case undo:
		want = p.before[p.id+" "+it.Id]
	case it.Kind != nushiv1.ItemKind_ITEM_KIND_USER_MESSAGE:
		want = p.words(toStep(items, i))
	}
	if !slices.Equal(got, want) {
		p.t.Errorf("after the rewind it has\n%v\nwant\n%v\nit shows\n%s\nwas\n%s", got, want, transcript(now), transcript(items))
	}
	p.rewound(items)
	return true
}

func (p *baker) forks() bool {
	items := p.get(p.id).Items
	if len(p.chats) == maxChats || len(p.words(items)) == 0 {
		return false
	}
	at := ""
	if p.rng.IntN(2) == 0 {
		var steps []int
		for i, it := range items {
			if it.Forkable {
				steps = append(steps, i)
			}
		}
		if len(steps) == 0 {
			return false
		}
		i := steps[p.rng.IntN(len(steps))]
		at, items = items[i].Id, toStep(items, i)
	}
	p.notef("fork at %q as chat %d", at, len(p.chats))
	p.forked(at, items)
	return true
}

// forked forks the chat at an item, "" for all, to a chat with what items say.
func (p *baker) forked(at string, has []*nushiv1.Item) {
	r, err := p.c.ForkAsChat(p.t.Context(), connect.NewRequest(&nushiv1.ForkAsChatRequest{ChatId: p.id, ItemId: at}))
	if err != nil {
		p.t.Errorf("fork: %v", err)
		return
	}
	p.adds(r.Msg.ChatId, p.words(has))
	if got, want := lines(p.get(r.Msg.ChatId).Items), lines(has); !slices.Equal(got, want) {
		p.t.Errorf("the fork has the lines %v, want %v", got, want)
	}
}

// lines are the ids of the summaries and rewinds.
func lines(items []*nushiv1.Item) []string {
	var ids []string
	for _, it := range items {
		if it.Status == "summary" || it.Status == "rewound" {
			ids = append(ids, it.Id)
		}
	}
	return ids
}

// adds follows a new chat, which has to have the words want.
func (p *baker) adds(id string, want []string) {
	p.chats = append(p.chats, id)
	until(p.t, "the new chat", func() bool { return len(p.get(id).Config) > 0 && !p.get(id).Status.Busy })
	c := p.get(id)
	p.seen[id], p.at[id] = c.Items, c.Seq
	if got := p.words(c.Items); !slices.Equal(got, want) {
		p.t.Errorf("the new chat has\n%v\nwant\n%v\nit shows\n%s", got, want, transcript(c.Items))
	}
	for at, words := range p.before { // which the chat has that it was made of
		if line, ok := strings.CutPrefix(at, p.id+" "); ok {
			p.before[id+" "+line] = words
		}
	}
}

// aside opens a side chat, says something there and keeps it.
func (p *baker) aside() bool {
	items := p.get(p.id).Items
	if len(p.chats) == maxChats || len(p.words(items)) == 0 {
		return false
	}
	m, r := p.word("m"), p.word("r")
	p.notef("side chat %s, kept as chat %d", m, len(p.chats))
	side := must(p.c.ForkChat(p.t.Context(), connect.NewRequest(&nushiv1.ForkChatRequest{ChatId: p.id}))).ChatId
	p.model.next(fake.Reply{fake.Text("Aside " + r + ".")})
	want := append(p.words(items), m)
	p.say(side, "By the way "+m)
	all := modelRequests(p.server)
	if got := sentWords(p.t, all[len(all)-1].Body); !slices.Equal(got, want) {
		p.t.Errorf("in the side chat the model got\n%v\nwant\n%v", got, want)
	}
	kept := must(p.c.KeepSideChat(p.t.Context(), connect.NewRequest(&nushiv1.KeepSideChatRequest{ChatId: side}))).ChatId
	p.get(kept)
	p.adds(kept, append(want, r))
	return true
}

func (p *baker) moves() {
	p.notef("move")
	if _, err := p.c.MoveChat(p.t.Context(), connect.NewRequest(&nushiv1.MoveChatRequest{ChatId: p.id, Folder: p.t.TempDir()})); err != nil {
		p.notef("refused: %v", err)
		return
	}
	p.moved[p.id] = true
}

// unsent sends a message while the connection is gone.
func (p *baker) unsent() {
	m := p.word("m")
	p.notef("message %s without a connection", m)
	must(p.c.DeleteConnection(p.t.Context(), connect.NewRequest(&nushiv1.DeleteConnectionRequest{Name: "oven"})))
	p.say(p.id, "Bake "+m)
	p.untaken[m] = true
	p.connect(p.model.url)
}

func (p *baker) restart() {
	p.notef("restart")
	was := map[string]string{}
	for _, id := range p.chats {
		was[id] = p.settledItems(id)
	}
	p.proving = nil // their commands end with the daemon
	p.app = p.d.reopen(p.t)
	for _, id := range p.chats {
		until(p.t, "the chat to be back", func() bool { return len(p.get(id).Config) > 0 && !p.get(id).Status.Busy })
		if got := p.settledItems(id); got != was[id] {
			p.t.Errorf("after a restart chat %d shows\n%s\nwas\n%s", slices.Index(p.chats, id), got, was[id])
		}
	}
	p.follow()
}
