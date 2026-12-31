package chats

import (
	"cmp"
	"context"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/afrase/nushi/internal/model"
)

// A message from another chat (ADR 0170) is a bare <nushi-from-chat id="…"
// title="…"/> note, its own text block, then the other agent's words as
// written, its user item marked FromChat. It goes into a running turn as the
// user's own does (steered_run.go), else it is a turn of its own, as a
// schedule's is (scheduled.go). It is refused into a chat the user stopped, or where a message of theirs waits
// in the held queue, until they write there, and goes behind those other
// chats sent before it. A turn that failed, or that an agent stopped, keeps
// it from nothing. Its run
// keeps the hop and budget of the turn that sent it (chain), so a loop
// between chats ends at the hop limit and a fan-out at the budget, both
// counted by the tools (internal/features/otherchats). A sender that
// asked to be told (Notify) hears how its turn ended (ended_turn.go).

// Errors of PromptFrom, beside the prompt's own (ErrRestarting, an
// archived chat's): model's, which the tools tell apart.
var (
	ErrChatStopped     = model.ErrChatStopped
	ErrChatMessagesOff = model.ErrChatMessagesOff
	ErrNoSuchChat      = model.ErrNoSuchChat
)

// maxFromTitle is how many characters of the sender's title its note
// and mark keep.
const maxFromTitle = 80

// chain is the hop and budget of a chat's turn: a turn of its own
// (the user's, a schedule's) is hop 0 with a budget of its own; one
// another chat's message started is that message's.
type chain struct {
	hop    int
	budget *model.ChatBudget
}

// fromNote is the note before another chat's message, or, alone, an
// ended turn's label.
func fromNote(f model.FromChat) string {
	if f.Ended != "" {
		attrs := []string{"id", f.ID, "title", f.Title, "end", f.Ended}
		if f.Background > 0 {
			attrs = append(attrs, "background", strconv.Itoa(f.Background))
		}
		return note("chat-ended", attrs...)
	}
	return note("from-chat", "id", f.ID, "title", f.Title)
}

// fromTag matches a from-chat or chat-ended note and its attributes;
// noteAttr one attribute of them.
var (
	fromTag  = regexp.MustCompile(`^<nushi-(from-chat|chat-ended)((?: [a-z]+="[^"]*")*)/>`)
	noteAttr = regexp.MustCompile(` ([a-z]+)="([^"]*)"`)
)

// fromChat is the chat in the notes at the start of a replayed user
// message (blanks before them allowed), read before unnoted takes them
// off; nil when none is a from-chat or chat-ended note.
func fromChat(text string) *model.FromChat {
	text = strings.TrimLeftFunc(text, unicode.IsSpace)
	for {
		loc := noteTag.FindStringIndex(text)
		if loc == nil {
			return nil
		}
		if m := fromTag.FindStringSubmatch(text[:loc[1]]); m != nil {
			f := &model.FromChat{}
			for _, a := range noteAttr.FindAllStringSubmatch(m[2], -1) {
				switch v := noteUnescapes.Replace(a[2]); a[1] {
				case "id":
					f.ID = v
				case "title":
					f.Title = v
				case "end":
					f.Ended = v
				case "background":
					f.Background, _ = strconv.Atoi(v)
				}
			}
			if m[1] == "from-chat" {
				f.Ended, f.Background = "", 0
			} else if f.Ended == "" {
				f.Ended = model.ChatEndedDone
			}
			return f
		}
		text = text[loc[1]:]
	}
}

// fromTitle is a sender's title as its note and mark keep it: one line,
// cut to maxFromTitle characters.
func fromTitle(t string) string {
	t = strings.Join(strings.Fields(t), " ")
	if utf8.RuneCountInString(t) > maxFromTitle {
		t = string([]rune(t)[:maxFromTitle-1]) + "…"
	}
	return t
}

// PromptFrom sends another chat's message (text; "" for an ended turn's
// label, run.From.Ended set) to the chat (see above), and says whether its
// turn started now or it waits in the queue for the agent's next chance.
// It goes as text, never as one of the commands Nushi runs in the agent's
// place, and wakes an asleep chat as any message does. Refused: while
// the daemon rests (ErrRestarting), with the setting off
// (ErrChatMessagesOff), into a side chat or one that isn't there
// (ErrNoSuchChat), an archived one, and one that is the user's to go on with
// (ErrChatStopped).
func (s *Service) PromptFrom(ctx context.Context, chatID string, run model.ChatRun, text string) (bool, error) {
	if s.resting.Load() {
		return false, ErrRestarting
	}
	if !s.chatMessagesOn() {
		return false, ErrChatMessagesOff
	}
	c, err := s.find(chatID)
	if err != nil || c.parent != nil {
		return false, ErrNoSuchChat
	}
	run.From.Title = fromTitle(run.From.Title)
	m := model.Message{Text: text, FromChat: new(run.From)}
	return s.promptAs(ctx, chatID, m, SendQueue, &promptRun{from: &run})
}

// chatMessagesOn says agents may message other chats now.
func (s *Service) chatMessagesOn() bool { return s.chatMessages == nil || s.chatMessages() }

