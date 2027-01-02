//go:build unix

package deshi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	acp "github.com/afrase/acp-go/unstable"
	harness "github.com/afrase/deshi"
	"github.com/afrase/deshi/fake"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// pond adds a second provider to the garden and opens a chat on its first model.
type pond struct {
	*garden

	server  *fake.Server
	sid     acp.SessionID
	offered []model.ConfigOption // initial chat options

	mu      sync.Mutex
	instead standIn
}

// standIn returns true if it handled the request in place of the fake server.
type standIn func(w http.ResponseWriter, r *http.Request) bool

var (
	moss = fake.Model{ID: "moss-1", Name: "Moss", Window: 100_000, Output: 8000, Adaptive: true, Efforts: []string{"low", "high"}}
	reed = fake.Model{ID: "reed-1", Name: "Reed", Window: 50_000, Output: 4000, Adaptive: true, Efforts: []string{"medium"}}
)

const (
	shedModels = "shed/rose-1|shed|rose-1|Rose|confirmed|default|low|high shed/fern-1|shed|fern-1|fern-1|none"
	mossModel  = "pond/moss-1|pond|moss-1|Moss|confirmed|default|low|high"
	reedModel  = "pond/reed-1|pond|reed-1|Reed|confirmed|default|medium"
	pondModels = mossModel + " " + reedModel
)

func newPond(t *testing.T) *pond {
	t.Helper()
	p := &pond{garden: newGarden(t), server: fake.New()}
	p.server.SetModels(moss, reed)
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		instead := p.instead
		p.mu.Unlock()
		if instead == nil || !instead(w, r) {
			p.server.ServeHTTP(w, r)
		}
	}))
	t.Cleanup(web.Close)
	_, err := p.host.SaveConnection(model.Connection{Name: "pond", BaseURL: web.URL, KeyEnv: "GARDEN_KEY"}, nil, true)
	testcheck.NoErr(t, err)
	if r := p.check(); r != (model.ConnectionTest{Models: 2}) {
		t.Fatalf("at first the check says %+v", r)
	}
	p.sid = p.chat()
	p.pick(p.sid, modelOption, "pond/moss-1")
	p.pick(p.sid, effortOption, "high")
	p.offered = p.options()
	p.wantPick()
	p.wantModels(pondModels)
	return p
}

// replaceAnswers installs a handler for selected requests. Pass nil to remove it.
func (p *pond) replaceAnswers(instead standIn) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.instead = instead
}

// check tests pond and verifies that shed gets no requests and the chat
// keeps its model and effort.
func (p *pond) check() model.ConnectionTest {
	p.t.Helper()
	asked := len(p.garden.server.Requests())
	r, err := p.host.TestConnection(p.t.Context(), "pond")
	testcheck.NoErr(p.t, err)
	if n := len(p.garden.server.Requests()) - asked; n != 0 {
		p.t.Errorf("the other provider got %d requests", n)
	}
	if strings.Contains(r.Problem, madeUp) {
		p.t.Error("the key is in the problem")
	}
	if p.sid != "" {
		p.wantPick()
	}
	return r
}

// options returns the available and selected options for the open chat.
func (p *pond) options() []model.ConfigOption {
	p.t.Helper()
	s, err := p.session(p.sid)
	testcheck.NoErr(p.t, err)
	return s.options()
}

func (p *pond) wantPick() {
	p.t.Helper()
	if o := p.options(); len(o) != 2 || o[0].Current != "pond/moss-1" || o[1].Current != "high" {
		p.t.Errorf("the chat's pick is now %+v", o)
	}
}

// models formats the saved models available to a new chat.
func (p *pond) models() string {
	p.t.Helper()
	s, err := p.host.SavedModels()
	testcheck.NoErr(p.t, err)
	if s.Partial {
		p.t.Error("some couldn't be read")
	}
	return strings.Join(saved(s), " ")
}

// wantModels checks pond's list and verifies that shed's list stays unchanged.
func (p *pond) wantModels(want string) {
	p.t.Helper()
	if got := p.models(); got != shedModels+" "+want {
		p.t.Errorf("the models are\n%s\nwant\n%s", got, shedModels+" "+want)
	}
}

// wantUnchanged compares the saved models and chat options with their initial values.
func (p *pond) wantUnchanged() {
	p.t.Helper()
	p.wantModels(pondModels)
	if o := p.options(); !reflect.DeepEqual(o, p.offered) {
		p.t.Errorf("the chat's options are\n%+v\nwant\n%+v", o, p.offered)
	}
}

