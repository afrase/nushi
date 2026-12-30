package assistant

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/afrase/nushi/internal/atomicfile"
	"github.com/afrase/nushi/internal/regularfile"
)

// The assistant's folder under the data folder (ADR 0168): its state
// files, its git store and its home.
const (
	stateFile  = "assistant.json"
	storeDir   = "history.git"
	homeDir    = "home"
	schedules  = "schedules"
	dreamFile  = "dream.md"
	chatDir    = "chat"
	journalDir = "journal"
)

// The home's files Nushi reads and writes by name.
const (
	agentsFile = "AGENTS.md"
	soulFile   = "SOUL.md"
	memoryFile = "MEMORY.md"
	todoFile   = "TODO.md"
)

// maxHomeFile is the most of one home file Nushi reads: far more than
// any part of AGENTS.md takes, and a schedule is a few lines.
const maxHomeFile = 4 << 20

// keptStarters are the starter files a home always has that the store
// holds too (CLAUDE.md and .claude/ are excluded): one missing says the
// home was removed, or made again by a stray write, or that one was
// deleted by hand.
var keptStarters = []string{soulFile, memoryFile, todoFile}

// excluded are the home's files the git store never commits: the ones
// Nushi makes again whenever it likes, for the agent alone (AGENTS.md,
// CLAUDE.md, the rules files), and the MCP
// configs of the servers added for the assistant alone (Claude's
// .mcp.json, PiG's .pig/), whose env and headers hold tokens the dream
// must never read from a commit.
var excluded = []string{"/" + agentsFile, "/CLAUDE.md", "/" + rulesDir + "/", "/.claude/", "/.mcp.json", "/.pig/"}

// starter is a starter file of the home: its path there and what Turn on
// writes when it is missing.
type starter struct{ name, text string }

// defaultDream is the default dream file: nightly at 03:00, no rules of
// the user's.
const defaultDream = "name: Memory consolidation\nwhen: daily 03:00\non: true\n---\n"

// starters are the home's starter files, but SOUL.md, which takes the
// sheet's About you, and options.json, which takes the Offers switch.
// Claude's auto memory is off in the home through its folder settings,
// so there is one memory, the home's; CLAUDE.md points Claude at
// AGENTS.md, which it doesn't read by itself.
var starters = []starter{
	{memoryFile, "# Memory\n\n"},
	{todoFile, "# To do\n\n## Done\n"},
	{path.Join(schedules, dreamFile), defaultDream},
	{"CLAUDE.md", "@AGENTS.md\n"},
	{".claude/settings.json", "{\"autoMemoryEnabled\": false}\n"},
}

// homeFolders are the home's empty folders at Turn on.
var homeFolders = []string{"memory", journalDir, chatDir, schedules, ".claude"}

// soulText is SOUL.md as Turn on writes it, from the sheet's About you.
func soulText(about string) string {
	about = strings.TrimSpace(about)
	if about == "" {
		return "# About me\n"
	}
	return "# About me\n\n" + about + "\n"
}

// soulHash is SOUL.md's hash, "sha256:<hex>", or "" when it is missing
// or can't be read.
func (s *Service) soulHash() string {
	data, err := s.readHome(soulFile)
	if err != nil || data == nil {
		return ""
	}
	return fmt.Sprintf("sha256:%x", sha256.Sum256(data))
}

// path is name in the assistant's folder.
func (s *Service) path(name string) string { return filepath.Join(s.dir, name) }

// homePath is the home folder in effect, for what names it (State) or
// looks at it alone; what reads or writes there goes through homeFor.
func (s *Service) homePath() string { return s.home.Load().path }

// IsHome identifies the assistant's own folder even while it starts or rolls,
// before State reports the active chat. Its AGENTS.md carries its memory.
func (s *Service) IsHome(folder string) bool { return folder == s.homePath() }

// homeIn is the home in effect: its folder, and why it is held ("" when
// it isn't): a move partway through, or a home a data folder of its own
// can't keep (MoveHome).
type homeIn struct{ path, held string }

// errHeld is a step refused because the home is held.
var errHeld = errors.New("the assistant's home is held")

// homeFor is the home's folder for a read or a write: an errHeld while
// it is held, so nothing reaches a home partway through its move.
func (s *Service) homeFor() (string, error) {
	h := s.home.Load()
	if h.held != "" {
		return "", fmt.Errorf("%w: %s", errHeld, h.held)
	}
	return h.path, nil
}

// openHome opens the home's folder as a root (homeFor).
func (s *Service) openHome() (*os.Root, error) {
	home, err := s.homeFor()
	if err != nil {
		return nil, err
	}
	return os.OpenRoot(home)
}

