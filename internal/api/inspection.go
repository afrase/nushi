package api

import (
	"context"

	"connectrpc.com/connect"

	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/model"
)

// InspectSession serves a local desktop's explicit request only.
func (s *server) InspectSession(ctx context.Context, req *connect.Request[nushiv1.InspectSessionRequest]) (*connect.Response[nushiv1.InspectSessionResponse], error) {
	m := req.Msg
	i, err := s.Chats.InspectSession(ctx, m.ChatId, model.InspectionQuery{At: m.At, Section: m.Section, Offset: m.Offset, Capabilities: m.Capabilities})
	if err != nil {
		return nil, refused(err)
	}
	out := &nushiv1.InspectSessionResponse{At: i.At, Tokens: i.Tokens, Window: i.Window, CompactAt: i.CompactAt, Text: i.Text, NextOffset: i.NextOffset}
	for _, p := range i.Sections {
		out.Sections = append(out.Sections, &nushiv1.ContextSection{Kind: p.Kind, Source: p.Source, Title: p.Title, Tokens: p.Tokens, Record: p.Record, HasContent: p.HasContent})
	}
	for _, v := range i.Compactions {
		out.Compactions = append(out.Compactions, &nushiv1.ContextChange{Record: v.Record, Before: v.Before, After: v.After})
	}
	if i.Capabilities != nil {
		out.Capabilities = capabilitiesProto(i.Capabilities)
	} else if m.At == 0 {
		out.Activity = activityProto(i.Activity)
		out.Total = spendProto(i.Total)
		out.Providers = groupProto(i.Providers)
		for _, t := range i.Turns {
			row := &nushiv1.TurnSpend{Turn: t.Turn, StartedMs: t.StartedMS, ElapsedMs: t.ElapsedMS, Connection: t.Connection, Model: t.Model, Cause: t.Cause,
				How: t.How, Title: t.Title, Rewound: t.Rewound, Total: spendProto(t.Total)}
			for _, r := range t.Attempts {
				row.Attempts = append(row.Attempts, &nushiv1.RequestSpend{Request: r.Request, Bytes: r.Bytes, Purpose: r.Purpose, Status: r.Status,
					Retry: r.Retry, Rewound: r.Rewound, PriceSource: r.PriceSource, Total: spendProto(r.Total)})
			}
			out.Turns = append(out.Turns, row)
		}
	}
	return connect.NewResponse(out), nil
}

func spendProto(t model.SessionSpend) *nushiv1.SessionSpend {
	return &nushiv1.SessionSpend{Input: t.Input, Output: t.Output, Reasoning: t.Reasoning, CacheRead: t.CacheRead, CacheWrite: t.CacheWrite,
		Reported: t.Reported, Estimated: t.Estimated, Requests: t.Requests, EstimatedRequests: t.EstimatedRequests, Missing: t.Missing, Unpriced: t.Unpriced, ModelMs: t.ModelMS, ShellMs: t.ShellMS, McpMs: t.MCPMS}
}

type spendingReader interface {
	Spending(context.Context) (model.Spending, error)
}

// GetDeshiSpending reads Deshi's logs independently of the usage database.
func (s *server) GetDeshiSpending(ctx context.Context, _ *connect.Request[nushiv1.GetDeshiSpendingRequest]) (*connect.Response[nushiv1.GetDeshiSpendingResponse], error) {
	reader, ok := s.Connections.(spendingReader)
	if !ok {
		return nil, errNoConnections
	}
	totals, err := reader.Spending(ctx)
	if err != nil {
		return nil, refused(err)
	}
	return connect.NewResponse(&nushiv1.GetDeshiSpendingResponse{Activity: activityProto(totals.Activity), Total: spendProto(totals.Total), Folders: groupProto(totals.Folders), Providers: groupProto(totals.Providers)}), nil
}

func groupProto(in map[string]model.SessionSpend) map[string]*nushiv1.SessionSpend {
	out := make(map[string]*nushiv1.SessionSpend, len(in))
	for name, t := range in {
		out[name] = spendProto(t)
	}
	return out
}
