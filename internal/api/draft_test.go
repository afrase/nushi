package api

import (
	"bytes"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"connectrpc.com/connect"
	acp "github.com/afrase/acp-go/unstable"
	"google.golang.org/protobuf/proto"

	"github.com/afrase/nushi/internal/features/chats"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/gen/nushi/v1/nushiv1connect"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/store"
	"github.com/afrase/nushi/internal/testcheck"
	"github.com/afrase/nushi/internal/tools"
)

// savedBreads are an agent's saved models, and how often they were read.
type savedBreads struct {
	have  model.SavedModels
	err   error
	reads int
}

func (s *savedBreads) SavedModels() (model.SavedModels, error) {
	s.reads++
	return s.have, s.err
}

// draftServices has the agent "oven", the default, with saved, and "kiln", which
// saves none. Neither may start. picks is the file of what the user picked last,
// in dir, "" for none.
func draftServices(t *testing.T, saved *savedBreads, dir, picks string) Services {
	t.Helper()
	if picks != "" {
		testcheck.Write(t, filepath.Join(dir, "agents.json"), picks)
	}
	launch := func(acp.Client, *slog.Logger) (chats.Agent, error) {
		t.Error("an agent was started")
		return nil, errors.New("not here")
	}
	st := store.New(dir)
	return Services{Chats: chats.New(t.Context(), []chats.Kind{{Harness: model.HarnessInfo{Name: "oven"}, Launch: launch, Saved: saved}, {Harness: model.HarnessInfo{Name: "kiln"}, Launch: launch}},
		chats.Options{Remembered: st, Sessions: st, Scratch: filepath.Join(dir, "scratch")})}
}

const (
	draftUnsupported = nushiv1.DraftOptionsState_DRAFT_OPTIONS_STATE_UNSUPPORTED
	draftNeedsSetup  = nushiv1.DraftOptionsState_DRAFT_OPTIONS_STATE_NEEDS_SETUP
	draftKnown       = nushiv1.DraftOptionsState_DRAFT_OPTIONS_STATE_KNOWN

	draftNobody     = nushiv1.DraftPickSource_DRAFT_PICK_SOURCE_NONE
	draftRequested  = nushiv1.DraftPickSource_DRAFT_PICK_SOURCE_REQUESTED
	draftRemembered = nushiv1.DraftPickSource_DRAFT_PICK_SOURCE_REMEMBERED
	draftDefault    = nushiv1.DraftPickSource_DRAFT_PICK_SOURCE_DEFAULT
)