// writeStarters makes the home and writes each starter file that is
// missing, SOUL.md with about; a file there already is left as it is.
// Under the home lock.
func (s *Service) writeStartersLocked(about string) error {
	home, err := s.homeFor()
	if err != nil {
		return err
	}
	if err := s.claimLocked(); err != nil {
		return err
	}
	if err := os.MkdirAll(home, 0o700); err != nil {
		return fmt.Errorf("making the assistant's home: %w", err)
	}
	root, err := os.OpenRoot(home)
	if err != nil {
		return fmt.Errorf("opening the assistant's home: %w", err)
	}
	defer root.Close() //nolint:errcheck // folders and renames only
	for _, dir := range homeFolders {
		if _, err := root.Lstat(dir); err == nil {
			continue // there already, whatever it is (a link out of the home too)
		}
		if err := root.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("making the home's %s: %w", dir, err)
		}
	}
	// options.json is written with the switch as it last read well (on
	// in a home beta 1 made, which has none).
	firsts := []starter{{soulFile, soulText(about)}, {optionsFile, optionsText(s.OffersOn())}}
	for _, f := range append(firsts, starters...) {
		if _, err := root.Lstat(f.name); err == nil || !errors.Is(err, fs.ErrNotExist) {
			continue // there already, whatever it is: never replaced
		}
		if err := atomicfile.ReplaceIn(root, f.name, []byte(f.text), 0o600); err != nil {
			return fmt.Errorf("writing the home's %s: %w", f.name, err)
		}
	}
	_, err = s.offersToHomeLocked(root)
	return err
}

// offersToHomeLocked writes options.json again with the switch as kept,
// which follows the settings file while the file can't (UseOffers), when
// the home's file reads but says otherwise, and says whether it wrote; a
// home beta 1 made, with no switch kept, keeps its file's. Once the file
// says the kept value, nothing is owed it (OffersOwed); a file that
// doesn't read is left as it is, owed still.
func (s *Service) offersToHomeLocked(root *os.Root) (wrote bool, err error) {
	s.mu.Lock()
	kept, owed := s.st.Offers, s.st.OffersOwed
	s.mu.Unlock()
	if kept == nil {
		return false, nil
	}
	on, problem, ok := s.readOptions()
	if !ok || problem != "" {
		return false, nil
	}
	if on != *kept {
		if err := atomicfile.ReplaceIn(root, optionsFile, []byte(optionsText(*kept)), 0o600); err != nil {
			return false, fmt.Errorf("writing the home's %s: %w", optionsFile, err)
		}
		wrote = true
	}
	if owed {
		if err := s.update(func(st *state) { st.OffersOwed = false }); err != nil {
			return wrote, err
		}
	}
	return wrote, nil
}

// readHome is the home's file name, at most maxHomeFile of it; nil with
// no error for a missing file. A link that leads out of the home is
// refused.
func (s *Service) readHome(name string) ([]byte, error) {
	root, err := s.openHome()
	if err != nil {
		return nil, err
	}
	defer root.Close() //nolint:errcheck // read-only
	data, err := regularfile.ReadIn(root, name, maxHomeFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return data, err
}

// writeHome writes the home's file name whole. Under the home lock.
func (s *Service) writeHomeLocked(name string, data []byte) error {
	root, err := s.openHome()
	if err != nil {
		return err
	}
	defer root.Close() //nolint:errcheck // the write's error is returned
	if err := root.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		return err
	}
	return atomicfile.ReplaceIn(root, name, data, 0o600)
}

// historyLocked is the home's git store, opened the first time it is
// needed (the store's Open finishes a store a crash left half made, and
// clears a stale lock). Under the home lock, which covers every call of
// the store.
func (s *Service) historyLocked(ctx context.Context) (History, error) {
	if s.history != nil {
		return s.history, nil
	}
	home, err := s.homeFor()
	if err != nil {
		return nil, err
	}
	if err := s.claimLocked(); err != nil { // the store's Open makes the home when it is gone
		return nil, err
	}
	h, err := s.git.Open(ctx, s.path(storeDir), home, excluded)
	if err != nil {
		return nil, fmt.Errorf("opening the assistant's history: %w", err)
	}
	s.history = guarded{History: h, s: s}
	return s.history, nil
}

// errHomeGone is a commit refused because the home looks deleted.
var errHomeGone = errors.New("the assistant's home looks deleted, so nothing was committed")

// guarded is the store as the service commits to it, whoever commits
// (the dream calls Commit itself). A commit that would record the home
// as deleted is refused: whatever made the folder again first (the
// agent writing in its cwd, the store's own Open) would otherwise get
// every file recorded as gone, and the home's check puts it back from
// the commit before. A commit that fails because the store itself
// vanished drops it and opens a new one, once.
type guarded struct {
	History
	s *Service
}

