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
	return tools.Tool{Name: newTool, Annotations: hinted, Description: "Starts a new Nushi chat with a first message, its agent's first turn. " +
		"Use it when the user asks for a new chat, or to split work off into one. " +
		"For project, use a desktop sidebar project, a project from chats_list (including archived chats), or an open chat's folder. " +
		"The assistant and scratch chats must specify project. Otherwise it defaults to this chat's folder, including its worktree. worktree true gives it a new worktree and branch from that folder's last commit. agent is an agent's name as chats_list shows it; by default this chat's own. " + now +
		" model and effort are the new chat's alone; left out, that agent's remembered ones, and always its remembered mode. " +
		"One the agent doesn't offer is refused with the list of those it does, and starts no chat. agents_list has the ids of the models each agent offers; the model chats_list shows can be another name. " +
		"The other agent gets only the text, after a tag naming this chat, so write a complete request. " +
		"notify works as chat_send's, with the same <nushi-chat-ended/> message. Returns the chat's id, model and effort.",
		InputSchema: tools.Schema(fmt.Sprintf(`"text":{"type":"string","minLength":1,"maxLength":%d,"description":"The first message."},`+
			`"title":{"type":"string","minLength":1,"maxLength":%d,"description":"The new chat's title: a few words, what sets this chat apart first, as the sidebar cuts a long one short. Chats started for parts of one job each name their part."},`+
			`"project":{"type":"string","maxLength":%d,"description":"A sidebar project, a project from chats_list, or an open chat's folder; this chat's folder when left out."},`+
			`"agent":{"type":"string","maxLength":%d,"description":"An agent's name as chats_list shows it; this chat's agent when left out."},`+
			`"model":{"type":"string","maxLength":%d,"description":"A model that agent offers, by its exact id from agents_list. Only when the user or the task asks for one; the agent's remembered model when left out."},`+
			`"effort":{"type":"string","maxLength":%d,"description":"A reasoning effort that model offers, such as low or high; the remembered one when left out."},`+
			`"worktree":{"type":"boolean","description":"True starts it in a new worktree on a branch of its own."},`+
			`"notify":{"type":"boolean","description":"True to be told once the new chat's turn has ended, and once more if commands it started ran on."}`, maxMessage, maxTitle, maxFolder, maxAgent, maxModel, maxEffort), "text", "title")}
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

// newArgs are chat_new's arguments. The schema asks for a title, but a
// call without one works: a session that listed the tool before it had
// one doesn't know it.
type newArgs struct {
	Text     string  `json:"text"`
	Title    *string `json:"title"`
	Project  string  `json:"project"`
	Agent    string  `json:"agent"`
	Model    string  `json:"model"`
	Effort   string  `json:"effort"`
	Worktree bool    `json:"worktree"`
	Notify   bool    `json:"notify"`
}

// bounded says no argument is longer than any it could name; the text and
// the title have refusals of their own.
func (a newArgs) bounded() bool {
	return len(a.Project) <= maxFolder && len(a.Agent) <= maxAgent && len(a.Model) <= maxModel && len(a.Effort) <= maxEffort
}

// newResult is chat_new's answer.
type newResult struct {
	ID      string `json:"id"`
	Project string `json:"project"`
	Agent   string `json:"agent"`
	Model   string `json:"model,omitempty"`
	Effort  string `json:"effort,omitempty"`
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
	if err := tools.Decode(raw, &args, "text", "title", "project", "agent", "model", "effort", "worktree", "notify"); err != nil || !args.bounded() {
		return "", errNewArgs
	}
	if err := textRefused(args.Text, errNewArgs); err != nil {
		return "", err
	}
	var name string
	if args.Title != nil {
		var err error
		if name, err = titleOf(*args.Title); err != nil {
			return "", err
		}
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
	folder, project, err := s.placeOf(caller, records, args.Project)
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
	if s.untrusted(agent.Name, folder) {
		return "", untrustedError(agent.Title)
	}
	start, cancel := context.WithTimeout(context.WithoutCancel(ctx), startWithin)
	defer cancel()
	made, err := s.chats.StartFrom(start, model.ChatStart{Agent: agent.Name, Folder: folder, StartedBy: g.Chat,
		Title: name, Model: strings.TrimSpace(args.Model), Effort: strings.TrimSpace(args.Effort), Worktree: args.Worktree})
	pick, refused := errors.AsType[*model.PickError](err)
	switch {
	case errors.Is(err, model.ErrRestarting):
		return "", errRestarting
	case refused:
		return "", pickRefusedError{agent: agent.Title, PickError: pick}
	case err != nil:
		return "", startError{title: agent.Title, why: startWhy(err, agent.Title)}
	}
	sent, err := s.chats.PromptFrom(start, made.ID, run, args.Text)
	if err != nil {
		// No chat is made of a start whose message was refused (the
		// setting turned off, a restart begun meanwhile).
		if err := s.chats.Unstart(start, made.ID); err != nil {
			slog.Info("a chat chat_new started stays", "chat", made.ID, "err", err)
		}
		return "", sendRefused(err)
	}
	out := newResult{ID: made.ID, Project: project, Agent: agent.Title, Model: made.Model, Effort: made.Effort, State: "working"}
	if !sent {
		out.State = "queued"
	}
	return marshal(out), nil
}

// untrusted says folder runs code of its own for agent that nobody trusted
// (ADR 0023): no session of it opens there unasked.
func (s *Set) untrusted(agent, folder string) bool {
	return s.deps.Untrusted != nil && s.deps.Untrusted(agent, folder)
}

func untrustedError(title string) error {
	return fmt.Errorf("That folder runs its own code for %s and nobody trusted it. Ask the user to start a %[1]s chat there.", title) //nolint:revive // shown as it is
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

// placeOf defaults to the caller's folder. An archived chat identifies
// its project but not a separate worktree, which may be gone or reused.
func (s *Set) placeOf(caller model.ChatRecord, records []model.ChatRecord, project string) (string, string, error) {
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
		if r.Scratch || r.Assistant || r.SideOf != nil {
			continue
		}
		switch {
		case !r.Archived && want == r.Folder:
			return want, r.ProjectFolder(), nil
		case want == r.ProjectFolder():
			return want, want, nil
		}
	}
	if s.deps.SidebarProject != nil && s.deps.SidebarProject(want) {
		return want, want, nil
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
