package assistant

import (
	"bytes"
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/afrase/nushi/internal/schedulefile"
)

// The dream (ADR 0168): a hidden turn in the home, on the chat's agent,
// that reads the day files of chat/ the last dream didn't take and
// tidies the memory files from them. The scheduler starts it
// (schedules/dream.md, or Dream now); its steps are here.

// dreamText is Nushi's text for a dream, with {days} and {rules} filled
// in (v3 7.4).
//
//go:embed dreamtext.md
var dreamText string

// maxDreamDays is the most day files one dream's turn takes, so a long
// gap doesn't make one turn read weeks of talk; the rest go in the next
// turn, at once.
const maxDreamDays = 3

// errNothingToDream is a dream started with no day file grown.
var errNothingToDream = errors.New("there was nothing to dream")

// Dream runs the dream: with today (Dream now) on today's day file too,
// up to its size now. Its day files go 3 at a time, oldest first, each
// three in a hidden turn of their own (dreamTurn), whose records share
// the run's id; the reports are joined, a blank line between. updated
// is called on each sign of life from the turn. The scheduler runs one
// dream at a time, and only once the chat has no turn running.
func (s *Service) Dream(ctx context.Context, today bool, updated func()) (string, error) {
	st := s.current()
	if !st.On || st.Chat == "" {
		return "", errors.New("the assistant is off")
	}
	// A focus chat's turn changes the list and notes the dream tidies: it
	// ends first, as the chat's own turn does (the scheduler waits for that).
	if err := s.waitQuiet(ctx); err != nil {
		return "", err
	}
	// The whole run holds Undo off: the days it picks below read offsets
	// an Undo moves.
	s.undo.mu.Lock()
	s.undo.dreaming.Store(true)
	defer func() {
		s.undo.dreaming.Store(false)
		s.undo.mu.Unlock()
	}()
	days, err := s.dreamDays(today)
	if err != nil {
		return "", fmt.Errorf("reading the day files: %w", err)
	}
	if len(days) == 0 {
		return "", errNothingToDream
	}
	run := newDreamRun(s.now())
	var reports []string
	for len(days) > 0 {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		n := min(len(days), maxDreamDays)
		report, err := s.dreamTurn(ctx, st.Chat, run, days[:n], updated)
		if err != nil {
			return "", err
		}
		if report = strings.TrimSpace(report); report != "" {
			reports = append(reports, report)
		}
		days = days[n:]
	}
	return strings.Join(reports, "\n\n"), nil
}

// dreamTurn is one turn of the dream on days: "Before dream" committed
// and the dream marked in progress, under the home lock; the hidden
// turn, without it (the chats may call back into the home); then, on a
// normal end, "Dream YYYY-MM-DD" committed, the day files' offsets
// moved, a roll marked when the dream changed the home, and the dream
// kept in dreams.json as a turn of run. A turn that fails or is stopped
// moves nothing: what it changed is committed as "Dream, interrupted"
// and kept as an interrupted turn of run, which Undo steps back with
// the rest of it; the next dream takes the same days from there.
func (s *Service) dreamTurn(ctx context.Context, chat, run string, days []dreamDay, updated func()) (string, error) {
	text, rules, err := s.dreamPrompt(days)
	if err != nil {
		return "", err
	}
	rec := dreamRecord{Run: run, Started: s.now(), Days: dayDates(days), RulesHash: rulesHash(rules)}
	if rec.Before, err = s.beginDream(ctx, rec); err != nil {
		return "", err
	}
	slog.Info("dream turn", "days", len(days))
	report, err := s.chats.RunHidden(ctx, chat, text, updated)
	if err == nil {
		err = ctx.Err() // stopped as it ended: not a dream to keep
	}
	if err != nil {
		s.dreamCut(ctx)
		return "", err
	}
	rec.Report = report
	return report, s.endDream(ctx, days, rec)
}

// newDreamRun is a dream run's id: when it started, then 4 random bytes,
// so two runs never share one, even on a clock that stands still. The
// Memory page and Undo take a run's records together by it (ADR 0168).
func newDreamRun(started time.Time) string {
	b := make([]byte, 4)
	_, _ = rand.Read(b) // never fails (crypto/rand)
	return started.UTC().Format("20060102T150405Z") + "-" + hex.EncodeToString(b)
}

// beginDream commits the home as "Before dream", taking in the user's
// own edits since the last commit, and marks the dream in progress with
// rec, its turn's record so far. It answers the commit's hash.
func (s *Service) beginDream(ctx context.Context, rec dreamRecord) (string, error) {
	s.homeMu.Lock()
	defer s.homeMu.Unlock()
	// The dream's text points at rules/todo.md: a home whose chat hasn't
	// rolled since it went missing gets it now.
	if err := s.writeRulesLocked(); err != nil {
		return "", err
	}
	h, err := s.historyLocked(ctx)
	if err != nil {
		return "", err
	}
	before, _, err := h.Commit(ctx, "Before dream")
	if err != nil {
		return "", fmt.Errorf("committing before the dream: %w", err)
	}
	rec.Before = before
	if err := s.update(func(st *state) { st.DreamInProgress, st.DreamTurn = true, &rec }); err != nil {
		return "", err
	}
	return before, nil
}

