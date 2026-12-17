package assistant

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/afrase/nushi/internal/chattext"
	"github.com/afrase/nushi/internal/model"
)

// The chat/ day files (ADR 0168): each turn of the assistant's chat, as
// it ends, is appended to chat/YYYY-MM-DD.md, every message to the file
// of its own day, so nothing said is lost across rolls. They are written
// from the chat's items, not read back from a file, and the agent greps
// them.

// maxScan is the most items a turn's end reads back through the chat to
// find the turn: far more than a turn makes. A turn whose items aren't
// found in it is passed over.
const maxScan = 5000

// assistantWho heads the agent's messages in the day files.
const assistantWho = "Assistant"

// tag is one of Nushi's bare tags (<nushi-scheduled name="..."/>,
// <nushi-quiet/>): never written to a day file.
var tag = regexp.MustCompile(`<nushi-[a-z-]+(?:\s+[a-z]+="[^"]*")*\s*/>`)

// fromStart is Written for a chat none of whose items are in chat/ yet.
const fromStart = "<start>"

// writeTurn appends the turn that ended with st to the day files, with
// every turn before it that isn't there yet: one a crash cut short, or
// whose end came after the assistant stopped listening.
func (s *Service) writeTurn(chat string, st model.Status, ended time.Time) {
	if st.TurnLast == "" {
		return // a turn with no items has nothing
	}
	s.catchUp(chat, st.TurnFirst, st.TurnLast, ended)
}

// catchUp appends the chat's items after the last one written (Written)
// up to last ("" for its newest) to the day files, and keeps the newest
// as Written. A quiet run's items are passed over (entries). Without a
// Written found, only the turn from first is written, or nothing with no
// first. It runs on the worker alone, so two never race; it reads
// through the chats first, then writes under the home lock, never
// holding it across the read.
func (s *Service) catchUp(chat, first, last string, ended time.Time) {
	items, err := s.unwritten(chat, first, last, s.current().Written)
	if err != nil {
		slog.Warn("a turn of the assistant's chat wasn't written to chat/", "chat", chat, "err", err)
		return
	}
	if len(items) == 0 {
		return
	}
	s.homeMu.Lock()
	err = s.appendDaysLocked(items, ended)
	s.homeMu.Unlock()
	if err != nil {
		slog.Warn("a turn of the assistant's chat wasn't written to chat/", "chat", chat, "err", err)
		return
	}
	newest := lastKept(items)
	if newest == "" {
		return
	}
	if err := s.update(func(st *state) { st.Written = newest }); err != nil {
		slog.Warn("where chat/ was written to wasn't kept", "err", err)
	}
}

// lastKept is the newest of items that stays in the chat for good, the
// one Written names: a notice is passed over, since a chat may take one
// back (a failed prompt's, once it went again to a fresh session), and
// with Written gone the next turn would be written again from its first
// item. A notice after it is read again at the next turn's end and left
// out of the day files as ever. "" when items are all notices.
func lastKept(items []model.Item) string {
	for _, it := range slices.Backward(items) {
		if it.Kind != model.Notice {
			return it.ID
		}
	}
	return ""
}

// errTurnGone is a turn whose items aren't in the chat any more.
var errTurnGone = errors.New("its items are gone from the chat")

// unwritten are the chat's items after written up to last, oldest first,
// read back from the end of the chat, so a turn begun since is passed
// over. When written isn't found within maxScan, they are the turn from
// first to last alone, as before Written was kept; none with no first.
// With written fromStart (a new chat, or a new home's chat/ written
// again) the whole chat is read, however long: no item of it is in
// chat/, and a new home's chat/ was cleared for it.
func (s *Service) unwritten(chat, first, last, written string) ([]model.Item, error) {
	var items []model.Item
	started, reached, behind, firstAt, scanned := last == "", false, false, 0, 0
	_, err := s.chats.Transcript(chat, "", func(model.Item) bool { return true }, func(it model.Item) bool {
		if scanned++; scanned > maxScan && written != fromStart {
			return false
		}
		if started = started || it.ID == last; !started {
			// A later turn's; written among them, last is written already.
			behind = written != "" && it.ID == written
			return !behind
		}
		if written != "" && it.ID == written {
			reached = true
			return false
		}
		items = append(items, it)
		if it.ID == first && firstAt == 0 {
			firstAt = len(items)
		}
		return true
	})
	switch {
	case err != nil:
		return nil, err
	case behind:
		return nil, nil
	case !started:
		return nil, fmt.Errorf("%w (first %s, last %s)", errTurnGone, first, last)
	case reached, written == fromStart:
	case firstAt > 0:
		items = items[:firstAt]
	case first == "":
		return nil, nil
	default:
		return nil, fmt.Errorf("%w (first %s, last %s)", errTurnGone, first, last)
	}
	slices.Reverse(items)
	return items, nil
}

