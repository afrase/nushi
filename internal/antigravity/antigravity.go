// Package antigravity knows what Google's Antigravity CLI (agy 1.5.25,
// `agy acp`) does beyond ACP: how to start it, and its quirks, as its
// Harness; the chats feature, which knows nothing of agy, takes that
// through its interfaces. What it does, as seen on a fake model (nothing
// here was run against Google's own models or an account), is in
// docs/facts/antigravity.md.
package antigravity

import (
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/agentproc"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/toolcall"
)

// Harness is agy as Nushi runs it, for the chats feature's interfaces.
// Nothing here reads agy's files.
type Harness struct{}

// Info is what Harness is. agy titles a session itself with a model call
// of its own during the first turn (NamesSessions). A question's free-text
// field is `q<N>_other`, and agy reads its text as a note after the pick,
// one choice or several ("A1: Red, <note>"). It takes no lock on a
// session (two processes loaded and prompted one), so no OneWriter; a
// moved chat isn't offered, since a fork into another folder wasn't seen.
func (Harness) Info() model.HarnessInfo {
	return model.HarnessInfo{
		Name: "antigravity", Title: "Antigravity", Resume: "agy --resume",
		NamesSessions: true,
		OtherSuffix:   "_other",
		OtherNotes:    model.NotesOnAll,
	}
}

// CLI is agy's program; Min the oldest Nushi takes, the one it was built
// against (no older agy was run).
const (
	CLI = "agy"
	Min = "1.5.25"
)

// Tested are the agy versions Nushi was run with (on a fake model).
var Tested = []string{"1.5.25"}

// NoSignIn are the sign-in methods agy offers that Nushi doesn't (ADR
// 0145): its Gemini API key ("gemini-api-key") and Agent Platform's
// Application Default Credentials ("agent-platform"). Each signs in only
// the process asked, from a key or settings in its environment: a
// sign-in process of Nushi's would succeed and the chat's own process
// would still be signed out. The two browser logins ("oauth-personal",
// "oauth-business") stay: agy opens the browser and waits on its own.
var NoSignIn = []string{"gemini-api-key", "agent-platform"}

// Also is where agy's installer puts it, ~/.local/bin (agy's own words
// check that folder is on PATH), for a login shell whose PATH hasn't it.
func Also() []string {
	home, _ := os.UserHomeDir()
	return []string{filepath.Join(home, ".local", "bin", CLI)}
}

// Version reads agy's version, `agy --version` (a bare "1.5.25"), with run
// (the agents feature's), in an environment of the PATH, your HOME and
// NoUpdate alone: asking agy what it is never starts its self-update,
// which a chat's agy has off too (Environ). "" when it says nothing like
// one.
func Version(run func(bare []string, args ...string) ([]byte, error)) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	out, err := run([]string{"HOME=" + home, NoUpdate + "=true"}, "--version")
	if err != nil {
		return ""
	}
	v, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	if strings.Count(v, ".") != 2 || strings.ContainsAny(v, " \t") {
		return ""
	}
	return v
}

// NoUpdate is the variable that keeps agy from updating itself, set in
// the environment of each agy Nushi starts unless the user's sets it.
const NoUpdate = "AGY_CLI_DISABLE_AUTO_UPDATE"

// WorkDir is the folder agy runs in, in dir (the daemon's folder): an
// empty one of Nushi's own. agy lists its process's folder as a second
// workspace of every session it opens there, and Start isn't told the
// chat's folder, so the daemon's own folder would be that workspace.
func WorkDir(dir string) string { return filepath.Join(dir, "antigravity") }

