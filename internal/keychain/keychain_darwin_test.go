//go:build cgo

package keychain

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/testcheck"
)

// garden is the password of the tests' keychain.
const garden = "garden"

// With NUSHI_KEYCHAIN_TEST=1 the tests have a home of their own, whose
// default keychain is made here and unlocked: neither the Security
// framework nor the security tool sees the login keychain. As the child
// (below) the binary is another program, in its parent's home.
func TestMain(m *testing.M) {
	if os.Getenv("NUSHI_KEYCHAIN_CHILD") != "" {
		child()
		return
	}
	if os.Getenv("NUSHI_KEYCHAIN_TEST") == "1" {
		home, err := os.MkdirTemp("", "nushi-keychain-")
		if err != nil {
			panic(err)
		}
		defer os.RemoveAll(home) //nolint:errcheck // a temp folder
		if err := errors.Join(os.Setenv("HOME", home), os.MkdirAll(filepath.Join(home, "Library", "Keychains"), 0o700),
			os.MkdirAll(filepath.Join(home, "Library", "Preferences"), 0o700)); err != nil {
			panic(err)
		}
		path := testKeychain()
		for _, args := range [][]string{{"create-keychain", "-p", garden, path}, {"default-keychain", "-s", path}, {"set-keychain-settings", path}} {
			if out, err := exec.Command(securityTool, args...).CombinedOutput(); err != nil {
				panic(fmt.Sprintf("%s: %s %v", args[0], out, err))
			}
		}
		defer exec.Command(securityTool, "delete-keychain", path).Run() //nolint:errcheck // its folder goes too
	}
	m.Run()
}

func testKeychain() string {
	return filepath.Join(os.Getenv("HOME"), "Library", "Keychains", "nushi-test.keychain-db")
}

// child removes its own file when asked, then reads the parent's item
// without and with the prompt, and prints what it got.
func child() {
	how := os.Getenv("NUSHI_KEYCHAIN_CHILD")
	if how == "removed" {
		exe, _ := os.Executable()
		_ = os.Remove(exe)
	}
	k := Keychain{Service: os.Getenv("NUSHI_KEYCHAIN_SERVICE")}
	for _, prompt := range []bool{false, true} {
		if prompt && how != "removed" {
			break // a prompt could show
		}
		got, err := k.Get("someone", prompt)
		if err == nil {
			_, _ = fmt.Fprintln(os.Stdout, string(got))
			continue
		}
		_, _ = fmt.Fprintln(os.Stdout, kindName(err))
	}
}

// live is a service in the tests' keychain.
func live(t *testing.T) Keychain {
	t.Helper()
	if os.Getenv("NUSHI_KEYCHAIN_TEST") != "1" {
		t.Skip("NUSHI_KEYCHAIN_TEST=1 runs it against a keychain of its own")
	}
	k := Keychain{Service: "Nushi test " + t.Name()}
	if at, _ := k.find(k.Service, "no one"); filepath.Base(at.path) != filepath.Base(testKeychain()) {
		t.Fatalf("the default keychain is %q, not the test's", at.path)
	}
	t.Cleanup(func() {
		security(t, "unlock-keychain", "-p", garden, testKeychain())
		if err := k.Delete("someone"); err != nil {
			t.Error(err)
		}
	})
	return k
}

func security(t *testing.T, args ...string) string {
	t.Helper()
	out, err := exec.Command("/usr/bin/security", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("%s: %s %v", args[0], out, err)
	}
	return string(out)
}

