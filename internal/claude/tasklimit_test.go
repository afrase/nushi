package claude

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
)

// A Monitor's watch has a limit only when its answer both says it isn't
// persistent and gives a timeout, and keeps it through later updates.
func TestAMonitorsLimit(t *testing.T) {
	for says, want := range map[string]time.Duration{
		`"persistent":false,"timeoutMs":300000`:   5 * time.Minute,
		`"persistent":true,"timeoutMs":300000`:    0,
		`"timeoutMs":300000`:                      0,
		`"persistent":false`:                      0,
		`"persistent":"false","timeoutMs":300000`: 0,
		`"persistent":false,"timeoutMs":"300000"`: 0,
		`"persistent":false,"timeoutMs":0`:        0,
		`"persistent":false,"timeoutMs":-1`:       0,
		`"persistent":false,"timeoutMs":1e300`:    0,
	} {
		var it model.Item
		for _, answer := range []string{`,"toolResponse":{"taskId":"bwatch42",` + says + `}`, ""} {
			var m meta
			if err := json.Unmarshal([]byte(`{"claudeCode":{"toolName":"Monitor"`+answer+`}}`), &m); err != nil {
				t.Fatal(err)
			}
			Harness{}.ToolCall(&it, m, nil)
			if it.TaskLimit != want || it.TaskID != "bwatch42" {
				t.Errorf("%s: limit %v, task %q", says, it.TaskLimit, it.TaskID)
			}
		}
	}
}
