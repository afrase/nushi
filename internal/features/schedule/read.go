package schedule

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/schedulefile"
)

// change is one schedule file that changed since the last read.
type change struct {
	file string
	kind string // "added", "changed" or "removed"
	name string // the schedule's name, or its file's for one that doesn't read
}

// read reads schedules/ and compares it with the last read, by each
// file's hash in slots.json, so an edit made while the daemon was down
// counts too. A new, edited or removed file is committed as "Schedules
// changed". A new file, or an edit of its when or on, sets that
// schedule's notBefore to the last read, the latest time the edit can
// have been made before, later by any sleep since it (a new one's added
// at now): moving 09:00 to
// 08:00 at 08:30 doesn't fire 08:00, and a file written at 08:59:40 and
// first read at 09:00:10 still fires 09:00. An edit of the task, the
// dream's rules or the late line keeps a slot that is due (spec 6.4). No
// file watcher: a tick and each turn's end are enough at a minute's
// resolution (ADR 0168).
func (s *Service) read(ctx context.Context, now time.Time) []change {
	return s.readOwn(ctx, now, "")
}

// readOwn is read, with own the file the app itself just wrote: its edit
// is known to be now, so its notBefore is now.
func (s *Service) readOwn(ctx context.Context, now time.Time, own string) []change {
	data, err := s.home.Schedules()
	if err != nil {
		slog.Warn("schedules not read", "err", err)
		return nil
	}
	files := parseAll(data)
	mono := s.clock.Mono()
	var changes []change
	s.mu.Lock()
	for _, file := range slices.Sorted(maps.Keys(data)) {
		sum := hash(data[file])
		st, known := s.state.Schedules[file]
		if known && st.Sum == sum {
			continue
		}
		kind, key := "changed", keyOf(files[file])
		if !known {
			kind, st.Added = "added", now
		}
		if !known || st.Key != key {
			st.NotBefore = s.editedAfterLocked(now, mono)
			if file == own {
				st.NotBefore = now
			}
		}
		st.Sum, st.Key = sum, key
		s.state.Schedules[file] = st
		changes = append(changes, change{file: file, kind: kind, name: nameOf(file, files[file])})
	}
	for _, file := range slices.Sorted(maps.Keys(s.state.Schedules)) {
		if _, ok := data[file]; ok {
			continue
		}
		delete(s.state.Schedules, file)
		changes = append(changes, change{file: file, kind: "removed", name: nameOf(file, s.files[file])})
	}
	s.files, s.lastRead = files, tickMark{wall: now, mono: mono, ok: true}
	s.mu.Unlock()
	if len(changes) == 0 {
		return nil
	}
	if err := s.home.Changed(ctx); err != nil {
		slog.Warn("schedules changed, not committed", "err", err)
	}
	s.persist()
	s.publish(model.Event{SchedulesChanged: true})
	return changes
}

// editedAfterLocked is the earliest time an edit found at now, with mono
// the monotonic reading, can have been made: the last read, which saw
// the file as it was before, or Start or Turn on when no read came since;
// now when the clock was set back past it. The edit was made while the
// computer was awake, so a sleep since the read doesn't count: no earlier
// than now less the monotonic time since it.
func (s *Service) editedAfterLocked(now time.Time, mono time.Duration) time.Time {
	last := s.lastRead
	if !last.ok || last.wall.After(now) {
		return now
	}
	if awake := now.Add(-(mono - last.mono)); awake.After(last.wall) {
		return awake
	}
	return last.wall
}

// baselineLocked takes schedules/ as Turn on finds it as the last read,
// with no commit and no notice: the starter dream.md, or what changed
// while the assistant was off, is no change of a turn's (the Start
// commit holds it). Every slot before now stays unrun.
func (s *Service) baselineLocked(data map[string][]byte, now time.Time) {
	for file := range s.state.Schedules {
		if _, ok := data[file]; !ok {
			delete(s.state.Schedules, file)
		}
	}
	for file, b := range data {
		st, known := s.state.Schedules[file]
		if !known {
			st.Added = now
		}
		st.Sum, st.NotBefore = hash(b), now
		s.state.Schedules[file] = st
	}
	s.files = parseAll(data)
	for file, e := range s.files {
		st := s.state.Schedules[file]
		st.Key = keyOf(e)
		s.state.Schedules[file] = st
	}
}

// keyOf is what of a schedule decides its slots: its when and its on
// line, "" for a file that doesn't read.
func keyOf(e entry) string {
	if e.err != nil {
		return ""
	}
	return e.file.WhenText + "|" + strconv.FormatBool(e.file.On)
}

// parseAll parses each file of schedules/.
func parseAll(data map[string][]byte) map[string]entry {
	files := make(map[string]entry, len(data))
	for file, b := range data {
		f, err := schedulefile.Parse(b)
		files[file] = entry{file: f, err: err}
	}
	return files
}

// dreamName is the dream's name wherever it shows: the user reads
// "consolidation", whatever name line an older home's dream.md keeps
// (ADR 0168's note of 2026-12-21).
const dreamName = "Memory consolidation"

// nameOf is a schedule's name for a row or a notice: the dream's own
// (dreamName), else the one its file gives, or the file's own without
// ".md" when it gives none or doesn't read.
func nameOf(file string, e entry) string {
	if file == dreamFile {
		return dreamName
	}
	if e.err == nil && e.file.Name != "" {
		return e.file.Name
	}
	return strings.TrimSuffix(file, ".md")
}

// hash is a file's sum as slots.json keeps it.
func hash(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
}
