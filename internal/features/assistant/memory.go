package assistant

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/afrase/nushi/internal/model"
)

// The dream runs as the Memory page reads them (spec 7.5, 7.6, 10.5):
// dreams.json's records taken together by run (lean call 13), each run's
// counts and warnings, the newest run's lines, and the run the next
// Undo steps back.

// Files' limits for the newest run: at most runLines diff lines over all
// its files, each cut to lineBytes.
const (
	runLines  = 200
	lineBytes = 400
)

// runOf is the run a record belongs to: its Run, or for a record from
// before runs were kept, which is a run of its own, its commit.
func runOf(rec dreamRecord) string {
	if rec.Run != "" {
		return rec.Run
	}
	return rec.Commit
}

// groupRuns takes dreams.json's records, oldest first, together by run,
// in the order each run's first record comes.
func groupRuns(recs []dreamRecord) [][]dreamRecord {
	var runs [][]dreamRecord
	at := map[string]int{}
	for _, rec := range recs {
		id := runOf(rec)
		if i, ok := at[id]; ok {
			runs[i] = append(runs[i], rec)
			continue
		}
		at[id] = len(runs)
		runs = append(runs, []dreamRecord{rec})
	}
	return runs
}

// Dreams are the dream runs, newest first, and the run the next Undo
// steps back: the newest one not undone that changed something outside
// chat/. A run's counts are its turns' summed, or counted from the store
// over the whole run when a turn's record has none (a dream from before
// beta 2); that count is not written back. Files are filled for the
// newest run only.
func (s *Service) Dreams(ctx context.Context) (model.Dreams, error) {
	s.homeMu.Lock()
	defer s.homeMu.Unlock()
	recs, err := readDreams(s.path(dreamsFile))
	if err != nil || len(recs) == 0 {
		return model.Dreams{}, err
	}
	runs := groupRuns(recs)
	list := make([]model.Dream, 0, len(runs))
	prevRules := ""
	for _, run := range runs {
		d, err := s.dreamOfLocked(ctx, run)
		if err != nil {
			return model.Dreams{}, err
		}
		rules := run[0].RulesHash
		d.NewRules = rules != "" && prevRules != "" && rules != prevRules
		prevRules = rules
		list = append(list, d)
	}
	slices.Reverse(list)
	if list[0].Files, err = s.dreamFilesLocked(ctx, list[0].Before, list[0].Commit); err != nil {
		slog.Warn("the last dream's lines didn't read", "err", err) // its counts still show
	}
	out := model.Dreams{List: list}
	for _, d := range list {
		if d.Undone.IsZero() && d.Added+d.Removed > 0 {
			out.Next = d.Run
			break
		}
	}
	return out, nil
}

// dreamOfLocked is one run, from its records, oldest first. Under the
// home lock.
func (s *Service) dreamOfLocked(ctx context.Context, run []dreamRecord) (model.Dream, error) {
	first, last := run[0], run[len(run)-1]
	d := model.Dream{Run: runOf(first), Commit: last.Commit, Before: first.Before, Started: first.Started, Ended: last.Ended,
		TrackedBefore: first.TrackedBefore}
	var reports []string
	counted := true
	for _, rec := range run {
		if r := strings.TrimSpace(rec.Report); r != "" {
			reports = append(reports, r)
		}
		d.Days = append(d.Days, rec.Days...)
		d.Added += rec.Added
		d.Removed += rec.Removed
		d.ChatChanged = d.ChatChanged || rec.ChatChanged
		counted = counted && rec.Counted
		if d.Undone.IsZero() {
			d.Undone = rec.Undone
		}
		if d.Restored == "" {
			d.Restored = rec.Restored
		}
		d.NoUndo = d.NoUndo || rec.NoUndo
	}
	d.Report = strings.Join(reports, "\n\n")
	restored := chatRestored(run) // what it changed in chat/ is back
	d.ChatChanged = d.ChatChanged && !restored
	if counted {
		return d, nil
	}
	h, err := s.historyLocked(ctx)
	if err != nil {
		return model.Dream{}, err
	}
	n, err := countDream(ctx, h, d.Before, d.Commit)
	if err != nil {
		// Its commits may be gone from a store made again: shown uncounted.
		slog.Warn("a dream from before its count was kept didn't count", "run", d.Run, "err", err)
		d.Added, d.Removed, d.TrackedBefore, d.ChatChanged = 0, 0, 0, false
		return d, nil
	}
	d.Added, d.Removed, d.TrackedBefore, d.ChatChanged = n.added, n.removed, n.trackedBefore, n.chatChanged && !restored
	return d, nil
}

// dreamFilesLocked are the files a run changed between before and
// commit, chat/ left out, with at most runLines of their lines in all,
// each cut to lineBytes; each file's More counts the lines it left out.
// Under the home lock.
func (s *Service) dreamFilesLocked(ctx context.Context, before, commit string) ([]model.DreamFile, error) {
	h, err := s.historyLocked(ctx)
	if err != nil {
		return nil, err
	}
	changes, err := h.Changes(ctx, before, commit, runLines)
	if err != nil {
		return nil, err
	}
	var files []model.DreamFile
	left := runLines
	for _, c := range changes {
		if inChat(c.Path) {
			continue
		}
		f := model.DreamFile{Path: c.Path, More: c.More}
		f.Added, left, f.More = takeLines(c.Added, left, f.More)
		f.Removed, left, f.More = takeLines(c.Removed, left, f.More)
		files = append(files, f)
	}
	return files, nil
}

// takeLines takes at most left of lines, each cut to lineBytes, and
// counts the rest into more.
func takeLines(lines []string, left, more int) (taken []string, stillLeft, moreNow int) {
	n := min(len(lines), left)
	for _, l := range lines[:n] {
		taken = append(taken, cutLine(l))
	}
	return taken, left - n, more + len(lines) - n
}

// cutLine is line cut to at most lineBytes, never inside a character.
func cutLine(line string) string {
	if len(line) <= lineBytes {
		return line
	}
	end := lineBytes
	for end > 0 && !utf8.RuneStart(line[end]) {
		end--
	}
	return line[:end]
}
