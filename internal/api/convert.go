package api

import (
	"time"

	"github.com/afrase/nushi/internal/features/chats"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/model"
)

// Conversions between the features' model types and the API's.

// messageProto is a message handed back to send again (Rewind, Unqueue,
// a cancelled turn's take-back): its images always whole.
func messageProto(m model.Message) *nushiv1.QueuedMessage {
	return queuedProto(m, false)
}

// queuedProto is a message for the API; with refs, its larger images go
// as references (imageProto), as an item's do.
func queuedProto(m model.Message, refs bool) *nushiv1.QueuedMessage {
	out := &nushiv1.QueuedMessage{Id: m.ID, Text: m.Text, Files: m.Files, ToSubagent: m.To, FromChat: fromChatProto(m.FromChat)}
	if m.ToSubagent != nil {
		out.ToSubagentName, out.ToSubagentStop = m.ToSubagent.Agent, m.ToSubagent.Stop
	}
	for _, img := range m.Images {
		out.Images = append(out.Images, imageProto(img, refs))
	}
	return out
}

// queueProto is a chat's queue for the API. It goes to every client on
// each change of the queue, and the app only counts its images, so with
// refs a queued screenshot goes as its hash, not its bytes (ADR 0099).
func queueProto(q []model.Message, refs bool) *nushiv1.ChatQueue {
	out := &nushiv1.ChatQueue{}
	for _, m := range q {
		out.Messages = append(out.Messages, queuedProto(m, refs))
	}
	return out
}

var itemKinds = map[model.ItemKind]nushiv1.ItemKind{
	model.UserMessage:  nushiv1.ItemKind_ITEM_KIND_USER_MESSAGE,
	model.AgentMessage: nushiv1.ItemKind_ITEM_KIND_AGENT_MESSAGE,
	model.ToolCall:     nushiv1.ItemKind_ITEM_KIND_TOOL_CALL,
	model.Permission:   nushiv1.ItemKind_ITEM_KIND_PERMISSION,
	model.Question:     nushiv1.ItemKind_ITEM_KIND_QUESTION,
	model.Thought:      nushiv1.ItemKind_ITEM_KIND_THOUGHT,
	model.Plan:         nushiv1.ItemKind_ITEM_KIND_PLAN,
	model.Notice:       nushiv1.ItemKind_ITEM_KIND_NOTICE,
}

var fieldTypes = map[model.FieldType]nushiv1.FieldType{
	model.Text:    nushiv1.FieldType_FIELD_TYPE_TEXT,
	model.Choice:  nushiv1.FieldType_FIELD_TYPE_CHOICE,
	model.Choices: nushiv1.FieldType_FIELD_TYPE_CHOICES,
	model.Number:  nushiv1.FieldType_FIELD_TYPE_NUMBER,
	model.Integer: nushiv1.FieldType_FIELD_TYPE_INTEGER,
	model.Boolean: nushiv1.FieldType_FIELD_TYPE_BOOLEAN,
}

