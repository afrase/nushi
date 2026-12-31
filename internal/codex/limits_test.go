package codex

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/afrase/codex-acp-go/appserver/appservertest"
	"github.com/afrase/codex-acp-go/codexacp"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// bakersLimits is an account with the plan's two windows, a limit of one
// feature's and credits that are used up, as codex-acp-go tells it.
const bakersLimits = `{"status":"ok","account":"b4ker","limits":[
	{"id":"codex","windows":[{"kind":"primary","usedPercent":86,"minutes":300,"resetsAt":1700000000},{"kind":"secondary","usedPercent":0,"minutes":10080}]},
	{"id":"codex_rye","name":"Rye","reached":"rate_limit_reached","windows":[{"kind":"primary","usedPercent":100,"reached":true},{"kind":"individual","usedPercent":12.5}]},
	{"id":"codex_oats","name":"Oats","reached":"workspace_member_credits_depleted","windows":[{"kind":"primary","usedPercent":3}]},
	{"id":"codex_malt","reached":"workspace_owner_credits_depleted","windows":[]}]}`

var bakersRead = []model.Limit{
	{ID: "codex", Kind: "primary", Window: 5 * time.Hour, Utilization: new(0.86), ResetsAt: time.Unix(1700000000, 0)},
	{ID: "codex", Kind: "secondary", Window: 7 * 24 * time.Hour, Utilization: new(0.0)},
	{ID: "codex_rye", Name: "Rye", Kind: "primary", Utilization: new(1.0), Status: model.LimitRejected}, // the reached one says it: not twice
	{ID: "codex_rye", Name: "Rye", Kind: "individual", Utilization: new(0.125)},
	{ID: "codex_oats", Name: "Oats", Kind: "primary", Utilization: new(0.03)},
	{ID: "codex_oats", Name: "Oats", Status: model.LimitRejected},       // of no window: the limit as a whole
	{ID: "codex_malt", Name: "codex_malt", Status: model.LimitRejected}, // Codex told no name: this isn't the plan's own
}

// What Codex says by itself is news of some limits; what it says when
// asked is all of them.
func TestLimitsRead(t *testing.T) {
	want := model.LimitsReport{State: model.LimitsRead, Login: "b4ker", Limits: bakersRead}
	if r, ok := (Harness{}).LimitsUpdate(codexacp.LimitsUpdateMethod, json.RawMessage(bakersLimits)); !ok || !reflect.DeepEqual(r, want) {
		t.Errorf("told\n%+v, %v, want\n%+v", r, ok, want)
	}
	for method, params := range map[string]string{codexacp.LimitsUpdateMethod: `"full"`, "_account/other": bakersLimits} {
		if r, ok := (Harness{}).LimitsUpdate(method, json.RawMessage(params)); ok {
			t.Errorf("%s %s: %+v", method, params, r)
		}
	}
	ask := func(answer string, err error) (model.LimitsReport, error) {
		return Harness{}.AccountLimits(t.Context(), func(_ context.Context, method string, params, result any) error {
			if method != "_account/limits" || params != nil {
				t.Errorf("asked %s of %+v", method, params)
			}
			if err != nil {
				return err
			}
			return json.Unmarshal([]byte(answer), result)
		}, "s1")
	}
	want.Whole = true
	if r, err := ask(bakersLimits, nil); err != nil || !reflect.DeepEqual(r, want) {
		t.Errorf("asked\n%+v, %v, want\n%+v", r, err, want)
	}
	for status, want := range map[string]model.LimitsState{"signedOut": model.LimitsSignedOut, "none": model.LimitsNone, "unsupported": model.LimitsUnsupported, "half-baked": model.LimitsUnsupported} {
		if r, err := ask(`{"status":"`+status+`","limits":[]}`, nil); err != nil || r.State != want || len(r.Limits) != 0 {
			t.Errorf("%s: %+v, %v", status, r, err)
		}
	}
	down := errors.New("the mill is closed")
	if _, err := ask("", down); !errors.Is(err, down) {
		t.Errorf("err %v", err)
	}
}

// codex-acp-go tells limits only to a client that asks for them as it
// starts.
func TestLimitsAreAskedFor(t *testing.T) {
	b, err := json.Marshal(Harness{}.Info().InitMeta)
	testcheck.NoErr(t, err)
	if want := `{"` + codexacp.LimitsCapability + `":true}`; string(b) != want {
		t.Errorf("initialize's _meta %s, want %s", b, want)
	}
}

// An app-server started only for the limits is asked nothing else, works
// in an empty folder of its own, and is gone with its answer.
func TestLimitsAlone(t *testing.T) {
	f := appservertest.New()
	f.On("account/read", appservertest.Reply(map[string]any{"account": map[string]any{"type": "chatgpt", "email": "baker@example.com", "planType": "plus"}, "requiresOpenaiAuth": true}))
	f.On("account/rateLimits/read", appservertest.Reply(map[string]any{"rateLimits": map[string]any{"limitId": "codex", "primary": map[string]any{"usedPercent": 42, "windowDurationMins": 300}}}))
	r, err := limitsAlone(t.Context(), model.AgentRun{CLI: "/bakery/codex", Env: []string{"PATH=/bakery"}}, f.Spawn)
	testcheck.NoErr(t, err)
	if want := []model.Limit{{ID: "codex", Kind: "primary", Window: 5 * time.Hour, Utilization: new(0.42)}}; r.State != model.LimitsRead || !r.Whole || r.Login == "" || !reflect.DeepEqual(r.Limits, want) {
		t.Errorf("read %+v, want %+v", r, want)
	}
	var asked []string
	for _, c := range f.All() {
		asked = append(asked, c.Method)
	}
	if want := []string{"initialize", "account/read", "account/rateLimits/read"}; !reflect.DeepEqual(asked, want) {
		t.Errorf("asked %q, want %q", asked, want)
	}
	select {
	case <-f.Exited():
	default:
		t.Error("the app-server still runs")
	}
	if s := f.Spec(); s.Dir == "" || !reflect.DeepEqual(s.Args, []string{"app-server"}) {
		t.Errorf("run as %+v", s)
	} else if _, err := os.Stat(s.Dir); !os.IsNotExist(err) {
		t.Errorf("its folder is still there: %v", err)
	}

	f = appservertest.New()
	f.On("account/rateLimits/read", appservertest.Fail(-32603, "the mill is closed", nil))
	if r, err := limitsAlone(t.Context(), model.AgentRun{CLI: "/bakery/codex"}, f.Spawn); err == nil {
		t.Errorf("a service that is down: %+v", r)
	}
	select {
	case <-f.Exited():
	default:
		t.Error("the app-server that failed still runs")
	}
}
