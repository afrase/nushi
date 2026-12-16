package schedulefile

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	tests := []struct {
		name, file string
		want       File
	}{
		{"a prompt schedule", "morning-prep.md", File{
			Name: "Morning prep", WhenText: "weekdays sometime 08:00-10:00", On: true,
			When: When{Kind: KindSometime, Days: Weekdays, From: 8 * 60, To: 10 * 60},
			Task: "Look over today's calendar and the open items in TODO.md.\nOffer to prep me for what's coming up.\nStay quiet when there is nothing to prep.",
		}},
		{"the dream with no rules", "dream.md", File{
			Name: "Dream", WhenText: "daily 03:00", When: When{Kind: KindAt, Days: Daily, From: 3 * 60}, On: true,
		}},
		{"CRLF line ends", "crlf.md", File{
			Name: "Plant watering", WhenText: "mon,thu 17:00", On: false,
			When: When{Kind: KindAt, Days: 1<<time.Monday | 1<<time.Thursday, From: 17 * 60}, Task: "Remind me to water the ferns.",
		}},
		{"a schedule that runs late", "late-run.md", File{
			Name: "Plant watering", WhenText: "daily 18:00", On: true, Late: true,
			When: When{Kind: KindAt, Days: Daily, From: 18 * 60}, Task: "Remind me to water the ferns.",
		}},
		{"a schedule that skips a late slot", "late-skip.md", File{
			Name: "Standup notes", WhenText: "weekdays 09:30", On: true,
			When: When{Kind: KindAt, Days: Weekdays, From: 9*60 + 30}, Task: "Draft my standup notes.",
		}},
		{"a schedule that runs once a day", "once-a-day.md", File{
			Name: "Bakery orders", WhenText: "weekdays 07:00", On: true, OnceADay: true,
			When: When{Kind: KindAt, Days: Weekdays, From: 7 * 60}, Task: "Sum up the bakery's orders for today.",
		}},
		{"front matter, keys out of order, blank lines", "front-matter.md", File{
			Name: "Ticket sale", WhenText: "once 2026-12-18 09:00", On: true,
			When: When{Kind: KindOnce, From: 9 * 60, Date: Date{2026, time.December, 18}},
			Task: "Remind me that the concert tickets go on sale at ten.",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("testdata", tt.file))
			if err != nil {
				t.Fatal(err)
			}
			got, err := Parse(data)
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			if got != tt.want {
				t.Errorf("Parse = %#v\nwant   %#v", got, tt.want)
			}
		})
	}
}

func TestParseKeepsTheTaskAsWritten(t *testing.T) {
	data := "name: Notes\nwhen: daily 07:30\non: true\n---\n\n  - indented first line\n\n---\nmore after a second dash line\n\n"
	got, err := Parse([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	want := "  - indented first line\n\n---\nmore after a second dash line"
	if got.Task != want {
		t.Errorf("Task = %q, want %q", got.Task, want)
	}
}

func TestParseErrors(t *testing.T) {
	long := strings.Repeat("x", 50)
	tests := []struct{ name, data, want string }{
		{"empty file", "", "There is no '---' line between the header and the task."},
		{"no dash line", "name: A\nwhen: daily 07:30\non: true\n", "There is no '---' line between the header and the task."},
		{"no dash line, no last line break", "name: A\nwhen: daily 07:30\non: true", "There is no '---' line between the header and the task."},
		{"front matter never closed", "---\nname: A\nwhen: daily 07:30\non: true\n", "There is no '---' line between the header and the task."},
		{"unknown key", "name: A\nkind: prompt\n---\n", "'kind' is not a header Nushi knows; use name, when, on, late and once a day."},
		{"late is yes", "name: A\nlate: yes\n---\n", "late must be run or skip, not 'yes'."},
		{"late is Run", "name: A\nlate: Run\n---\n", "late must be run or skip, not 'Run'."},
		{"late is empty", "name: A\nlate:\n---\n", "late must be run or skip, not ''."},
		{"late twice", "name: A\nlate: run\nlate: skip\n---\n", "'late' is given twice."},
		{"once a day is yes", "name: A\nonce a day: yes\n---\n", "once a day must be true or false, not 'yes'."},
		{"once a day is empty", "name: A\nonce a day:\n---\n", "once a day must be true or false, not ''."},
		{"once a day twice", "name: A\nonce a day: true\nOnce a day: false\n---\n", "'once a day' is given twice."},
		{"once-a-day is no key", "name: A\nonce-a-day: true\n---\n", "'once-a-day' is not a header Nushi knows; use name, when, on, late and once a day."},
		{"not a key line", "name: A\nevery morning\n---\n", "'every morning' is not a header line like name: Morning prep."},
		{"a long line is cut", long + "\n---\n", "'" + strings.Repeat("x", 40) + "…' is not a header line like name: Morning prep."},
		{"name twice", "name: A\nName: B\n---\n", "'name' is given twice."},
		{"empty name", "name:  \n---\n", "The name is empty."},
		{"empty when", "name: A\nwhen:\n---\n", "The when is empty."},
		{"on is yes", "name: A\non: yes\n---\n", "on must be true or false, not 'yes'."},
		{"on is True", "name: A\non: True\n---\n", "on must be true or false, not 'True'."},
		{"no name", "when: daily 07:30\non: true\n---\n", "There is no name line, like name: Morning prep."},
		{"no when", "name: A\non: true\n---\n", "There is no when line, like when: weekdays 09:00."},
		{"a when that doesn't read", "name: A\nwhen: daily 5am\non: true\n---\n", "'5am' is not a time like 05:00."},
		{"no on", "name: A\nwhen: daily 07:30\n---\n", "There is no on line; write on: true or on: false."},
		{"only a dash line", "---\n", "There is no '---' line between the header and the task."},
		{"two dash lines", "---\n---\n", "There is no name line, like name: Morning prep."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse([]byte(tt.data))
			if err == nil {
				t.Fatalf("Parse(%q) took it", tt.data)
			}
			if err.Error() != tt.want {
				t.Errorf("Parse(%q) = %q\nwant %q", tt.data, err, tt.want)
			}
			if _, ok := errors.AsType[ReadError](err); !ok {
				t.Errorf("Parse(%q) = %T, want a ReadError", tt.data, err)
			}
		})
	}
}

func TestBytesRoundTrips(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("testdata", "*.md"))
	if err != nil || len(files) == 0 {
		t.Fatalf("testdata: %v, %d files", err, len(files))
	}
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		f, err := Parse(data)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		again, err := Parse(f.Bytes())
		if err != nil {
			t.Fatalf("%s: Parse(Bytes): %v\n%s", path, err, f.Bytes())
		}
		if again != f {
			t.Errorf("%s: Parse(Bytes) = %#v\nwant %#v", path, again, f)
		}
	}
}