// toProto is an event for the API; with refs, its item's larger images go
// as references (imageProto).
func toProto(e model.Event, refs bool) *nushiv1.EventsResponse {
	out := &nushiv1.EventsResponse{ChatId: e.ChatID, Seq: e.Seq}
	switch {
	case e.Item != nil:
		out.Kind = &nushiv1.EventsResponse_Item{Item: &nushiv1.ItemEvent{Item: itemProto(e.Item, refs), Append: e.Append, Index: int32(e.Index), WorkflowEnded: e.WorkflowEnded}}
	case e.Record != nil:
		out.Kind = &nushiv1.EventsResponse_Chat{Chat: chatProto(*e.Record)}
	case e.Config != nil:
		out.Kind = &nushiv1.EventsResponse_Config{Config: &nushiv1.ChatConfig{Options: configProto(e.Config)}}
	case e.Status != nil:
		out.Kind = &nushiv1.EventsResponse_Status{Status: statusProto(*e.Status)}
	case e.Usage != nil:
		out.Kind = &nushiv1.EventsResponse_Usage{Usage: usageProto(*e.Usage)}
	case e.Removed:
		out.Kind = &nushiv1.EventsResponse_Removed{Removed: true}
	case e.Cut != "":
		out.Kind = &nushiv1.EventsResponse_Cut{Cut: e.Cut}
	case e.Dropped != "":
		out.Kind = &nushiv1.EventsResponse_Dropped{Dropped: e.Dropped}
	case e.Show != "":
		out.Kind = &nushiv1.EventsResponse_Show{Show: e.Show}
	case e.ShowURL != "":
		out.Kind = &nushiv1.EventsResponse_ShowUrl{ShowUrl: e.ShowURL}
	case e.Servers != "":
		out.Kind = &nushiv1.EventsResponse_ServersChanged{ServersChanged: e.Servers}
	case e.Queue != nil:
		out.Kind = &nushiv1.EventsResponse_Queue{Queue: queueProto(*e.Queue, refs)}
	case e.Commands != nil:
		out.Kind = &nushiv1.EventsResponse_Commands{Commands: &nushiv1.ChatCommands{Commands: commandsProto(e.Commands)}}
	case e.Remote != nil:
		out.Kind = &nushiv1.EventsResponse_Remote{Remote: remoteProto(*e.Remote)}
	case e.Update != nil:
		out.Kind = &nushiv1.EventsResponse_Update{Update: updateProto(*e.Update)}
	case e.Terminals != nil:
		out.Kind = &nushiv1.EventsResponse_Terminals{Terminals: &nushiv1.ChatTerminals{Terminals: terminalsProto(*e.Terminals)}}
	case e.Related != nil:
		out.Kind = &nushiv1.EventsResponse_RelatedWorktrees{RelatedWorktrees: &nushiv1.ChatRelatedWorktrees{Worktrees: relatedProto(*e.Related)}}
	case e.Assistant != nil:
		out.Kind = &nushiv1.EventsResponse_Assistant{Assistant: assistantProto(*e.Assistant)}
	case e.SchedulesChanged:
		out.Kind = &nushiv1.EventsResponse_SchedulesChanged{SchedulesChanged: true}
	case e.TodoChanged:
		out.Kind = &nushiv1.EventsResponse_TodoChanged{TodoChanged: true}
	case e.LimitsChanged:
		out.Kind = &nushiv1.EventsResponse_LimitsChanged{LimitsChanged: true}
	}
	return out
}