// old makes an item as an earlier build of Nushi did, under the service
// itself: one of another build's, which this process reads only with the
// user's OK, or one of its own (ours), read unasked, on whose partition
// list is this program's hash.
func old(t *testing.T, k Keychain, secret string, ours bool) {
	t.Helper()
	item := []string{"-s", k.Service, "-a", "someone"}
	security(t, append([]string{addCommand, "-A", "-l", "Nushi: tulips", "-w", secret}, item...)...)
	if !ours {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("codesign", "-dvvv", exe).CombinedOutput()
	_, hash, ok := strings.Cut(string(out), "\nCDHash=")
	if err != nil || !ok {
		t.Fatalf("no hash: %s %v", out, err)
	}
	hash, _, _ = strings.Cut(hash, "\n")
	security(t, append([]string{"set-generic-password-partition-list", "-S", "cdhash:" + hash, "-k", garden}, item...)...)
}

// has says whether there is an item of service.
func has(t *testing.T, k Keychain, service string) bool {
	t.Helper()
	_, err := k.find(service, "someone")
	if err != nil && !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	return err == nil
}

// Another program, as each build of Nushi is to macOS, reads what this
// one saved with no prompt, whether or not its file is still there; an
// old item needs the user's OK, which one whose file is gone can't ask.
func TestAnotherProgram(t *testing.T) {
	k := live(t)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	run := func(how, want string) {
		t.Helper()
		copied := filepath.Join(t.TempDir(), "child")
		if err := os.WriteFile(copied, b, 0o700); err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command("codesign", "-s", "-", "-f", "-i", "nushi.keychain.child", copied).CombinedOutput(); err != nil {
			t.Fatalf("%s %v", out, err)
		}
		cmd := exec.Command(copied)
		cmd.Env = append(os.Environ(), "NUSHI_KEYCHAIN_CHILD="+how, "NUSHI_KEYCHAIN_SERVICE="+k.Service)
		out, err := cmd.Output()
		if err != nil || string(out) != want {
			t.Errorf("%s: %q, %v; want %q", how, out, err, want)
		}
	}
	old(t, k, "secret", false)
	run("intact", "needs ok\n")
	run("removed", "restart\nrestart\n") //nolint:dupword // once without the prompt, once with
	if err := k.Set("someone", "Nushi test", []byte("secret")); err != nil {
		t.Fatal(err)
	}
	run("intact", "secret\n")
	run("removed", "secret\nsecret\n") //nolint:dupword // as above
}

// An old item readable unasked moves on the first read, its label with
// it; one that needs an OK stays whole until there is one.
func TestOldItemMoves(t *testing.T) {
	for _, prompt := range []bool{false, true} { // the item asks nothing either way
		k := live(t)
		old(t, k, "first", true)
		for range 2 {
			if got, err := k.Get("someone", prompt); err != nil || string(got) != "first" {
				t.Fatalf("got %q, %v", got, err)
			}
			if has(t, k, k.Service) || !has(t, k, k.current()) {
				t.Fatal("the item didn't move")
			}
		}
		if out := security(t, findCommand, "-s", k.current(), "-a", "someone"); !strings.Contains(out, "Nushi: tulips") {
			t.Errorf("no label: %s", out)
		}
		if err := k.Delete("someone"); err != nil {
			t.Fatal(err)
		}
	}
	k := live(t)
	old(t, k, "second", false)
	if _, err := k.Get("someone", false); !errors.Is(err, ErrNeedsOK) {
		t.Fatalf("an item that needs an OK: %v", err)
	}
	if !has(t, k, k.Service) || has(t, k, k.current()) {
		t.Error("the item moved without an OK")
	}
	if err := k.Delete("someone"); err != nil || has(t, k, k.Service) {
		t.Errorf("an old item after Delete: %v", err)
	}
}

// A move or a save that fails leaves the old item, and a read still
// answers; a save that works takes the old item away.
func TestOldItemKept(t *testing.T) {
	k := live(t)
	old(t, k, "first", true)
	stand := func(script string) { standIn(t, script) }
	silent := `[ "$1" = -i ] || exec /usr/bin/security "$@"` // a save that fails with exit 0
	for _, script := range []string{silent, "exit 45", "exit 1"} {
		t.Run(script, func(t *testing.T) {
			stand(script)
			if got, err := k.Get("someone", false); err != nil || string(got) != "first" {
				t.Errorf("a move that fails: %q, %v", got, err)
			}
			if err := k.Set("someone", "Nushi test", []byte("second")); err == nil || errors.Is(err, ErrNotFound) {
				t.Errorf("a save that fails: %v", err)
			}
			if !has(t, k, k.Service) {
				t.Error("the old item is gone")
			}
		})
	}
	securityTool = "/usr/bin/security"
	if err := k.Set("someone", "Nushi test", []byte("second")); err != nil {
		t.Fatal(err)
	}
	if got, err := k.Get("someone", false); err != nil || string(got) != "second" || has(t, k, k.Service) {
		t.Errorf("after a save: %q, %v", got, err)
	}
}

// A locked keychain is never asked about without the prompt: the tool,
// which would show one, isn't run.
func TestLocked(t *testing.T) {
	k := live(t)
	if err := k.Set("someone", "Nushi test", []byte("secret")); err != nil {
		t.Fatal(err)
	}
	security(t, "lock-keychain", testKeychain())
	ran := filepath.Join(t.TempDir(), "ran")
	standIn(t, "touch "+ran)
	for range 2 { // the new item, then an old one's place
		if _, err := k.Get("someone", false); !errors.Is(err, ErrNeedsOK) && !errors.Is(err, ErrRestart) {
			t.Errorf("reading: %v", err)
		}
		if err := k.Set("someone", "Nushi test", []byte("other")); !errors.Is(err, ErrLocked) {
			t.Errorf("saving: %v", err)
		}
		security(t, "unlock-keychain", "-p", garden, testKeychain())
		if err := k.Delete("someone"); err != nil {
			t.Fatal(err)
		}
		old(t, k, "secret", true)
		security(t, "lock-keychain", testKeychain())
	}
	if _, err := os.Stat(ran); err == nil {
		t.Error("the tool ran on a locked keychain")
	}
	if err := k.Delete("someone"); err != nil {
		t.Errorf("deleting: %v", err)
	}
}

// A home with no keychain says so, and the tool, which would offer to make
// one, isn't run (Set and Get look first), also when the keychain's file
// went after this process used it.
func TestNoKeychain(t *testing.T) {
	k := live(t)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe)
	cmd.Env = append(os.Environ(), "NUSHI_KEYCHAIN_CHILD=intact", "NUSHI_KEYCHAIN_SERVICE="+k.Service, "HOME="+t.TempDir())
	if out, err := cmd.Output(); err != nil || string(out) != "no keychain\n" {
		t.Errorf("%q, %v", out, err)
	}

	if err := k.Set("someone", "Nushi test", []byte("secret")); err != nil {
		t.Fatal(err)
	}
	ran := filepath.Join(t.TempDir(), "ran")
	standIn(t, "touch "+ran)
	away := testKeychain() + ".away"
	testcheck.NoErr(t, os.Rename(testKeychain(), away))
	t.Cleanup(func() { testcheck.NoErr(t, os.Rename(away, testKeychain())) }) // before live's
	if err := k.Set("someone", "Nushi test", []byte("other")); !errors.Is(err, ErrNoKeychain) {
		t.Errorf("saving: %v", err)
	}
	for _, prompt := range []bool{false, true} {
		if _, err := k.Get("someone", prompt); !errors.Is(err, ErrNoKeychain) {
			t.Errorf("reading: %v", err)
		}
	}
	if _, err := os.Stat(ran); err == nil {
		t.Error("the tool ran with no keychain")
	}
}

