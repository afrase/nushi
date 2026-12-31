package otherchats

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/tools"
)

// maxArchived is how many archived chats chats_list gives at a time.
const maxArchived = 50

// listListed is chats_list as MCP lists it.
func listListed() tools.Tool {
	return tools.Tool{Name: listTool, Description: "Lists the other Nushi chats, across projects, latest change first: each one's id, title, agent, model, folder, " +
		"state and last change, and where it has them its branch, pull requests, pin, color and started_here (this chat started it). " +
		"The state unread says a turn ended that the user hasn't looked at, failed that the last turn failed; neither says the work is finished. " +
		"Side chats and this chat are left out. With archived true, the archived chats instead, latest archived first, " + strconv.Itoa(maxArchived) + " at a time; before gives those archived earlier.",
		InputSchema: tools.Schema(fmt.Sprintf(`"archived":{"type":"boolean","description":"True for the archived chats."},`+
			`"before":{"type":"string","maxLength":%d,"description":"Archived chats only: an RFC 3339 time, such as the archived of the last one given, or a date YYYY-MM-DD for that day's start."}`, maxTime))}
}

// listed is a chat as chats_list gives it.
type listed struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Agent   string   `json:"agent"`
	Model   string   `json:"model,omitempty"`
	Folder  string   `json:"folder"`
	Project string   `json:"project,omitempty"` // a worktree's chat's: its repository's folder, as the sidebar groups it
	Branch  string   `json:"branch,omitempty"`  // its worktree's
	Pulls   []string `json:"pulls,omitempty"`   // "garden/bakery-site#12"
	State   string   `json:"state"`
	Pinned  bool     `json:"pinned,omitempty"`
	Color   string   `json:"color,omitempty"`
	Started bool     `json:"started_here,omitempty"` // the caller's agent started it (chat_new)
	Updated string   `json:"updated"`
	// Archived is when, to the nanosecond: one call archives several chats
	// within a second, and as before it must name one of them.
	Archived string `json:"archived,omitempty"`
}

// listAnswer is chats_list's answer. More says that chats archived earlier
// were left out.
type listAnswer struct {
	Chats []listed `json:"chats"`
	More  bool     `json:"more,omitempty"`
}

// list is every chat but self that isn't archived, newest change first, or
// a page of the archived ones, as JSON.
func (s *Set) list(self string, raw json.RawMessage) (string, error) {
	var args struct {
		Archived bool   `json:"archived"`
		Before   string `json:"before"`
	}
	if err := tools.Decode(raw, &args, "archived", "before"); err != nil || len(args.Before) > maxTime || args.Before != "" && !args.Archived {
		return "", errListArgs
	}
	before, ok := s.readTime(args.Before)
	if args.Before != "" && !ok {
		return "", errListArgs
	}
	records, err := s.chats.List()
	if err != nil {
		return "", errList
	}
	when := changed
	if args.Archived {
		when = archivedAt
	}
	records = slices.DeleteFunc(records, func(r model.ChatRecord) bool {
		return r.Archived != args.Archived || r.ID == self || ok && !archivedAt(r).Before(before)
	})
	slices.SortStableFunc(records, func(a, b model.ChatRecord) int { return when(b).Compare(when(a)) })
	out := listAnswer{Chats: []listed{}}
	for i, r := range records {
		// A page ends between two times, never between two chats of one: the
		// next begins strictly before the last time given.
		if args.Archived && i >= maxArchived && !when(r).Equal(when(records[i-1])) {
			out.More = true
			break
		}
		out.Chats = append(out.Chats, s.listed(self, r))
	}
	return marshal(out), nil
}

// listed is r as chats_list gives it to self's agent.
func (s *Set) listed(self string, r model.ChatRecord) listed {
	l := listed{ID: r.ID, Title: title(r), Agent: s.chats.AgentTitle(r.Agent), Model: s.chats.Model(r), Folder: r.Folder,
		State: stateWord(r, s.chats.Status(r)), Pinned: r.Pin > 0, Color: r.Color, Started: r.StartedBy != "" && r.StartedBy == self,
		Updated: changed(r).Format(time.RFC3339)}
	if p := r.ProjectFolder(); p != r.Folder {
		l.Project = p
	}
	if r.Worktree != nil {
		l.Branch = r.Worktree.Branch
	}
	for _, p := range r.AllPulls() {
		l.Pulls = append(l.Pulls, fmt.Sprintf("%s#%d", p.Repo, p.Number))
	}
	if r.Archived {
		l.Archived = archivedAt(r).Format(time.RFC3339Nano)
	}
	return l
}

// archivedAt is when r was archived; for one archived before that was kept,
// its last change.
func archivedAt(r model.ChatRecord) time.Time {
	if r.ArchivedAt.IsZero() {
		return changed(r)
	}
	return r.ArchivedAt
}

// assistantTitle is the assistant's chat's title in every answer, as
// its pushes and notices name it (ADR 0168).
const assistantTitle = "Assistant"

// title is a chat's title as the user sees it, a generated one too, so an
// agent finds the chat they mean; the assistant's chat is "Assistant",
// whatever its record holds (a record from before it was named, or renamed
// through the API).
func title(r model.ChatRecord) string {
	if r.Assistant {
		return assistantTitle
	}
	return r.DisplayTitle()
}

// changed is when a chat last changed: a message or a turn's end, else
// its start.
func changed(r model.ChatRecord) time.Time {
	if r.Updated.IsZero() {
		return r.Created
	}
	return r.Updated
}

// stateWord is a chat's state in the app's word (its ChatPhase and
// phaseWord), but for three. The app's done is unread here: it means a turn
// ended that the user hasn't looked at, and an agent would take the word
// for finished work. failed is the last turn's, looked at or not. And a pull
// request's failed checks only the app knows. An archived chat runs nothing,
// so it is only archived.
func stateWord(r model.ChatRecord, st model.Status) string {
	switch {
	case r.Archived:
		return "archived"
	case st.Waiting:
		return "needs you"
	case st.Busy || st.OwnTurn || st.Workflows > 0:
		return "working"
	case st.Background > 0:
		return "in background"
	case st.SessionGone:
		return "expired"
	case st.ReopenFailed:
		return "couldn't start"
	case r.Failed:
		return "failed"
	case r.Done:
		return "unread"
	case st.Asleep:
		return "asleep"
	case !r.HasMessages:
		return "new"
	}
	return "idle"
}