// itemProto is an item for the API; with refs, its larger images go as
// references (imageProto).
func itemProto(it *model.Item, refs bool) *nushiv1.Item {
	summary, actions := chats.InspectCall(it)
	out := &nushiv1.Item{Id: it.ID, Kind: itemKinds[it.Kind], Text: it.Text,
		Title: it.Title, ToolKind: it.ToolKind, Status: it.Status, Answer: it.Answer, Parent: it.Parent, Agent: it.Agent, Tool: it.Tool,
		Prompt: it.Prompt, Model: it.Model, Effort: it.Effort, RanModel: it.RanModel, AgentId: it.AgentID, ToSubagentName: it.ToSubagentName,
		ToSubagent: it.ToSubagent, ToSubagentState: it.ToSubagentState, ToSubagentStop: it.ToSubagentStop,
		Rewindable: it.Rewindable, Steered: it.Steered, Forkable: chats.Forkable(*it), Report: it.Report, Sent: unixMs(it.Sent), Started: unixMs(it.Started), Ended: unixMs(it.Ended),
		CommandSummary: summary,
		Input:          it.Input, RawOutput: it.RawOutput, Files: it.Files, ServerCommand: it.ServerCommand,
		McpServer: it.MCPServer, McpTool: it.MCPTool, Scheduled: it.Scheduled, Quiet: it.Quiet, Compaction: it.Compaction, TooLong: it.TooLong, Unfinished: it.Unfinished, OfMessage: it.OfMessage,
		FromChat: fromChatProto(it.FromChat), QuestionCall: it.QuestionCall, RetriedWhy: it.RetriedWhy}
	if actions != (chats.PullActions{}) {
		out.PullActions = &nushiv1.PullCallActions{Push: actions.Push, Creates: actions.Creates, Merge: actions.Merge, MergeNumber: actions.MergeNumber}
	}
	if sh := it.BackgroundCommand; sh != nil {
		out.BackgroundCommand = &nushiv1.BackgroundCommand{Id: sh.ID, State: string(sh.State), Started: unixMs(sh.Started), Ended: unixMs(sh.Ended), Output: sh.Output, End: sh.End}
	}
	if !it.Again.IsZero() {
		out.Again = it.Again.UnixMilli()
	}
	if w := it.WorksIn; w != nil {
		out.WorksIn = &nushiv1.WorksIn{Path: w.Path}
	}
	if w := it.Workflow; w != nil && w.State != "" { // unset until the run is followed, as the proto says
		out.Workflow = workflowProto(*w)
	}
	if sa := it.Subagent; sa != nil {
		out.Subagent = &nushiv1.Subagent{State: string(sa.State), Started: unixMs(sa.Started), Ended: unixMs(sa.Ended), Result: sa.Result, Session: sa.Session,
			Worked: sa.Worked.Milliseconds(), WorkingSince: unixMs(sa.Working), Tokens: sa.Tokens}
	}
	if f := it.Findings; f != nil {
		out.Findings = &nushiv1.Findings{Level: f.Level}
		for _, x := range f.Items {
			out.Findings.Items = append(out.Findings.Items, &nushiv1.Finding{File: x.File, Line: int32(x.Line),
				Summary: x.Summary, ShortSummary: x.ShortSummary, FailureScenario: x.FailureScenario,
				Category: x.Category, Verdict: x.Verdict, Outcome: x.Outcome})
		}
	}
	out.Options = optionsProto(it.Options)
	out.Paths = sendablePaths(it.Paths)
	for _, img := range it.Images {
		out.Images = append(out.Images, imageProto(img, refs))
	}
	for _, e := range it.Plan {
		out.Plan = append(out.Plan, &nushiv1.PlanEntry{Content: e.Content, Status: e.Status})
	}
	for _, d := range it.Diffs {
		if sendable(d.Path) {
			out.Diffs = append(out.Diffs, &nushiv1.FileChange{Path: d.Path, Status: d.Status, OldText: d.Old, NewText: d.New})
		}
	}
	for _, f := range it.Fields {
		out.Fields = append(out.Fields, &nushiv1.Field{Id: f.ID, Title: f.Title, Description: f.Description,
			Type: fieldTypes[f.Type], Options: optionsProto(f.Options), Required: f.Required, Values: f.Values, OtherFor: f.OtherFor, Note: f.Note, Replaces: f.Replaces})
	}
	return out
}

func commandsProto(cmds []model.Command) []*nushiv1.Command {
	var out []*nushiv1.Command
	for _, c := range cmds {
		out = append(out, &nushiv1.Command{Name: c.Name, Description: c.Description, Hint: c.Hint})
	}
	return out
}

func usageProto(u model.Usage) *nushiv1.Usage {
	return &nushiv1.Usage{ContextUsed: u.Used, ContextSize: u.Size, Cost: u.Cost, EstimatedUsd: u.Estimate, Currency: u.Currency,
		InputTokens: u.Input, OutputTokens: u.Output, CachedReadTokens: u.CachedRead, CachedWriteTokens: u.CachedWrite}
}

