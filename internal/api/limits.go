package api

import (
	"context"
	"fmt"
	"strings"
	"time"

	"connectrpc.com/connect"

	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/model"
)

// GetAccountLimits is this computer's only (macOnly), as GetUsage is.
func (s *server) GetAccountLimits(context.Context, *connect.Request[nushiv1.GetAccountLimitsRequest]) (*connect.Response[nushiv1.GetAccountLimitsResponse], error) {
	out, now := &nushiv1.GetAccountLimitsResponse{}, time.Now()
	for _, a := range s.Usage.AccountLimits() {
		p := &nushiv1.AccountLimits{Agent: a.Agent, State: limitsStates[a.State], Refreshing: a.Refreshing}
		for _, l := range a.Limits {
			p.Limits = append(p.Limits, limitProto(l, now))
		}
		out.Agents = append(out.Agents, p)
	}
	return connect.NewResponse(out), nil
}

var limitsStates = map[model.LimitsState]nushiv1.AccountLimitsState{
	model.LimitsUnread:      nushiv1.AccountLimitsState_ACCOUNT_LIMITS_STATE_UNSPECIFIED,
	model.LimitsRead:        nushiv1.AccountLimitsState_ACCOUNT_LIMITS_STATE_READ,
	model.LimitsSignedOut:   nushiv1.AccountLimitsState_ACCOUNT_LIMITS_STATE_SIGNED_OUT,
	model.LimitsNone:        nushiv1.AccountLimitsState_ACCOUNT_LIMITS_STATE_NO_PLAN,
	model.LimitsUnsupported: nushiv1.AccountLimitsState_ACCOUNT_LIMITS_STATE_UNSUPPORTED,
	model.LimitsNoChat:      nushiv1.AccountLimitsState_ACCOUNT_LIMITS_STATE_NO_CHAT,
	model.LimitsFailed:      nushiv1.AccountLimitsState_ACCOUNT_LIMITS_STATE_FAILED,
}

var limitLevels = map[model.LimitLevel]nushiv1.AccountLimitLevel{
	model.LimitUnknown: nushiv1.AccountLimitLevel_ACCOUNT_LIMIT_LEVEL_UNSPECIFIED,
	model.LimitOK:      nushiv1.AccountLimitLevel_ACCOUNT_LIMIT_LEVEL_OK,
	model.LimitNear:    nushiv1.AccountLimitLevel_ACCOUNT_LIMIT_LEVEL_NEAR,
	model.LimitReached: nushiv1.AccountLimitLevel_ACCOUNT_LIMIT_LEVEL_REACHED,
}

// limitProto is l as it stands now. Once its window has reset, how it stood
// is left out, so no client can take it for how the next window stands.
func limitProto(l model.Limit, now time.Time) *nushiv1.AccountLimit {
	out := &nushiv1.AccountLimit{Id: l.ID, Name: l.Name, Window: l.Kind, WindowMinutes: int64(l.Window / time.Minute),
		ResetsAt: unixMs(l.ResetsAt), Seen: unixMs(l.Seen), StaleAt: unixMs(l.StaleAt())}
	if !l.Reset(now) {
		out.Level, out.Utilization = limitLevels[l.Level()], l.Utilization
	}
	return out
}

// olderLimits are limits for an app before API 209. It knows them by agent
// and window alone, so a second one of the same name is left out, and it
// takes a status for how the limit stands now. So an old one is left out
// once the limit has reset, or is stale when nobody said when it does.
func olderLimits(limits []model.Limit, now time.Time) []*nushiv1.UsageLimit {
	type row struct{ agent, kind string }
	told := map[row]bool{}
	var out []*nushiv1.UsageLimit
	for _, l := range limits {
		r := row{l.Agent, olderKind(l)}
		if told[r] {
			continue
		}
		told[r] = true
		p := &nushiv1.UsageLimit{Agent: l.Agent, Kind: r.kind, ResetsAt: unixMs(l.ResetsAt), Seen: unixMs(l.Seen)}
		if !l.Reset(now) && (!l.ResetsAt.IsZero() || now.Before(l.StaleAt())) {
			p.Status, p.Utilization = olderStatuses[l.Level()], l.Utilization
		}
		out = append(out, p)
	}
	return out
}

var olderStatuses = map[model.LimitLevel]string{model.LimitOK: model.LimitAllowed, model.LimitNear: model.LimitWarning, model.LimitReached: model.LimitRejected}

// olderKind names l's window for olderLimits. An older app has words for
// Claude's names, and shows any other as it is.
func olderKind(l model.Limit) string {
	const day = 24 * time.Hour
	switch {
	case strings.HasPrefix(l.Kind, "five_hour"), strings.HasPrefix(l.Kind, "seven_day"):
		return l.Kind
	case l.Name == "" && l.Window == 5*time.Hour:
		return "five_hour"
	case l.Name == "" && l.Window == 7*day:
		return "seven_day"
	}
	words := l.Kind
	switch w := l.Window; {
	case w == 7*day:
		words = "weekly"
	case w > 0 && w%day == 0:
		words = fmt.Sprintf("%d-day", w/day)
	case w > 0 && w%time.Hour == 0:
		words = fmt.Sprintf("%d-hour", w/time.Hour)
	}
	if l.Name != "" && words != "" {
		words += ", "
	}
	return words + l.Name
}
