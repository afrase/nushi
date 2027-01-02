//go:build unix

package deshi

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	harness "github.com/afrase/deshi"

	"github.com/afrase/nushi/internal/model"
)

// Connections are the user's, in the order they were made. The good ones are
// there beside an error, which says what is wrong with the others.
func (h *Host) Connections() ([]model.Connection, error) {
	lib, err := h.harness()
	if err != nil {
		return nil, err
	}
	all, err := lib.Connections()
	out := make([]model.Connection, len(all))
	for i, c := range all {
		out[i] = shown(lib, c)
	}
	return out, err
}

// shown is a connection as Nushi shows it.
func shown(lib *harness.Harness, c harness.Connection) model.Connection {
	models, _ := lib.Models(c.Name) // a list that can't be read is none, until the next test
	out := model.Connection{Name: c.Name, API: string(c.API), BaseURL: c.BaseURL, KeyEnv: c.KeyEnv, HasKey: c.HasKey,
		Headers: len(c.Headers) > 0, Models: len(models), ModelsURL: modelsURL(c.Address()), Listed: listed(c, models), ChatGPT: onPlan(lib, c)}
	out.Typed = typed(c, out.Listed)
	return out
}

// listed are those of a connection's models that its server gave. The library
// adds the ones that only the user named, which have no name.
func listed(c harness.Connection, models []harness.Model) []model.ListedModel {
	var out []model.ListedModel
	for _, m := range models {
		_, sized := c.Limits[m.ID]
		_, said := c.Models[m.ID]
		if m.Name != "" || !sized && !said {
			out = append(out, model.ListedModel{ID: m.ID, Name: cmp.Or(m.Name, m.ID)})
		}
	}
	return out
}

func isListed(all []model.ListedModel, id string) bool {
	return slices.ContainsFunc(all, func(m model.ListedModel) bool { return m.ID == id })
}

// typed is what the user says of single models as Nushi shows it. A listed one of
// which the file only says what Nushi doesn't show, as its efforts, is left out.
func typed(c harness.Connection, listed []model.ListedModel) []model.TypedModel {
	ids := map[string]bool{}
	for id := range c.Limits {
		ids[id] = true
	}
	for id, said := range c.Models {
		if said.API != "" || !isListed(listed, id) {
			ids[id] = true
		}
	}
	var out []model.TypedModel
	for _, id := range slices.Sorted(maps.Keys(ids)) {
		out = append(out, model.TypedModel{ID: id, Window: c.Limits[id].Window, Output: c.Limits[id].Output, API: string(c.Models[id].API)})
	}
	return out
}

// setTyped puts rows in the place of what typed shows of c. What else the file
// says of a model stays, unless its row is gone and the server doesn't list it: then
// so is the model. A row that says nothing of a listed model isn't kept.
func setTyped(c *harness.Connection, rows []model.TypedModel, listed []model.ListedModel) {
	limits, models := map[string]harness.Limits{}, map[string]harness.Said{}
	maps.Copy(models, c.Models)
	for _, was := range typed(*c, listed) {
		said := models[was.ID]
		if said.API = ""; isListed(listed, was.ID) && saysMore(said) {
			models[was.ID] = said
		} else {
			delete(models, was.ID)
		}
	}
	for _, m := range rows {
		id := strings.TrimSpace(m.ID)
		said := c.Models[id]
		said.API = harness.API(m.API)
		if m.API != "" || saysMore(said) {
			models[id] = said
		}
		if _, there := models[id]; m.Window > 0 || m.Output > 0 || !there && !isListed(listed, id) {
			limits[id] = harness.Limits{Window: m.Window, Output: m.Output}
		}
	}
	c.Limits, c.Models = limits, models
}

// saysMore is whether the file says something of a model that Nushi doesn't show.
func saysMore(s harness.Said) bool { return len(s.Efforts) > 0 || s.NoEffort || s.Prices != nil }