func statusProto(st model.Status) *nushiv1.ChatStatus {
	out := &nushiv1.ChatStatus{Busy: st.Busy, Waiting: st.Waiting, CanFork: st.CanFork, CanWriteCommit: st.CanWriteCommit, Images: st.Images, CanRewind: st.CanRewind,
		McpChanged: st.MCPChanged, Started: unixMs(st.Started), CanAskContext: st.CanAskContext, Asleep: st.Asleep, CanSleep: st.CanSleep, ReopenFailed: st.ReopenFailed, SessionGone: st.SessionGone,
		Background: int32(st.Background), Ended: turnEndProto[st.Ended], Failure: st.Failure, Workflows: int32(st.Workflows), OwnTurn: st.OwnTurn, SideChat: st.Side,
		Quiet: st.Quiet}
	if v := st.CurrentModel; v.Value != "" {
		out.CurrentModel = &nushiv1.ConfigValue{Value: v.Value, Name: v.Name, Group: v.Group}
	}
	if st.Timed { // unset when not known, as the proto says
		out.Worked, out.WorkingSince = new(st.Worked.Milliseconds()), unixMs(st.Working)
	}
	return out
}

// turnEndProto is each turn's end as the API says it.
var turnEndProto = map[model.TurnEnd]nushiv1.TurnEnd{
	model.NotEnded:    nushiv1.TurnEnd_TURN_END_UNSPECIFIED,
	model.TurnDone:    nushiv1.TurnEnd_TURN_END_DONE,
	model.TurnFailed:  nushiv1.TurnEnd_TURN_END_FAILED,
	model.TurnStopped: nushiv1.TurnEnd_TURN_END_STOPPED,
}

// unixMs is t in Unix milliseconds, 0 for the zero time.
func unixMs(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}

func optionsProto(opts []model.Option) []*nushiv1.Option {
	var out []*nushiv1.Option
	for _, o := range opts {
		out = append(out, &nushiv1.Option{Id: o.ID, Name: o.Name, Kind: o.Kind, Description: o.Description, Preview: o.Preview})
	}
	return out
}

func configProto(opts []model.ConfigOption) []*nushiv1.ConfigOption {
	var out []*nushiv1.ConfigOption
	for _, o := range opts {
		co := &nushiv1.ConfigOption{Id: o.ID, Name: o.Name, Description: o.Description,
			Category: o.Category, Type: o.Type, Current: o.Current, Pending: o.Pending, Note: o.Note.Text, NoteMore: o.Note.More}
		if o.Note.Page != (model.Option{}) {
			co.NotePage = optionsProto([]model.Option{o.Note.Page})[0]
		}
		for _, v := range o.Values {
			co.Values = append(co.Values, &nushiv1.ConfigValue{Value: v.Value, Name: v.Name, Description: v.Description, Group: v.Group, IsDefault: v.Default})
		}
		out = append(out, co)
	}
	return out
}

// fromChatProto is the chat a message came from (ADR 0170), or nil.
func fromChatProto(f *model.FromChat) *nushiv1.FromChat {
	if f == nil {
		return nil
	}
	return &nushiv1.FromChat{Id: f.ID, Title: f.Title, Ended: f.Ended}
}

func chatProto(s model.ChatRecord) *nushiv1.Chat {
	out := &nushiv1.Chat{Id: s.ID, Agent: s.Agent, Folder: s.Folder, Title: s.DisplayTitle(),
		CreatedUnixMs: s.Created.UnixMilli(), Archived: s.Archived, SessionId: s.SessionID, Scratch: s.Scratch, Done: s.Done, Pin: int32(s.Pin), Color: s.Color, ArchivedUnixMs: unixMs(s.ArchivedAt), Assistant: s.Assistant, Todo: s.Todo,
		StartedBy: s.StartedBy}
	if !s.Updated.IsZero() {
		out.UpdatedUnixMs = s.Updated.UnixMilli()
	}
	for _, p := range s.Pins {
		out.PinnedMessages = append(out.PinnedMessages, p.Item)
		out.MessagePins = append(out.MessagePins, &nushiv1.MessagePin{ItemId: p.Item, Title: p.Title})
	}
	out.Worktree = worktreeProto(s.Worktree)
	if is := s.Issue; is != nil {
		out.JiraSite, out.JiraKey = is.Site, is.Key
	}
	out.Github, out.Pull, out.Pulls = linkProto(s.GitHub), linkProto(s.PullLink()), pullsProto(s)
	return out
}