func TestBytes(t *testing.T) {
	f := File{Name: "Wrap-up", WhenText: "fri 16:00", On: false, Task: "\n\nSum up the week.\n\n"}
	want := "name: Wrap-up\nwhen: fri 16:00\non: false\n---\nSum up the week.\n"
	if got := string(f.Bytes()); got != want {
		t.Errorf("Bytes = %q, want %q", got, want)
	}
	dream := File{Name: "Dream", WhenText: "daily 03:00", On: true}
	if got := string(dream.Bytes()); got != "name: Dream\nwhen: daily 03:00\non: true\n---\n" {
		t.Errorf("Bytes of an empty task = %q", got)
	}
}

// Only late: run is written: a file with no late line, or with late:
// skip, comes back without one.
func TestBytesWritesLateOnlyToRun(t *testing.T) {
	f := File{Name: "Wrap-up", WhenText: "fri 16:00", On: true, Late: true, Task: "Sum up the week."}
	want := "name: Wrap-up\nwhen: fri 16:00\non: true\nlate: run\n---\nSum up the week.\n"
	if got := string(f.Bytes()); got != want {
		t.Errorf("Bytes = %q, want %q", got, want)
	}
	for _, data := range []string{
		"name: Wrap-up\nwhen: fri 16:00\non: true\n---\nSum up the week.\n",
		"name: Wrap-up\nwhen: fri 16:00\non: true\nlate: skip\n---\nSum up the week.\n",
	} {
		f, err := Parse([]byte(data))
		if err != nil {
			t.Fatal(err)
		}
		if got := string(f.Bytes()); got != "name: Wrap-up\nwhen: fri 16:00\non: true\n---\nSum up the week.\n" || f.Late {
			t.Errorf("Bytes of %q = %q", data, got)
		}
	}
}

// Only once a day: true is written: a file with no such line, or with
// once a day: false, comes back without one.
func TestBytesWritesOnceADayOnlyWhenTrue(t *testing.T) {
	f := File{Name: "Bakery orders", WhenText: "weekdays 07:00", On: true, Late: true, OnceADay: true, Task: "Sum up the orders."}
	want := "name: Bakery orders\nwhen: weekdays 07:00\non: true\nlate: run\nonce a day: true\n---\nSum up the orders.\n"
	if got := string(f.Bytes()); got != want {
		t.Errorf("Bytes = %q, want %q", got, want)
	}
	plain := "name: Bakery orders\nwhen: weekdays 07:00\non: true\n---\nSum up the orders.\n"
	for _, data := range []string{plain, "name: Bakery orders\nwhen: weekdays 07:00\non: true\nonce a day: false\n---\nSum up the orders.\n"} {
		f, err := Parse([]byte(data))
		if err != nil {
			t.Fatal(err)
		}
		if got := string(f.Bytes()); got != plain || f.OnceADay {
			t.Errorf("Bytes of %q = %q", data, got)
		}
	}
}

func TestBytesKeepsTheHeaderToItsLines(t *testing.T) {
	f := File{Name: "Sneaky\non: true", WhenText: "daily 07:30", On: false, Task: "Hello."}
	got, err := Parse(f.Bytes())
	if err != nil {
		t.Fatalf("Parse(Bytes): %v\n%s", err, f.Bytes())
	}
	bad := File{Name: "A", WhenText: "daily 07:30\r\non: true", On: false}
	if _, err := Parse(bad.Bytes()); err == nil || err.Error() != "'on: true' is left over after the time." {
		t.Errorf("Parse of a when with a line break = %v\n%s", err, bad.Bytes())
	}
	if got.Name != "Sneaky on: true" || got.On || got.Task != "Hello." {
		t.Errorf("Parse(Bytes) = %#v", got)
	}
}

func TestParseSkipsAByteOrderMark(t *testing.T) {
	got, err := Parse([]byte("\ufeffname: A\nwhen: daily 07:30\non: true\n---\n"))
	if err != nil || got.Name != "A" {
		t.Errorf("Parse = %#v, %v", got, err)
	}
}
