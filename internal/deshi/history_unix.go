//go:build unix

package deshi

import (
	"os"
	"slices"

	harness "github.com/afrase/deshi"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/regularfile"
)

// collector makes the items of a history out of what a view tells.
type collector struct {
	items []model.Item
	at    map[string]int // where each is, by its id
	usage *model.UsageTold
	files map[string][]harness.InputImage // of each message and call with images

	view    *view
	last    int64 // the last event
	before  int   // the items of the chat that this one was forked from
	end     int   // where among the items the last turn ended
	rewound bool  // something was taken back
}

func (h *collector) take(e model.AgentEvent) {
	switch e := e.(type) { //nolint:gochecksumtype // a view tells no more of a history
	case model.MessagePiece:
		h.set(model.Item{ID: e.ID, Kind: e.Kind, Text: e.Text, Sent: e.Sent, Rewindable: e.Rewindable})
	case model.CallChanged:
		h.set(e.Item)
	case model.NoticeTold:
		h.set(e.Item)
	case model.PlanSet: // as the chat takes it live
		switch at, ok := model.PlacePlan(h.items, e.Entries); {
		case !ok:
		case at < len(h.items):
			h.items[at].Plan = e.Entries
		default:
			h.set(model.Item{ID: e.ID, Kind: model.Plan, Plan: e.Entries})
		}
	case model.RequestLost: // no summary came
		h.items = slices.DeleteFunc(h.items, func(it model.Item) bool { return slices.Contains(e.Drop, it.ID) })
	case model.UsageTold:
		e.TurnEstimate, e.TurnReported = nil, false // restore the display, not another billable turn
		h.usage = &e
	}
}

func (h *collector) set(it model.Item) {
	if i, ok := h.at[it.ID]; ok {
		h.items[i] = it
		return
	}
	h.at[it.ID] = len(h.items)
	h.items = append(h.items, it)
}

// went is how a turn of deshi's own ended, as the chat takes it.
func went(e ending) *model.TurnWent {
	w := &model.TurnWent{End: model.TurnDone, TooLong: e.long, Input: e.used.Input, Output: e.used.Output, CacheRead: e.used.CacheRead, CacheWrite: e.used.CacheWrite}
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
		w.End, w.Failure, w.Notice, w.MendedAt = model.TurnFailed, failure(e.why), model.NoticeTurnFailed, mendedAt(e.why)
	}
	return w
}

// interrupted is why a turn failed whose program ended first.
const interrupted = "Deshi was closed before it was done"

// endNotice is the notice of how the last turn of a history ended, for a
// chat that didn't see it end; ok is false for one that was done, or that
// runs on.
func endNotice(v *view) (it model.Item, ok bool) {
	if !v.over {
		return it, false
	}
	w := went(ending{how: v.how, why: v.why, long: v.tooLong()})
	text := "The turn failed: " + w.Failure
	switch {
	case v.how == "interrupted":
		text = "The turn was interrupted"
	case w.Notice != model.NoticeTurnFailed:
		text = "" // the chat has its own words for it
	}
	it = model.Item{ID: v.id("e", v.end), Kind: model.Notice, Status: w.Notice, Text: text, TooLong: w.TooLong, Options: w.MendedAt}
	return it, w.Notice != ""
}

// What is read of the images of a message or a call: the library keeps none larger
// than what Nushi sends.
const (
	maxImageFile = 8 << 20
	maxImages    = 32
)

// images reads files, which are in dir, the library's folder of the chat.
// One that can't be read is left out.
func images(dir string, files []harness.InputImage) []model.Image {
	if len(files) == 0 {
		return nil
	}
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
