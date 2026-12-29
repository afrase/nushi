//go:build unix

package deshi

import (
	"strings"
	"testing"
	"unicode/utf8"

	harness "github.com/afrase/deshi"

	"github.com/afrase/nushi/internal/model"
)

func TestInspectionTextPages(t *testing.T) {
	text := strings.Repeat("x", (32<<10)-1) + "🍞"
	c := harness.ContextReport{At: 6, Sections: []harness.ContextSection{{Text: text}}}
	q := model.InspectionQuery{At: 6, Section: 1}
	a, err := sectionText(c, q)
	if err != nil || !utf8.ValidString(a.Text) || a.NextOffset != int64(len(a.Text)) {
		t.Fatal("wrong first page")
	}
	q.Offset = a.NextOffset
	b, err := sectionText(c, q)
	if err != nil || b.NextOffset != 0 || a.Text+b.Text != text || b.At != q.At {
		t.Fatal("wrong last page")
	}
	q.Offset++
	if _, err := sectionText(c, q); err == nil {
		t.Fatal("split a character")
	}
	for _, bad := range []model.InspectionQuery{{At: 6, Section: 2}, {Section: 1}, {At: 6, Section: 1, Offset: -1}} {
		if _, err := sectionText(c, bad); err == nil {
			t.Fatal("accepted invalid page")
		}
	}
}

func TestInspectionCountsFailedRequests(t *testing.T) {
	var last model.UsageTold
	v := newView(func(e model.AgentEvent) {
		if m, ok := e.(model.UsageTold); ok {
			last = m
		}
	})
	v.take(harness.Event{Body: harness.TurnStarted{Turn: 1}})
	v.take(harness.Event{Body: harness.Reply{Usage: &harness.Usage{Input: 7, Cost: 0.5}}})
	v.take(harness.Event{Body: harness.TurnStarted{Turn: 2}})
	v.take(harness.Event{Body: harness.RequestVoid{Usage: &harness.Usage{Estimate: 1.25, PriceSource: "user"}}})
	if last.Used != 7 || last.TurnReported || !last.Costed || last.Cost != 0.5 || last.Estimate == nil || *last.Estimate != 1.25 || last.TurnEstimate == nil || *last.TurnEstimate != 1.25 || last.Before == nil || *last.Before != 0.5 {
		t.Fatalf("bad meter %+v", last)
	}
	v.take(harness.Event{Body: harness.Reply{Usage: &harness.Usage{Cost: 0.25}}})
	if !last.TurnReported || last.Cost != 0.75 || last.TurnEstimate == nil || *last.TurnEstimate != 1.25 {
		t.Errorf("mixed turn: %+v", last)
	}
	v.take(harness.Event{Body: harness.TurnStarted{Turn: 3}})
	v.take(harness.Event{Body: harness.Reply{Usage: &harness.Usage{PriceSource: "catalog"}}})
	if last.TurnReported || last.Estimate == nil || *last.Estimate != 1.25 || last.TurnEstimate == nil || *last.TurnEstimate != 0 {
		t.Errorf("zero estimate: %+v", last)
	}
	v.take(harness.Event{Body: harness.Reply{Usage: &harness.Usage{Free: true}}})
	if !last.TurnReported || last.Cost != 0.75 {
		t.Errorf("reported zero: %+v", last)
	}
}

func TestPricesSurviveEditingAListedModel(t *testing.T) {
	prices := &harness.Prices{Output: new(3.0)}
	c := harness.Connection{Models: map[string]harness.Said{"fern": {Prices: prices}}}
	listed := []model.ListedModel{{ID: "fern"}}
	setTyped(&c, []model.TypedModel{{ID: "fern", Window: 32000}}, listed)
	if c.Models["fern"].Prices != prices {
		t.Fatal("editing the window lost prices")
	}
	setTyped(&c, nil, listed)
	if c.Models["fern"].Prices != prices {
		t.Fatal("clearing the window lost prices")
	}
}

func TestInspectionSchemaLimit(t *testing.T) {
	schema := []byte(strings.Repeat("a", (32<<10)-1) + "🍞")
	server := harness.ServerCapability{}
	for range 34 {
		server.Tools = append(server.Tools, harness.CapabilityTool{Name: "recipe", Schema: schema})
	}
	out := capabilities(harness.CapabilityReport{Servers: []harness.ServerCapability{server}})
	tools := out.Capabilities.Servers[0].Tools
	if len(tools) != 34 || len(tools[0].Schema) != (32<<10)-1 || !utf8.ValidString(tools[0].Schema) || !tools[0].Clipped || tools[33].Schema != "" || !tools[33].Clipped {
		t.Error("expected UTF-8 schema previews with a total byte limit")
	}
}