// endDream keeps a dream's turn that ended normally: its commit, its day
// files' new offsets, a roll when it changed the home, and its record,
// rec (its run, start, "Before dream" commit, days, rules and report)
// filled with the rest: the commit, the end, the offsets and the count
// of its change. A commit that fails leaves the offsets where they
// were, so the next dream takes the same days. A count that fails
// leaves the record uncounted, to be counted when it is read.
func (s *Service) endDream(ctx context.Context, days []dreamDay, rec dreamRecord) error {
	s.homeMu.Lock()
	defer s.homeMu.Unlock()
	h, err := s.historyLocked(ctx)
	if err != nil {
		return err
	}
	commit, changed, err := h.Commit(ctx, "Dream "+rec.Started.In(s.zone()).Format(time.DateOnly))
	if err != nil {
		s.dreamCutLocked(ctx)
		return fmt.Errorf("committing the dream: %w", err)
	}
	offsets := make(map[string][2]int64, len(days))
	if err := s.update(func(st *state) {
		st.DreamInProgress, st.DreamTurn = false, nil
		if st.Dreamed == nil {
			st.Dreamed = map[string]int64{}
		}
		for _, d := range days {
			st.Dreamed[d.name] = d.to
			offsets[d.name] = [2]int64{d.from, d.to}
		}
	}); err != nil {
		return err
	}
	if changed {
		s.MarkRoll("dream")
	}
	rec.Commit, rec.Ended, rec.Offsets = commit, s.now(), offsets
	s.keepDreamLocked(ctx, h, rec)
	slog.Info("dream kept", "commit", commit, "changed", changed)
	return nil
}

// keepDreamLocked counts rec's change and appends it to dreams.json. A
// count that fails leaves it uncounted, to be counted when it is read;
// a write that fails is logged: the turn ran and is committed. Under
// the home lock.
func (s *Service) keepDreamLocked(ctx context.Context, h History, rec dreamRecord) {
	if n, err := countDream(ctx, h, rec.Before, rec.Commit); err != nil {
		slog.Warn("the dream's change wasn't counted", "err", err)
	} else {
		rec.Added, rec.Removed, rec.TrackedBefore, rec.ChatChanged = n.added, n.removed, n.trackedBefore, n.chatChanged
		rec.Counted = true
	}
	if err := s.addDreamLocked(rec); err != nil {
		slog.Warn("the dream wasn't kept in dreams.json", "err", err)
	}
}

// interruptedReport is the report of a dream's turn cut short, as the
// Memory page shows it.
const interruptedReport = "Interrupted before it ended. What it changed so far is kept."

// cutTime bounds the "Dream, interrupted" commit, which runs after the
// dream's own context ended.
const cutTime = time.Minute

func init() { //nolint:gochecknoinits // adds the dream's step to Start through onStart, the seam assistant.go keeps for it
	// A dream still in progress as the daemon starts was cut short by
	// its end: what it changed so far is committed as interrupted.
	onStart = append(onStart, func(ctx context.Context, s *Service) {
		if !s.current().DreamInProgress {
			return
		}
		slog.Info("a dream was cut short by the daemon's end")
		s.homeMu.Lock()
		defer s.homeMu.Unlock()
		s.dreamCutLocked(ctx)
	})
}

// dreamCut ends a dream that didn't end normally, under the home lock.
func (s *Service) dreamCut(ctx context.Context) {
	s.homeMu.Lock()
	defer s.homeMu.Unlock()
	s.dreamCutLocked(ctx)
}

// dreamCutLocked commits what a dream that didn't end normally changed
// as "Dream, interrupted", so it is told apart from the user's edits,
// keeps a commit that changed something in dreams.json as an
// interrupted turn of its run, so the Memory page lists it and Undo
// reaches it, and ends the dream's progress; its offsets don't move.
// The commit runs past ctx's end, for at most cutTime. A commit that
// fails keeps the dream in progress, for the next start to try again.
// Under the home lock.
func (s *Service) dreamCutLocked(ctx context.Context) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cutTime)
	defer cancel()
	h, err := s.historyLocked(ctx)
	if err != nil {
		slog.Warn("the cut-short dream wasn't committed", "err", err)
		return
	}
	commit, changed, err := h.Commit(ctx, "Dream, interrupted")
	if err != nil {
		slog.Warn("the cut-short dream wasn't committed", "err", err)
		return
	}
	if turn := s.current().DreamTurn; turn != nil && changed {
		rec := *turn
		rec.Commit, rec.Ended, rec.Interrupted, rec.Report = commit, s.now(), true, interruptedReport
		s.keepDreamLocked(ctx, h, rec)
	}
	if err := s.update(func(st *state) { st.DreamInProgress, st.DreamTurn = false, nil }); err != nil {
		slog.Warn("the dream's end wasn't kept", "err", err)
	}
}

