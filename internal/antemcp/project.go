package antemcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/afrase/nushi/internal/agentproc"
	"github.com/afrase/nushi/internal/ante"
	"github.com/afrase/nushi/internal/jsonsettings"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/procgroup"
	"github.com/afrase/nushi/internal/realpath"
)

// A project's servers, from Ante 0.4.1 (run, docs/facts/ante.md): the
// nearest .ante/settings.json's "mcp_servers", in Ante's format, and the
// nearest .mcp.json's "mcpServers", in Claude's (Claude reads that file
// too), the first winning on a name in both; a project's server replaces
// yours of its name. Ante loads them with no trust and asks nothing.
// Nushi adds a project's server to the nearest .ante/settings.json, made
// in the folder when there is none, and changes or removes one in the
// file that has it, each held inside its folder (jsonsettings.EditIn).

// projectSince is the first Ante seen reading a project's servers; an
// older one ignores them (0.2.14 says so as it starts).
const projectSince = "0.4.1"

// notChecked is a project server's detail: the check runs Ante in an
// empty folder, which reads yours alone.
const notChecked = "Ante checks a project's servers only in a chat here."

// projectFile is one of the project's files Ante reads servers from.
type projectFile struct {
	path string // the file, by its real path
	key  string // its servers' key: "mcp_servers" or Claude's "mcpServers"
}

// claudes says f is a .mcp.json, in Claude's format.
func (f projectFile) claudes() bool { return f.key == "mcpServers" }

// edit changes f's servers alone, held inside the folder that holds it
// (its .ante, or the .mcp.json itself), every other byte kept.
func (f projectFile) edit(change func(map[string]json.RawMessage) error) error {
	base, name := filepath.Dir(f.path), filepath.Base(f.path)
	if !f.claudes() {
		base, name = filepath.Dir(base), filepath.Join(".ante", name)
	}
	_, err := jsonsettings.EditIn(base, name, func(m map[string]json.RawMessage) error {
		servers := map[string]json.RawMessage{}
		if raw, ok := m[f.key]; ok && string(raw) != "null" {
			if err := json.Unmarshal(raw, &servers); err != nil {
				return fmt.Errorf("%s isn't an object", f.key)
			}
		}
		if err := change(servers); err != nil {
			return err
		}
		b, err := json.Marshal(servers)
		m[f.key] = b
		return err
	})
	return err
}

// servers are f's servers by name, as stored.
func (f projectFile) servers() (map[string]json.RawMessage, error) {
	var m map[string]json.RawMessage
	if err := jsonsettings.Read(f.path, &m); err != nil {
		return nil, err
	}
	var servers map[string]json.RawMessage
	if raw, ok := m[f.key]; ok && string(raw) != "null" {
		if err := json.Unmarshal(raw, &servers); err != nil {
			return nil, fmt.Errorf("%s doesn't read: %s isn't an object", f.path, f.key)
		}
	}
	return servers, nil
}

// projectFiles are the files Ante reads a project's servers from in
// folder, the winning one first: the nearest .ante/settings.json (never
// Ante's own, ante.ProjectSettings) and the nearest .mcp.json; none for
// a folder that isn't absolute.
func projectFiles(folder string) []projectFile {
	if !filepath.IsAbs(folder) {
		return nil
	}
	var out []projectFile
	if p := ante.ProjectSettings(folder); p != "" {
		out = append(out, projectFile{path: p, key: "mcp_servers"})
	}
	for dir := realpath.Of(folder); ; dir = filepath.Dir(dir) {
		if p := filepath.Join(dir, ".mcp.json"); regular(p) {
			out = append(out, projectFile{path: p, key: "mcpServers"})
			break
		}
		if dir == filepath.Dir(dir) {
			break
		}
	}
	return out
}

// regular says path is a regular file, a link followed.
func regular(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.Mode().IsRegular()
}

// projectRows are folder's project servers as the page lists them, each
// file's by name, one a higher file has too shadowed. A file that doesn't
// read is left out, logged, as PiG's is: yours and the other file's still
// list.
func projectRows(folder string) []model.MCPServer {
	var out []model.MCPServer
	seen := map[string]bool{}
	for _, f := range projectFiles(folder) {
		servers, err := f.servers()
		if err != nil {
			slog.Warn("leaving out a project's MCP servers", "err", err)
			continue
		}
		for _, name := range slices.Sorted(maps.Keys(servers)) {
			config := shown(servers[name])
			if f.claudes() {
				config = string(servers[name]) // Claude's format is the form's
			}
			out = append(out, model.MCPServer{Name: name, Scope: "project", Source: f.path, Config: config, Shadowed: seen[name]})
			seen[name] = true
		}
	}
	return out
}

// holding is the project's file that has name, the one Ante uses.
func holding(folder, name string) (projectFile, error) {
	for _, f := range projectFiles(folder) {
		servers, err := f.servers()
		if err != nil {
			return projectFile{}, err
		}
		if _, ok := servers[name]; ok {
			return f, nil
		}
	}
	return projectFile{}, fmt.Errorf("the project has no server named %s here", name)
}

