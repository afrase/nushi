// Package deshi runs deshi (github.com/afrase/deshi) as one of Nushi's
// agents. It is a Go library, so its chats run in the daemon's own process:
// no CLI, no process of the agent's and no ACP (ADR 0173). The package maps
// the library's numbered events, and its history of a chat, to the events a
// chat takes (model.AgentEvent), and meets the chats feature's Agent by
// shape. What deshi does is in docs/facts/deshi.md.
//
// The library runs on macOS and Linux. On Windows the package builds
// without it, and the agent says that it doesn't run there.
package deshi

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/tools"
)

// Harness is deshi as Nushi runs it, for the chats feature's interfaces.
type Harness struct{}

// Info is what Harness is. It has no Resume: deshi's CLI can't show a chat in
// a terminal yet. A chat that moves is a fork whose commands run in the new
// folder, which the library tells the model.
func (Harness) Info() model.HarnessInfo {
	return model.HarnessInfo{Name: "deshi", Title: "Deshi", ClientMCP: true, Moves: true, SteerAtOnce: true, Continues: true, RewindsInPlace: true,
		PricesRequests: true, QuestionTool: questionTool, OtherSuffix: otherSuffix, OtherNotes: model.NotesOnOne}
}

// questionTool is the one of Nushi's tools that asks the user (askTool).
const questionTool = "ask"

// otherSuffix names the box for the user's own words in a question's form.
const otherSuffix = "_custom"

// ToolsServer is the name of the server that Nushi's own tools are in, which no
// server of the user's or a project's can have.
const ToolsServer = "nushi"

// Tools are Nushi's own, which a chat's sessions get by a key (tools.Service).
type Tools interface {
	Granted(key string) ([]tools.Tool, tools.Grant, error)
	Call(ctx context.Context, key, tool string, arguments json.RawMessage) (string, error)
	// Seen says that the key's session is one that a person sees, who can
	// answer a question.
	Seen(key string) bool
	// IssueKey is the linked Jira key, or "" for an unlinked chat.
	IssueKey(key string) string
}

// Wishes read what the user set for Deshi, each time it is needed. One that is
// nil is as nothing set.
type Wishes struct {
	Prompt              func() string            // replaces the default for new chats in Nushi
	Instructions        func() string            // after it and Nushi's part
	ProjectInstructions func(folder string) bool // whether to load AGENTS.md or CLAUDE.md
	LivePlans           func() bool              // whether to offer the live checklist
	PruneContext        func() bool              // whether the model may omit old tool outputs
	ModelsDev           func() bool              // whether models are looked up on models.dev
	Catalog             string                   // the address of that list (ModelsDev); "" for none
}

// ModelsDev is the address of the public list of models at models.dev.
const ModelsDev = "https://models.dev/api.json"

// Ask puts a form to the user and waits for the answer (chats.Ask).
type Ask = func(context.Context, *acp.CreateElicitationRequest) (*acp.CreateElicitationResponse, error)

const contextCounts = "deshi/context"

// Context gives the idle chat's Context card counts only. The separate,
// local Inspect call is the only one that can read actual text.
func (Harness) Context(ctx context.Context, call func(context.Context, string, any, any) error, id string) (model.ContextUsage, error) {
	var out model.ContextUsage
	err := call(ctx, contextCounts, id, &out)
	return out, err
}

// stopCommand is an extension of an Agent's Call: it ends a command
// that runs in the background, with all that it started.
const stopCommand = "deshi/stopCommand"

// stopParams are stopCommand's.
type stopParams struct{ Session, Call string }

// EndTask stops the command taskID, which runs in the background, with no
// turn of the agent's (chats.TaskStopper).
func (Harness) EndTask(ctx context.Context, call func(ctx context.Context, method string, params, result any) error, sessionID, taskID string) error {
	return call(ctx, stopCommand, stopParams{Session: sessionID, Call: taskID}, nil)
}

// errGone is a chat deshi no longer has.
var errGone = errors.New("Deshi no longer has this chat")

// ForkAt says how to fork a chat at one of the agent's messages or calls:
// with its id (chats.Forker).
func (Harness) ForkAt(*acp.InitializeResponse) func(itemID string) model.Meta {
	return model.ForkAfterMeta
}

// Gone says err is deshi's word that it no longer has a session
// (chats.GoneReader).
func (Harness) Gone(err error) bool { return errors.Is(err, errGone) }

// Home is deshi's folder of chats and connections, which its CLI uses too:
// DESHI_HOME, else ~/.deshi. "" when there is no home folder to look in.
func Home() string {
	if dir := os.Getenv("DESHI_HOME"); dir != "" {
		return dir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".deshi")
}