// SaveConnection adds a connection (add), or changes the one of its name,
// and keeps key for it unless that is blank. What the file has beyond a
// model.Connection stays, but headers go when the server is another one:
// they may hold a secret, as the key does, which the library then drops.
func (h *Host) SaveConnection(c model.Connection, key []byte, add bool) (model.Connection, error) {
	c.BaseURL, c.KeyEnv = base(c.BaseURL), strings.TrimSpace(c.KeyEnv)
	if err := usable(c, key); err != nil {
		return model.Connection{}, err
	}
	lib, err := h.harness()
	if err != nil {
		return model.Connection{}, err
	}
	end := h.change(c.Name)
	defer end()
	all, listErr := lib.Connections()
	to := harness.Connection{Name: c.Name}
	i := slices.IndexFunc(all, func(o harness.Connection) bool { return o.Name == c.Name })
	switch {
	case add && i >= 0:
		return model.Connection{}, errors.New("There is a connection of this name already")
	case !add && i < 0:
		return model.Connection{}, cmp.Or(listErr, errors.New("This connection is gone"))
	case i >= 0:
		to = all[i]
	}
	before := server(to)
	to.BaseURL = c.BaseURL
	if server(to) != before {
		to.Headers = nil
	}
	to.API, to.KeyEnv = harness.API(c.API), c.KeyEnv
	models, _ := lib.Models(c.Name) // none for a new one
	setTyped(&to, c.Typed, listed(to, models))
	if err := lib.SaveConnection(to); err != nil {
		return model.Connection{}, err
	}
	defer h.relist()
	if !blank(key) {
		if err := lib.SetKey(c.Name, key); err != nil {
			// So that Add can be pressed again. With broken ones in the file it
			// may be one of them that was mended, and that stays.
			if add && listErr == nil {
				return model.Connection{}, errors.Join(err, lib.DeleteConnection(c.Name))
			}
			return model.Connection{}, fmt.Errorf("The connection is saved, but not this key: %w", err)
		}
	}
	all, err = lib.Connections()
	if i := slices.IndexFunc(all, func(o harness.Connection) bool { return o.Name == c.Name }); i >= 0 {
		return shown(lib, all[i]), nil // err is another one's
	}
	return model.Connection{}, cmp.Or(err, errors.New("This connection is gone"))
}

// server is the scheme, host and port of a connection, which the library
// keeps its key for.
func server(c harness.Connection) string {
	u, err := url.Parse(c.Address())
	if err != nil {
		return ""
	}
	port := cmp.Or(u.Port(), map[string]string{"http": "80", "https": "443"}[u.Scheme])
	return u.Scheme + "://" + net.JoinHostPort(strings.ToLower(u.Hostname()), port)
}

// DeleteConnection removes a connection, its key and its list of models.
func (h *Host) DeleteConnection(name string) error {
	lib, err := h.harness()
	if err != nil {
		return err
	}
	end := h.change(name)
	defer end()
	defer h.relist()
	return lib.DeleteConnection(name)
}

// test is one of a connection that runs.
type test struct {
	connection string
	stop       context.CancelCauseFunc
	over       chan struct{}
}

// errChanged ends a test whose connection is no longer what it asked.
var errChanged = errors.New("The connection was changed while it was tested")

// change begins a change of a connection and gives what ends it. The tests
// of the connection as it was are over by then: one that ended later would
// save the old server's list in place of the new one's.
func (h *Host) change(name string) (end func()) {
	h.changing.Lock()
	h.mu.Lock()
	running := slices.Collect(maps.Keys(h.tests))
	h.mu.Unlock()
	for _, t := range running {
		if t.connection == name {
			t.stop(errChanged)
			<-t.over
		}
	}
	return h.changing.Unlock
}

// begin gives a test its context, and what to call when it is over.
func (h *Host) begin(ctx context.Context, name string) (within context.Context, over func()) {
	h.changing.Lock()
	defer h.changing.Unlock()
	ctx, stop := context.WithCancelCause(ctx)
	t := &test{name, stop, make(chan struct{})}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.tests == nil {
		h.tests = map[*test]struct{}{}
	}
	h.tests[t] = struct{}{}
	within, cancel := context.WithTimeout(ctx, testLimit)
	return within, func() {
		cancel()
		stop(nil)
		h.mu.Lock()
		delete(h.tests, t)
		h.mu.Unlock()
		close(t.over)
	}
}

// testLimit is how long a server may take to list its models.
const testLimit = 30 * time.Second

// TestConnection asks a connection's server for its models, which chats then
// offer. When it gives none, the ones it gave before stay.
func (h *Host) TestConnection(ctx context.Context, name string) (model.ConnectionTest, error) {
	lib, err := h.harness()
	if err != nil {
		return model.ConnectionTest{}, err
	}
	within, over := h.begin(ctx, name)
	defer over()
	models, err := lib.Refresh(within, name)
	h.LookUp() //nolint:contextcheck // it may still be on its way, and is for every provider
	if err == nil {
		h.relist()
		return model.ConnectionTest{Models: len(models)}, nil
	}
	if errors.Is(context.Cause(within), errChanged) {
		return model.ConnectionTest{}, errChanged
	}
	e, ok := errors.AsType[*harness.Error](orNoAnswer(ctx, within, err))
	if !ok {
		return model.ConnectionTest{}, err
	}
	kept, _ := lib.Models(name)
	return model.ConnectionTest{Models: len(kept), Problem: checkFailure(e), NoList: e.Kind == harness.KindNotFound,
		Failure: kindOf(e)}, nil
}

