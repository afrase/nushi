package api

import (
	"context"
	"maps"
	"slices"
	"time"

	"connectrpc.com/connect"

	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/model"
)

// Usage sums what the chats' turns used and keeps the agents' account
// limits (internal/features/usage, ADR 0136 and 0183).
type Usage interface {
	// Report sums the turns that ended at from or later (zero: all of
	// them), days counted in the daemon's time zone. It asks no agent.
	Report(ctx context.Context, from time.Time) (model.UsageReport, error)
	// AccountLimits is what is known of each agent's account limits, at
	// once; what is old is asked for again.
	AccountLimits() []model.AccountLimits
}

// GetUsage is this computer's only (macOnly): the page names project
// folders and chats' titles, and the phone has none.
func (s *server) GetUsage(ctx context.Context, req *connect.Request[nushiv1.GetUsageRequest]) (*connect.Response[nushiv1.GetUsageResponse], error) {
	m := req.Msg
	r, err := s.Usage.Report(ctx, msTime(m.From))
	if err != nil {
		return nil, refused(err) // not Unavailable: the app takes that for the daemon gone
	}
	if s.Chats != nil {
		hidden, err := s.Chats.Hidden()
		if err != nil {
			return nil, refused(err)
		}
		r = withoutChats(r, hidden)
	}
	return connect.NewResponse(reportProto(r, time.Now())), nil
}

// withoutChats is r without the rows of chats no list shows now (the
// assistant's while it is off, ADR 0168): their own rows and their
// folders', the ones their earlier sessions ran in too (the assistant's
// home before it moved to ~/.nushi). The totals and the days still count them, as they count a
// deleted chat's turns.
func withoutChats(r model.UsageReport, hidden []model.ChatRecord) model.UsageReport {
	if len(hidden) == 0 {
		return r
	}
	ids, folders := map[string]bool{}, map[string]bool{}
	for _, h := range hidden {
		ids[h.ID], folders[h.ProjectFolder()] = true, true
		for _, e := range h.Earlier {
			folders[e.Folder] = true
		}
	}
	r.Chats = slices.DeleteFunc(slices.Clone(r.Chats), func(c model.UsageChat) bool { return ids[c.ID] })
	r.Folders = slices.DeleteFunc(slices.Clone(r.Folders), func(g model.UsageGroup) bool { return folders[g.Key] })
	return r
}

// msTime is a time the API gives in ms; 0 is none.
func msTime(ms int64) time.Time {
	if ms == 0 {
		return time.Time{}
	}
	return time.UnixMilli(ms)
}

func reportProto(r model.UsageReport, now time.Time) *nushiv1.GetUsageResponse {
	out := &nushiv1.GetUsageResponse{Totals: totalsProto(r.Totals), Days: groupsProto(r.Days), Agents: groupsProto(r.Agents), Models: groupsProto(r.Models),
		Folders: groupsProto(r.Folders), NoCost: r.NoCost, Earliest: unixMs(r.Earliest), Limits: olderLimits(r.Limits, now)}
	for _, c := range r.Chats {
		out.Chats = append(out.Chats, &nushiv1.UsageChat{ChatId: c.ID, Title: c.Title, Agent: c.Agent, Totals: totalsProto(c.UsageTotals)})
	}
	return out
}

func groupsProto(gs []model.UsageGroup) []*nushiv1.UsageGroup {
	out := make([]*nushiv1.UsageGroup, 0, len(gs))
	for _, g := range gs {
		out = append(out, &nushiv1.UsageGroup{Key: g.Key, Totals: totalsProto(g.UsageTotals)})
	}
	return out
}

func totalsProto(t model.UsageTotals) *nushiv1.UsageTotals {
	out := &nushiv1.UsageTotals{EstimatedUsd: t.Estimate, InputTokens: t.Input, OutputTokens: t.Output, CacheReadTokens: t.CacheRead, CacheWriteTokens: t.CacheWrite, Turns: t.Turns}
	for _, c := range slices.Sorted(maps.Keys(t.Cost)) {
		out.Cost = append(out.Cost, &nushiv1.UsageCost{Currency: c, Amount: t.Cost[c]})
	}
	return out
}
