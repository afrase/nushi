package codexmcp

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

// A change runs Codex's writer on a copy of the file, read by the copy's
// app-server as its own config, where the keys Codex drops from a
// project's layer are live; and a project's file is anyone's on the
// repository. Run on Codex 0.172.0 (docs/facts/codex.md), an app-server
// doing only initialize, config/batchWrite and config/read on such a
// copy ran a provider's auth command and called its host, ran [otel]'s
// headers_helper and posted telemetry to the hosts it named, ran git
// against a [marketplaces] URL and made its databases where sqlite_home
// and log_dir pointed, all with the chats' environment, and its plugin
// sync ran git against GitHub whatever the file said. A project's copy
// also got a link to each file of its .codex folder that a path key
// named (model_instructions_file = "hooks.json"), under that name, in
// the home where Codex keeps files of its own. So the design is not
// overrides for the keys known to act, which a key a later Codex adds
// would slip past, but an allowlist of the top-level keys a project's
// file may hold for its copy to be run at all (copyKeys, projectKeys):
// any other key refuses the change before Codex starts. A project's copy
// holds its config.toml alone, Codex pointed at Nushi's own instructions
// file (copyInstructions). Under that, every copy's app-server, yours
// too, gets only the environment Codex needs to start (copyEnv) and
// overrides for what was seen acting (copyFlags): with those alone,
// every hostile file tried ran nothing, reached nothing and wrote
// nothing outside the copy's folder under a sandbox denying all three.
// What stays open: a later Codex acting as it starts on a key the
// allowlist lets through (an [mcp_servers] entry's command or
// http_headers_helper, which no app-server started for config alone,
// even with reloadUserConfig), with no secret in its environment.

// copySeed is a change's copy: fill puts its config.toml (and the files
// beside it) in the copy's home before Codex starts; project says the
// file is a project's, anyone's on the repository (copyEnv).
type copySeed struct {
	fill    func(home string) error
	project bool
}

// copyHome is the home a change's copy of config.toml is in, in dir.
func copyHome(dir string) string { return filepath.Join(dir, "home") }

// copyFlags turn off, for a copy's app-server, what the copied file
// would have it do as it starts: the file is read as the app-server's
// own config, so keys Codex drops from a project's file are live there
// (docs/facts/codex.md, run on Codex 0.172.0). Each closes what was seen:
// sqlite_home and log_dir made Codex create its databases where they
// pointed; the plugin sync ran git against every marketplace (a
// [marketplaces] entry's URL too) and looked up GitHub; [otel]'s
// exporters posted to the hosts they named and its headers_helper ran;
// model_provider's provider had its auth command run and its /models
// called. analytics is off as Codex's own help says a file can turn it
// on. A -c layer is never written, so the copy keeps every value the
// file holds. These are a second line: a project's file holding a key
// beyond the few Codex only reads is refused before Codex starts
// (projectKeys), and the app-server gets no secret (copyEnv).
func copyFlags(home, instructions string) []string {
	q := func(path string) string { b, _ := json.Marshal(path); return string(b) } // a JSON string is a TOML one
	kvs := []string{
		"sqlite_home=" + q(home), "log_dir=" + q(filepath.Join(home, "log")),
		"features.plugins=false",
		`otel.exporter="none"`, `otel.trace_exporter="none"`, `otel.metrics_exporter="none"`,
		"analytics.enabled=false",
		`model_provider="openai"`,            // built in: a file can't redefine it
		`mcp_oauth_credentials_store="file"`, // in the copy's home: no keyring
	}
	if instructions != "" {
		kvs = append(kvs, "model_instructions_file="+q(instructions))
	}
	var out []string
	for _, kv := range kvs {
		out = append(out, "-c", kv)
	}
	return out
}

// copyInstructions writes Nushi's own instructions file in dir, beside
// a project's copy's home, and returns its path, for copyFlags to name
// as model_instructions_file. Codex reads that key's file as its config
// loads, a relative one against its home, and fails without it: a
// project's copy gets nothing from the project but its config.toml,
// since a file of the project's linked into the home under a name Codex
// itself loads there (hooks.json, another .toml, rules/) would bring in
// what the allowlist keeps out. With the override Codex reads this file
// and never the one the project's file names (run on Codex 0.172.0:
// a FIFO and a missing hooks.json named there were never opened), and
// the copy keeps the file's value. Codex refuses an empty one.
func copyInstructions(dir string) (string, error) {
	path := filepath.Join(dir, "instructions.md")
	return path, os.WriteFile(path, []byte("Nushi changes this config's MCP servers.\n"), 0o600)
}

