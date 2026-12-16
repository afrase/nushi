// Package schedulefile reads and writes the assistant's schedule files
// (schedules/<name>.md in its home): a header of name, when, on, an
// optional late and an optional once a day, a "---" line, then the task
// sent at each run. dream.md is one too, whose
// task is the user's dream rules and may be empty. The when's grammar
// is ParseWhen's, and its slots are When's Latest and Next. It is plain code over
// bytes and the times it is given: no files, no clock. Reading the folder,
// deciding what is due and firing runs are internal/features/schedule's.
package schedulefile

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// File is one schedule file.
type File struct {
	// Name is shown in the app and in each run's label.
	Name string
	// WhenText is the when line as written, which Bytes writes back.
	WhenText string
	// When is WhenText, read.
	When When
	// On says whether the schedule runs.
	On bool
	// Late says a slot that could not run on time runs once at the first
	// chance after it ("late: run"), rather than being missed ("late:
	// skip", or no late line).
	Late bool
	// OnceADay says a slot is skipped when the schedule already ran that
	// day ("once a day: true"); false for "once a day: false" or no line.
	OnceADay bool
	// Task is the text after the "---" line, without blank lines around
	// it: what each run sends, or the dream's rules.
	Task string
}

// Parse reads a schedule file. Its error is one plain sentence the app
// shows on the schedule's row, after "Can't read schedules/<file>: ".
// Header lines may be in any order with blank lines between them; a "---"
// line before them is passed over, since a file written as front matter
// is easy to mistake for this format.
func Parse(data []byte) (File, error) {
	text := strings.TrimPrefix(string(data), "\ufeff")
	var f File
	var hasName, hasWhen, hasOn, hasLate, hasOnce, started bool
	for {
		line, rest, more := strings.Cut(text, "\n")
		text = rest
		line = strings.TrimSpace(line)
		switch {
		case line == "---" && !started:
			started = true
			continue
		case line == "---":
			f.Task = cleanTask(text)
			return f, checkHeader(hasName, hasWhen, hasOn)
		case line == "":
			if !more {
				return File{}, ReadError("There is no '---' line between the header and the task.")
			}
			continue
		}
		// The first header line ends the room for a front matter "---".
		started = true
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			return File{}, ReadError(quote(line) + " is not a header line like name: Morning prep.")
		}
		key, value = strings.ToLower(strings.TrimSpace(key)), strings.TrimSpace(value)
		var seen *bool
		switch key {
		case "name":
			if value == "" {
				return File{}, ReadError("The name is empty.")
			}
			f.Name, seen = value, &hasName
		case "when":
			when, err := ParseWhen(value)
			if err != nil {
				return File{}, err
			}
			f.WhenText, f.When, seen = value, when, &hasWhen
		case "on":
			on, err := parseBool(key, value)
			if err != nil {
				return File{}, err
			}
			f.On, seen = on, &hasOn
		case "late":
			late, err := parseLate(value)
			if err != nil {
				return File{}, err
			}
			f.Late, seen = late, &hasLate
		case "once a day":
			once, err := parseBool(key, value)
			if err != nil {
				return File{}, err
			}
			f.OnceADay, seen = once, &hasOnce
		default:
			return File{}, ReadError(quote(key) + " is not a header Nushi knows; use name, when, on, late and once a day.")
		}
		if *seen {
			return File{}, ReadError(quote(key) + " is given twice.")
		}
		*seen = true
		if !more {
			return File{}, ReadError("There is no '---' line between the header and the task.")
		}
	}
}

// ReadError says why a schedule file or a when can't be read, as one
// plain sentence the app shows as it is. A type of its own, since Go's
// errors are lower case clauses wrapped into others, and these are not.
type ReadError string

// Error is the sentence.
func (e ReadError) Error() string { return string(e) }

// checkHeader names the first header line the file lacks.
func checkHeader(hasName, hasWhen, hasOn bool) error {
	switch {
	case !hasName:
		return ReadError("There is no name line, like name: Morning prep.")
	case !hasWhen:
		return ReadError("There is no when line, like when: weekdays 09:00.")
	case !hasOn:
		return ReadError("There is no on line; write on: true or on: false.")
	}
	return nil
}

// parseBool reads the value of key's line (on, once a day): true or
// false only.
func parseBool(key, value string) (bool, error) {
	switch value {
	case "true":
		return true, nil
	case "false":
		return false, nil
	}
	return false, ReadError(fmt.Sprintf("%s must be true or false, not %s.", key, quote(value)))
}

// parseLate reads the late line's value: run or skip only.
func parseLate(value string) (bool, error) {
	switch value {
	case "run":
		return true, nil
	case "skip":
		return false, nil
	}
	return false, ReadError(fmt.Sprintf("late must be run or skip, not %s.", quote(value)))
}

// Bytes is the file's text. Parse(f.Bytes()) gives back what Parse gave.
// A line break in the name or the when becomes a space, so neither can
// add a header line of its own. The late line is written only for run,
// and the once a day line only for true, so a file without them, skip
// and false being the defaults, comes back the same.
func (f File) Bytes() []byte {
	var b strings.Builder
	b.WriteString("name: " + oneLine(f.Name) + "\n")
	b.WriteString("when: " + oneLine(f.WhenText) + "\n")
	b.WriteString("on: " + strconv.FormatBool(f.On) + "\n")
	if f.Late {
		b.WriteString("late: run\n")
	}
	if f.OnceADay {
		b.WriteString("once a day: true\n")
	}
	b.WriteString("---\n")
	if task := cleanTask(f.Task); task != "" {
		b.WriteString(task + "\n")
	}
	return []byte(b.String())
}

// cleanTask drops the blank lines before and the space after the task,
// keeping the first line's indent.
func cleanTask(s string) string {
	s = strings.TrimRight(s, " \t\r\n")
	for {
		line, rest, more := strings.Cut(s, "\n")
		if !more || strings.TrimSpace(line) != "" {
			return s
		}
		s = rest
	}
}

// oneLine is s with its line breaks as spaces, trimmed.
func oneLine(s string) string {
	return strings.TrimSpace(strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(s))
}

// quote is s in single quotes for an error, cut to 40 characters.
func quote(s string) string {
	const most = 40
	if utf8.RuneCountInString(s) > most {
		s = string([]rune(s)[:most]) + "…"
	}
	return "'" + s + "'"
}