// dreamDay is a day file a dream takes: its path in the home
// ("chat/2026-12-13.md"), the bytes the last dream took (from) and its
// size when the dream was picked (to).
type dreamDay struct {
	name     string
	from, to int64
}

// dreamDays are the day files grown past what the last dream took,
// oldest first: from days before today in the service's zone, and
// today's too when today is set, each up to its size now. A file dated
// after today is left for its day.
func (s *Service) dreamDays(today bool) ([]dreamDay, error) {
	names, err := s.dayFiles(chatDir)
	if err != nil || len(names) == 0 {
		return nil, err
	}
	root, err := s.openHome()
	if err != nil {
		return nil, err
	}
	defer root.Close() //nolint:errcheck // read-only
	now := s.now().In(s.zone()).Format(time.DateOnly) + ".md"
	dreamed := s.current().Dreamed
	var days []dreamDay
	for _, name := range names {
		if name > now || name == now && !today {
			continue
		}
		file := path.Join(chatDir, name)
		info, err := root.Lstat(file)
		if errors.Is(err, fs.ErrNotExist) {
			continue // removed since it was listed
		}
		if err != nil {
			return nil, err
		}
		if from := dreamed[file]; info.Mode().IsRegular() && info.Size() > from {
			days = append(days, dreamDay{name: file, from: from, to: info.Size()})
		}
	}
	return days, nil
}

// Dreamable says there is something to dream: a day file of a past day
// grew since the last dream, or, with today, today's did. False while
// the assistant is off.
func (s *Service) Dreamable(today bool) bool {
	if !s.current().On {
		return false
	}
	days, err := s.dreamDays(today)
	if err != nil {
		slog.Warn("the assistant's day files didn't read for the dream", "err", err)
		return false
	}
	return len(days) > 0
}

// dreamPrompt is the dream's text for days: each day file, with the
// line its new part starts on for one dreamed before, and the user's
// rules from schedules/dream.md, or "(none)"; rules are those rules.
func (s *Service) dreamPrompt(days []dreamDay) (text, rules string, err error) {
	listed := make([]string, 0, len(days))
	for _, d := range days {
		if d.from == 0 {
			listed = append(listed, d.name)
			continue
		}
		line, err := s.lineAt(d.name, d.from)
		if err != nil {
			return "", "", fmt.Errorf("reading %s: %w", d.name, err)
		}
		listed = append(listed, fmt.Sprintf("%s from line %d", d.name, line))
	}
	if rules, err = s.dreamRules(); err != nil {
		return "", "", err
	}
	pick, err := s.dreamPick(s.now())
	if err != nil {
		return "", "", err
	}
	return strings.NewReplacer("{days}", strings.Join(listed, ", "), "{rules}", rules, "{pick}", pick).Replace(dreamText), rules, nil
}

// dreamPick is what the dream that runs at now is told of Today's
// three, for the day four hours on: a 03:00 dream's is the day that
// starts at 04:00, an afternoon's the day it runs in. It picks only when
// no item carries that day's today: key yet; the rule's pick (tododay.go)
// never runs during a dream, so whichever picks first wins.
func (s *Service) dreamPick(now time.Time) (string, error) {
	day := dayOf(now.Add(dayStartHour*time.Hour), s.zone())
	data, err := s.readHome(todoFile)
	if err != nil {
		return "", fmt.Errorf("reading %s: %w", todoFile, err)
	}
	if slices.ContainsFunc(todoItems(data), func(it todoItem) bool { return it.Keys.Today == day }) {
		return day + "'s three are picked: leave every today: key as it is.", nil
	}
	return "Then pick " + day + "'s three: put today: " + day + " on up to three open items, what is due or overdue " +
		"first, then what moves something forward, then what fits the calendar. Leave out items blocked on someone, snoozed or in Someday.", nil
}

// dreamRules are the user's dream rules: the task of
// schedules/dream.md, or "(none)" when it has none or is missing.
func (s *Service) dreamRules() (string, error) {
	data, err := s.readHome(path.Join(schedules, dreamFile))
	if err != nil {
		return "", fmt.Errorf("reading the dream's file: %w", err)
	}
	if data == nil {
		return "(none)", nil
	}
	f, err := schedulefile.Parse(data)
	if err != nil {
		return "", fmt.Errorf("can't read schedules/%s: %w", dreamFile, err)
	}
	if strings.TrimSpace(f.Task) == "" {
		return "(none)", nil
	}
	return f.Task, nil
}

// lineAt is the line of the home's file name that byte off falls on,
// counting from 1.
func (s *Service) lineAt(name string, off int64) (int, error) {
	root, err := s.openHome()
	if err != nil {
		return 0, err
	}
	defer root.Close() //nolint:errcheck // read-only
	f, err := root.Open(name)
	if err != nil {
		return 0, err
	}
	defer f.Close() //nolint:errcheck // read-only
	r, buf, line := io.LimitReader(f, off), make([]byte, 32<<10), 1
	for {
		n, err := r.Read(buf)
		line += bytes.Count(buf[:n], []byte{'\n'})
		if errors.Is(err, io.EOF) {
			return line, nil
		}
		if err != nil {
			return 0, err
		}
	}
}
