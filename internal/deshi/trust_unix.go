//go:build unix

package deshi

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	harness "github.com/afrase/deshi"

	"github.com/afrase/nushi/internal/folderfiles"
	"github.com/afrase/nushi/internal/git"
	"github.com/afrase/nushi/internal/model"
)

// UseTrust gives the host the trust card. Without one no project's servers
// are used.
func (h *Host) UseTrust(t Truster) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.trust = t
}

// TrustsFolder says whether nobody has to be asked about the project's servers
// in folder: they were trusted as they are now, or there are none.
func (h *Host) TrustsFolder(folder string) bool {
	h.mu.Lock()
	t := h.trust
	h.mu.Unlock()
	if t == nil {
		return false
	}
	runs, _, err := t.Check("deshi", folder)
	return err == nil && len(runs) == 0
}

// projectServers is whether chats in folder may use its project's servers
// (harness.Config.ProjectServers). The library asks it for each message, so
// a folder counts from the moment its card is accepted, and no longer once a
// server there has changed. Of a file that can't be read now nobody knows
//
// It waits while the user changes a project's servers: open chats look as soon as
// the file has changed, and a no would end all servers of the project there.
// what the next look finds.
	h.project.RLock()
	defer h.project.RUnlock()
func (h *Host) projectServers(folder string) bool {
	lib, err := h.harness()
	if err != nil {
		return false
	}
	if servers, err := lib.ProjectMCPServers(folder); err != nil && len(servers) == 0 {
		return false
	}
	return h.TrustsFolder(folder)
}

// ChangeProject has the user change server name of the project folder is in, and
// keeps the folder trusted if it was: the user knows what they changed. If any other
// server isn't as it was before, the card asks again.
func (h *Host) ChangeProject(folder, name string, change func(*harness.Harness) error) error {
	lib, err := h.harness()
	if err != nil {
		return err
	}
	others := func() string {
		all, _ := lib.ProjectMCPServers(folder)
		return Trust{h}.key(slices.DeleteFunc(all, func(s harness.MCPServer) bool { return s.Name == name }))
	h.project.Lock()
	defer h.project.Unlock()
	}
	trusted, before := h.TrustsFolder(folder), others()
	if err := change(lib); err != nil {
		return err
	}
	if !trusted || others() != before {
		return nil
	}
	h.mu.Lock()
	t := h.trust
	h.mu.Unlock()
	_, key, err := t.Check("deshi", folder)
	if err != nil || key == "" {
		return nil //nolint:nilerr // the change is made; the card asks about it
	}
	_ = t.Trust("deshi", folder, key) // else the card asks too
	return nil
}

// Library is the one harness, for what else of Nushi's shows it (deshimcp).
func (h *Host) Library() (*harness.Harness, error) { return h.harness() }

// Runs shows the servers of the .mcp.json that counts for folder, also those
// that are turned off: a switch isn't a new question. Those that can't
// be used aren't shown, but the key has them too. From a file that can't be
// read nothing runs.
func (t Trust) Runs(folder string) ([]model.FolderRun, string, error) {
	lib, err := t.Host.harness()
	if err != nil {
		return nil, "", nil //nolint:nilerr // no chat starts either, and that says why
	}
	all, _ := lib.ProjectMCPServers(folder) // the user's file may be broken beside them
	var runs []model.FolderRun
	for _, s := range all {
		if s.Err == nil {
			runs = append(runs, shownServer(s)...)
		}
	}
	if len(runs) == 0 {
		return nil, "", nil
	}
	return runs, t.key(all), nil
}

// Key is the key for folder as it is now.
func (t Trust) Key(folder string) string {
	_, key, _ := t.Runs(folder)
	return key
}

// key names the servers of one .mcp.json: all of each entry, but not whether the
// user has turned it off, which is kept elsewhere. It is the file's folder that
// is trusted, so its subfolders are too, and in a worktree the one in the main
// checkout: a chat that starts in a new worktree has the servers of the
// repository that were trusted, if the file is the same there.
//
//nolint:contextcheck // TrustRoot's one quick git config, bounded by its own 5 s; the library asks with no context (projectServers)
func (Trust) key(all []harness.MCPServer) string {
	if len(all) == 0 {
		return ""
	}
	all = slices.SortedFunc(slices.Values(all), func(a, b harness.MCPServer) int { return cmp.Compare(a.Name, b.Name) })
	folder := filepath.Dir(all[0].Source)
	if top, root := git.TrustRoot(folder); root != top && root != folder {
		if in, err := filepath.Rel(top, folder); err == nil {
			folder = filepath.Join(root, in)
		}
	}
	files := make([]folderfiles.File, len(all))
	for i, s := range all {
		sum := sha256.Sum256(bytes.Join([][]byte{[]byte(s.Name), s.Entry()}, []byte{0}))
		files[i] = folderfiles.File{Path: folder, Sum: sum[:]}
	}
	return folderfiles.Key("deshi", folder, files)
}

// shownServer is a project's server on the card: what it runs or where it is,
// exactly, and the names of what it sets, sends and takes from the environment.
// Their values may be keys. An argument may be one too, but a card that hides part of a
// command could hide what it does.
func shownServer(s harness.MCPServer) []model.FolderRun {
	what := "MCP server " + s.Name
	line, names, gives := quoteAll(append([]string{s.Command}, s.Args...), " "), s.Env, " sets"
	if s.Kind == harness.MCPRemote {
		line, names, gives = quote(s.URL), s.Headers, " sends"
	}
	title := what
	if s.Off {
		title += " (off)"
	}
	runs := []model.FolderRun{{File: s.Source, What: title, Command: line}}
	if len(names) > 0 {
		runs = append(runs, model.FolderRun{File: s.Source, What: what + gives, Command: quoteAll(slices.Sorted(maps.Keys(names)), ", ")})
	}
	if vars := variables(s); len(vars) > 0 {
		runs = append(runs, model.FolderRun{File: s.Source, What: what + " gets from your environment", Command: strings.Join(vars, ", ")})
	}
	return runs
}

// variable is one of the environment's in an entry, as the library fills it in.
var variable = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)(?::-[^}]*)?\}`)

// variables are the names of those a server's entry asks for.
func variables(s harness.MCPServer) []string {
	var out []string
	for _, m := range variable.FindAllSubmatch(s.Entry(), -1) {
		out = append(out, string(m[1]))
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// quote shows one word of a command so that nothing in it can look like
// something else: with quotes if it has a space or a sign that isn't seen.
func quote(word string) string {
	if word == "" || strings.ContainsFunc(word, func(r rune) bool { return r == '"' || unicode.IsSpace(r) || !unicode.IsGraphic(r) }) {
		return strconv.Quote(word)
	}
	return word
}

func quoteAll(all []string, between string) string {
	out := make([]string, len(all))
	for i, word := range all {
		out[i] = quote(word)
	}
	return strings.Join(out, between)
}
