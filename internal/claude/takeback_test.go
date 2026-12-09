package claude

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/afrase/claude-acp-go/claudeacp"
)

// A take-back is the Go agent's _session/takeBack for the session: taken
// back on its "takenBack", kept with its reason (and claude's detail) on
// "kept"; the call's error is the take-back's.
func TestTakeBack(t *testing.T) {
	for _, tc := range []struct {
		answer  string
		err     error
		ok      bool
		why     string
		wantErr bool
	}{
		{answer: `{"outcome":"takenBack","text":"two"}`, ok: true},
		{answer: `{"outcome":"kept","reason":"laterWork"}`, why: "laterWork"},
		{answer: `{"outcome":"kept","reason":"refused","detail":"turn_running"}`, why: "refused: turn_running"},
		{answer: `{"outcome":"something new"}`},
		{err: errors.New("Method not found"), wantErr: true},
	} {
		var sent any
		call := func(_ context.Context, method string, params, result any) error {
			if method != claudeacp.TakeBackMethod {
				t.Errorf("called %q", method)
			}
			sent = params
			if tc.err != nil {
				return tc.err
			}
			return json.Unmarshal([]byte(tc.answer), result)
		}
		ok, why, err := (Harness{}).TakeBack(t.Context(), call, "s1")
		if ok != tc.ok || why != tc.why || (err != nil) != tc.wantErr {
			t.Errorf("%s: %v %q %v", tc.answer, ok, why, err)
		}
		if sent != (claudeacp.TakeBackRequest{SessionID: "s1"}) {
			t.Errorf("sent %+v", sent)
		}
	}
}