// All that is known of a draft's choices arrives, in the agent's order and with
// the values that pick them as they were.
func TestGetDraftOptions(t *testing.T) {
	heat := model.ConfigOption{ID: "heat", Name: "Heat", Description: "How hot", Category: "thought_level", Type: "select", Current: "default", Pending: "low",
		Values: []model.ConfigValue{{Value: "default", Name: "Default", Default: true}, {Value: "low", Name: "Low", Description: "Slow", Group: "Gentle"}},
		Note:   model.OptionNote{Text: "Unconfirmed", More: "Nobody said", Page: model.Option{ID: "https://bread.example/heat", Name: "Heat", Kind: "link"}}}
	saved := &savedBreads{have: model.SavedModels{State: model.SavedKnown, Providers: []string{"south", "empty", "north"}, Partial: true, Models: []model.SavedModel{
		{Value: "south/mill/spelt", Provider: "south", ID: "mill/spelt", Name: "Spelt", Efforts: model.EffortsConfirmed, Effort: heat},
		{Value: "north\x1fmill/spelt ", Name: "Spelt", Description: "Dark", Group: "Old", Default: true, Efforts: model.EffortsUnconfirmed, Effort: heat},
		{Value: "north/rye", Provider: "north", ID: "rye", Name: "rye", Efforts: model.EffortsNone},
		{Value: "north/oat", Provider: "north", ID: "oat", Name: "oat"},
	}}}
	option := &nushiv1.ConfigOption{Id: "heat", Name: "Heat", Description: "How hot", Category: "thought_level", Type: "select", Current: "default", Pending: "low",
		Values: []*nushiv1.ConfigValue{{Value: "default", Name: "Default", IsDefault: true}, {Value: "low", Name: "Low", Description: "Slow", Group: "Gentle"}},
		Note:   "Unconfirmed", NoteMore: "Nobody said", NotePage: &nushiv1.Option{Id: "https://bread.example/heat", Name: "Heat", Kind: "link"}}
	want := &nushiv1.GetDraftOptionsResponse{State: draftKnown, Providers: []string{"south", "empty", "north"}, Partial: true, Models: []*nushiv1.DraftModel{
		{Value: "south/mill/spelt", Provider: "south", Id: "mill/spelt", Name: "Spelt", EffortConfidence: nushiv1.DraftEffortConfidence_DRAFT_EFFORT_CONFIDENCE_CONFIRMED, Effort: option},
		{Value: "north\x1fmill/spelt ", Name: "Spelt", Description: "Dark", Group: "Old", IsDefault: true, EffortConfidence: nushiv1.DraftEffortConfidence_DRAFT_EFFORT_CONFIDENCE_UNCONFIRMED, Effort: option},
		{Value: "north/rye", Provider: "north", Id: "rye", Name: "rye", EffortConfidence: nushiv1.DraftEffortConfidence_DRAFT_EFFORT_CONFIDENCE_NONE},
		{Value: "north/oat", Provider: "north", Id: "oat", Name: "oat", EffortConfidence: nushiv1.DraftEffortConfidence_DRAFT_EFFORT_CONFIDENCE_UNKNOWN},
	}}
	c := client(t, New(draftServices(t, saved, t.TempDir(), `{"oven": {"picks": {"model": "north\u001fmill/spelt ", "heat": "high"}}}`)))
	folder := t.TempDir()
	for name, tc := range map[string]struct {
		req           *nushiv1.GetDraftOptionsRequest
		model, effort *nushiv1.DraftPick
	}{
		"remembered": {&nushiv1.GetDraftOptionsRequest{Agent: "oven", Folder: folder},
			&nushiv1.DraftPick{Value: "north\x1fmill/spelt ", Source: draftRemembered}, &nushiv1.DraftPick{Value: "default", Source: draftDefault, Missing: "high"}},
		"the default agent in a scratch folder": {&nushiv1.GetDraftOptionsRequest{},
			&nushiv1.DraftPick{Value: "north\x1fmill/spelt ", Source: draftRemembered}, &nushiv1.DraftPick{Value: "default", Source: draftDefault, Missing: "high"}},
		"requested, with no effort": {&nushiv1.GetDraftOptionsRequest{Agent: "oven", Folder: folder, Model: "north/rye"},
			&nushiv1.DraftPick{Value: "north/rye", Source: draftRequested}, &nushiv1.DraftPick{Source: draftNobody}},
		"requested and gone": {&nushiv1.GetDraftOptionsRequest{Agent: "oven", Model: "north/mill/spelt"},
			&nushiv1.DraftPick{Source: draftNobody, Missing: "north/mill/spelt"}, &nushiv1.DraftPick{Source: draftNobody}},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := c.GetDraftOptions(t.Context(), connect.NewRequest(tc.req))
			testcheck.NoErr(t, err)
			want := proto.CloneOf(want)
			want.Model, want.Effort = tc.model, tc.effort
			if !proto.Equal(got.Msg, want) {
				t.Errorf("options\n%s, want\n%s", testcheck.JSON(t, got.Msg), testcheck.JSON(t, want))
			}
		})
	}
}

// An agent to set up, one with nothing offered and one that can't say differ.
func TestDraftOptionsWithNoModels(t *testing.T) {
	nobody := &nushiv1.DraftPick{Source: draftNobody}
	setup := model.SavedModels{State: model.SavedNeedsSetup, Providers: []string{"north"}}
	for name, tc := range map[string]struct {
		saved       model.SavedModels
		agent, pick string
		want        *nushiv1.GetDraftOptionsResponse
	}{
		"to set up": {setup, "oven", "", &nushiv1.GetDraftOptionsResponse{State: draftNeedsSetup, Providers: []string{"north"}, Model: nobody, Effort: nobody}},
		"to set up again": {setup, "oven", `{"oven": {"picks": {"model": "north/rye"}}}`,
			&nushiv1.GetDraftOptionsResponse{State: draftNeedsSetup, Providers: []string{"north"}, Model: &nushiv1.DraftPick{Source: draftNobody, Missing: "north/rye"}, Effort: nobody}},
		"none offered":     {model.SavedModels{State: model.SavedKnown}, "oven", "", &nushiv1.GetDraftOptionsResponse{State: draftKnown, Model: nobody, Effort: nobody}},
		"can't say":        {model.SavedModels{}, "oven", "", &nushiv1.GetDraftOptionsResponse{State: draftUnsupported, Model: nobody, Effort: nobody}},
		"no chat is awake": {setup, "kiln", "", &nushiv1.GetDraftOptionsResponse{State: draftUnsupported, Model: nobody, Effort: nobody}},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := client(t, New(draftServices(t, &savedBreads{have: tc.saved}, t.TempDir(), tc.pick))).GetDraftOptions(t.Context(),
				connect.NewRequest(&nushiv1.GetDraftOptionsRequest{Agent: tc.agent, Folder: t.TempDir()}))
			testcheck.NoErr(t, err)
			if !proto.Equal(got.Msg, tc.want) {
				t.Errorf("options\n%s, want\n%s", testcheck.JSON(t, got.Msg), testcheck.JSON(t, tc.want))
			}
		})
	}
}