// Start starts the user's agy (r's CLI) as an ACP agent, with telemetry
// off and no self-update (NoUpdate), in WorkDir and r's environment (the
// login shell's, ADR 0048), its stderr to log. Both are per process: agy
// reads its own settings, sign-in and conversations (~/.gemini); Nushi
// never writes them.
//
// It is stopped as other agents are, its input closed: agy exits at once
// and kills a foreground command. A command it started as a daemon leads
// a process group of its own and outlives it (docs/facts/antigravity.md).
func (Harness) Start(dir string, r model.AgentRun, client acp.Client, log *slog.Logger) (*agentproc.Agent, error) {
	work := WorkDir(dir)
	if err := os.MkdirAll(work, 0o700); err != nil {
		return nil, err
	}
	cmd := exec.Command(r.CLI, "acp", "--disable-telemetry") //nolint:gosec,noctx // lives until Stop or Close, not a context; the agy found on PATH
	cmd.Dir, cmd.Env = work, Environ(r.Env)
	return agentproc.Start(cmd, client, log)
}

// Environ is env, the user's agent environment, with NoUpdate on unless
// env sets it, so a user's own value stands.
func Environ(env []string) []string {
	env = slices.Clone(env)
	for _, kv := range env {
		if k, _, _ := strings.Cut(kv, "="); k == NoUpdate {
			return env
		}
	}
	return append(env, NoUpdate+"=true")
}

// GeminiDir is agy's folder for a user whose home folder is home
// (`--gemini-dir`'s default): its config, skills and plugins.
func GeminiDir(home string) string { return filepath.Join(home, ".gemini") }

// AppDataDir is agy's CLI's own folder in GeminiDir (`--app-data-dir`'s
// default): its conversations, logs and built-in skills.
func AppDataDir(home string) string { return filepath.Join(GeminiDir(home), "antigravity-cli") }

// Gone says a session/load error means agy has no such session: ACP's
// Resource not found (-32002), "Session not found: <id>". session/resume
// answers -32603 for one, but chats reopen with session/load.
func (Harness) Gone(err error) bool {
	e, ok := errors.AsType[*acp.Error](err)
	return ok && e.Code == acp.ErrorCodeResourceNotFound && strings.HasPrefix(e.Message, "Session not found")
}

// fileTitle is how agy titles a call of its file tools, the path after it
// relative to the agy process's own folder (WorkDir), not the session's.
const fileTitle = "File "

// ToolCall titles a file tool's call with the path as the chat shows it
// (fileTitled).
func (Harness) ToolCall(it *model.Item, _ map[string]any, _ json.RawMessage) (ownText bool) {
	it.Title = fileTitled(it.Title, it.Paths)
	return false
}

// AskTitle titles a permission prompt for a file tool's call as its call
// is titled (fileTitled): agy's request has the same title as the call.
func (Harness) AskTitle(title string, paths []string) string { return fileTitled(title, paths) }

// commandOutput is what comes before a command's output in agy's text for
// a run_command call: "Command exited with code 0.", then this and the
// output, its lines ending "\r\n" (a terminal's), at the call's end.
const commandOutput = "\n\nCommand output:\n"

// Output puts a command's output in a fence, its lines' "\r\n" ends made
// "\n", after agy's words before it ("Command exited with code 0."), which
// stay; Markdown would run its lines together. A command's text without
// output ("No output from the command.") and any other call's stay agy's.
func (Harness) Output(it *model.Item) {
	if it.ToolKind != "execute" {
		return
	}
	head, out, ok := strings.Cut(it.Text, commandOutput)
	if !ok {
		return
	}
	out = strings.TrimRight(strings.ReplaceAll(out, "\r\n", "\n"), "\n")
	it.Text = head + "\n\n" + toolcall.Fence(out)
}

// fileTitled is title, a file tool's, with the path as the chat shows it
// (its one location, relative to the chat's folder when inside it) in
// place of agy's, which is relative to WorkDir ("File ../../x/notes.txt").
// Any other title, or a call without one location, stays agy's.
func fileTitled(title string, paths []string) string {
	if strings.HasPrefix(title, fileTitle) && len(paths) == 1 {
		return fileTitle + paths[0]
	}
	return title
}