// wantKept checks the failure code and message prefix twice, then retries
// after the server recovers. The saved models and chat options must stay the same.
func (p *pond) wantKept(failure model.ConnectionFailure, problem string) {
	p.t.Helper()
	for _, when := range []string{"the check", "a retry too soon"} {
		r := p.check()
		if !strings.HasPrefix(r.Problem, problem) || r.Failure != failure || r.Models != 2 {
			p.t.Errorf("%s says %+v, want the failure %q and %q", when, r, failure, problem)
		}
		p.wantUnchanged()
	}
	p.replaceAnswers(nil)
	p.server.SetModels(moss, reed)
	if r := p.check(); r != (model.ConnectionTest{Models: 2}) {
		p.t.Errorf("once the server is well the check says %+v", r)
	}
	p.wantUnchanged()
}

func isList(r *http.Request) bool { return strings.HasSuffix(r.URL.Path, "/models") }

// isDetail recognizes requests for missing details via the Anthropic model
// list or a gateway's info endpoint.
func isDetail(r *http.Request) bool {
	return isList(r) && r.Header.Get("Anthropic-Version") != "" || strings.HasSuffix(r.URL.Path, "/info")
}

// says sends the given status and JSON body for matching requests.
func says(is func(*http.Request) bool, status int, body string) standIn {
	return func(w http.ResponseWriter, r *http.Request) bool {
		if !is(r) {
			return false
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
		return true
	}
}

// A failed check reports the error and preserves both providers' saved models.
func TestACheckThatFailsKeepsTheModels(t *testing.T) {
	const frozen = `{"error": {"message": "The pond is frozen."}}`
	for name, c := range map[string]struct {
		instead standIn
		failure model.ConnectionFailure
		problem string // expected prefix
	}{
		"a refused key":    {says(isList, http.StatusUnauthorized, frozen), model.FailedKeyRefused, "The server refused the key: The pond is frozen."},
		"a server's error": {says(isList, http.StatusInternalServerError, frozen), model.FailedBusy, "The server failed: The pond is frozen."},
		"no data":          {says(isList, http.StatusOK, `{"data": null}`), model.FailedOtherwise, notRefreshed + ": "},
		"no JSON":          {says(isList, http.StatusOK, `<p>Sign in with `+madeUp), model.FailedOtherwise, notRefreshed + ": <p>Sign in with [key]"},
		"no second page": {func(w http.ResponseWriter, r *http.Request) bool {
			if r.URL.Query().Get("after_id") != "" {
				return says(isList, http.StatusInternalServerError, frozen)(w, r)
			}
			return says(isList, http.StatusOK, `{"data": [{"id": "moss-1"}], "has_more": true, "last_id": "moss-1"}`)(w, r)
		}, model.FailedBusy, "The server failed: The pond is frozen."},
	} {
		t.Run(name, func(t *testing.T) {
			p := newPond(t)
			p.replaceAnswers(c.instead)
			p.wantKept(c.failure, c.problem)
		})
	}
}

// A complete list can add or remove models immediately.
func TestACheckTakesAWholeList(t *testing.T) {
	p := newPond(t)
	p.server.SetModels(moss, reed, fake.Model{ID: "lily-1", Name: "Lily", Adaptive: true, Efforts: []string{"low"}})
	if r := p.check(); r != (model.ConnectionTest{Models: 3}) {
		t.Errorf("with one more the check says %+v", r)
	}
	p.wantModels(pondModels + " pond/lily-1|pond|lily-1|Lily|confirmed|default|low")
	p.server.SetModels(reed)
	if r := p.check(); r != (model.ConnectionTest{Models: 1}) {
		t.Errorf("with two fewer the check says %+v", r)
	}
	p.wantModels(reedModel)
}

// A list of IDs can replace the saved list even if the server has no
// endpoint for extra details.
func TestACheckWithoutDetails(t *testing.T) {
	for name, instead := range map[string]standIn{
		"none said": nil,
		"no place":  says(isDetail, http.StatusNotFound, `{"error": {"message": "Not found"}}`),
	} {
		t.Run(name, func(t *testing.T) {
			p := newPond(t)
			p.server.SetModels(fake.Model{ID: "lily-1", Silent: true}, fake.Model{ID: "moss-1", Silent: true})
			p.replaceAnswers(instead)
			if r := p.check(); r != (model.ConnectionTest{Models: 2}) {
				t.Errorf("the check says %+v", r)
			}
			p.wantModels("pond/lily-1|pond|lily-1|lily-1|unknown pond/moss-1|pond|moss-1|moss-1|unknown")
		})
	}
}

// An HTTP 200 reply can still omit models or details. If the server refuses
// only the detail request, the check must not report a rejected key.
func TestACheckWithAnIncompleteList(t *testing.T) {
	for name, c := range map[string]struct {
		models  []fake.Model
		instead standIn
	}{
		"an empty list":     {instead: says(isList, http.StatusOK, `{"data": []}`)},
		"none for a chat":   {models: []fake.Model{{ID: "seed-1", APIs: []string{"embeddings"}}}},
		"none with an id":   {instead: says(isList, http.StatusOK, `{"data": [{"name": "Moss"}, 7]}`)},
		"no way to page on": {instead: says(isList, http.StatusOK, `{"data": [{"id": "moss-1"}], "has_more": true}`)},
		"failed details":    {instead: says(isDetail, http.StatusInternalServerError, `{"error": {"message": "The pond is frozen."}}`)},
		"refused details":   {instead: says(isDetail, http.StatusUnauthorized, `{"error": {"message": "No."}}`)},
		"broken details":    {instead: says(isDetail, http.StatusOK, `{"data": [{"id": "mo`)},
	} {
		t.Run(name, func(t *testing.T) {
			p := newPond(t)
			if c.models != nil {
				p.server.SetModels(c.models...)
			}
			p.replaceAnswers(c.instead)
			p.wantKept(model.FailedOtherwise, notRefreshed+": ")
		})
	}
}

// For KindBroken, the check cleans and limits the detail without interpreting
// it as advice about the API.
func TestACheckOfABrokenReply(t *testing.T) {
	long := strings.Repeat("a", maxWords)
	for message, want := range map[string]string{
		"":                            notRefreshed,
		"\u202e\n":                    notRefreshed,
		"The pond\u202e is\n frozen.": notRefreshed + ": The pond is frozen.",
		long + "b":                    notRefreshed + ": " + long,
		"No list (the API chat is chosen for it)": notRefreshed + ": No list (the API chat is chosen for it)",
	} {
		e := &harness.Error{Kind: harness.KindBroken, Message: message}
		if got := checkFailure(e); got != want || kindOf(e) != model.FailedOtherwise {
			t.Errorf("%q: %q as %q, want %q", message, got, kindOf(e), want)
		}
	}
}

// Chat failures and provider checks for unreachable servers or invalid
// certificates keep their usual messages.
func TestOtherFailuresKeepTheirWords(t *testing.T) {
	const message = "The pond is frozen."
	if got, want := failure(&harness.Error{Kind: harness.KindBroken, Message: message}), failures[harness.KindBroken]+": "+message; got != want {
		t.Errorf("a chat says %q, want %q", got, want)
	}
	for _, kind := range []harness.ErrorKind{harness.KindUnreachable, harness.KindCertificate} {
		e := &harness.Error{Kind: kind, Message: message}
		if got, want := checkFailure(e), sentence(failures[kind])+": "+message; got != want || kindOf(e) != model.FailedUnreachable {
			t.Errorf("%s: %q as %q, want %q", kind, got, kindOf(e), want)
		}
	}
}

// A check that runs out of time got no answer, unless Deshi found the reply broken.
// If the caller gave up, or there was time left, the error stays as it is.
func TestACheckThatRunsOutOfTime(t *testing.T) {
	broken := &harness.Error{Kind: harness.KindBroken, Message: "some details are missing"}
	frozen := &harness.Error{Kind: harness.KindServerError, Message: "The pond is frozen."}
	for name, c := range map[string]struct {
		limit    time.Duration // at 0 the time is up at once
		gaveUp   bool          // the caller did
		err      error
		noAnswer bool
	}{
		"a broken reply":                {err: broken},
		"another failure":               {err: frozen, noAnswer: true},
		"no answer":                     {err: context.DeadlineExceeded, noAnswer: true},
		"the caller gave up":            {gaveUp: true, err: context.Canceled},
		"the caller gave up, a failure": {gaveUp: true, err: frozen},
		"time left":                     {limit: testLimit, err: frozen},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, stop := context.WithCancel(t.Context())
			defer stop()
			if c.gaveUp {
				stop()
			}
			within, cancel := context.WithTimeout(ctx, c.limit)
			defer cancel()
			got := orNoAnswer(ctx, within, c.err)
			if !c.noAnswer {
				if !errors.Is(got, c.err) {
					t.Errorf("it is now %v, want %v", got, c.err)
				}
				return
			}
			if e, ok := errors.AsType[*harness.Error](got); !ok || e.Kind != harness.KindUnreachable || e.Message != "no answer in 30s" {
				t.Errorf("it is now %v, want no answer", got)
			}
		})
	}
}