// addToProject adds a server to the nearest .ante/settings.json, or one
// made in folder: refused when a project's file has the name, by an Ante
// too old to read it, and where the folder's .ante is Ante's own.
func (a Ante) addToProject(ctx context.Context, folder, name, config string) error {
	raw, err := normalize(config)
	if err != nil {
		return err
	}
	if err := a.readsProjects(ctx); err != nil {
		return err
	}
	if f, err := holding(folder, name); err == nil {
		return fmt.Errorf("%s already has a server named %s", f.path, name)
	}
	f := projectFile{path: filepath.Join(folder, ".ante", "settings.json"), key: "mcp_servers"}
	if p := ante.ProjectSettings(folder); p != "" {
		f.path = p
	} else if ante.Own(filepath.Dir(f.path)) {
		// The folder's .ante is Ante's home (the folder is your home
		// folder, say): its settings.json is yours, which only
		// ante.EditSettings writes, under Ante's lock.
		return fmt.Errorf("%s is your own Ante settings, not a project's: add the server as yours", f.path)
	}
	return f.edit(func(servers map[string]json.RawMessage) error {
		if _, ok := servers[name]; ok {
			return fmt.Errorf("%s already has a server named %s", f.path, name)
		}
		servers[name] = raw
		return nil
	})
}

// changeInProject replaces (raw config) or removes (none) a project's
// server in the file that has it: Ante's format in .ante/settings.json,
// Claude's, as the form sends it, in .mcp.json.
func changeInProject(folder, name string, config *string) error {
	f, err := holding(folder, name)
	if err != nil {
		return err
	}
	var raw json.RawMessage
	if config != nil {
		if raw, err = projectConfig(f, *config); err != nil {
			return err
		}
	}
	return f.edit(func(servers map[string]json.RawMessage) error {
		if _, ok := servers[name]; !ok {
			return fmt.Errorf("%s has no server named %s", f.path, name)
		}
		if raw == nil {
			delete(servers, name)
		} else {
			servers[name] = raw
		}
		return nil
	})
}

// projectConfig is config as f keeps it: Ante's (normalize), or Claude's
// for a .mcp.json, its nulls left out.
func projectConfig(f projectFile, config string) (json.RawMessage, error) {
	if !f.claudes() {
		return normalize(config)
	}
	var cfg map[string]any
	if err := json.Unmarshal([]byte(config), &cfg); err != nil || cfg == nil {
		return nil, errors.New("the config isn't a JSON object")
	}
	for k, v := range cfg {
		if v == nil {
			delete(cfg, k)
		}
	}
	return json.Marshal(cfg)
}

// readsProjects refuses an Ante older than projectSince, which wouldn't
// read a server added to a project's file.
func (a Ante) readsProjects(ctx context.Context) error {
	old, err := a.tooOld(ctx)
	if err != nil {
		return err
	}
	if old != "" {
		return fmt.Errorf("Ante %s reads no project's MCP servers (%s does): run `ante update`, or add it for you", old, projectSince)
	}
	return nil
}

// versions are what `ante --version` said, by the binary as it was then
// (its path, size and time): a list asks for each folder.
var versions sync.Map // string → string

// tooOld is the chats' Ante's version when it is older than projectSince,
// so reads no project's servers; "" for a newer one, one whose version
// doesn't read, or none to ask (no Run).
func (a Ante) tooOld(ctx context.Context) (string, error) {
	if a.Run == nil {
		return "", nil
	}
	r, err := a.Run()
	if err != nil {
		return "", err
	}
	key := ""
	if fi, err := os.Stat(r.CLI); err == nil {
		key = fmt.Sprint(r.CLI, "\x00", fi.Size(), "\x00", fi.ModTime().UnixNano())
	}
	v, ok := versions.Load(key)
	if !ok || key == "" {
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, r.CLI, "--version") //nolint:gosec // the user's ante
		cmd.Dir, cmd.Env = ante.Home(), r.Env
		procgroup.Bound(cmd)
		out, err := cmd.Output()
		if err != nil {
			return "", fmt.Errorf("asking ante its version: %w", err)
		}
		v = strings.TrimPrefix(strings.TrimSpace(string(out)), "ante ")
		if key != "" {
			versions.Store(key, v)
		}
	}
	text, _ := v.(string)
	if got := agentproc.Numbers(text); got != nil && slices.Compare(got, agentproc.Numbers(projectSince)) < 0 {
		return text, nil
	}
	return "", nil
}

// projectOnly refuses a sign-in to a server only a project has: Ante
// signs in to one only when run in its folder (its guide says; not seen
// working), which Nushi doesn't do.
func projectOnly(folder, name string, yours []model.MCPServer) error {
	if slices.ContainsFunc(yours, func(s model.MCPServer) bool { return s.Name == name }) {
		return nil
	}
	if _, err := holding(folder, name); err == nil {
		return fmt.Errorf("Ante signs in to a project's server only when run in its folder, which Nushi doesn't do: "+
			"run `ante auth login %s` in %s in a terminal", name, folder)
	}
	return fmt.Errorf("Ante has no server named %s", name)
}
