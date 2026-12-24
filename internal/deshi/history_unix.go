//go:build unix

package deshi

import (
	"os"

	harness "github.com/afrase/deshi"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/regularfile"
)

// collector makes the items of a history out of what a view tells.
type collector struct {
	items []model.Item
	at    map[string]int // where each is, by its id
	usage *model.UsageTold
	files map[string][]harness.InputImage // of each message with images
	end   int64                           // the event of the last turn's end
}

func (h *collector) take(e model.AgentEvent) {
	switch e := e.(type) { //nolint:gochecksumtype // a view tells no more of a history
	case model.MessagePiece:
		h.items = append(h.items, model.Item{ID: e.ID, Kind: e.Kind, Text: e.Text, Sent: e.Sent})
	case model.CallChanged:
		if i, ok := h.at[e.Item.ID]; ok {
			h.items[i] = e.Item
			return
		}
		h.at[e.Item.ID] = len(h.items)
		h.items = append(h.items, e.Item)
	case model.UsageTold:
		h.usage = &e
	}
}

// went is how a turn of deshi's own ended, as the chat takes it.
func went(e ending) *model.TurnWent {
	w := &model.TurnWent{End: model.TurnDone, Input: e.used.Input, Output: e.used.Output, CacheRead: e.used.CacheRead, CacheWrite: e.used.CacheWrite}
	switch e.how {
	case "stopped":
		w.End, w.Notice = model.TurnStopped, model.NoticeCancelled
	case "refused":
		w.Notice = model.NoticeRefusal
	case "length":
		w.Notice = model.NoticeMaxTokens
	case "interrupted":
		w.End, w.Failure, w.Notice = model.TurnFailed, interrupted, model.NoticeTurnFailed
	case "failed":
		w.End, w.Failure, w.Notice = model.TurnFailed, failure(e.why), model.NoticeTurnFailed
	}
	return w
}

// interrupted is why a turn failed whose program ended first.
const interrupted = "deshi was closed before it was done"

// endNotice is the notice of how the last turn of a history ended, for a
// chat that didn't see it end; ok is false for one that was done, or that
// runs on.
func endNotice(v *view) (it model.Item, ok bool) {
	if !v.over {
		return it, false
	}
	w := went(ending{how: v.how, why: v.why})
	text := "The turn failed: " + w.Failure
	switch {
	case v.how == "interrupted":
		text = "The turn was interrupted"
	case w.Notice != model.NoticeTurnFailed:
		text = "" // the chat has its own words for it
	}
	return model.Item{Kind: model.Notice, Status: w.Notice, Text: text}, w.Notice != ""
}

// What is read of the images of a message: the library keeps none larger
// than what Nushi sends.
const (
	maxImageFile = 8 << 20
	maxImages    = 32
)

// images reads files, which are in dir, the library's folder of the chat.
// One that can't be read is left out.
func images(dir string, files []harness.InputImage) []model.Image {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil
	}
	defer root.Close() //nolint:errcheck // it was only read
	var out []model.Image
	for _, f := range files[:min(len(files), maxImages)] {
		if data, err := regularfile.ReadIn(root, f.File, maxImageFile); err == nil {
			out = append(out, model.Image{MimeType: f.Type, Data: data})
		}
	}
	return out
}
