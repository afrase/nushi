package freehand

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	acp "github.com/afrase/acp-go/unstable"
)

func ask(sid acp.SessionID, text string) *acp.PromptRequest {
	return &acp.PromptRequest{SessionID: sid, Prompt: []acp.ContentBlock{{Type: "text", Text: &acp.TextContent{Text: text}}}}
}

// A failed turn says Freehand's own reason, which its ACP leaves out, and
// only that turn's.
func TestAFailedTurnSaysWhy(t *testing.T) {
	const generic = "The Freehand turn failed or reached a usage limit."
	key := "sk-" + strings.Repeat("a1", 12)
	home := t.TempDir()
	fake := newFakeFreehand(home)
	fake.failPrompt = &acp.Error{Code: acp.ErrorCodeInternalError, Message: generic}
	conn, _, sid := usageBridge(t, fake, home)
	meta := filepath.Join(home, "sessions", string(sid), ".state", "meta.json")
	for i, tc := range []struct {
		wrote map[string]any // nil: the turn wrote nothing
		want  string
	}{
		{map[string]any{"status": "error", "finish_summary": "garden.example answered HTTP 400: Request exceeds the maximum allowed size."},
			"garden.example answered HTTP 400: Request exceeds the maximum allowed size."},
		{nil, generic}, // the last turn's reason is still there
		{map[string]any{"status": "running", "finish_summary": "An older reason."}, generic},
		{map[string]any{"status": "error", "finish_summary": nil}, generic},
		{map[string]any{"status": "stopped_usage_limit", "finish_summary": "Refused " + key}, "Refused "},
		{map[string]any{"status": "error", "finish_summary": strings.Repeat("é", failedMax+1)}, strings.Repeat("é", failedMax) + "…"},
	} {
		fake.prompted = func(context.Context, acp.SessionID) {
			if tc.wrote != nil {
				writeFillFile(t, meta, tc.wrote)
			}
		}
		_, err := conn.Prompt(t.Context(), ask(sid, "Water the beds."))
		e, ok := errors.AsType[*acp.Error](err)
		if !ok || e.Code != acp.ErrorCodeInternalError || !strings.HasPrefix(e.Message, tc.want) || strings.Contains(e.Message, key) {
			t.Errorf("turn %d: %v, want %q", i, err, tc.want)
		}
	}
}
