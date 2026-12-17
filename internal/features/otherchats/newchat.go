package otherchats

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/tools"
)

// startWithin bounds a new chat's start, its session's opening and its
// first message, on a context of its own: the request's may end sooner,
// and a session half opened would be a chat nobody asked for.
const startWithin = 90 * time.Second

// newListed is chat_new as MCP lists it, ready naming the agents a chat
// can start now.
func newListed(ready []string) tools.Tool {
	now := "No agent is ready now."
	if len(ready) > 0 {
		now = "Ready now: " + strings.Join(ready, ", ") + "."
	}
	return tools.Tool{Name: newTool, Annotations: hinted, Description: "Starts a new Nushi chat with a first message, which its agent gets as a turn of its own. " +
		"Use it when the user asks for a new chat, or to split work off into one. " +
		"project is a folder or project from chats_list, one that has an open chat; by default this chat's own folder, its worktree included " +
		"(required from the assistant's chat or a scratch chat). agent is an agent's name as chats_list shows it; by default this chat's own. " +
		now + " The chat runs in that agent's remembered mode and model. " +
		"The other agent gets the text as written, after a tag naming this chat, and nothing else, so write a complete request. " +
		"notify works as chat_send's. Returns the new chat's id once its session has opened and the message went, in a few seconds.",
		InputSchema: tools.Schema(fmt.Sprintf(`"text":{"type":"string","minLength":1,"maxLength":%d,"description":"The first message."},`+
			`"project":{"type":"string","maxLength":%d,"description":"A folder or project from chats_list; this chat's folder when left out."},`+
			`"agent":{"type":"string","maxLength":%d,"description":"An agent's name as chats_list shows it; this chat's agent when left out."},`+
			`"notify":{"type":"boolean","description":"True to get a turn of this chat's own once the new chat's turn has ended."}`, maxMessage, maxFolder, maxAgent), "text")}
}

// readyTitles are the titles of the agents a chat can start now.
func (s *Set) readyTitles() []string {
	var out []string
	for _, a := range s.chats.AgentStates() {
		if a.Ready {
			out = append(out, a.Title)
		}
	}
	return out
}

// newArgs are chat_new's arguments.
type newArgs struct {
	Text    string `json:"text"`
	Project string `json:"project"`
	Agent   string `json:"agent"`
	Notify  bool   `json:"notify"`
}

// newResult is chat_new's answer.
type newResult struct {
	ID      string `json:"id"`
	Project string `json:"project"`
	Agent   string `json:"agent"`
	State   string `json:"state"` // "working", or "queued" behind a turn it started on its own
}

// startError is a start that failed: the agent sees why, the log only
// that it failed (tools.Logged), as why can quote the folder's files.
type startError struct{ title, why string }

func (e startError) Error() string  { return "Couldn't start " + e.title + ": " + e.why }
func (e startError) Logged() string { return "the chat's session didn't open" }

// newChat is chat_new for the chat g names.
func (s *Set) newChat(ctx context.Context, g tools.Grant, raw []byte) (string, error) {
	var args newArgs
	if err := tools.Decode(raw, &args, "text", "project", "agent", "notify"); err != nil || len(args.Project) > maxFolder || len(args.Agent) > maxAgent {
		return "", errNewArgs
	}
	if err := textRefused(args.Text, errNewArgs); err != nil {
		return "", err
	}
	if args.Notify && g.Side {
		return "", errNotifySide
	}
	records, err := s.chats.List()
	if err != nil {
		return "", errList
	}
	i := slices.IndexFunc(records, func(r model.ChatRecord) bool { return r.ID == g.Chat })
	if i < 0 {
		return "", errList
	}
	caller := records[i]
	folder, project, err := placeOf(caller, records, args.Project)
	if err != nil {
		return "", err
	}
	run, err := s.runFor(g, records, args.Notify)
	if err != nil {
		return "", err
	}
	agent, err := s.agentFor(caller, args.Agent)
	if err != nil {
		return "", err
	}
	if s.deps.Untrusted != nil && s.deps.Untrusted(agent.Name, folder) {
		return "", fmt.Errorf("That folder runs its own code for %s and nobody trusted it. Ask the user to start a %[1]s chat there.", agent.Title) //nolint:revive // shown as it is
	}
	start, cancel := context.WithTimeout(context.WithoutCancel(ctx), startWithin)
	defer cancel()
	id, err := s.chats.StartFrom(start, agent.Name, folder, g.Chat)
	switch {
	case errors.Is(err, model.ErrRestarting):
		return "", errRestarting
	case err != nil:
		return "", startError{title: agent.Title, why: startWhy(err, agent.Title)}
	}
	sent, err := s.chats.PromptFrom(start, id, run, args.Text)
	if err != nil {
		// No chat is made of a start whose message was refused (the
		// setting turned off, a restart begun meanwhile).
		if err := s.chats.Unstart(start, id); err != nil {
			slog.Info("a chat chat_new started stays", "chat", id, "err", err)
		}
		return "", sendRefused(err)
	}
	out := newResult{ID: id, Project: project, Agent: agent.Title, State: "working"}
	if !sent {
		out.State = "queued"
	}
	return marshal(out), nil
}

// startWhy is why a start failed, without the "couldn't start <agent>:"
// chats' error begins with (chats.ErrStart).
func startWhy(err error, title string) string {
	why := err.Error()
	for _, head := range []string{"couldn't start " + title + ": ", "couldn't start: "} {
		if rest, ok := strings.CutPrefix(why, head); ok {
			return rest
		}
	}
	return why
}

// placeOf is where a new chat of caller's starts: project, when it names
// the folder or the project of an open chat that is neither a scratch
// chat nor the assistant's (as the sidebar lists projects), else the
// caller's own folder, its worktree included; and the project it shows
// under. Neither the assistant's chat nor a scratch chat has a folder of
// its own to give.
func placeOf(caller model.ChatRecord, records []model.ChatRecord, project string) (string, string, error) {
	if project == "" {
		if caller.Assistant || caller.Scratch {
			return "", "", errNameProject
		}
		return caller.Folder, caller.ProjectFolder(), nil
	}
	want := filepath.Clean(project)
	if !filepath.IsAbs(want) {
		return "", "", errFolder
	}
	for _, r := range records {
		if r.Archived || r.Scratch || r.Assistant {
			continue
		}
		switch want {
		case r.Folder:
			return want, r.ProjectFolder(), nil
		case r.ProjectFolder():
			return want, want, nil
		}
	}
	return "", "", errFolder
}

// agentFor is the agent a new chat runs: the one name names, by its
// title or name in any case, else caller's own; refused, with the ready
// ones' titles, when it can't start now.
func (s *Set) agentFor(caller model.ChatRecord, name string) (model.AgentState, error) {
	all := s.chats.AgentStates()
	i := slices.IndexFunc(all, func(a model.AgentState) bool {
		if name == "" {
			return a.Name == caller.Agent
		}
		return strings.EqualFold(a.Title, name) || strings.EqualFold(a.Name, name)
	})
	if i >= 0 && all[i].Ready {
		return all[i], nil
	}
	ready := s.readyTitles()
	if len(ready) == 0 {
		return model.AgentState{}, errors.New("That agent can't start on this computer, and no other agent is ready.") //nolint:revive // shown as it is
	}
	return model.AgentState{}, fmt.Errorf("That agent can't start on this computer. Ready: %s.", strings.Join(ready, ", ")) //nolint:revive // shown as it is
}
