package freehand

import "testing"

// Only Freehand's retry line, whole and exact, is a retried mark (as
// freehand 0.1.5's acp.py sends it); the same words in any other chunk
// are the model's.
func TestNoticeReadsOnlyTheRetryLine(t *testing.T) {
	if RetryLine != "\n\n[Retrying the model request; partial output may repeat.]\n\n" {
		t.Errorf("RetryLine = %q, not freehand's", RetryLine)
	}
	if n, ok := (Harness{}).Notice(nil, RetryLine); !ok || !n.Retried || n.Warning || n.Stopped {
		t.Errorf("the retry line read as %+v, %v", n, ok)
	}
	for _, text := range []string{
		"[Retrying the model request; partial output may repeat.]",
		"\n\n[Retrying the model request; partial output may repeat.]\n",
		"Before.\n\n[Retrying the model request; partial output may repeat.]\n\n",
		RetryLine + "After.",
		"\n\n[Retrying the model request.]\n\n",
		"Retrying the model request; partial output may repeat.",
		"I'll retry the model request if partial output may repeat.",
		"",
	} {
		if n, ok := (Harness{}).Notice(map[string]any{}, text); ok {
			t.Errorf("%q read as a notice: %+v", text, n)
		}
	}
}
