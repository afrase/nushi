package assistant

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/gitstore"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/schedulefile"
)

// read is the home's file name, failing the test when it can't be read.
func read(t *testing.T, r *rig, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(r.dir, homeDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Nothing of the assistant is on disk until it is turned on: a start, and
// a look at its state, write nothing.
func TestNothingBeforeTurnOn(t *testing.T) {
	r := newRig(t)
	r.s.Start(t.Context())
	if a := r.s.State(); a.On || a.Home != "" || a.ChatID != "" {
		t.Errorf("state %+v", a)
	}
	if _, err := os.Stat(r.dir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the assistant's folder is there: %v", err)
	}
	if len(r.chats.shown) != 0 {
		t.Errorf("the chat was shown: %v", r.chats.shown)
	}
}

// With no git, Turn on says why in the user's words and writes nothing.
func TestTurnOnWithoutGit(t *testing.T) {
	r := newRig(t)
	r.git.gone = gitstore.ErrNoGit
	a := r.on(t, "")
	if a.On || a.Problem != r.git.gone.Error() {
		t.Errorf("state %+v", a)
	}
	if _, err := os.Stat(r.dir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the assistant's folder is there: %v", err)
	}
	if len(r.chats.started) != 0 || r.slots.on != 0 {
		t.Error("a chat or the scheduler started")
	}
	if len(r.events) != 1 || r.events[0].Assistant == nil || r.events[0].Assistant.Problem == "" {
		t.Errorf("published %+v", r.events)
	}
	r.git.gone = nil
	if a := r.on(t, ""); !a.On || a.Problem != "" {
		t.Errorf("a later Turn on: %+v", a)
	}
}

// Turn on makes the home and its starter files, commits it as Start,
// starts the chat in the home and shows it, and starts the scheduler.
func TestTurnOnMakesTheHome(t *testing.T) {
	r := newRig(t)
	a := r.on(t, "  I run a small bakery. Keep replies short.\n")
	home := filepath.Join(r.dir, homeDir)
	if want := (model.Assistant{On: true, ChatID: "chat-a1", Agent: "claude", Home: home}); a != want {
		t.Errorf("state %+v, want %+v", a, want)
	}
	for name, want := range map[string]string{
		soulFile:                "# About me\n\nI run a small bakery. Keep replies short.\n",
		memoryFile:              "# Memory\n\n",
		todoFile:                "# To do\n\n## Done\n",
		"CLAUDE.md":             "@AGENTS.md\n",
		".claude/settings.json": "{\"autoMemoryEnabled\": false}\n",
		"schedules/dream.md":    "name: Memory consolidation\nwhen: daily 03:00\non: true\n---\n",
	} {
		if got := read(t, r, name); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
	for _, dir := range []string{"memory", "journal", "chat"} {
		if fi, err := os.Stat(filepath.Join(home, dir)); err != nil || !fi.IsDir() {
			t.Errorf("no %s/: %v", dir, err)
		}
	}
	if _, err := os.Lstat(filepath.Join(home, "todo")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a todo/ folder, which nothing in beta 1 uses: %v", err)
	}
	dream, err := schedulefile.Parse([]byte(read(t, r, "schedules/dream.md")))
	if err != nil || dream.Name != "Memory consolidation" || !dream.On || dream.Task != "" {
		t.Errorf("the dream file reads as %+v, %v", dream, err)
	}
	if got := r.git.messages(); !slices.Equal(got, []string{"Start"}) {
		t.Errorf("commits %q", got)
	}
	if r.git.opened[0] != filepath.Join(r.dir, storeDir) || !slices.Contains(r.git.exclude, "/AGENTS.md") || !slices.Contains(r.git.exclude, "/.claude/") {
		t.Errorf("store %v excluding %v", r.git.opened, r.git.exclude)
	}
	if !slices.Equal(r.chats.started, []string{"claude " + home}) || !slices.Equal(r.chats.shown, []bool{true}) || r.slots.on != 1 {
		t.Errorf("started %v, shown %v, scheduler on %d", r.chats.started, r.chats.shown, r.slots.on)
	}
	st, err := readState(filepath.Join(r.dir, stateFile))
	if err != nil || !st.On || st.Chat != "chat-a1" || st.Agent != "claude" || st.DataPath != "/data" || !strings.HasPrefix(st.SoulHash, "sha256:") {
		t.Errorf("assistant.json %+v, %v", st, err)
	}
	if last := r.events[len(r.events)-1]; last.Assistant == nil || !last.Assistant.On {
		t.Errorf("published %+v", last)
	}
}

// Turn off stops a running turn and the scheduler, hides the chat and
// lets it sleep; the home and the chat stay. Turning on again takes up
// the kept chat on its kept agent and writes only the missing files.
func TestTurnOffAndOnAgain(t *testing.T) {
	r := newRig(t)
	r.on(t, "First words.")
	r.s.Follow(model.Event{ChatID: "chat-a1", Status: &model.Status{Busy: true}})
	if a, err := r.s.Set(t.Context(), false, "", ""); err != nil || a.On || a.ChatID != "chat-a1" {
		t.Fatalf("off: %+v, %v", a, err)
	}
	if !slices.Equal(r.chats.stopped, []string{"chat-a1"}) || !slices.Equal(r.chats.slept, []string{"chat-a1"}) ||
		!slices.Equal(r.chats.shown, []bool{true, false}) || r.slots.off != 1 {
		t.Errorf("stopped %v, slept %v, shown %v, scheduler off %d", r.chats.stopped, r.chats.slept, r.chats.shown, r.slots.off)
	}
	home := filepath.Join(r.dir, homeDir)
	if err := os.WriteFile(filepath.Join(home, memoryFile), []byte("# Memory\n- 2026-12-14 Likes rye.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(home, todoFile)); err != nil {
		t.Fatal(err)
	}
	r.open(t) // a daemon start between
	r.s.Start(t.Context())
	if len(r.chats.shown) != 2 {
		t.Error("an off assistant's chat was shown at a start")
	}
	a, err := r.s.Set(t.Context(), true, "claude", "Other words.") // another agent switches (TestTurnOnAgainWithAnotherAgent)
	if err != nil || !a.On || a.ChatID != "chat-a1" || a.Agent != "claude" {
		t.Fatalf("on again: %+v, %v", a, err)
	}
	if len(r.chats.started) != 1 {
		t.Errorf("a second chat started: %v", r.chats.started)
	}
	if got := read(t, r, memoryFile); got != "# Memory\n- 2026-12-14 Likes rye.\n" {
		t.Errorf("MEMORY.md written over: %q", got)
	}
	if got := read(t, r, soulFile); got != "# About me\n\nFirst words.\n" {
		t.Errorf("SOUL.md written over: %q", got)
	}
	if got := read(t, r, todoFile); got != "# To do\n\n## Done\n" {
		t.Errorf("TODO.md not put back: %q", got)
	}
	// Off with an idle chat stops nothing: Stop would wake it.
	r.s.Follow(model.Event{ChatID: "chat-a1", Status: &model.Status{Asleep: true}})
	if _, err := r.s.Set(t.Context(), false, "", ""); err != nil {
		t.Fatal(err)
	}
	if len(r.chats.stopped) != 1 {
		t.Errorf("an idle chat was stopped: %v", r.chats.stopped)
	}
	// A prompt the scheduler's last tick sent is stopped, though the
	// chat's events haven't said it runs yet.
	if _, err := r.s.Set(t.Context(), true, "", ""); err != nil {
		t.Fatal(err)
	}
	r.slots.mu.Lock()
	r.slots.live = true
	r.slots.mu.Unlock()
	if _, err := r.s.Set(t.Context(), false, "", ""); err != nil {
		t.Fatal(err)
	}
	if len(r.chats.stopped) != 2 {
		t.Errorf("the scheduled prompt's turn wasn't stopped: %v", r.chats.stopped)
	}
}

// A chat that can't start leaves the assistant off, with the error.
func TestTurnOnChatFails(t *testing.T) {
	r := newRig(t)
	r.chats.startErr = errors.New("the agent isn't set up")
	if a, err := r.s.Set(t.Context(), true, "claude", ""); err == nil || a.On {
		t.Errorf("got %+v, %v", a, err)
	}
	if _, err := r.s.Set(t.Context(), true, "", ""); err == nil {
		t.Error("a Turn on with no agent went through")
	}
}

// A state file that doesn't read is set aside and the assistant starts
// off.
func TestUnreadableState(t *testing.T) {
	r := newRig(t)
	r.on(t, "")
	if err := os.WriteFile(filepath.Join(r.dir, stateFile), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.open(t)
	if r.s.State().On {
		t.Error("on from a file that doesn't read")
	}
	matches, _ := filepath.Glob(filepath.Join(r.dir, stateFile+".unreadable-*"))
	if len(matches) != 1 {
		t.Errorf("set aside as %v", matches)
	}
}

// The scheduler reads the home's schedule files, writes and removes them
// by plain name only, and commits before a run and on a change.
func TestTheSchedulersHome(t *testing.T) {
	r := newRig(t)
	if _, ok := r.s.Active(); ok {
		t.Error("active while off")
	}
	r.on(t, "")
	if chat, ok := r.s.Active(); !ok || chat != "chat-a1" {
		t.Errorf("Active() = %q, %v", chat, ok)
	}
	morning := []byte("name: Morning prep\nwhen: weekdays 08:00\non: true\n---\nCheck the oven schedule.\n")
	if err := r.s.Write("morning-prep.md", morning); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.dir, homeDir, "schedules", "notes.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	files, err := r.s.Schedules()
	if err != nil || len(files) != 2 || !bytes.Equal(files["morning-prep.md"], morning) || files["dream.md"] == nil {
		t.Errorf("schedules %v, %v", files, err)
	}
	for _, bad := range []string{"", "..", "../SOUL.md", "a/b.md"} {
		if r.s.Write(bad, morning) == nil || r.s.Remove(bad) == nil {
			t.Errorf("%q was taken as a schedule's name", bad)
		}
	}
	if err := r.s.Remove("morning-prep.md"); err != nil {
		t.Fatal(err)
	}
	if err := r.s.Remove("morning-prep.md"); err != nil {
		t.Errorf("removing it again: %v", err)
	}
	if err := r.s.Before(t.Context(), "Morning prep"); err != nil {
		t.Fatal(err)
	}
	if err := r.s.Changed(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := r.git.messages(); !slices.Equal(got, []string{"Start", "Before Morning prep", "Schedules changed"}) {
		t.Errorf("commits %q", got)
	}
}

// A chat the last Turn on made but couldn't keep the id of (it crashed,
// or assistant.json couldn't be written) is taken up by the next Turn
// on, on its own agent, rather than left listed and undeletable beside
// a second one.
func TestTurnOnTakesUpAChatItCouldNotKeep(t *testing.T) {
	r := newRig(t)
	r.chats.kept, r.chats.keptAgent = "chat-z9", "codex"
	a := r.on(t, "")
	if a.ChatID != "chat-z9" || a.Agent != "codex" || len(r.chats.started) != 0 {
		t.Errorf("turned on %+v, started %v", a, r.chats.started)
	}
	st, err := readState(filepath.Join(r.dir, stateFile))
	if err != nil || st.Chat != "chat-z9" || st.Written != fromStart {
		t.Errorf("assistant.json %+v, %v", st, err)
	}
}

// chats_activity is offered while Turn on starts the chat, whose session
// may list its tools before the state says on, and not after a Turn on
// whose chat failed to start.
func TestActivityOnWhileTheChatStarts(t *testing.T) {
	r := newRig(t)
	var during bool
	r.chats.starting = func() { during = r.s.ActivityOn() }
	r.on(t, "")
	if !during || !r.s.ActivityOn() {
		t.Errorf("offered while starting %v, after %v", during, r.s.ActivityOn())
	}

	r = newRig(t)
	r.chats.startErr = errors.New("claude isn't set up")
	if _, err := r.s.Set(t.Context(), true, "claude", ""); err == nil {
		t.Fatal("the failed start was answered with no error")
	}
	if r.s.ActivityOn() {
		t.Error("offered after a failed Turn on")
	}
}

// A chat whose assistant.json was lost while Nushi was down is taken up
// as it stands: the next turn's end writes only what is new to chat/,
// its day files count as dreamed, and its session keeps its AGENTS.md.
func TestTurnOnAfterALostStateWritesNothingTwice(t *testing.T) {
	r := newRig(t)
	r.on(t, "")
	r.say(model.Item{ID: "u1", Kind: model.UserMessage, Text: "Order more rye flour.", Sent: at(0, 9, 14)},
		model.Item{ID: "a1", Kind: model.AgentMessage, Text: "Noted.", Sent: at(0, 9, 15)})
	r.ended("u1", "a1", false)
	agents, err := os.ReadFile(filepath.Join(r.dir, homeDir, agentsFile))
	if err != nil {
		t.Fatal(err)
	}
	r.s.Close()
	if err := os.Remove(filepath.Join(r.dir, stateFile)); err != nil {
		t.Fatal(err)
	}
	r.chats.kept, r.chats.keptAgent = "chat-a1", "claude" // its record is still marked
	r.open(t)
	r.on(t, "")
	r.say(model.Item{ID: "u2", Kind: model.UserMessage, Text: "And the seed potatoes?", Sent: at(0, 10, 2)})
	r.ended("u2", "u2", false)
	want := "## 09:14 User\nOrder more rye flour.\n\n## 09:15 Assistant\nNoted.\n\n## 10:02 User\nAnd the seed potatoes?\n\n"
	if got := dayFile(t, r, "2026-12-14"); got != want {
		t.Errorf("chat/ after the take-up\n%s\nwant\n%s", got, want)
	}
	day := filepath.ToSlash(filepath.Join(chatDir, "2026-12-14.md"))
	if got := r.s.current().Dreamed[day]; got != int64(len("## 09:14 User\nOrder more rye flour.\n\n## 09:15 Assistant\nNoted.\n\n")) {
		t.Errorf("dreamed %d bytes of the day taken up", got)
	}
	if now, err := os.ReadFile(filepath.Join(r.dir, homeDir, agentsFile)); err != nil || !bytes.Equal(now, agents) {
		t.Errorf("AGENTS.md was written again (%v)", err)
	}
}

// The kept chat is marked the assistant's again at each start and Turn
// on, whether the assistant is on or off, so a record a downgrade saved
// without the mark gets it back; with no kept chat nothing is marked.
func TestStartAndTurnOnMarkTheKeptChat(t *testing.T) {
	r := newRig(t)
	r.s.Start(t.Context())
	r.on(t, "")
	if len(r.chats.marked) != 0 {
		t.Fatalf("marked %q with no chat kept", r.chats.marked)
	}
	if _, err := r.s.Set(t.Context(), false, "", ""); err != nil {
		t.Fatal(err)
	}
	r.s.Close()
	r.open(t)
	r.s.Start(t.Context())
	r.on(t, "")
	if !slices.Equal(r.chats.marked, []string{"chat-a1", "chat-a1"}) {
		t.Errorf("marked %q, want the kept chat at the start and at Turn on", r.chats.marked)
	}
}
