# 0044. A Claude turn ends with its own work, not when the adapter answers its prompt; Stop spares background subagents

## Context
claude-agent-acp holds a turn's `session/prompt` open, for v1 clients, until the background subagents the turn started have ended and Claude has answered their reports (so their permission requests land inside a turn). A chat that waited for the answer showed "Thinking" for as long as a subagent ran (30 minutes in use), queued every message, and offered only "stop Claude and send". Stopping it was worse: without a host option, Claude Code's interrupt kills background subagents, and nothing tells the client, so the subagent's row ran on forever. Claude Code's terminal lets you talk to Claude while a background agent works, and Esc there leaves it running.

## Decision
- A turn is over for the chat at its result: Claude's usage report with the cost from a cycle the user started (`_claude/origin.kind` "human"), when subagents the turn started still run in the background (`Dialect.TurnDone`). The chat is idle; a message goes as the next prompt, which the adapter takes at once (answering the held one); the held prompt's answer changes nothing. A result just after a steered message is the cut-short work's and doesn't count; a turn told to stop ends with its answer, as before.
- Claude's sessions declare `perTaskStopAffordance` (`Dialect.SessionMeta`), as Claude Code's terminal does: Stop stops only the turn. Nushi has no per-subagent stop (the adapter's `_session/async_task/stop` is AIR's); one is stopped by asking Claude, or by stopping Claude.
- Whatever stops Claude stops its background subagents: Sleep, Archive and Reload ask first, a subagent stopped that way shows "stopped", and Move and Rewind wait for them.

## Consequences
- The end of a turn rests on vendor `_meta` (`_claude/origin`); without it a held turn stays busy, as before. A new adapter that answers the prompt at the result needs nothing.
- Claude's answer to a subagent's report comes outside a turn: it shows as Claude working on its own, as after a background command.
- A runaway background subagent can't be stopped from its row.

## Alternatives considered
- Advertising the ACP subagents RFD (`subagents` client capability), which also spares subagents on cancel and gives each a session that can be cancelled: it changes how every subagent update arrives; a bigger move.
- Treating any idle moment while only background tasks run as the turn's end: no signal says when that is.

## Amendment (2026-10-27): subagents are sessions of their own, and each has a Stop
- A chat showed a background subagent Claude had stopped (its `TaskStop`) as running for good: nothing Nushi read says a background subagent ended but its `SubagentHandback`, which Claude Code 2.1.310's subagents often skip, and a stop sends none. And there was no way to stop one.
- Claude's sessions now take the subagents RFD (`Dialect.Subagents`: `clientCapabilities.subagents`), which is what this ADR's alternatives deferred: each subagent's work comes on a session of its own, routed to the chat as the steps of the Agent call its first message names (never by name or description), and the adapter says when each runs and ends, and why (done, stopped, failed). That end is the subagent's state, live and after a reopen (session/load replays it; a stop Nushi saw first keeps its word). The replayed steps are dropped: the transcript's copy has them, and the merge isn't made for them.
- Stop on a running subagent (its row under the pointer, its pane, the Background tasks card) cancels its session: it stops alone, idle or mid-turn, and shows as stopped once the adapter says so. A subagent without a session (none known) and a background command, which has no stop of its own outside AIR, are stopped by asking Claude to use `TaskStop` on its id: a message of the user's ("Stop …, through Claude"), sent at the agent's next chance, which costs a short turn. Killing the command's process instead was tried: Claude then reports that it failed.
- `TaskStop`'s result (or its "is not running" error) also ends the subagent it names, for whatever the adapter doesn't say.
- Alternatives: AIR's extension (async tasks, `_session/async_task/stop`): it turns on AIR's behaviour throughout the adapter and still has no stop for subagents; ending a background subagent at the next task notification turn (it names no task); a stop shown in the app only (the subagent would go on).

**Note (ADR [0077](0077-each-harness-is-a-type.md)):** `Dialect` and `Kind`'s function fields are now the interfaces of `features/chats/harness.go`, met by each agent's `Harness` type.

**Note (2026-11-25):** the Go agent holds no prompt for background subagents, so a Claude turn ends at its prompt's answer and `TurnDone` is gone; what of this still holds is in [0066](0066-claude-through-nushis-go-agent.md)'s amendment of that day.

## Amendment (2026-12-09): a Stop takes a message back past background work
- A message sent while a background subagent, a background command or a workflow ran (the chat idle, so the message started a turn) and then stopped stayed sent: the Stop that takes back an unanswered message rewinds the chat, and a rewind waits for background work, so the Stop failed and the message stayed in the transcript.
- Such a Stop now takes the message back without a rewind: it comes back in the box, stays in the transcript and the agent's history, and a notice says why (a rewind would stop the background work). The work runs on; a Stop still stops only the turn. Whether to rewind is decided under the same lock that begins the rewind, so work starting in between can't make it fail.
- Nor does a Stop rewind past a subagent's steps that came after the message, the subagent ended or not: the rewind would cut them, and the old session it closes is where Claude delivered the subagent's report. The notice names the cause it has: background work that would stop, a subagent's work that would be cut, or none when the agent is only busy (answering a task that just ended, say).
- A rewind can't spare the work: it forks the session and closes the old one, where the subagent, command or workflow runs; kept open, the old session would get the work's report and the chat would not.
- A subagent's steps after the message aren't the agent's answer: a background subagent's are added at the end of the transcript, so they came right after a new message, and the Stop took nothing back, with no error. The daemon's Stop (`lastUnanswered`) and the app's box lock (`unanswered`) read only the agent's own text and tool calls, as the fork point already did (a twin group, `stop-take-back`).
- That holds only for a message that began its own turn. After a message steered into a running turn, a subagent's steps are that turn's work (Ante's subagents run within their call), so they answer it and a Stop only stops the turn, as before.