// dayEntry is one item as a day file has it.
type dayEntry struct {
	file string // its day file's path in the home
	who  string // the heading's writer
	at   string // the heading's time, HH:MM
	text string
}

// entries are the items that go into day files, as they read there:
// messages and the agent's tool calls, without bare tags, quiet or
// compaction items, each dated by when it was sent (ended for one with
// no time) in the zone of now.
func (s *Service) entries(items []model.Item, ended time.Time) []dayEntry {
	var out []dayEntry
	for _, it := range items {
		if !chattext.Readable(it) || it.Quiet || it.Compaction {
			continue
		}
		var e dayEntry
		switch it.Kind {
		case model.ToolCall:
			e.who, e.text = assistantWho, chattext.ToolLine(it)
		case model.UserMessage:
			e.who = "User"
			switch {
			case it.Scheduled != "":
				// Named as a schedule's, so one called "User" or "To do"
				// never reads as the user's words or the flow-back's.
				e.who = "Schedule " + strings.Join(strings.Fields(it.Scheduled), " ")
			case it.FromChat != nil: // another chat's agent's words, never the user's (ADR 0170)
				e.who = chattext.FromWho(*it.FromChat)
			}
			e.text = dayText(it.Text)
		default:
			e.who, e.text = assistantWho, dayText(it.Text)
		}
		if e.text == "" {
			continue
		}
		at := it.Sent
		if at.IsZero() {
			at = ended
		}
		at = at.In(s.zone())
		e.file, e.at = path.Join(chatDir, at.Format(time.DateOnly)+".md"), at.Format("15:04")
		out = append(out, e)
	}
	return out
}

// dayText is a message's text as a day file has it: without bare tags,
// and with a backslash before the # that starts a line, so no line of a
// message reads as a heading ("## 09:31 User" quoted from a mail would
// pass for a turn the user never took, in the dream's eyes and in
// Restore's).
func dayText(text string) string {
	text = strings.TrimSpace(tag.ReplaceAllString(text, ""))
	if !strings.Contains(text, "#") {
		return text
	}
	lines := strings.SplitAfter(text, "\n")
	for i, line := range lines {
		if body := strings.TrimLeft(line, " \t"); strings.HasPrefix(body, "#") {
			lines[i] = line[:len(line)-len(body)] + "\\" + body
		}
	}
	return strings.Join(lines, "")
}

// appendDaysLocked appends items to their day files: a heading of the
// time and the writer whenever the writer changes or a new file starts,
// then each message's text or tool call's line. Under the home lock.
func (s *Service) appendDaysLocked(items []model.Item, ended time.Time) error {
	var file string
	var b strings.Builder
	var who string
	flush := func() error {
		if b.Len() == 0 {
			return nil
		}
		err := s.appendHomeLocked(file, b.String())
		b.Reset()
		return err
	}
	for _, e := range s.entries(items, ended) {
		if e.file != file {
			if err := flush(); err != nil {
				return err
			}
			file, who = e.file, ""
		}
		if e.who != who || e.who != assistantWho {
			b.WriteString("## " + e.at + " " + e.who + "\n")
			who = e.who
		}
		b.WriteString(e.text + "\n\n")
	}
	return flush()
}

// appendHomeLocked appends text to the home's file name, made when
// missing. Under the home lock.
func (s *Service) appendHomeLocked(name, text string) error {
	root, err := s.openHome()
	if err != nil {
		return err
	}
	defer root.Close() //nolint:errcheck // the write's error is returned
	if err := root.MkdirAll(path.Dir(name), 0o700); err != nil {
		return err
	}
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(text); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