// worktreeProto is wt, nil for none and for one that can't be sent as it
// is: a client reads its folder and branch by name. git.Worktrees.Found
// doesn't record such a worktree, so this is for one already stored, or a
// branch an agent renamed under its chat.
func worktreeProto(wt *model.Worktree) *nushiv1.Worktree {
	if wt == nil || !sendable(wt.Repo, wt.Path, wt.Branch, wt.Base) {
		return nil
	}
	return &nushiv1.Worktree{Repo: wt.Repo, Path: wt.Path, Branch: wt.Branch, Base: wt.Base, BaseCommit: wt.BaseCommit, Found: wt.Found}
}

// worktreeStateProto is what removing a worktree would lose, or why that
// can't be told (err).
func worktreeStateProto(st model.WorktreeState, err error) *nushiv1.WorktreeState {
	out := &nushiv1.WorktreeState{Gone: st.Gone, Changed: int32(st.Changed), Ignored: int32(st.Ignored), Commits: int32(st.Commits), Detached: int32(st.Detached), BranchGone: st.BranchGone}
	if err != nil {
		out.Error = err.Error()
	}
	return out
}

// assistantProto is the assistant for the API.
func assistantProto(a model.Assistant) *nushiv1.Assistant {
	return &nushiv1.Assistant{On: a.On, ChatId: a.ChatID, Agent: a.Agent, Home: a.Home, Problem: a.Problem,
		OffersOff: a.OffersOff, OffersProblem: a.OffersProblem, AgentNext: a.AgentNext,
		AgentNextSideChat: a.AgentNextSideChat, AgentProblem: a.AgentProblem}
}

// dreamProto is a dream run for the API.
func dreamProto(d *model.Dream) *nushiv1.Dream {
	files := make([]*nushiv1.DreamFile, 0, len(d.Files))
	for _, f := range d.Files {
		files = append(files, &nushiv1.DreamFile{Path: f.Path, Added: f.Added, Removed: f.Removed, More: int32(f.More)})
	}
	return &nushiv1.Dream{Run: d.Run, Commit: d.Commit, Before: d.Before, Started: unixMs(d.Started), Ended: unixMs(d.Ended),
		Report: d.Report, Days: d.Days, Files: files, Added: int32(d.Added), Removed: int32(d.Removed),
		TrackedBefore: int32(d.TrackedBefore), ChatChanged: d.ChatChanged, NewRules: d.NewRules,
		Undone: unixMs(d.Undone), Restored: d.Restored, Kept: d.Kept, NoUndo: d.NoUndo}
}

// scheduleProto is a schedule for the API.
func scheduleProto(sc *model.Schedule) *nushiv1.Schedule {
	return &nushiv1.Schedule{File: sc.File, Name: sc.Name, When: sc.When, Words: sc.Words, On: sc.On, Dream: sc.Dream, Late: sc.Late, OnceADay: sc.OnceADay,
		Problem: sc.Problem, Added: unixMs(sc.Added), Next: unixMs(sc.Next), NextEnd: unixMs(sc.NextEnd),
		Last: scheduleRunProto(sc.Last), Running: scheduleRunProto(sc.Running)}
}

// scheduleRunProto is a schedule's run for the API; nil for none.
func scheduleRunProto(r *model.ScheduleRun) *nushiv1.ScheduleRun {
	if r == nil {
		return nil
	}
	return &nushiv1.ScheduleRun{Id: r.ID, File: r.File, Name: r.Name, Due: unixMs(r.Due), Started: unixMs(r.Started), Ended: unixMs(r.Ended),
		Outcome: string(r.Outcome), Note: r.Note, Report: r.Report}
}