// orNoAnswer replaces err if the check ran out of time. KindBroken stays: the list
// may have arrived in time, and only the requests for its details were too late.
func orNoAnswer(ctx, within context.Context, err error) error {
	e, ok := errors.AsType[*harness.Error](err)
	if ctx.Err() != nil || within.Err() == nil || ok && e.Kind == harness.KindBroken {
		return err
	}
	return &harness.Error{Kind: harness.KindUnreachable, Message: "no answer in " + testLimit.String()}
}

// sentence is words with a capital first letter, for a line of their own.
func sentence(words string) string {
	first, n := utf8.DecodeRuneInString(words)
	if n == 0 {
		return ""
	}
	return string(unicode.ToUpper(first)) + words[n:]
}

// kindOf classifies a failed provider check for the app. KindBroken maps to
// FailedOtherwise because the server may have replied (see checkFailure).
func kindOf(e *harness.Error) model.ConnectionFailure {
	switch e.Kind {
	case harness.KindNoKey, harness.KindKeyStore:
		return model.FailedNoKey
	case harness.KindKeyRefused, harness.KindNotAllowed:
		return model.FailedKeyRefused
	case harness.KindUnreachable, harness.KindCertificate:
		return model.FailedUnreachable
	case harness.KindRateLimit, harness.KindOverloaded, harness.KindServerError:
		return model.FailedBusy
	default:
		return model.FailedOtherwise
	}
}

// relist tells every open chat its options anew: the connections or their
// models have changed, or a model has refused an effort.
func (h *Host) relist() {
	h.mu.Lock()
	open := slices.Collect(maps.Keys(h.open))
	h.mu.Unlock()
	for _, s := range open {
		s.listOptions()
	}
}

// The most a connection may have of each: far more than any needs.
const (
	maxAddress = 2 << 10
	maxKey     = 16 << 10
	maxTyped   = 200
	maxModelID = 256
)

// nameForm is the library's form of a connection's name. Nushi checks it
// first, as the library quotes a name it refuses, and a key may have been
// pasted there.
var nameForm = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// usable says what is wrong with a connection from the app, without quoting
// any of it. The library checks the address and the variable before it
// saves.
func usable(c model.Connection, key []byte) error {
	switch {
	case !nameForm.MatchString(c.Name):
		return errors.New("A name has up to 64 letters, digits, dots, dashes and underscores, and begins with a letter or a digit")
	case c.BaseURL == "":
		return errors.New("It needs the address of a server")
	case !knownAPI(c.API), slices.ContainsFunc(c.Typed, func(m model.TypedModel) bool { return !knownAPI(m.API) }):
		return errors.New("This version of Nushi doesn't know that API")
	case len(c.BaseURL) > maxAddress, len(c.KeyEnv) > maxAddress:
		return errors.New("The address or the variable is too long")
	case len(key) > maxKey:
		return errors.New("That is too long for a key")
	case slices.ContainsFunc(bytes.TrimSpace(key), func(b byte) bool { return b <= ' ' || b > '~' }):
		// The library says so too, but only once the connection is saved and
		// the key before this one may be gone.
		return errors.New("A key has no spaces, line breaks or special characters. Paste the key alone, without a word such as Bearer")
	case len(c.Typed) > maxTyped:
		return fmt.Errorf("A connection can have %d typed models", maxTyped)
	}
	for _, m := range c.Typed {
		switch {
		case strings.TrimSpace(m.ID) == "", len(m.ID) > maxModelID:
			return fmt.Errorf("A model's id has 1 to %d characters", maxModelID)
		case m.Window < 0, m.Output < 0:
			return errors.New("A model's sizes can't be below zero")
		}
	}
	return nil
}

// knownAPI says that an API can be chosen; "" leaves it open.
func knownAPI(name string) bool {
	return slices.Contains([]harness.API{"", harness.APIResponses, harness.APIMessages, harness.APIChat}, harness.API(name))
}

// The ends of an address that are left out as it is kept: the version that the
// library looks for by itself, and the path of an API, behind any version. Without
// one only that of Chat Completions can't be anything else.
var (
	pathEnd    = regexp.MustCompile(`(/v\d+[a-z0-9]*)/(responses|messages|models)$|/chat/completions$`)
	versionEnd = regexp.MustCompile(`/v\d+[a-z0-9]*$`)
)

// base is an address as it is kept, where the APIs' paths begin. People paste
// what a server's page shows, which often has /v1, or a path after it, at its end.
func base(address string) string {
	address = pathEnd.ReplaceAllString(strings.TrimRight(strings.TrimSpace(address), "/"), "$1")
	return strings.TrimRight(strings.TrimSuffix(address, "/v1"), "/")
}

// modelsURL is where a server at that address is asked for its models first.
func modelsURL(address string) string {
	if versionEnd.MatchString(address) {
		return address + "/models"
	}
	return address + "/v1/models"
}

// blank says that key is none.
func blank(key []byte) bool { return len(bytes.TrimSpace(key)) == 0 }
