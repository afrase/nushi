package assistant

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"math"
	"path"
	"strings"
)

// The count of a dream's change, kept in its record as it ends and
// counted again from the store for a record from before beta 2 (lean
// calls 3 and 13 of the beta 2 plan): lines from the diff, chat/ left
// out, and whether the dream edited a chat/ file in place.

// allLines asks the store's Changes for every changed line: the home's
// files are small text, and the count needs added and removed apart.
const allLines = math.MaxInt

// dreamCount is what a dream changed between two commits: the lines it
// added and removed in every tracked file but chat/'s, the lines those
// files held before it, and whether some chat/ file changed beyond
// Nushi's own appends.
type dreamCount struct {
	added, removed, trackedBefore int
	chatChanged                   bool
}

// countDream counts the change from before to commit. Under the home
// lock, which covers every call of the store.
func countDream(ctx context.Context, h History, before, commit string) (dreamCount, error) {
	var n dreamCount
	changes, err := h.Changes(ctx, before, commit, allLines)
	if err != nil {
		return n, fmt.Errorf("reading the consolidation's change: %w", err)
	}
	for _, c := range changes {
		if !inChat(c.Path) {
			n.added += len(c.Added)
			n.removed += len(c.Removed)
			continue
		}
		if n.chatChanged {
			continue
		}
		if n.chatChanged, err = chatEdited(ctx, h, before, commit, c.Path); err != nil {
			return n, err
		}
	}
	if n.trackedBefore, err = h.Lines(ctx, before, chatDir); err != nil {
		return n, fmt.Errorf("counting the lines before the consolidation: %w", err)
	}
	return n, nil
}

// chatEdited says the chat/ file name was changed between before and
// commit beyond an append: it held something at before that is not the
// start of what it holds at commit. Nushi only appends to a day file,
// while the dream's edits change it in place; a file that is new at
// commit is Nushi's next day file.
func chatEdited(ctx context.Context, h History, before, commit, name string) (bool, error) {
	was, ok, err := h.Show(ctx, before, name)
	if err != nil || !ok {
		return false, err
	}
	now, ok, err := h.Show(ctx, commit, name)
	if err != nil {
		return false, err
	}
	return !ok || !bytes.HasPrefix(now, was), nil
}

// inChat says the home's file name is in chat/.
func inChat(name string) bool { return strings.HasPrefix(name, chatDir+"/") }

// rulesHash is the hash of the dream rules a turn ran with, as its
// record keeps it ("sha256:<hex>"), to tell the first run after they
// changed.
func rulesHash(rules string) string {
	return fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(rules)))
}

// dayDates are the dates of the day files a turn took ("2026-12-13").
func dayDates(days []dreamDay) []string {
	out := make([]string, 0, len(days))
	for _, d := range days {
		out = append(out, strings.TrimSuffix(path.Base(d.name), ".md"))
	}
	return out
}