// Names and secrets of any printable kind come back as they were.
func TestNamesAndSecrets(t *testing.T) {
	for _, service := range []string{`"quoted" \ and 'single'`, "Bäckerei é -w x"} {
		k := live(t)
		k.Service += service
		for _, secret := range []string{"", "00ff", "a\nb\x00\xff", "base64:", strings.Repeat("rye", 800)} {
			if err := k.Set(`so"me\one`, service, []byte(secret)); err != nil {
				t.Fatalf("%q: %v", secret, err)
			}
			if got, err := k.Get(`so"me\one`, false); err != nil || string(got) != secret {
				t.Errorf("%q: got %q, %v", secret, got, err)
			}
		}
		if out := security(t, findCommand, "-s", k.current(), "-l", service); out == "" {
			t.Error("no item by its label")
		}
		if err := k.Delete(`so"me\one`); err != nil {
			t.Error(err)
		}
	}
}

// The tool splits a line back into what it was made of (an unknown
// command's name is printed as read, and no keychain is touched); one it
// would cut short or read as two is refused, the secret not in the error.
func TestCommandLine(t *testing.T) {
	for _, arg := range []string{`rye "bread"`, `back\slash\`, "it's", "Bäckerei é", "  spaces  "} {
		line, err := commandLine(arg)
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("/usr/bin/security", "-i")
		cmd.Stdin = bytes.NewReader(line)
		out, _ := cmd.CombinedOutput()
		if want := `unknown command "` + arg + `"`; !strings.Contains(string(out), want) {
			t.Errorf("%q: %s", arg, out)
		}
	}
	for _, arg := range []string{"a\nb", "a\rb", "a\x00b", "a\x7fb", "\xff"} {
		if _, err := commandLine(arg); err == nil {
			t.Errorf("%q was taken", arg)
		}
	}
	longest := strings.Repeat("x", maxLine-3) // two quotes and the newline
	if line, err := commandLine(longest); err != nil || len(line) != maxLine {
		t.Errorf("the longest line: %d bytes, %v", len(line), err)
	}
	if _, err := commandLine(longest + "x"); err == nil || strings.Contains(err.Error(), "xx") {
		t.Errorf("a line too long: %v", err)
	}
}

// standIn replaces the security tool with a shell script.
func standIn(t *testing.T, script string) {
	t.Helper()
	was := securityTool
	t.Cleanup(func() { securityTool = was })
	securityTool = filepath.Join(t.TempDir(), "security")
	testcheck.NoErr(t, os.WriteFile(securityTool, []byte("#!/bin/sh\n"+script+"\n"), 0o700))
}

// What the tool's end means, with no word of its stderr in the error.
func TestRun(t *testing.T) {
	k := Keychain{Service: "Nushi test"}
	for _, c := range []struct {
		script string
		want   error
	}{
		{"exit 44", ErrNotFound},
		{"exit 36", ErrNeedsOK},
		{"exit 51", ErrNeedsOK},
		{"exit 128", ErrNeedsOK},
		{"exit 37", ErrNoKeychain},
		{"exit 1", nil},
		{"exec sleep 60", nil},
	} {
		standIn(t, "echo hunter2; echo hunter2 >&2; "+c.script)
		start := time.Now()
		_, err := k.run(2*time.Second, nil, findCommand)
		if err == nil || strings.Contains(err.Error(), "hunter2") || time.Since(start) > 30*time.Second {
			t.Errorf("%s: %v after %s", c.script, err, time.Since(start))
		}
		if c.want != nil && !errors.Is(err, c.want) && (!errors.Is(c.want, ErrNeedsOK) || !errors.Is(err, ErrRestart)) { // no screen on a CI machine
			t.Errorf("%s: %v, want %v", c.script, err, c.want)
		}
	}
}

// What a status means, to a process that can ask for the user's OK and
// to one that can't.
func TestKinds(t *testing.T) {
	for _, m := range []struct {
		why  string
		want map[int]error
	}{
		{"", map[int]error{-25300: ErrNotFound, -25308: ErrNeedsOK, -25293: ErrNeedsOK, -128: ErrNeedsOK, 100002: ErrRestart,
			-25307: ErrNoKeychain, -25294: ErrNoKeychain, -25291: ErrNoKeychain, -25299: nil}},
		{"it runs outside your login session", map[int]error{-25300: ErrNotFound, -25308: ErrRestart, -128: ErrRestart, 100002: ErrRestart}},
	} {
		for status, want := range m.want {
			if got := kind(status, m.why); !errors.Is(got, want) || (got == nil) != (want == nil) {
				t.Errorf("can't ask %q: %d: %v, want %v", m.why, status, got, want)
			}
		}
	}
}
