package chats

import (
	"cmp"
	"slices"

	"github.com/afrase/nushi/internal/model"
)

// applyLocked takes one thing the agent said or did into the chat: its
// transcript, its options and usage, and the state of its own turn. It
// knows nothing of how the agent said it (updates.go does, for ACP).
func (c *chat) applyLocked(e model.AgentEvent) {
	switch e := e.(type) {
	case model.MessagePiece:
		c.pieceLocked(e)
	case model.AgentNotice:
		c.agentNoticeLocked(e)
	case model.PlanSet:
		c.planLocked(e.Entries)
	case model.CallChanged:
		c.callLocked(e.Item)
	case model.TaskTold:
		c.taskToldLocked(e)
	case model.CommandsListed:
		c.commandsListedLocked(e.Commands)
	case model.OptionsListed:
		c.config = e.Options
		c.configChangedLocked()
		select {
		case c.optionsTold <- struct{}{}:
		default: // nobody waits, or it hasn't looked at the last one yet
		}
	case model.ModeChanged:
		if i := modeIndex(c.config); i >= 0 {
			c.config[i].Current = e.Mode
			c.configChangedLocked()
		}
	case model.UsageTold:
		c.usageToldLocked(e)
	case model.Titled:
		c.saveLocked(func(s *model.ChatRecord) { s.Title = e.Title })
		c.titled = true
		c.nameBranchLocked() // when it came between turns; else at the turn's end
	case model.TurnStarted:
		c.ownTurnStartedLocked(e)
	case model.TurnEnded:
		c.ownTurnEndedLocked(e)
	case model.HistoryTold:
		c.historyLocked(e)
	case model.RequestLost:
		c.requestLostLocked(e)
	case model.RequestAgain:
		c.requestAgainLocked(e.Sent)
	case model.NoticeTold:
		if it := c.itemLocked(e.Item.ID); it != nil {
			*it = e.Item
			c.publishLocked(e.Item)
			c.copyLocked(false)
		} else {
			c.addLocked(e.Item)
		}
	}
}

// commandsListedLocked takes the commands the agent offers, with /compact for
// a Compacter, and remembers them for its next chat.
func (c *chat) commandsListedLocked(listed []model.Command) {
	listed = c.withCompactLocked(listed)
	c.commands = c.kind.withTerminalCommands(listed)
	c.emitLocked(model.Event{ChatID: c.id, Commands: slices.Clone(c.commands)})
	if len(listed) > 0 && !slices.Equal(listed, c.svc.remembered.Commands(c.kind.Name)) {
		if err := c.svc.remembered.SetCommands(c.kind.Name, listed); err != nil {
			c.logLocked().Warn("commands not remembered", "err", err)
		}
	}
}

// callLocked takes a tool call as it now is: a new one, or in place of the
// one the chat has by its id, which keeps what only Nushi knows of it.
func (c *chat) callLocked(call model.Item) {
	it := c.itemLocked(call.ID)
	if it == nil {
		c.callChangedLocked(&call, "", true)
		return
	}
	call.Subagent, call.BackgroundCommand = it.Subagent, cmp.Or(call.BackgroundCommand, it.BackgroundCommand)
	if call.WorksIn == nil && call.Status != "failed" { // its result came on an update before
		call.WorksIn = it.WorksIn
	}
	call.Started, call.Ended, call.Totals = it.Started, it.Ended, cmp.Or(call.Totals, it.Totals)
	call.Compaction = call.Compaction || it.Compaction
	if it.Workflow != nil {
		call.Workflow, call.TaskID = it.Workflow, it.TaskID
	}
	if now := call.BackgroundCommand; c.kind.inProcess() && now != nil && it.BackgroundCommand != nil && it.BackgroundCommand.State == model.RunRunning &&
		c.started.IsZero() && !c.ownTurn { // it answers one that ends between turns, as Claude does (commandTaskLocked)
		c.taskEndedLocked(call.ID, now.State)
	}
	was := it.Status
	*it = call
	c.callChangedLocked(it, was, false)
}

