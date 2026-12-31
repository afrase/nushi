package api

import (
	"context"
	"reflect"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/gen/nushi/v1/nushiv1connect"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// limitsUsage is a usage service that only knows account limits.
type limitsUsage struct {
	failingUsage
	limits []model.AccountLimits
}

func (u limitsUsage) AccountLimits() []model.AccountLimits { return u.limits }

// Each limit goes out with what its agent said and until when it counts;
// one whose window is over says nothing of how it stood, for a client that
// doesn't look at the time.
func TestGetAccountLimits(t *testing.T) {
	now := time.Now()
	soon, past := now.Add(time.Hour), now.Add(-time.Second)
	u := limitsUsage{limits: []model.AccountLimits{
		{Agent: "claude", State: model.LimitsFailed, Limits: []model.Limit{
			{Agent: "claude", Kind: "five_hour", Window: 5 * time.Hour, Status: model.LimitWarning, Utilization: new(0.47), ResetsAt: soon, Seen: now},
			{Agent: "claude", Kind: "seven_day_opus", Name: "Opus", Window: 7 * 24 * time.Hour, Status: model.LimitRejected, Utilization: new(1.0), ResetsAt: past, Seen: past},
		}},
		{Agent: "codex", State: model.LimitsRead, Refreshing: true, Limits: []model.Limit{
			{Agent: "codex", ID: "codex", Kind: "primary", Utilization: new(0.0), Seen: now},
			{Agent: "codex", ID: "codex_rye", Name: "Rye", Status: model.LimitRejected, Seen: now},
		}},
	}}
	got, err := client(t, New(Services{Usage: u})).GetAccountLimits(t.Context(), connect.NewRequest(&nushiv1.GetAccountLimitsRequest{}))
	testcheck.NoErr(t, err)
	want := &nushiv1.GetAccountLimitsResponse{Agents: []*nushiv1.AccountLimits{
		{Agent: "claude", State: nushiv1.AccountLimitsState_ACCOUNT_LIMITS_STATE_FAILED, Limits: []*nushiv1.AccountLimit{
			{Window: "five_hour", WindowMinutes: 300, Level: nushiv1.AccountLimitLevel_ACCOUNT_LIMIT_LEVEL_NEAR, Utilization: new(0.47),
				ResetsAt: soon.UnixMilli(), Seen: now.UnixMilli(), StaleAt: now.Add(30 * time.Minute).UnixMilli()},
			{Name: "Opus", Window: "seven_day_opus", WindowMinutes: 10080, ResetsAt: past.UnixMilli(), Seen: past.UnixMilli(), StaleAt: past.UnixMilli()},
		}},
		{Agent: "codex", State: nushiv1.AccountLimitsState_ACCOUNT_LIMITS_STATE_READ, Refreshing: true, Limits: []*nushiv1.AccountLimit{
			{Id: "codex", Window: "primary", Level: nushiv1.AccountLimitLevel_ACCOUNT_LIMIT_LEVEL_OK, Utilization: new(0.0), Seen: now.UnixMilli(), StaleAt: now.Add(30 * time.Minute).UnixMilli()},
			{Id: "codex_rye", Name: "Rye", Level: nushiv1.AccountLimitLevel_ACCOUNT_LIMIT_LEVEL_REACHED, Seen: now.UnixMilli(), StaleAt: now.Add(30 * time.Minute).UnixMilli()},
		}},
	}}
	if !proto.Equal(got.Msg, want) {
		t.Errorf("limits\n%s, want\n%s", testcheck.JSON(t, got.Msg), testcheck.JSON(t, want))
	}
	for s := model.LimitsUnread; s <= model.LimitsFailed; s++ {
		if p, ok := limitsStates[s]; !ok || int(p) != int(s) {
			t.Errorf("state %d goes out as %v", s, p)
		}
	}
}

// An app before API 209 has only an agent and a window's name to tell two
// limits apart by, and Claude's words for how one stands.
func TestLimitsForAnOlderApp(t *testing.T) {
	const day = 24 * time.Hour
	now := time.UnixMilli(1_800_000_000_000)
	limits := []model.Limit{
		{Agent: "claude", Kind: "five_hour", Window: 5 * time.Hour, Status: "allowed", Utilization: new(0.85), ResetsAt: now.Add(time.Hour), Seen: now},
		{Agent: "claude", Kind: "seven_day", Window: 7 * day, Status: "allowed", Utilization: new(0.2), ResetsAt: now, Seen: now.Add(-day)},
		{Agent: "claude", Kind: "seven_day_opus", Name: "Opus", Window: 7 * day, Status: "rejected", Seen: now},
		{Agent: "claude", ID: "Rye 2", Kind: "model_scoped", Name: "Rye 2", Window: 7 * day, Utilization: new(0.1), Seen: now},
		{Agent: "codex", ID: "codex", Kind: "primary", Window: 5 * time.Hour, Utilization: new(0.0), Seen: now},
		{Agent: "codex", ID: "codex", Kind: "secondary", Window: 7 * day, Seen: now},
		{Agent: "codex", ID: "codex", Kind: "individual", Utilization: new(1.0), Seen: now},
		{Agent: "codex", ID: "codex_month", Kind: "primary", Window: 30 * day, Seen: now},
		{Agent: "codex", ID: "codex_rye", Name: "Rye", Kind: "primary", Window: 3 * time.Hour, Seen: now},
		{Agent: "codex", ID: "codex_rye", Name: "Rye", Kind: "secondary", Seen: now},
		{Agent: "codex", ID: "codex_rye", Name: "Rye", Status: "rejected", Seen: now},
		{Agent: "codex", ID: "codex_malt", Kind: "primary", Window: 5 * time.Hour, Utilization: new(0.9), Seen: now}, // no name of its own: a second "5-hour"
		{Agent: "codex", ID: "codex_oats", Name: "Oats", Status: "rejected", Seen: now.Add(-time.Hour)},              // for how long, nobody said
		{Agent: "codex", ID: "codex_oats", Name: "Oats", Kind: "primary", Window: 7 * day, Utilization: new(0.4), ResetsAt: now.Add(day), Seen: now.Add(-day)},
	}
	type row struct {
		agent, kind, status string
		used                float64
	}
	var got []row
	for _, l := range reportProto(model.UsageReport{Limits: limits}, now).GetLimits() {
		used := -1.0
		if l.Utilization != nil {
			used = l.GetUtilization()
		}
		got = append(got, row{l.GetAgent(), l.GetKind(), l.GetStatus(), used})
		if l.GetSeen() == 0 {
			t.Errorf("no time seen: %v", l)
		}
	}
	want := []row{
		{"claude", "five_hour", "allowed_warning", 0.85}, {"claude", "seven_day", "", -1}, {"claude", "seven_day_opus", "rejected", -1}, {"claude", "weekly, Rye 2", "allowed", 0.1},
		{"codex", "five_hour", "allowed", 0}, {"codex", "seven_day", "", -1}, {"codex", "individual", "rejected", 1}, {"codex", "30-day", "", -1},
		{"codex", "3-hour, Rye", "", -1}, {"codex", "secondary, Rye", "", -1}, {"codex", "Rye", "rejected", -1},
		{"codex", "Oats", "", -1}, {"codex", "weekly, Oats", "allowed", 0.4},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("limits\n%+v, want\n%+v", got, want)
	}
}

// Word that the limits changed goes to this computer's app alone.
func TestLimitsChangedStaysHere(t *testing.T) {
	for local, want := range map[bool]int{true: 2, false: 1} {
		sent := &sentConn{spec: connect.Spec{Procedure: nushiv1connect.NushiServiceEventsProcedure}}
		testcheck.NoErr(t, localGuard{local: local}.WrapStreamingHandler(func(_ context.Context, conn connect.StreamingHandlerConn) error {
			testcheck.NoErr(t, conn.Send(toProto(model.Event{LimitsChanged: true}, false)))
			return conn.Send(toProto(model.Event{TodoChanged: true}, false))
		})(t.Context(), sent))
		if len(sent.msgs) != want || !sent.msgs[len(sent.msgs)-1].GetTodoChanged() || local && !sent.msgs[0].GetLimitsChanged() {
			t.Errorf("local %v: sent %v", local, sent.msgs)
		}
	}
}

// sentConn keeps the events sent on a stream.
type sentConn struct {
	specConn
	msgs []*nushiv1.EventsResponse
}

func (c *sentConn) Send(msg any) error {
	c.msgs = append(c.msgs, msg.(*nushiv1.EventsResponse))
	return nil
}