// refusesRunLocked says why the chat takes no message from another
// chat now: the setting is off, read again under the chat's lock, so a
// message is either refused here or in the queue when the switch's drop
// (DropChatMessages) sweeps the chat; or the user stopped its last turn, or
// is stopping one that hasn't wound down; or a message of theirs waits in
// the held queue, which another chat's must not let go. The user's Send now
// of a queued one is theirs, and goes.
func (c *chat) refusesRunLocked(r *promptRun, how Send) error {
	switch {
	case r == nil || r.scheduled() || how == SendNow:
		return nil
	case !c.svc.chatMessagesOn():
		return ErrChatMessagesOff
	case c.started.IsZero() && c.userStopped, !c.started.IsZero() && c.stopped && c.stoppedBy == nil, c.held && c.userWaitsLocked():
		return ErrChatStopped
	}
	return nil
}

// userWaitsLocked says a message of the user's is in the queue, or out for
// steering (not another chat's) and back in it if the turn it was for has ended (steerQueue).
func (c *chat) userWaitsLocked() bool {
	return c.steering && c.steered.out == nil || slices.ContainsFunc(c.queue, func(m model.Message) bool { return !c.isRunLocked(m.ID) })
}

// letGoForLocked ends a failed or stopped turn's hold for another chat's
// message, which refusesRunLocked let in: only such messages wait, if any. It
// says whether some do: they came first, and go first.
func (c *chat) letGoForLocked(r *promptRun, how Send) bool {
	if r == nil || r.scheduled() || how == SendNow || !c.held {
		return false
	}
	c.held = false
	return len(c.queue) > 0
}

// nameLocked is the chat's title as the notes to other chats' agents have
// it: "Assistant" for the assistant's, else its name or title, never one
// that was generated.
func (c *chat) nameLocked() string {
	if c.record.Assistant {
		return assistantName
	}
	return c.record.WrittenTitle()
}

// Chain is the hop and budget of the chat's current or last turn, for a
// message its agent sends now (otherchats): with side, of its side
// chat's, the one running a turn if any. A chat not open, or one with no
// turn since the daemon started, is at hop 0 with a budget of its own.
func (s *Service) Chain(chatID string, side bool) (int, *model.ChatBudget) {
	s.mu.Lock()
	c := s.chats[chatID]
	s.mu.Unlock()
	if c != nil && side {
		c.mu.Lock()
		sides := slices.Collect(maps.Values(c.sides))
		c.mu.Unlock()
		c = nil
		for _, sc := range sides {
			sc.mu.Lock()
			running := !sc.started.IsZero()
			sc.mu.Unlock()
			if c == nil || running {
				c = sc
			}
			if running {
				break
			}
		}
	}
	if c == nil {
		return 0, &model.ChatBudget{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.chain.budget == nil {
		c.chain.budget = &model.ChatBudget{}
	}
	return c.chain.hop, c.chain.budget
}

// AgentStates is each agent the chats run, as chat_new and chat_send see it:
// ready when Kind.Ready finds it can start (its CLI found; no CLI is run,
// so a sign-in isn't checked).
func (s *Service) AgentStates() []model.AgentState {
	out := make([]model.AgentState, 0, len(s.kinds))
	for _, k := range s.kinds {
		out = append(out, model.AgentState{Name: k.Name, Title: cmp.Or(k.Title, k.Name), Ready: k.ready() == nil})
	}
	return out
}

// StartFrom starts a chat for another chat's agent (chat_new): one that
// remembers it was started by that chat, under the title, on the model and
// effort and in the new worktree it was given, a model.PickError for one the agent doesn't
// offer or take. It says which model and effort the chat is on.
func (s *Service) StartFrom(ctx context.Context, n model.ChatStart) (model.ChatStarted, error) {
	id, err := s.StartOn(ctx, n.Agent, n.Folder, StartOptions{StartedBy: n.StartedBy, Title: n.Title, Model: n.Model, Effort: n.Effort, Worktree: n.Worktree})
	if err != nil {
		return model.ChatStarted{}, err
	}
	out := model.ChatStarted{ID: id}
	s.mu.Lock()
	c := s.chats[id]
	s.mu.Unlock()
	if c != nil {
		c.mu.Lock()
		out.Model, out.Effort = shownModel(c.modelLocked()), c.optionLocked(effortCategory).Current
		c.mu.Unlock()
	}
	return out, nil
}

// Unstart deletes chat id, which StartFrom started, when its first
// message was refused: chat_new makes no chat that doesn't start. The
// worktree made for it goes too, unless something is in it by now.
func (s *Service) Unstart(ctx context.Context, id string) error {
	c, err := s.listed(id)
	if err != nil {
		return err
	}
	c.mu.Lock()
	wt := c.record.Worktree
	c.mu.Unlock()
	if err := s.Delete(ctx, id, nil); err != nil {
		return err
	}
	s.dropWorktree(wt)
	return nil
}

// DropChatMessages takes every queued message from another chat out of
// the queues, and forgets every ended turn not yet told: the setting was
// turned off (ADR 0170). Nobody is told of the dropped ones.
func (s *Service) DropChatMessages() {
	for _, c := range s.openChats() {
		c.mu.Lock()
		c.dropEndedLocked()
		n := len(c.queue)
		c.queue = slices.DeleteFunc(c.queue, func(m model.Message) bool {
			r := c.runs[m.ID]
			if r == nil || r.scheduled() {
				return false
			}
			delete(c.runs, m.ID)
			return true
		})
		if len(c.queue) != n {
			c.queueChangedLocked()
			c.logLocked().Info("messages from other chats dropped", "count", n-len(c.queue))
		}
		c.mu.Unlock()
	}
}
