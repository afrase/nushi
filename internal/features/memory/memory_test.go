package memory

import (
	"os/exec"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

type chats map[string][]model.Process

func (c chats) AgentMemory() (map[string][]model.Process, map[string]uint64) {
	return c, map[string]uint64{"inside": 321}
}

// The test is the daemon: one child is a chat's agent, the other a
// terminal.
func TestReport(t *testing.T) {
	var pids []int
	for range 2 {
		cmd := exec.Command("sleep", "5")
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
		pids = append(pids, cmd.Process.Pid)
	}
	s := New(chats{
		"c1": {{Pid: pids[0]}},
		// A command whose PID now belongs to the terminal.
		"inside": {{Pid: pids[1], Started: time.Unix(10, 0)}},
	})
	// A process just started still grows as it loads: read until the two
	// readings of the second (as the app, and as another child) agree.
	var r Report
	testcheck.Eventually(func() bool {
		var err error
		r, err = s.Report(pids[1])
		testcheck.NoErr(t, err)
		return r.App == r.Other
	})
	if len(r.Chats) != 1 || r.Transcripts["inside"] != 321 || r.Daemon == 0 || r.Chats["c1"] == 0 || r.Other == 0 || r.App != r.Other {
		t.Errorf("%+v", r)
	}
}
