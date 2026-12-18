// Package codexmcp shows and changes the MCP servers Codex uses
// (docs/facts/codex.md's Your MCP servers, Codex 0.160.1 to 0.178.0):
// yours, [mcp_servers.<name>] tables in $CODEX_HOME/config.toml, and a
// project's, in the .codex/config.toml of each folder from the project
// root down, which Nushi's chats always load (they open every thread
// trusted). A server is a command ("command", "args", "env") or a
// streamable HTTP URL ("url", "http_headers", "bearer_token_env_var"),
// with an "enabled" switch and an OAuth sign-in; Codex has no legacy SSE.
//
// Everything goes through Codex itself, never Nushi's reading of its
// TOML: the list through its app-server's config/read (read.go), which
// parses every layer by Codex's own rules and runs nothing; a change
// through its own config writer, config/batchWrite, run on a copy of
// config.toml and swapped in once Codex reads the result back as meant
// (change.go); the check through its thread-less mcpServerStatus/list
// in an empty folder (check.go); sign-in through `codex mcp login` and
// `logout` (login.go). Codex's writer changes only your file, so a
// project's file is changed as a copy standing for yours (project.go).
package codexmcp

import (
	"errors"
	"regexp"

	"github.com/afrase/codex-acp-go/appserver"

	"github.com/afrase/nushi/internal/model"
)

// Codex is Codex's MCP config.
type Codex struct {
	// Run finds the codex the chats run and their environment, or why
	// Codex can't run.
	Run func() (model.AgentRun, error)
	// spawn starts the app-server (nil: the real one, spawn); a test's
	// is a fake.
	spawn appserver.Spawner
}

// codexName is the name Codex takes for a server: letters, digits and
// -_:@/. (docs/facts/codex.md), not starting with -, which its CLI would
// read as a flag.
var codexName = regexp.MustCompile(`^[A-Za-z0-9_:@/.][A-Za-z0-9_:@/.-]*$`)

// NameError says why Codex doesn't take name, or nil (mcp's namer).
func (Codex) NameError(name string) error {
	if !codexName.MatchString(name) {
		return errors.New("a Codex server's name can only have letters, digits and - _ : @ / ., and can't start with -")
	}
	return nil
}

// Shape is yours and a project's to add, edit and remove, an "enabled"
// switch in the file that has the server (yours reaching every folder, a
// project's everyone on it), sign-in, and no legacy SSE (mcp.Config).
func (Codex) Shape() model.MCPShape {
	return model.MCPShape{Scopes: []string{"user", "project"}, Switch: true, UserSwitch: model.SwitchEverywhere, ProjectShared: true}
}

// Project is folder's project root as Codex finds it by default (the
// nearest folder with a .git): a change to a project's file reaches the
// chats under it. A project_root_markers of yours isn't read here.
func (Codex) Project(folder string) string { return projectRoot(folder, defaultMarkers) }

// ChecksInFolder is false: Check runs Codex in an empty temp folder,
// where it reads no folder's config and runs none of its servers
// (mcp.Config).
func (Codex) ChecksInFolder() bool { return false }

// ChecksByScope is true: Check says each result's scope (mcp's byScope),
// so a result for your server isn't taken for a project's of its name.
func (Codex) ChecksByScope() bool { return true }
