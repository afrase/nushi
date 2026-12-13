package assistant

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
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
	root, err := os.OpenRoot(s.homePath())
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
// rules from schedules/dream.md, or "(none)".
func (s *Service) dreamPrompt(days []dreamDay) (string, error) {
	listed := make([]string, 0, len(days))
	for _, d := range days {
		if d.from == 0 {
			listed = append(listed, d.name)
			continue
		}
		line, err := s.lineAt(d.name, d.from)
		if err != nil {
			return "", fmt.Errorf("reading %s: %w", d.name, err)
		}
		listed = append(listed, fmt.Sprintf("%s from line %d", d.name, line))
	}
	rules, err := s.dreamRules()
	if err != nil {
		return "", err
	}
	return strings.NewReplacer("{days}", strings.Join(listed, ", "), "{rules}", rules).Replace(dreamText), nil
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
	root, err := os.OpenRoot(s.homePath())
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