func (g guarded) Commit(ctx context.Context, msg string) (string, bool, error) {
	if err := g.s.wholeLocked(); err != nil {
		slog.Warn("the assistant's home wasn't committed", "msg", msg, "err", err)
		return "", false, err
	}
	hash, changed, err := g.History.Commit(ctx, msg)
	if _, serr := os.Lstat(g.s.path(storeDir)); err == nil || !errors.Is(serr, fs.ErrNotExist) {
		return hash, changed, err
	}
	slog.Warn("the assistant's history was gone; a new one starts", "err", err)
	g.s.history = nil
	home, oerr := g.s.homeFor()
	if oerr != nil {
		return "", false, errors.Join(err, oerr)
	}
	h, oerr := g.s.git.Open(ctx, g.s.path(storeDir), home, excluded)
	if oerr != nil {
		return "", false, errors.Join(err, oerr)
	}
	g.s.history = guarded{History: h, s: g.s}
	return h.Commit(ctx, msg) // the home passed the check above; Open is tried once
}

// wholeLocked says why the home looks deleted: a kept starter is
// missing. A home removed and made again by a stray write always misses
// them. The share of tracked files gone is no reason on its own: the
// home's check acts only on a missing starter, so a refusal it never
// clears would stop every later commit, and a clean-up, a dream that
// folds files together or an Undo of one that added many remove most
// files with the starters in place. Under the home lock.
func (s *Service) wholeLocked() error {
	if name := s.starterMissing(); name != "" {
		return fmt.Errorf("%w: its %s is missing", errHomeGone, name)
	}
	return nil
}

// starterMissing is a kept starter missing from the home, the home
// itself gone included; "" when each is there.
func (s *Service) starterMissing() string {
	home, err := s.homeFor()
	if err != nil {
		return "" // held: nothing is put back
	}
	for _, name := range keptStarters {
		if _, err := os.Lstat(filepath.Join(home, name)); errors.Is(err, fs.ErrNotExist) {
			return name
		}
	}
	return ""
}

// commitLocked commits the home as it stands with msg. Under the home
// lock.
func (s *Service) commitLocked(ctx context.Context, msg string) error {
	h, err := s.historyLocked(ctx)
	if err != nil {
		return err
	}
	_, _, err = h.Commit(ctx, msg)
	return err
}

// The home as the scheduler (internal/features/schedule) reads and
// writes it.

// Active is the assistant's chat, and whether the assistant is on: not
// while its home is held, so no schedule runs then.
func (s *Service) Active() (chatID string, ok bool) {
	s.mu.Lock()
	chatID, on := s.st.Chat, s.st.On // no copy: the scheduler asks at every event
	s.mu.Unlock()
	return chatID, on && !s.held()
}

// Schedules are the files of the home's schedules/ folder by name (only
// .md files, and only regular ones; a file too large to be one is left
// out).
func (s *Service) Schedules() (map[string][]byte, error) {
	root, err := s.openHome()
	if err != nil {
		return nil, err
	}
	defer root.Close() //nolint:errcheck // read-only
	entries, err := fs.ReadDir(root.FS(), schedules)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string][]byte{}, nil
	}
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{}
	for _, e := range entries {
		if !e.Type().IsRegular() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		data, err := regularfile.ReadIn(root, path.Join(schedules, e.Name()), maxHomeFile)
		if errors.Is(err, regularfile.ErrTooLarge) || errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		files[e.Name()] = data
	}
	return files, nil
}

// scheduleName is file's path in the home, or an error for a name that
// isn't a plain file name.
func scheduleName(file string) (string, error) {
	if file == "" || file == "." || file == ".." || file != filepath.Base(file) || strings.ContainsAny(file, `/\`) {
		return "", fmt.Errorf("%q is not a schedule's file name", file)
	}
	return path.Join(schedules, file), nil
}

// Write writes the schedule file named file whole, under the home lock.
func (s *Service) Write(file string, data []byte) error {
	name, err := scheduleName(file)
	if err != nil {
		return err
	}
	s.homeMu.Lock()
	defer s.homeMu.Unlock()
	return s.writeHomeLocked(name, data)
}

// Remove removes the schedule file named file, under the home lock; one
// already gone is no error.
func (s *Service) Remove(file string) error {
	name, err := scheduleName(file)
	if err != nil {
		return err
	}
	s.homeMu.Lock()
	defer s.homeMu.Unlock()
	root, err := s.openHome()
	if err != nil {
		return err
	}
	defer root.Close() //nolint:errcheck // the remove's error is returned
	if err := root.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// Before commits the home as "Before <name>", ahead of a run of the
// schedule called name, so what the run changes can be told apart.
func (s *Service) Before(ctx context.Context, name string) error {
	return s.commit(ctx, "Before "+name)
}

// Changed commits the home as "Schedules changed": the scheduler found a
// schedule file added, changed or removed.
func (s *Service) Changed(ctx context.Context) error {
	return s.commit(ctx, "Schedules changed")
}

// commit commits the home with msg under the home lock.
func (s *Service) commit(ctx context.Context, msg string) error {
	s.homeMu.Lock()
	defer s.homeMu.Unlock()
	return s.commitLocked(ctx, msg)
}
