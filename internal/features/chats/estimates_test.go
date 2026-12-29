package chats

import (
	"context"
	"encoding/json"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
)

// testPrices charges only the model in our catalog. Refresh holds until
// shutdown: neither a turn nor its price lookup can wait for the network.
type testPrices struct{}

func (testPrices) RefreshPrices(ctx context.Context) { <-ctx.Done() }

func (testPrices) Estimate(name string, input, output, read, write int64) (float64, bool) {
	return float64(input + 2*output + 3*read + 4*write), name == "ivy"
}

const ivySession = `{"sessionId":"s1","configOptions":[{"id":"model","name":"Model","category":"model","type":"select","currentValue":"ivy","options":[{"value":"ivy","name":"Ivy"}]}]}`

func TestEstimatesUseOnlyTheTurnsTokens(t *testing.T) {
	svc, agent, c, m := meteredChat(t, model.HarnessInfo{Name: "codex"}, ivySession)
	svc.UsePrices(testPrices{})
	agent.updates = []acp.SessionUpdate{{SessionUpdate: "usage_update", UsageUpdate: &acp.UsageUpdate{Used: 100, Size: 1000}}}
	turn(t, svc, c, "one")
	agent.failTurns(&acp.Error{Code: acp.ErrorCodeInternalError, Message: "Internal error", Data: json.RawMessage(`{"usage":{"totalTokens":3,"inputTokens":1,"outputTokens":2}}`)})
	turn(t, svc, c, "two")
	agent.failTurns(&acp.Error{Code: acp.ErrorCodeInternalError, Message: "No tokens"})
	turn(t, svc, c, "three")
	got := m.told()
	if len(got) != 3 || got[0].Costed || got[0].Estimate == nil || *got[0].Estimate != 300 || got[1].Estimate == nil || *got[1].Estimate != 5 || got[2].Estimate != nil {
		t.Fatalf("wrong turn estimates: %+v", got)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.usage.Estimate == nil || *c.usage.Estimate != 305 || c.usage.Cost != 0 || c.record.Last.Usage.Estimate == nil || *c.record.Last.Usage.Estimate != 305 {
		t.Errorf("wrong chat estimate: %+v", c.usage)
	}
}

func TestReportedCostWinsEvenWhenZero(t *testing.T) {
	svc, agent, c, m := meteredChat(t, model.HarnessInfo{Name: "ante", CacheInInput: true}, ivySession)
	svc.UsePrices(testPrices{})
	agent.usage = &acp.Usage{InputTokens: 30, OutputTokens: 1, CachedReadTokens: new(uint64(20))}
	for _, cost := range []float64{0, 2} {
		agent.updates = []acp.SessionUpdate{costUpdate(cost)}
		turn(t, svc, c, "priced")
	}
	agent.updates = nil
	turn(t, svc, c, "without a price")
	got := m.told()
	if len(got) != 3 || got[0].Estimate != nil || got[1].Estimate != nil || !got[0].Costed || got[1].Total != 2 ||
		got[2].Costed || got[2].Estimate == nil || *got[2].Estimate != 72 {
		t.Fatalf("wrong source or cache counted twice: %+v", got)
	}
}

func TestNoEstimateForMissingModelOrRequestPricing(t *testing.T) {
	for _, tc := range []struct {
		kind    model.HarnessInfo
		session string
	}{
		{model.HarnessInfo{Name: "guest"}, `{"sessionId":"s1"}`},
		{model.HarnessInfo{Name: "native", PricesRequests: true}, ivySession},
	} {
		svc, _, c, m := meteredChat(t, tc.kind, tc.session)
		svc.UsePrices(testPrices{})
		turn(t, svc, c, "hi")
		if got := m.told(); len(got) != 1 || got[0].Costed || got[0].Estimate != nil {
			t.Fatalf("%s: priced an unknown turn: %+v", tc.kind.Name, got)
		}
	}
}
