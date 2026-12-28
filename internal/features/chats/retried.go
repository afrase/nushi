package chats

import (
	"cmp"
	"strconv"
	"strings"
	"time"

	"github.com/afrase/nushi/internal/model"
)

// retriedLocked marks where the agent sent its model request again
// (AgentNotice.Retried): a quiet notice, "Retried", in the line's place.
// The retries of one message are one mark that counts them ("Retried 3
// times"), where the first was: a later one, after only the agent's text
// and thinking since that mark, raises its count. What streamed before a
// retry and what streams after it are messages of their own, so the
// agent's text around it joins up without the line's blank paragraphs and
// nothing is glued to what was cut; a restarted response may repeat the
// cut one, which stays as it streamed.
func (c *chat) retriedLocked() {
	if mark := c.retriedMarkLocked(); mark != nil {
		mark.Text = retriedWords(retriedCount(mark.Text) + 1)
		c.publishLocked(*mark)
		c.retryCut = true
		return
	}
	c.retryCut = false
	c.noticeLocked(model.NoticeRetried, retriedWords(1))
}

// tryingAgain ends a waiting mark's text, after why it waits.
const tryingAgain = ", trying again"

// requestLostLocked takes back what streamed of a request that gave no
// reply. While the agent waits to send it again, the retried mark says why
// and when, for the app to count down ("Overloaded, trying again").
func (c *chat) requestLostLocked(e model.RequestLost) {
	for _, id := range e.Drop {
		c.unsendLocked(id)
	}
	if e.Again.IsZero() {
		return
	}
	mark := cmp.Or(c.waitingMarkLocked(), c.retriedMarkLocked())
	if mark == nil {
		c.retries = 0
		mark = c.itemLocked(c.addLocked(model.Item{Kind: model.Notice, Status: model.NoticeRetried}))
	} else if mark.Again.IsZero() {
		c.retries = retriedCount(mark.Text)
	}
	c.retries++
	mark.Text, mark.Again = e.Why+tryingAgain, e.Again
	c.publishLocked(*mark)
}

// requestAgainLocked ends that wait: the request went again (sent), which
// the mark counts, or the turn ended first.
func (c *chat) requestAgainLocked(sent bool) {
	mark := c.waitingMarkLocked()
	if mark == nil {
		return
	}
	if sent {
		mark.RetriedWhy = waitedFor(mark)
	} else {
		c.retries--
	}
	if c.retries == 0 {
		c.unsendLocked(mark.ID)
		return
	}
	mark.Text, mark.Again = retriedWords(c.retries), time.Time{}
	c.publishLocked(*mark)
}

// waitedFor is why a waiting mark waits, from its text.
func waitedFor(mark *model.Item) string {
	return strings.TrimSuffix(mark.Text, tryingAgain)
}

// waitingMarkLocked is the retried mark that still waits, if any, wherever
// it stands: a message sent during the wait comes after it.
func (c *chat) waitingMarkLocked() *model.Item {
	for i := len(c.items) - 1; i >= 0; i-- {
		if it := &c.items[i]; it.Kind == model.Notice && it.Status == model.NoticeRetried && !it.Again.IsZero() {
			return it
		}
	}
	return nil
}

// retriedMarkLocked is the retried mark of the message streaming now: the
// last one with only the agent's own text and thinking after it, if any.
func (c *chat) retriedMarkLocked() *model.Item {
	for i := len(c.items) - 1; i >= 0; i-- {
		it := &c.items[i]
		switch {
		case it.Parent != "":
			return nil
		case it.Kind == model.Notice && it.Status == model.NoticeRetried:
			return it
		case it.Kind != model.AgentMessage && it.Kind != model.Thought:
			return nil
		}
	}
	return nil
}

// cutLocked says a message or thought chunk with no id starts one of its
// own: a retry cut the agent's last (retriedLocked). It holds for the
// agent's next chunk only.
func (c *chat) cutLocked(kind model.ItemKind, parent string) bool {
	if !c.retryCut || kind != model.AgentMessage && kind != model.Thought || parent != "" {
		return false
	}
	c.retryCut = false
	return true
}

// retriedWords is a retried mark's text for n tries again.
func retriedWords(n int) string {
	if n <= 1 {
		return "Retried"
	}
	return "Retried " + strconv.Itoa(n) + " times"
}

// retriedCount is how many tries again a retried mark's text counts
// (retriedWords); 1 for any other text.
func retriedCount(text string) int {
	n, ok := strings.CutPrefix(text, "Retried ")
	if !ok {
		return 1
	}
	n, ok = strings.CutSuffix(n, " times")
	if k, err := strconv.Atoi(n); ok && err == nil && k > 1 {
		return k
	}
	return 1
}
