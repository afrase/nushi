package capped

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

// Write takes all of every write, keeps Max bytes, and says it cut.
func TestHead(t *testing.T) {
	h := Head{Max: 5}
	for _, p := range []string{"ab", "cde", "fg", ""} {
		if n, err := h.Write([]byte(p)); n != len(p) || err != nil {
			t.Fatalf("Write(%q) = %d, %v", p, n, err)
		}
	}
	if h.String() != "abcde" || string(h.Bytes()) != "abcde" || !h.Cut() {
		t.Errorf("kept %q, cut %v", h.Bytes(), h.Cut())
	}
	exact := Head{Max: 3}
	_, _ = exact.Write([]byte("abc"))
	if exact.String() != "abc" || exact.Cut() {
		t.Errorf("exactly Max: kept %q, cut %v", exact.Bytes(), exact.Cut())
	}
}

// A program that prints far past the cap runs to its end, its exit
// status read: a writer that reports a short count (Freehand's
// limitedWriter did) made exec close the pipe, so a program like this one
// died of SIGPIPE or was cut off with no error.
func TestHeadLetsAProgramFinish(t *testing.T) {
	for _, size := range []int{1<<20 + 1000, 8 << 20} {
		cmd := exec.Command(os.Args[0], "-test.run=^TestHelperProcess$")
		cmd.Env = append(os.Environ(), "CAPPED_PRINT="+strconv.Itoa(size))
		out, errs := Head{Max: 1 << 20}, Head{Max: 1 << 10}
		cmd.Stdout, cmd.Stderr = &out, &errs
		if err := cmd.Run(); err != nil {
			t.Fatalf("%d bytes: %v (%s)", size, err, errs.Bytes())
		}
		if len(out.Bytes()) != 1<<20 || !out.Cut() || !bytes.Equal(out.Bytes(), bytes.Repeat([]byte{'x'}, 1<<20)) {
			t.Errorf("%d bytes: kept %d, cut %v", size, len(out.Bytes()), out.Cut())
		}
		if !strings.Contains(errs.String(), "done\n") {
			t.Errorf("%d bytes: the program didn't finish: %q", size, errs.Bytes())
		}
	}
}

// TestHelperProcess is this test binary run by TestHeadLetsAProgramFinish
// as a program that prints much: CAPPED_PRINT bytes of x to stdout, in
// many writes, then "done" to stderr. Skipped as a test of its own.
func TestHelperProcess(t *testing.T) {
	n, err := strconv.Atoi(os.Getenv("CAPPED_PRINT"))
	if err != nil {
		t.Skip("run by TestHeadLetsAProgramFinish")
	}
	chunk := bytes.Repeat([]byte{'x'}, 32<<10)
	for n > 0 {
		k := min(n, len(chunk))
		if _, err := os.Stdout.Write(chunk[:k]); err != nil {
			t.Fatal(err)
		}
		n -= k
	}
	_, _ = fmt.Fprintln(os.Stderr, "done")
}
