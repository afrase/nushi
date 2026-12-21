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
var errNothingToDream = errors.New("there was nothing to consolidate")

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
	s.flowBackAll() // what the focus chat did is told before the dream writes
	// The whole run holds Undo off: the days it picks below read offsets
	// an Undo moves. shared starts again before dreaming is set, so a
	// turn that starts as the run does is never lost (sharedRun).
	s.undo.mu.Lock()
	s.undo.shared.Store(false)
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
	s.sawOwnTurn(s.watch.Load().busyFocus()) // its ticks are the dream's, not the focus chat's, kept or cut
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

// errEarlierDream is a dream that can't begin: an earlier one cut short
// is still in progress, its "Dream, interrupted" commit failing again.
var errEarlierDream = errors.New("an earlier consolidation cut short couldn't be committed")

// beginDream commits the home as "Before dream", taking in the user's
// own edits since the last commit, and marks the dream in progress with
// rec, its turn's record so far. It answers the commit's hash. An
// earlier dream still in progress (its cut's commit failed) is cut
// first, shared, so its change isn't taken in as the user's; one whose
// cut fails again keeps this one from beginning.
func (s *Service) beginDream(ctx context.Context, rec dreamRecord) (string, error) {
	s.homeMu.Lock()
	defer s.homeMu.Unlock()
	if s.current().DreamInProgress {
		s.dreamCutLocked(ctx, true)
		if s.current().DreamInProgress {
			return "", errEarlierDream
		}
	}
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
		return "", fmt.Errorf("committing before the consolidation: %w", err)
	}
	s.sharedIfBusy()
	rec.Before = before
	if err := s.update(func(st *state) { st.DreamInProgress, st.DreamTurn = true, &rec }); err != nil {
		return "", err
	}
	return before, nil
}

// endDream keeps a dream's turn that ended normally: its commit, its
// record, rec (its run, start, "Before dream" commit, days, rules and
// report) filled with the rest: the commit, the end, the offsets and
// the count of its change, then its day files' new offsets and a roll
// when it changed the home. A commit that fails leaves the offsets
// where they were, so the next dream takes the same days. The record
// goes in before the offsets move, so a dream that moved them can
// always be undone: one that can't be kept ends the dream with the
// offsets where they were, and a crash between the two leaves it in
// progress, for the next start to cut (changing nothing). A count that
// fails leaves the record uncounted, to be counted when it is read.
func (s *Service) endDream(ctx context.Context, days []dreamDay, rec dreamRecord) error {
	s.homeMu.Lock()
	defer s.homeMu.Unlock()
	h, err := s.historyLocked(ctx)
	if err != nil {
		return err
	}
	commit, changed, err := h.Commit(ctx, "Dream "+rec.Started.In(s.zone()).Format(time.DateOnly))
	if err != nil {
		s.dreamCutLocked(ctx, s.undo.shared.Load())
		return fmt.Errorf("committing the consolidation: %w", err)
	}
	offsets := make(map[string][2]int64, len(days))
	for _, d := range days {
		offsets[d.name] = [2]int64{d.from, d.to}
	}
	rec.Commit, rec.Ended, rec.Offsets, rec.Shared = commit, s.now(), offsets, s.undo.shared.Load()
	if err := s.keepDreamLocked(ctx, h, rec); err != nil {
		if uerr := s.update(func(st *state) { st.DreamInProgress, st.DreamTurn = false, nil }); uerr != nil {
			slog.Warn("the dream's end wasn't kept", "err", uerr)
		}
		return fmt.Errorf("keeping the consolidation: %w", err)
	}
	if err := s.update(func(st *state) {
		st.DreamInProgress, st.DreamTurn = false, nil
		if st.Dreamed == nil {
			st.Dreamed = map[string]int64{}
		}
		for _, d := range days {
			st.Dreamed[d.name] = d.to
		}
	}); err != nil {
		return err
	}
	if changed {
		s.MarkRoll("dream")
	}
	slog.Info("dream kept", "commit", commit, "changed", changed)
	return nil
}

// keepDreamLocked counts rec's change and appends it to dreams.json. A
// count that fails leaves it uncounted, to be counted when it is read.
// Under the home lock.
func (s *Service) keepDreamLocked(ctx context.Context, h History, rec dreamRecord) error {
	if n, err := countDream(ctx, h, rec.Before, rec.Commit); err != nil {
		slog.Warn("the dream's change wasn't counted", "err", err)
	} else {
		rec.Added, rec.Removed, rec.TrackedBefore, rec.ChatChanged = n.added, n.removed, n.trackedBefore, n.chatChanged
		rec.Counted = true
	}
	return s.addDreamLocked(rec)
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

// Quiet says the chat and its focus chat run no turn, as their events
// show it: what Dream waits for before it starts (waitQuiet).
func (s *Service) Quiet() bool {
	w := s.watch.Load()
	return !w.busy && !w.focusBusy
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
	return strings.NewReplacer("{days}", strings.Join(listed, ", "), "{rules}", rules).Replace(dreamText), rules, nil
}

// dreamRules are the user's dream rules: the task of
// schedules/dream.md, or "(none)" when it has none or is missing.
func (s *Service) dreamRules() (string, error) {
	data, err := s.readHome(path.Join(schedules, dreamFile))
	if err != nil {
		return "", fmt.Errorf("reading schedules/dream.md: %w", err)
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
