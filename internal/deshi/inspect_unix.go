//go:build unix

package deshi

import (
	"context"
	"errors"
	"maps"
	"slices"
	"unicode/utf8"

	acp "github.com/afrase/acp-go/unstable"
	harness "github.com/afrase/deshi"

	"github.com/afrase/nushi/internal/model"
)

// Inspect reads the agent's log without sending a message. The initial
// report contains only metadata. Text is asked for by record and index.
func (a *Agent) Inspect(ctx context.Context, id acp.SessionID, q model.InspectionQuery) (model.Inspection, error) {
	s, err := a.session(id)
	if err != nil {
		return model.Inspection{}, err
	}
	if q.Capabilities {
		if q.Section != 0 || q.Offset != 0 {
			return model.Inspection{}, errors.New("request capabilities separately from context text")
		}
		inventory, err := s.chat.Capabilities(ctx, q.At)
		if err != nil {
			return model.Inspection{}, said(err)
		}
		return capabilities(inventory), nil
	}
	var c harness.ContextReport
	var ledger harness.Account
	if q.At == 0 {
		c, ledger, err = s.chat.Snapshot(ctx)
	} else {
		c, err = s.chat.Inspect(ctx, q.At)
	}
	if err != nil {
		return model.Inspection{}, said(err)
	}
	if q.Section != 0 || q.Offset != 0 {
		return sectionText(c, q)
	}
	out := model.Inspection{At: c.At, Tokens: c.Tokens, Window: c.Window, CompactAt: c.CompactAt}
	for _, p := range c.Sections {
		out.Sections = append(out.Sections, model.ContextSection{Kind: category(p.Kind), Source: p.Source, Title: p.Title, Tokens: p.Tokens, Record: p.Record, HasContent: p.Text != ""})
	}
	for _, v := range c.Compactions {
		out.Compactions = append(out.Compactions, model.ContextChange{Record: v.Record, Before: v.Before, After: v.After})
	}
	if q.At == 0 {
		spending(&out, ledger)
	}
	return out, nil
}

func sectionText(c harness.ContextReport, q model.InspectionQuery) (model.Inspection, error) {
	const page = 32 << 10
	if q.At == 0 || q.Section < 1 || int(q.Section) > len(c.Sections) {
		return model.Inspection{}, errors.New("no such section in this snapshot")
	}
	text := c.Sections[q.Section-1].Text
	if q.Offset < 0 || q.Offset >= int64(len(text)) || !utf8.RuneStart(text[q.Offset]) {
		return model.Inspection{}, errors.New("no text at that position")
	}
	text = text[q.Offset:]
	out := model.Inspection{At: c.At, Text: text}
	if len(text) > page {
		end := page
		for !utf8.RuneStart(text[end]) {
			end--
		}
		out.Text, out.NextOffset = text[:end], q.Offset+int64(end)
	}
	return out, nil
}

func spending(out *model.Inspection, a harness.Account) {
	out.Activity = activity(a.Activity)
	out.Total = totals(a.Total)
	out.Providers = groups(a.Providers)
	for _, t := range a.Turns {
		row := model.TurnSpend{Turn: int64(t.Turn), StartedMS: t.Started.UnixMilli(), ElapsedMS: t.ElapsedMS, Connection: t.Connection,
			Model: t.Model, Cause: t.Cause, How: t.How, Title: t.Title, Rewound: t.Rewound, Total: totals(t.Total)}
		for _, r := range t.Attempts {
			row.Attempts = append(row.Attempts, attempt(r))
		}
		out.Turns = append(out.Turns, row)
	}
}

func attempt(r harness.RequestSpend) model.RequestSpend {
	a := model.RequestSpend{Request: r.Request, Bytes: r.Bytes, Purpose: r.For, Status: r.Status, Retry: r.Retry}
	a.Rewound = r.Rewound
	a.Total = totals(r.Totals())
	if r.Usage != nil {
		a.PriceSource = r.Usage.PriceSource
		if a.PriceSource == "" && a.Total.Unpriced == 0 {
			a.PriceSource = "server"
		}
	}
	return a
}

func totals(t harness.Totals) model.SessionSpend {
	return model.SessionSpend{Input: t.Input, Output: t.Output, Reasoning: t.Thinking, CacheRead: t.CacheRead, CacheWrite: t.CacheWrite,
		Reported: t.Cost, Estimated: t.Estimate, Requests: int64(t.Requests), EstimatedRequests: int64(t.Estimated), Missing: int64(t.Missing), Unpriced: int64(t.Unpriced),
		ModelMS: t.ModelMS, ShellMS: t.ShellMS, MCPMS: t.MCPMS}
}

func category(kind string) string {
	switch kind {
	case "system":
		return "System prompt"
	case "tools":
		return "Tool definitions"
	case "instructions":
		return "Project instructions"
	case "skills":
		return "Skill descriptions"
	case "skill":
		return "Loaded skills"
	case "mcp":
		return "MCP descriptions"
	case "user":
		return "User messages"
	case "assistant":
		return "Assistant messages"
	case "summary":
		return "Summary"
	case "images":
		return "Images"
	case "calls":
		return "Tool calls"
	case "results":
		return "Tool results"
	default:
		return "Other notes"
	}
}

func counts(c harness.ContextReport) model.ContextUsage {
	var out model.ContextUsage
	if c.Window <= 0 {
		return out
	}
	add := func(name, kind, part string, n int64) {
		out.Categories = append(out.Categories, model.ContextCategory{Name: name, Kind: kind, Part: part, Tokens: n, Percent: float64(n) * 100 / float64(c.Window)})
	}
	for _, key := range slices.Sorted(maps.Keys(c.Categories)) {
		add(category(key), "", "", c.Categories[key])
	}
	add("Auto-compact buffer", "", model.PartBuffer, max(0, c.Window-max(c.CompactAt, c.Tokens)))
	add("Free space", "free", "", max(0, c.CompactAt-c.Tokens))
	out.AutoCompact = &model.AutoCompact{Window: c.CompactAt, Enabled: true, Auto: true, AutoWindow: c.CompactAt, Limit: c.Window}
	return out
}

// Spending groups saved sessions on demand, including CLI sessions.
func (h *Host) Spending(ctx context.Context) (model.Spending, error) {
	lib, err := h.harness()
	if err != nil {
		return model.Spending{}, err
	}
	sums, err := lib.Spending(ctx)
	if err != nil {
		return model.Spending{}, said(err)
	}
	return model.Spending{Activity: activity(sums.Activity), Total: totals(sums.Total), Folders: groups(sums.Folders), Providers: groups(sums.Providers)}, nil
}

func groups(in map[string]harness.Totals) map[string]model.SessionSpend {
	out := make(map[string]model.SessionSpend, len(in))
	for name, t := range in {
		out[name] = totals(t)
	}
	return out
}