// Each value the model has goes out as one of its own, none as unspecified.
func TestDraftValuesStayApart(t *testing.T) {
	for v := model.SavedUnsupported; v <= model.SavedKnown; v++ {
		if p := draftStates[v]; int(p) != int(v)+1 || p.Descriptor().Values().Len() != len(draftStates)+1 {
			t.Errorf("state %d goes out as %v", v, p)
		}
	}
	for v := model.EffortsUnknown; v <= model.EffortsConfirmed; v++ {
		if p := draftConfidences[v]; int(p) != int(v)+1 || p.Descriptor().Values().Len() != len(draftConfidences)+1 {
			t.Errorf("confidence %d goes out as %v", v, p)
		}
	}
	for v := model.DraftByNobody; v <= model.DraftDefault; v++ {
		if p := draftSources[v]; int(p) != int(v)+1 || p.Descriptor().Values().Len() != len(draftSources)+1 {
			t.Errorf("source %d goes out as %v", v, p)
		}
	}
}

// A failed call says and logs its fixed words and nothing of why: not a name or
// path that was sent, what a file holds, where it is or what a library said.
func TestDraftOptionsFailInFixedWords(t *testing.T) {
	const marker = "MARKER-PRIVATE"
	dir := filepath.Join(t.TempDir(), marker)
	file := filepath.Join(dir, "a-file")
	testcheck.Write(t, file, "")
	rye := savedBreads{have: model.SavedModels{State: model.SavedKnown, Models: []model.SavedModel{{Value: marker + "/rye", Name: marker}}}}
	for name, tc := range map[string]struct {
		saved savedBreads
		picks string
		req   *nushiv1.GetDraftOptionsRequest
		code  connect.Code
		says  string
	}{
		"an unknown agent":  {rye, "", &nushiv1.GetDraftOptionsRequest{Agent: marker}, connect.CodeInvalidArgument, draftAgentInvalid},
		"a relative folder": {rye, "", &nushiv1.GetDraftOptionsRequest{Folder: marker}, connect.CodeInvalidArgument, draftFolderInvalid},
		"a folder gone":     {rye, "", &nushiv1.GetDraftOptionsRequest{Folder: filepath.Join(dir, "gone")}, connect.CodeInvalidArgument, draftFolderInvalid},
		"a file":            {rye, "", &nushiv1.GetDraftOptionsRequest{Folder: file}, connect.CodeInvalidArgument, draftFolderInvalid},
		"models":            {savedBreads{err: errors.New("open " + file + ": " + marker)}, "", &nushiv1.GetDraftOptionsRequest{Model: marker}, connect.CodeInternal, draftReadFailed},
		"picks":             {rye, `{"oven": {"picks": {"model": ["` + marker + `"]}}}`, &nushiv1.GetDraftOptionsRequest{}, connect.CodeInternal, draftReadFailed},
	} {
		t.Run(name, func(t *testing.T) {
			var log bytes.Buffer
			old := slog.Default()
			slog.SetDefault(slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug})))
			t.Cleanup(func() { slog.SetDefault(old) })
			srv := httptest.NewServer(New(draftServices(t, &tc.saved, filepath.Join(t.TempDir(), marker), tc.picks)))
			_, err := nushiv1connect.NewNushiServiceClient(http.DefaultClient, srv.URL).GetDraftOptions(t.Context(), connect.NewRequest(tc.req))
			srv.Close() // once the call is logged
			ce, ok := errors.AsType[*connect.Error](err)
			if !ok || ce.Code() != tc.code || ce.Message() != tc.says || tc.says == "" || len(ce.Details()) != 0 {
				t.Errorf("%v, want %v: %q", err, tc.code, tc.says)
			}
			if got := log.String(); strings.Contains(got, marker) || !strings.Contains(got, "rpc=GetDraftOptions") {
				t.Errorf("logged %s", got)
			}
		})
	}
}

// Only the socket's app with its token gets the options: a paired device is
// refused before anything is read.
func TestDraftOptionsStayOnThisComputer(t *testing.T) {
	saved := &savedBreads{have: model.SavedModels{State: model.SavedKnown}}
	socket, devices := Handlers(draftServices(t, saved, t.TempDir(), ""), tools.New(), "tok")
	ask := func(h http.Handler, token string) error {
		req := connect.NewRequest(&nushiv1.GetDraftOptionsRequest{Agent: "oven"})
		req.Header().Set("Authorization", "Bearer "+token)
		_, err := client(t, h).GetDraftOptions(t.Context(), req)
		return err
	}
	if err := ask(devices, "tok"); connect.CodeOf(err) != connect.CodePermissionDenied || saved.reads != 0 {
		t.Errorf("a device: %v, %d reads", err, saved.reads)
	}
	if err := ask(socket, "other"); connect.CodeOf(err) != connect.CodeUnauthenticated || saved.reads != 0 {
		t.Errorf("another token: %v, %d reads", err, saved.reads)
	}
	if err := ask(socket, "tok"); err != nil || saved.reads != 1 {
		t.Errorf("the app: %v, %d reads", err, saved.reads)
	}
}
