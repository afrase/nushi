//go:build unix

package deshi

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	acp "github.com/afrase/acp-go/unstable"
	harness "github.com/afrase/deshi"

	"github.com/afrase/nushi/internal/model"
)

// causeCompact is the cause of a turn that only makes the chat shorter.
const causeCompact = "compact"

// Compact makes a chat shorter, in a turn of its own: the model writes a
// summary, which hint says what to keep in, or with plain it isn't asked
// (chats' Compacter).
func (a *Agent) Compact(ctx context.Context, id acp.SessionID, hint string, plain bool) (func(context.Context) (*acp.PromptResponse, error), error) {
	s, err := a.session(id)
	if err != nil {
		return nil, err
	}
	if !plain && s.chat.Options().Model == "" {
		return nil, errNoModel
	}
	start := func() error { return s.chat.Compact(ctx, hint, plain) }
	w, err := s.begin("", nil, start)
	if errors.Is(err, harness.ErrRunning) {
		return answered(func(ctx context.Context) (ending, error) { return s.beginNext(ctx, start) }), nil
	}
	if err != nil {
		return nil, said(err)
	}
	return answered(w.wait), nil
}

// nextLook is how often a turn that has to wait for one of deshi's own looks
// whether that is over.
const nextLook = 250 * time.Millisecond

// beginNext begins a turn with start once the one that deshi began by itself
// is over, and waits for its end. A Stop meanwhile ends that one, and this
// doesn't begin.
func (s *session) beginNext(ctx context.Context, start func() error) (ending, error) {
	for {
		waits := s.expect("", true)
		select {
		case <-time.After(nextLook):
		case e := <-waits.end: // the chat was closed
			return e, acp.ErrClosed
		case <-ctx.Done():
			s.forget(waits)
			return ending{}, ctx.Err()
		}
		switch w, err := s.begin("", waits, start); {
		case err == nil:
			return w.wait(ctx)
		case !errors.Is(err, harness.ErrRunning):
			return ending{}, unsentError{said(err)}
		}
	}
}

// notice shows a notice of the agent's own history.
func (v *view) notice(id, status, title, text string) {
	v.tell(model.NoticeTold{Item: model.Item{ID: id, Kind: model.Notice, Status: status, Title: title, Text: text}})
}

// sums takes the start of a request: whether it is for a summary of the
// chat. Such a one says no message, only that it is under way.
func (v *view) sums(yes bool) {
	v.summing, v.summed = "", yes
	if yes {
		v.summing = v.id("k", v.request)
		v.notice(v.summing, model.NoticeCompacting, "", "Summing up the chat")
	}
}

// compacted takes the end of a compaction: a line that says how much
// shorter the chat is now, with the summary.
func (v *view) compacted(n int64, b harness.Compacted) {
	v.waited(false) // for a request, which isn't tried again
	if b.Request != 0 {
		n = b.Request // the notice that it was under way
	}
	v.summing, v.summed = "", false
	title, text := "Compacted here", b.Summary
	if b.How == "plain" {
		title, text = "Compacted here without the model", withoutSummary
	}
	title += fmt.Sprintf(", %s to %s tokens", grouped(b.Before), grouped(b.After))
	v.notice(v.id("k", n), model.NoticeSummary, title, text)
	v.tellLines()
	v.count(b.Usage)
	v.meter(b.After)
}

// withoutSummary stands in place of a summary that no model wrote.
const withoutSummary = "No summary was written. The agent goes on from your latest messages and can look up the rest in its log of the chat."

// grouped is n with a comma after each thousand.
func grouped(n int64) string {
	s := strconv.FormatInt(max(n, 0), 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// shrunk says what was taken out of what the model is sent.
func shrunk(b harness.Shrunk) string {
	var out []string
	if b.New { // what tools just gave
		out = append(out, plural(b.Images, "new image"))
	} else if b.Images > 0 {
		out = append(out, plural(b.Images, "older image"))
	}
	if b.Outputs > 0 {
		out = append(out, plural(b.Outputs, "older output"))
	}
	if b.Why == harness.ShrinkByModel {
		return "The model omitted " + strings.Join(out, " and ") + " from future requests. Nothing was deleted."
	}
	if len(out) == 0 { // then the library left out nothing but this, maybe on a guess
		return "The request only went through without the model's earlier thinking. The chat goes on without it."
	}
	return fmt.Sprintf("The server refused the request (%s). Took %s out of what the agent sees, %s to %s", b.Why, strings.Join(out, " and "), megabytes(b.Before), megabytes(b.After))
}

func plural(n int, what string) string {
	if n != 1 {
		what += "s"
	}
	return fmt.Sprintf("%d %s", n, what)
}

func megabytes(n int64) string {
	if n < 1<<20 {
		return grouped(max(n>>10, 1)) + " KB"
	}
	return grouped(n>>20) + " MB"
}

// tooLong says whether the last turn's failure may be the chat's length, so
// that making it shorter without the model may help: the model was to make it
// shorter, or the server refused what it was sent.
func (v *view) tooLong() bool {
	if v.how != "failed" || v.why == nil {
		return false
	}
	switch v.why.Kind {
	case harness.KindTooBig:
		return true
	case harness.KindRefused:
		return !refusedAPI(v.why)
	case harness.KindNotWritten: // nor would a shorter one be
		return false
	default:
		return v.compact || v.summed
	}
}