// copyEnv is a copy's app-server's environment: an allowlist of what
// Codex needs to start (run with none but CODEX_HOME and HOME on Codex
// 0.172.0), never Nushi's or a chat's whole environment, so nothing a
// copied file names (a provider's env_key, a server's bearer token
// variable, a program it runs) finds a key, a token, a proxy's password
// or the SSH agent. It keeps PATH, LANG and LC_*, the launcher's own
// variables (codex.Program's), and on Windows what its programs need
// to start; TMPDIR (TEMP and TMP) and CODEX_HOME are the copy's own.
// HOME is the temp folder for a project's file, so a path it names with
// ~ resolves inside it; for yours it stays your HOME, since Codex
// expands ~ in your path keys against it (model_instructions_file =
// "~/…", run) and the copy must read as your file does.
func copyEnv(env []string, dir, home string, project bool) []string {
	var out []string
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		if keptVar(name) || !project && homeVar(name) {
			out = append(out, kv)
		}
	}
	out = append(out, "TMPDIR="+dir, "CODEX_HOME="+home)
	if runtime.GOOS == "windows" {
		out = append(out, "TEMP="+dir, "TMP="+dir)
	}
	if project {
		out = append(out, "HOME="+dir)
		if runtime.GOOS == "windows" {
			out = append(out, "USERPROFILE="+dir)
		}
	}
	return out
}

// keptVar says a copy's app-server keeps the variable name (copyEnv).
func keptVar(name string) bool {
	if runtime.GOOS == "windows" {
		name = strings.ToUpper(name) // Windows' names ignore case
		if slices.Contains([]string{"SYSTEMROOT", "SYSTEMDRIVE", "WINDIR", "COMSPEC", "PATHEXT"}, name) {
			return true
		}
	}
	return slices.Contains([]string{"PATH", "LANG", "CODEX_PATH"}, name) ||
		strings.HasPrefix(name, "LC_") || strings.HasPrefix(name, "CODEX_MANAGED_")
}

// homeVar says name is the user's home folder's variable.
func homeVar(name string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(name, "USERPROFILE") || strings.EqualFold(name, "HOME")
	}
	return name == "HOME"
}

// copyKeys are the top-level keys a project's file may hold for its copy
// to be run: servers, and settings Codex reads only when a chat runs,
// each seen doing nothing as the copy's app-server started when set to
// do harm under a sandbox denying every exec, connection and write
// outside the copy's folder (docs/facts/codex.md): the instruction texts
// too, holding $(…), backticks and a leading !. Three are taken over by
// copyFlags: sqlite_home and log_dir, and mcp_oauth_credentials_store;
// a project's model_instructions_file, a file Codex reads as its config
// loads (seen reading one outside, a deny report), by copyInstructions.
var copyKeys = []string{
	"mcp_servers",
	"model", "review_model", "model_reasoning_effort", "model_reasoning_summary", "model_verbosity",
	"model_context_window", "model_auto_compact_token_limit", "plan_mode_reasoning_effort", "service_tier",
	"approval_policy", "approvals_reviewer", "sandbox_mode", "sandbox_workspace_write", "shell_environment_policy",
	"developer_instructions", "instructions", "compact_prompt", "model_instructions_file",
	"project_doc_max_bytes", "project_doc_fallback_filenames", "project_root_markers", "projects",
	"web_search", "tools", "hide_agent_reasoning", "show_raw_agent_reasoning", "tool_output_token_limit",
	"mcp_oauth_credentials_store", "sqlite_home", "log_dir",
}

// keyHarm says what Codex was seen doing, or would do, with a key a
// project's file may not bring to its copy, for the words.
var keyHarm = map[string]string{
	"notify":           "Codex runs it as a program",
	"model_providers":  "Codex runs a provider's sign-in command and calls its host",
	"model_provider":   "it picks the host Codex calls",
	"otel":             "Codex sends telemetry to the hosts it names and runs its headers_helper",
	"marketplaces":     "Codex fetches them with git",
	"chatgpt_base_url": "it names a host Codex calls",
	"openai_base_url":  "it names a host Codex calls",
	"hooks":            "they are programs Codex runs",
}

// projectKeys refuses a change to the project's file w, whose bytes are
// b0, when a top-level key it holds isn't in copyKeys (a dotted key or an
// inline table counts by its first part), or when it isn't TOML Nushi
// can read to tell, naming the file, the keys and name, the server to
// change by hand.
func projectKeys(w where, b0 []byte, name string) error {
	var top map[string]toml.Primitive
	if _, err := toml.Decode(string(b0), &top); err != nil {
		return fmt.Errorf("Nushi can't read %s to check which keys it sets, so nothing was saved: change %s in it yourself", w.file, name)
	}
	var keys []string
	for k := range top {
		if !slices.Contains(copyKeys, k) {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return nil
	}
	slices.SortFunc(keys, func(a, b string) int { // a key whose harm is known first
		_, ka := keyHarm[a]
		_, kb := keyHarm[b]
		switch {
		case ka && !kb:
			return -1
		case kb && !ka:
			return 1
		}
		return strings.Compare(a, b)
	})
	why, ok := keyHarm[keys[0]]
	if !ok {
		why = "Nushi lets through only keys Codex just reads"
	}
	return fmt.Errorf("%s sets %s, which Nushi doesn't have Codex load as your own config to change the file (%s), "+
		"so nothing was saved: change %s in it yourself", w.file, inWords(keys), why, name)
}

// inWords is keys as words: "a", "a and b", "a, b and c".
func inWords(keys []string) string {
	if len(keys) == 1 {
		return keys[0]
	}
	return strings.Join(keys[:len(keys)-1], ", ") + " and " + keys[len(keys)-1]
}
