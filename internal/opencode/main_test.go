package opencode

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// OpenCode's config and data are read from OPENCODE_CONFIG_DIR and XDG's
// folders, else under the home folder: the test's, never the user's. With
// fakeEnv set, this test program is a fake opencode CLI instead (fakeCLI).
func TestMain(m *testing.M) {
	if os.Getenv(fakeEnv) != "" {
		os.Exit(fakeCLI(os.Args[1:]))
	}
	testcheck.RunInTempHome(m)
}

// The fake opencode's environment: fakeEnv names the file of its
// sessions (fakeState), fakeVersion the version it says, fakeQueues has
// its moves only queued (opencode 2.4.3 and 2.4.4), fakeFails names the
// calls that fail ("<op>" or "<op> <session>", split by commas), and
// fakeLog a file each run's arguments are added to.
const (
	fakeEnv     = "NUSHI_TEST_FAKE_OPENCODE"
	fakeVersion = "NUSHI_TEST_FAKE_OPENCODE_VERSION"
	fakeQueues  = "NUSHI_TEST_FAKE_OPENCODE_QUEUES"
	fakeFails   = "NUSHI_TEST_FAKE_OPENCODE_FAILS"
	fakeLog     = "NUSHI_TEST_FAKE_OPENCODE_LOG"
)

// fakeState is the fake opencode's sessions, by id, and how many it made.
type fakeState struct {
	Sessions map[string]fakeSession `json:"sessions"`
	Made     int                    `json:"made"`
}

// fakeSession is one of its sessions; Pending, a move it queued.
type fakeSession struct {
	Title, Directory, Pending string
}

// fakeCLI answers as opencode 2.5.1's CLI does for what a move runs:
// `--version`, and `--standalone api <op> --param sessionID=<id> [-d
// <json>]` for session.get, fork, move, update and remove, each answer
// {"data": …} on stdout, or an error's JSON on stdout and `HTTP <status>`
// on stderr with exit 1. An api call without --standalone (opencode's
// background service) fails.
func fakeCLI(args []string) int {
	if path := os.Getenv(fakeLog); path != "" {
		f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err == nil {
			_, _ = fmt.Fprintln(f, strings.Join(args, " "))
			_ = f.Close()
		}
	}
	if len(args) == 1 && args[0] == "--version" {
		_, _ = fmt.Fprintln(os.Stdout, "opencode v"+os.Getenv(fakeVersion))
		return 0
	}
	if len(args) < 5 || args[0] != "--standalone" || args[1] != "api" || args[3] != "--param" || !strings.HasPrefix(args[4], "sessionID=") {
		fmt.Fprintln(os.Stderr, "fake opencode: unexpected", args)
		return 2
	}
	op, id := args[2], strings.TrimPrefix(args[4], "sessionID=")
	var body struct{ Directory, Title string }
	if len(args) == 7 && args[5] == "-d" {
		if err := json.Unmarshal([]byte(args[6]), &body); err != nil {
			return fail(400, "InvalidRequestError", "bad body")
		}
	}
	file := os.Getenv(fakeEnv)
	var st fakeState
	if b, err := os.ReadFile(file); err == nil {
		_ = json.Unmarshal(b, &st)
	}
	s, ok := st.Sessions[id]
	switch {
	case slices.Contains(strings.Split(os.Getenv(fakeFails), ","), op) || slices.Contains(strings.Split(os.Getenv(fakeFails), ","), op+" "+id):
		return fail(500, "UnknownError", op+" failed on purpose")
	case !ok:
		return fail(404, "SessionNotFoundError", "Session not found: "+id)
	}
	answer := func(s fakeSession, id string) int {
		b, _ := json.Marshal(map[string]any{"data": map[string]any{"id": id, "title": s.Title, "location": map[string]string{"directory": s.Directory}}})
		_, _ = fmt.Fprintln(os.Stdout, string(b))
		return 0
	}
	save := func() {
		b, _ := json.Marshal(st)
		_ = os.WriteFile(file, b, 0o600)
	}
	switch op {
	case "session.get":
		return answer(s, id)
	case "session.fork":
		st.Made++
		fork := fmt.Sprintf("ses_fork%d", st.Made)
		st.Sessions[fork] = fakeSession{Title: s.Title + " (fork #1)", Directory: s.Directory}
		save()
		return answer(st.Sessions[fork], fork)
	case "session.move":
		if _, err := os.Stat(body.Directory); err != nil {
			return fail(400, "InvalidRequestError", "Directory does not exist: "+body.Directory)
		}
		if os.Getenv(fakeQueues) != "" {
			s.Pending = body.Directory
		} else {
			s.Directory = body.Directory
		}
	case "session.update":
		s.Title = body.Title
	case "session.remove":
		delete(st.Sessions, id)
		save()
		return 0
	default:
		return fail(404, "NotFound", "no "+op)
	}
	st.Sessions[id] = s
	save()
	return 0
}

// fail answers as opencode's CLI does an HTTP error.
func fail(status int, tag, message string) int {
	b, _ := json.Marshal(map[string]string{"_tag": tag, "message": message})
	_, _ = fmt.Fprintln(os.Stdout, string(b))
	fmt.Fprintf(os.Stderr, "HTTP %d\n", status)
	return 1
}
