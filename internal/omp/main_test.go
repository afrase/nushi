package omp

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/afrase/nushi/internal/acptest"
	"github.com/afrase/nushi/internal/testcheck"
)

// omp's sessions are read from its agent folder (PI_CODING_AGENT_DIR,
// else ~/.omp/agent): the test's, never the user's. With fakeOmpEnv set,
// this test program is a fake one-shot omp instead (fakeOmp).
func TestMain(m *testing.M) {
	if os.Getenv(fakeOmpEnv) != "" {
		os.Exit(fakeOmp())
	}
	testcheck.RunInTempHome(m)
}

// The fake one-shot omp's environment: fakeOmpEnv names the folder its
// copies go in, fakeOmpRan a file it writes its folder and arguments
// to, fakeOmpCwd a folder its copy's header names in place of its own,
// and fakeOmpEnds has it end before it answers.
const (
	fakeOmpEnv  = "NUSHI_TEST_FAKE_OMP"
	fakeOmpRan  = "NUSHI_TEST_FAKE_OMP_RAN"
	fakeOmpCwd  = "NUSHI_TEST_FAKE_OMP_CWD"
	fakeOmpEnds = "NUSHI_TEST_FAKE_OMP_ENDS"
)

// ran is what the fake one-shot omp was started with.
type ran struct {
	Dir  string
	Args []string
}

// fakeOmp is acptest's one-shot omp, in this process's folder.
func fakeOmp() int {
	dir, _ := os.Getwd()
	args := os.Args[1:]
	if path := os.Getenv(fakeOmpRan); path != "" {
		b, _ := json.Marshal(ran{Dir: dir, Args: args})
		_ = os.WriteFile(path, b, 0o600)
	}
	f := acptest.OmpFork{Sessions: os.Getenv(fakeOmpEnv), Ends: os.Getenv(fakeOmpEnds) != ""}
	if cwd := os.Getenv(fakeOmpCwd); cwd != "" {
		f.Spell = func(string) string { return cwd }
	}
	return f.Serve(dir, args, os.Stdin, os.Stdout)
}
