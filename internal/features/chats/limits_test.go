package chats

import (
	"reflect"
	"testing"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// What an agent says of its limits by itself is told with when its process
// started, a side chat's too: that says whose login is the latest.
func TestToldLimitsSayWhoseTheyAre(t *testing.T) {
	svc, _, c, m := meteredChat(t, testHarness{Name: "claude"}, `{"sessionId":"s1"}`)
	c.mu.Lock()
	began := c.agentBegan
	c.mu.Unlock()
	side, err := svc.Fork(t.Context(), c.id)
	testcheck.NoErr(t, err)
	meta := map[string]any{"_claude/account": "b4ker", "_claude/rateLimit": map[string]any{"status": "allowed_warning", "rateLimitType": "five_hour", "unknown": true}}
	send(c, acp.SessionUpdate{SessionUpdate: "usage_update", UsageUpdate: &acp.UsageUpdate{Used: 1, Size: 2, Meta: meta}})
	testcheck.NoErr(t, c.SessionUpdate(t.Context(), &acp.SessionNotification{SessionID: acp.SessionID(side),
		Update: acp.SessionUpdate{SessionUpdate: "session_info_update", SessionInfoUpdate: &acp.SessionInfoUpdate{Meta: meta}}}))
	want := model.LimitsReport{Agent: "claude", State: model.LimitsRead, Login: "b4ker", Since: began,
		Limits: []model.Limit{{Kind: "five_hour", Window: 5 * time.Hour, Status: "allowed_warning"}}}
	m.mu.Lock()
	defer m.mu.Unlock()
	if began.IsZero() || len(m.limits) != 2 || !reflect.DeepEqual(m.limits[0], want) || !reflect.DeepEqual(m.limits[1], want) {
		t.Errorf("told %+v, want %+v twice", m.limits, want)
	}
}