// callChangedLocked runs what follows a tool call's change, a new call
// (add) or one the chat has: was is its status before ("" for a new
// call). Its times, subagent, background command and workflow are read
// from it, it is shown, and when it has just ended (not on each change
// after its end) what its end tells is taken: a pull request opened, a
// push, a stop, its related worktrees, and, between the agent's own tool
// calls, the queue's chance.
func (c *chat) callChangedLocked(it *model.Item, was string, add bool) {
	from := ""
	if !add {
		from = cmp.Or(was, "pending")
	}
	c.timeCallLocked(it, from)
	c.subagentLocked(it)
	c.backgroundCommandLocked(it)
	c.workflowLocked(it)
	if add {
		c.addLocked(*it)
		it = &c.items[len(c.items)-1]
	} else {
		c.publishLocked(*it)
	}
	c.reportedLocked(*it)
	c.passedOnLocked(*it)
	if !callEnded(it.Status) || callEnded(was) {
		return
	}
	c.openedPullLocked(*it)
	c.pushedLocked(*it)
	c.stoppedLocked(*it)
	c.copyLocked(false)
	if it.Parent != "" || ownWorktreeCommand(it) {
		c.relatedStepLocked()
	}
	if it.Parent == "" && !c.started.IsZero() {
		c.deliverLocked() // between tool calls: the agent's chance to take queued messages
	}
}

// pieceLocked adds a piece of a message (text or images): to the message
// with its id, or, when it has none, to the last item if that is a message
// of the same kind.
func (c *chat) pieceLocked(p model.MessagePiece) {
	it := c.itemLocked(p.ID)
	if p.ID == "" && len(c.items) > 0 && !c.cutLocked(p.Kind, p.Parent) {
		it = &c.items[len(c.items)-1]
	}
	if it != nil && it.Parent != p.Parent {
		it = nil // another agent's message
	}
	if it != nil && it.Kind == p.Kind && p.Images != nil {
		it.Images = append(it.Images, p.Images...)
		c.publishLocked(*it)
		return
	}
	if it != nil && it.Kind == p.Kind {
		it.Text += p.Text
		if noted := c.unnotedLocked(it); c.readToSubagentLocked(it) || noted { // whole now
			c.publishLocked(*it)
			return
		}
		c.emitLocked(model.Event{ChatID: c.id, Item: &model.Item{ID: it.ID, Kind: p.Kind, Text: p.Text}, Append: true})
		return
	}
	item := model.Item{ID: p.ID, Kind: p.Kind, Text: p.Text, Images: p.Images, Parent: p.Parent, Sent: p.Sent, Rewindable: p.Rewindable}
	c.unnotedLocked(&item)
	c.readToSubagentLocked(&item)
	c.addLocked(item)
}

// agentNoticeLocked adds a notice of the agent's own (NoticeReader). One
// that says the model's safeguards stopped the response before it marks
// what streamed of that response, the message just before, if any; one
// that says the model request was sent again is a retried mark
// (retriedLocked).
func (c *chat) agentNoticeLocked(n model.AgentNotice) {
	if n.Retried {
		c.retriedLocked()
		return
	}
	if last := len(c.items) - 1; n.Stopped && last >= 0 {
		if it := &c.items[last]; it.Kind == model.AgentMessage && it.Parent == "" {
			it.Status = model.StoppedBySafeguards
			c.publishLocked(*it)
		}
	}
	reason := model.NoticeAgent
	if n.Warning {
		reason = model.NoticeAgentWarning
	}
	c.noticeLocked(reason, n.Text)
}

// planLocked shows the agent's plan: it replaces the plan of the current
// turn (since the last user message), or starts one, unless the plan is
// the chat's latest unchanged. Claude sends its plan again as each prompt
// starts (docs/facts/claude.md), which session/load doesn't replay: a
// card for it would repeat the plan in every turn, and live and a reload
// would differ.
func (c *chat) planLocked(plan []model.PlanEntry) {
	turn := true // still in the current turn, going back
	for i := len(c.items) - 1; i >= 0; i-- {
		switch it := &c.items[i]; {
		case it.Kind == model.UserMessage:
			turn = false
		case it.Kind == model.Plan && turn:
			it.Plan = plan
			c.publishLocked(*it)
			return
		case it.Kind == model.Plan:
			if slices.Equal(it.Plan, plan) {
				return
			}
			c.addLocked(model.Item{Kind: model.Plan, Plan: plan})
			return
		}
	}
	c.addLocked(model.Item{Kind: model.Plan, Plan: plan})
}

func (c *chat) publishLocked(it model.Item) {
	c.emitLocked(model.Event{ChatID: c.id, Item: &it})
	c.taskChangedLocked(it)
}

// taskChangedLocked keeps the record's unfinished tasks (unfinished.go)
// as an item that may start one changes.
func (c *chat) taskChangedLocked(it model.Item) {
	if it.BackgroundCommand != nil || it.Subagent != nil || it.Workflow != nil {
		c.keepUnfinishedLocked()
	}
}
