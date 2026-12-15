package freehand

import "github.com/afrase/nushi/internal/model"

// RetryLine is the message chunk Freehand sends, whole, where it tries its
// model request again (its events retry and transport_fallback: ACP's
// chunks can't be taken back, so a restarted response may repeat what
// streamed of the cut one). Its session file keeps no trace of it
// (docs/facts/freehand.md).
const RetryLine = "\n\n[Retrying the model request; partial output may repeat.]\n\n"

// Notice reads Freehand's retry line as a retried mark, not the model's
// words: only that chunk, exactly; any other text, the same words in a
// sentence of the model's included, stays the model's.
func (Harness) Notice(_ model.Meta, text string) (model.AgentNotice, bool) {
	if text != RetryLine {
		return model.AgentNotice{}, false
	}
	return model.AgentNotice{Retried: true}, true
}
