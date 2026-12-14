package api

import (
	"testing"

	"google.golang.org/protobuf/proto"

	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/model"
)

// The agent's auto-compact window goes out as it said it (API 174); an
// agent that said nothing leaves the field unset, so the app offers no
// row for it.
func TestContextUsageCarriesTheAutoCompactWindow(t *testing.T) {
	said := contextUsage(model.ContextUsage{AutoCompact: &model.AutoCompact{Enabled: true, Window: 300000, AutoWindow: 400000, Limit: 1000000, FixedBy: "env"}})
	want := &nushiv1.AutoCompact{Enabled: true, Window: 300000, AutoWindow: 400000, Limit: 1000000, FixedBy: "env"}
	if !proto.Equal(said.GetAutoCompact(), want) {
		t.Errorf("AutoCompact = %v, want %v", said.GetAutoCompact(), want)
	}
	auto := contextUsage(model.ContextUsage{AutoCompact: &model.AutoCompact{Enabled: true, Window: 400000, Auto: true}})
	if !auto.GetAutoCompact().GetAuto() {
		t.Errorf("the agent's own pick went as %v", auto.GetAutoCompact())
	}
	if none := contextUsage(model.ContextUsage{Markdown: "Messages: 12"}); none.AutoCompact != nil || none.Markdown != "Messages: 12" {
		t.Errorf("an answer without the window went as %v", none)
	}
}
