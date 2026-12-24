package keychain

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/afrase/nushi/internal/procgroup"
)

// The security tool: macOS's own keychain command, which makes and reads
// Nushi's items (ADR 0172). macOS lets the program that made an item read
// it unasked, and this one stays the same program through every update of
// Nushi. The secret goes in on its stdin and comes back on its stdout,
// never as an argument, which ps shows.

// securityTool is the tool's path (a test's stand-in).
var securityTool = "/usr/bin/security"

// toolWait is how long a run may take when it has nobody to wait for.
var toolWait = 10 * time.Second

// findCommand and addCommand are the tool's commands Nushi uses.
const (
	findCommand = "find-generic-password"
	addCommand  = "add-generic-password"
)

// encoded starts a stored secret, its base64 after it: the tool prints a
// secret that isn't plain ASCII as hex, which a plain one can look like.
const encoded = "base64:"

// maxLine is the longest line `security -i` reads whole, its newline
// included: the rest of a longer one would run as another command.
const maxLine = 4095

// save stores secret in account's new item and reads it back, so that
// what isn't there is never called saved.
func (k Keychain) save(account, label string, secret []byte) error {
	at, err := k.find(k.current(), account)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	if at.locked {
		return &Error{Call: addCommand, Kind: ErrLocked}
	}
	line, err := commandLine(addCommand, "-U", "-s", k.current(), "-a", account, "-l", label,
		"-w", encoded+base64.StdEncoding.EncodeToString(secret), at.path)
	if err != nil {
		return err
	}
	defer clear(line)
	if _, err := k.run(toolWait, line, "-i"); err != nil {
		return err
	}
	got, err := k.read(account, at.path, false)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	defer clear(got)
	if err != nil || !bytes.Equal(got, secret) {
		return &Error{Call: addCommand, Msg: "macOS didn't keep what was saved"}
	}
	return nil
}

// read reads account's new item in the keychain at path. With prompt it
// waits for the user, whom the tool asks to unlock a locked keychain:
// without, the caller has seen that it isn't.
func (k Keychain) read(account, path string, prompt bool) ([]byte, error) {
	wait := toolWait
	if prompt {
		wait = 0
	}
	out, err := k.run(wait, nil, findCommand, "-s", k.current(), "-a", account, "-w", path)
	if err != nil {
		return nil, err
	}
	defer clear(out)
	text, ok := bytes.CutPrefix(bytes.TrimSuffix(out, []byte("\n")), []byte(encoded))
	if ok {
		if secret, err := base64.StdEncoding.AppendDecode(nil, text); err == nil {
			return secret, nil
		}
	}
	return nil, &Error{Call: findCommand, Msg: "the item isn't as Nushi saved it"}
}

// run runs the tool, for wait at most (0: as long as it takes), and
// returns its stdout. Its stderr is dropped: it can quote its input.
func (k Keychain) run(wait time.Duration, stdin []byte, args ...string) ([]byte, error) {
	ctx, cancel := context.Background(), context.CancelFunc(func() {})
	if wait > 0 {
		ctx, cancel = context.WithTimeout(ctx, wait)
	}
	defer cancel()
	cmd := exec.CommandContext(ctx, securityTool, args...) //nolint:gosec // macOS's own tool, no secret among its arguments
	cmd.Stdin = bytes.NewReader(stdin)
	procgroup.Bound(cmd)
	out, err := cmd.Output()
	if err == nil {
		return out, nil
	}
	clear(out)
	call := findCommand
	if stdin != nil {
		call = addCommand
	}
	var exit *exec.ExitError
	switch {
	case ctx.Err() != nil:
		return nil, &Error{Call: call, Msg: fmt.Sprintf("macOS's security tool didn't answer in %s", wait)}
	case errors.As(err, &exit) && exitStatus(exit.ExitCode()) != 0:
		return nil, k.failed(call, exitStatus(exit.ExitCode()), noScreen())
	}
	return nil, &Error{Call: call, Msg: fmt.Sprintf("running macOS's security tool: %v", err)}
}

// exitStatus is the OSStatus behind the tool's exit code, its low byte:
// 44 is -25300, no such item, and 128 is -128, a prompt the user
// dismissed. Another code (1, 2) is the tool's own, with none (0).
func exitStatus(code int) int {
	switch {
	case code == 128:
		return -128
	case code >= 30 && code <= 63: // -25314 to -25281, the keychain's own
		return code - 25344
	}
	return 0
}

// commandLine is a command as `security -i` reads it: each argument in
// double quotes, a backslash before a quote or a backslash in it.
func commandLine(args ...string) ([]byte, error) {
	var b bytes.Buffer
	for i, a := range args {
		if !utf8.ValidString(a) || strings.ContainsFunc(a, unicode.IsControl) {
			return nil, errors.New("keychain: a name with a line break or a control character can't be kept")
		}
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteByte('"')
		b.WriteString(strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(a))
		b.WriteByte('"')
	}
	b.WriteByte('\n')
	if b.Len() > maxLine {
		clear(b.Bytes())
		return nil, fmt.Errorf("keychain: too long to keep: macOS's security tool takes %d bytes, names included, and this needs %d", maxLine, b.Len())
	}
	return b.Bytes(), nil
}
