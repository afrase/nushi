# 0170. Agents start chats and message other chats

Status: accepted, 2026-12-17, as a beta; amended 2026-12-22 (a title, model and effort for a new chat; `chat_rename`), 2026-12-26 (a turn an agent ended), 2026-12-28 (into a running turn) and 2026-12-30 (background work). Supersedes [0158](0158-an-agent-reads-the-other-chats.md)'s turned-down "tool that starts a chat" and its amendment of 2026-12-13 that nobody starts a chat; builds on [0043](0043-an-mcp-server-of-nushis-own-for-a-chats-tools.md), [0168](0168-the-assistant-one-endless-chat.md)'s scheduled turns.

## Context
An agent can read the other chats (0158) but can't act on them: the user still copies a brief from the assistant into a project chat, or opens a chat by hand for work an agent split off. The request: let agents start chats and send messages to other chats, the assistant included, while keeping loops, fan-out and forged marks out.

## Decision
- **Two tools in the same set** (`internal/features/otherchats`): `chat_send {id, text, notify?}` and `chat_new {text, project?, agent?, notify?}`. Both return at once; neither waits for a turn. `chats_list` already gives ids, agents and folders.
- **A message is a turn of its own**, sent as a schedule's is: a bare `<nushi-from-chat id="…" title="…"/>` text block, then the other agent's words as written, never through Nushi's own commands. Never steered into a running turn (steering drops the tag), never ahead of a held queue, refused into a chat the user stopped or whose last turn failed until the user writes there (a failed one takes it since the amendment of 2026-12-26). It leaves the chat's Updated alone until its turn ends. The item carries `FromChat` (API 180), read back from the tag on a replay; Send now keeps it. `chattext` heads it `From chat "<title>"`, never User.
- **Who sends**: the chat the key was made for. A side or focus session's key is its own (`tools.Grant.Side`): its calls are its chat's, `notify` is refused there, and side chats can't be messaged. Nushi's own sessions that nobody sees (a hidden turn, the assistant's dream; a commit message's fork) have a key of their own too (`tools.Grant.Hidden`) that lists neither tool: nobody would see the call, and the dream's mode asks nothing.
- **notify**: once the receiving chat settles after the turn (no turn, own turn, queue, question, running subagent or workflow), a done or failed turn, or a failed reopen, sends the sender a turn of its own holding only `<nushi-chat-ended id title end/>`, through the same path. A stop, an unqueue or the chat closing tells nothing. The sender reads the answer with `chat_read`.
- **Guards, in memory**: a hop limit, the 10th message in a row refused (a user's or a schedule's turn is hop 0, and so is a turn the user writes into; an ended turn takes the hop of the turn that sent the message), and a budget of 100 `chat_new` and `chat_send` calls per request (everything that follows from one user or schedule turn). Text of 1 to 20,000 characters that doesn't start with `<nushi-` or `[Nushi]` (what a replay takes off a message's start) and holds none of Claude's own tags (what its replay takes out anywhere), so a replay shows the message as it was sent. Self-sends refused. Refusals are fixed text; the log has tool, caller and outcome, and chat ids, never text or titles.
- **`chat_new` takes only a project that has an open chat** (an unarchived chat that isn't scratch or the assistant's, as the sidebar lists projects): its folder, or a worktree's repository; by default the caller's own folder, worktree included. The assistant and scratch chats must name one. The agent is the caller's unless named, and must be ready; the trust card's check (0023) runs for it, and code nobody trusted is a refusal that asks for the user. The chat starts on the agent's remembered mode and model, and records `started_by`, which the app's New chat default skips.
- **No permission system of Nushi's**: both tools carry MCP annotations `destructiveHint` and `openWorldHint`, so a harness that asks by them asks; the harness's own ask is the gate (0007). Freehand and OpenCode call them from code and ask nothing.
- **One switch**: `chats.agentsMessageChats`, on by default. Off, the tools aren't listed, and every queued message from a chat and every pending ended turn is dropped.
- **The assistant** starts chats only when the user asks, and a message whose first tag is `<nushi-from-chat …/>` is never the user's yes to change schedules or setup.

## Consequences
- Relayed text runs as instructions in the receiving chat, in that chat's mode: a sandboxed Codex chat can send words to a chat in Bypass permissions. The hop limit and budget bound loops and worms, not what one message does.
- An older app (API below 180) shows such a message as the user's own; acceptable for a beta.
- "Ready" is the agent's CLI found, with no CLI run (chats' Kind.Ready), so `chat_new`'s description can name the ready agents each time the tools are listed. A signed-out agent isn't refused up front: its chat says it needs a sign-in, as any chat does.
- Nushi's own sessions that nobody sees keep the reads, as the chat's: the dream reads other chats' activity as before.

## Alternatives considered
- A wait tool or `wait` argument: MCP calls time out at 2 minutes; `notify` plus `chat_read` covers it.
- Steering into a running turn, an interrupt, group sends, setting mode, model, title or worktree on a new chat, images in a message: left out to keep the surface small.
- Any folder for `chat_new`, adding a project: turned down, it lets an agent invent a path and puts projects in the user's sidebar.
- A file-backed day total instead of the per-request budget: it would refuse tomorrow's request for today's worm.
- Ended turns counting as a hop: an orchestrating chat would stop after five rounds.
- Parking a new chat at its trust card: needs a never-started chat state.

## Amendment (2026-12-22): a new chat's title, model and effort
`chat_new` takes `title`, `model` and `effort` too. They were left out to keep the surface small, and use showed what that costs. An agent that splits work into chats sends near-identical first messages, so the sidebar rows looked alike; and work that needs a certain model could only be had by the user picking it by hand in each new chat. Mode and worktree stay out: a mode is a right the user gives, and the other reasons above hold (a worktree came with the amendment of 2026-12-26).

- **`title`** is the chat's name from the start, as the user's Rename sets one: one line of 1 to 80 characters, no control or format characters, not starting as Nushi's own words. The schema asks for it; a call without one works, as a session keeps the tool list it read when it started.
- **`model` and `effort`** name what the agent offers: a value exactly, else a value in any case, with a provider and model joined by a slash as `chats_list` shows them, else the name the agent shows. Part of a name, or a name two values share, is refused, not guessed at. An effort is looked up once the model is on, as its levels are the model's.
- **A refusal, never a fallback.** One the agent doesn't offer or doesn't take is refused with the list of what it offers (40 at most). A remembered pick is dropped quietly when it's gone; a pick asked for is not. Deshi has no default model, so with none asked for and none remembered it is refused the same way.
- **Checked on the open session**, as Nushi knows an agent's models no sooner. Such a chat is registered only once it is on its picks, so a refused one was never stored, listed or told of; its agent stops and its session is deleted, where the agent deletes sessions.
- **The chat's own picks**: they come back with it after a sleep or a restart, and never become the agent's remembered ones. What isn't asked for is the remembered pick, as before.
- **Freehand's and OpenCode's lists can come late** (`HarnessInfo.LateModels`): Freehand's bridge offers the current model alone when `freehand models` is slow, and a new OpenCode process offers the catalogue it has while it fetches a fresh one; the rest comes as an update. A model not offered yet, the remembered one too when only an effort is asked for, waits up to 6 seconds for that. A slower fetch than that still misses. The other agents' lists come with their sessions, so their refusals are at once.
- **A start that broke isn't a refusal**: an agent that quits, or a start out of time, while it waits or sets the pick is answered as a chat that couldn't start, with why, not as a model that isn't offered.
- **A Claude chat's model in `chats_list` isn't a name to ask for**: once it has run a turn it is listed by the full id its usage names (`claude-opus-5-5`), while Claude's option has short values (`opus`). The tool's description says so. Nushi can't match the two: ACP doesn't carry the ids, and handing Claude's library the id would take `opus` for an older Opus too.

Turned down: guessing at the nearest model (it spends on a model nobody named), and a list of every agent's models in the tool's description (known only from an open session, and long).

## Amendment (2026-12-22): chat_rename
A third tool, `chat_rename {title, id?}`, sets a chat's title as the user's Rename does. The decision had no rename: a first message named the chat, and the user could rename it. With agents splitting work over chats, "name these for what they do" is a request the agent has the context for and the user had to do by hand, one chat at a time.

- `id` is a chat from `chats_list`, or the caller's own when left out (a side session's is its chat). Archived chats, side chats and the assistant's chat, whose name is fixed, are refused. The title is held to the same rules as `chat_new`'s.
- The answer gives the new title and the old one, so a rename can be put back. A chat's own title can be one the rules refuse (Codex titles a session with its whole first prompt): it is told on one line cut to 80 characters, and given back takes the name off, so the chat's own title shows again, whole. A name the user typed has no limit and is told whole; one past 80 characters only the user can put back.
- Every session has it but a hidden one, whatever `chats.agentsMessageChats` says: it sends no agent anything, so neither the switch nor the hop limit and budget apply.
- Its annotations say what it does: `destructiveHint` and `openWorldHint` false, `idempotentHint` true. `readOnlyHint` stays out, as it writes. A harness that asks only before a destructive or open-world call may run it unasked.

## Amendment (2026-12-26): a turn that another agent ended
A stop, an unqueue and a chat closing tell the sender nothing, as the user did it and knows. Since [0174](0174-an-agent-archives-and-deletes-chats.md) an agent can end a turn too, by stopping the turn, or by archiving or deleting the chat with `stop`. The chat that asked to be told would then wait for good, so it gets its `<nushi-chat-ended/>` with `failed`, also for a message whose turn hadn't begun. The chat whose agent did it isn't told of its own doing.

`chat_send` and `chat_rename` refuse an archived chat by naming the way back: `chats_archive` with `archived` false.

## Amendment (2026-12-26): into a failed chat, and one an agent stopped
The decision refused a message into any chat held after a stop or a failed turn. The user presses Continue or Try again there, and an agent asked to get a chat going had no way to. So only what is the user's to go on with refuses now:

- **The user's own stop of a turn**, until they go on with the chat. A turn the agent itself ended as cancelled counts as one, since a prompt the user turned down ends so. A schedule's turn in between changes nothing. A stop by an agent ([0174](0174-an-agent-archives-and-deletes-chats.md)) isn't one.
- **A message of the user's that waits in the held queue**: another chat's would let it go, or pass it.

Else the message goes in and ends the hold. What other chats sent before the failure waits there still and goes first, in order. The loop limits hold as before: a chat that fails each time costs its sender's hops and budget.

## Amendment (2026-12-26): a new chat in a worktree
`chat_new` takes `worktree` too, which the decision and the amendment of 2026-12-22 left out. Asked to split work over chats that each change the code, an agent could only put them all in one folder.

- True starts the chat as New chat does with its worktree switch: a new worktree under a name of Nushi's, on a branch of its own from the last commit of the folder the chat would else work in. What isn't committed there stays behind.
- The trust card's check (0023) is of that folder, as when the user starts one. A folder that is no repository, or has no commit, is refused with why, and no chat starts.
- A first message refused after the start takes the worktree and its branch away with the chat, unless something is in it by then.
- Mode stays out.

## Amendment (2026-12-28): into a running turn
The decision never steered a message: it waited for the chat's turn to end, since the hand-over into a turn left the tag out. An agent that splits work over chats has long turns. It got what the others had finished one after another once its own work was done, and went on without them until then. A message of the user's that waited behind one was kept out of the turn too.

- **A chat's message and the note of an ended turn go into the running turn as the user's do**: between tool calls, at once for Deshi, the tag first, the item marked both `Steered` and `FromChat`. An agent that takes none in a turn gets them after it, as before. A schedule's message is still a turn of its own.
- **notify** follows the turn the message went into. A sender with several messages in one turn is told once.
- **Hop and budget stay the turn's.** Taking the message's hop would stop an agent that directs others after five rounds in one turn, which the decision ruled out for ended turns. Loops stay bounded: each call counts against the budget of the turn that makes it, and turns that messages start still count hops.
- **A question of Deshi's stays open.** A message ends its question at once, which is right for the user's words only. Another chat's waits, and the user's go past it. One on its way as the question opens comes back to the queue.
- **A held queue stays held through a schedule's turn**, the user's own messages in it too, until the user writes.
- A message on its way when the turn ends starts the next one, or, when the agent had it by then, ends as that turn did. One on its way when the user stops waits in the held queue.

## Amendment (2026-12-28): the models are listed, not guessed
An agent asked for "opus" passes that as the model. Most agents' ids are longer (a server, a vendor and a version), so the start was refused, and the refusal names 40 models at most. Nothing told an agent the ids beforehand.

- **`agents_list {agent?}`** names the agents and whether each is ready. With one, it gives the models that agent offers in the caller's folder, by the ids `chat_new` and `chats_update` take, 500 at most.
- **The list is an awake chat's in that folder**, else that of a session opened to ask and deleted again, as for a refused start. No message is sent. Deshi is always asked, as its list changes under an open chat.
- An untrusted folder is refused as for `chat_new`. Every session has the tool but a hidden one.
- Efforts aren't listed: they are the model's, and only a session on that model has them. A wrong one is still refused with those it takes.
- Matching part of a name was considered and turned down: a new model could change what the same words start.

## Amendment (2026-12-30): a turn's background work
A sender heard `end="done"` as the turn ended though a Monitor it had started still watched, and nothing when Claude had answered the watch and the work was really done. The ended turn had been told, and Claude's own turns were nobody's. A background command was left out on purpose, since one may never end. A chat near the hop limit had no other way to report, as its own `chat_send` was refused.

- **The turn's work** is the background tasks it started, and those the agent's own turns on them start in turn. What ran before is not, nor is what other turns start. Which work an own turn is on is taken as it begins: that of the tasks whose ends it answers. With no end before it a Monitor's line began it, as no other command starts a turn but by its end; which Monitor's isn't said, so it counts only where every Monitor that runs is one sender's.
- **A Monitor known to end is waited for**, with the agent's answer, as a subagent is: Claude's result says both `persistent: false` and a timeout. A minute past the timeout, or with either unsaid, it counts as any command.
- **Any other command is told of at once**: `background="2"` in the note says how many run of all that sender asked for there. One more note comes once all the turn's have ended and the agent has answered, however long that takes, at the same hop and on the same budget. It is the last.
- **Beside a server that runs on, no second note comes**, though the checks beside it ended: a note that they had, while work goes on, would be the early "done" again, and one after a set time a guess. The first note says to look. The user's stop of the server lets the second go, if anything else had ended or an answer had failed.
- **Each message gets its own two at most**, in order: the second never overtakes the first, and none comes where the first was refused. Second notes to one sender that are due together and say the same go as one; a failure is never left out for a "done". A note asks for none itself.
- **An own turn on that work that fails** makes the end failed, whatever later ones say, and is told with the rest once all of it has ended, so it doesn't use up the last note while a check still runs. One the user stops tells nothing, as does the user's stop of the last command when nothing else had ended or failed, and the user's archive. An agent's stop tells that it failed, as an own turn's failure does, and its archive at once, but not the chat that did it. The agent quitting tells that at once too. A sleep the user asks for tells only a sender that has heard nothing yet.
- **The second note is a courtesy, not a hold**: it keeps no chat awake, holds no restart or archive of the sender, lives in memory only, and is dropped with the switch off or when the first was refused.
- **An answer that never comes** ends the wait after its 30 seconds (0056). Before, the sender waited until something else changed in the chat. For work a sender waits on they count from the end of the turn that runs: a task that ends during its last step gets a turn of its own after it, and nothing says whether that comes.
- Deshi answers a command that ended between its turns, or in a turn's last step, too, unless it was stopped, its last turn failed or it has gone on 20 times by itself. So its chat waits for that answer as Claude's does, but only for work another chat waits to hear of. So does Claude's for a workflow's end, in a chat a sender waits on. The other agents' background commands aren't seen, so a turn of theirs is told as it ends.

Turned down: waiting for every command (a server would hold the first note for good), a note for each that ends (a chat that polls would wake its sender without end), a second note a while after the last end (the first try, 30 minutes: checks further apart lost the true end), guessing from the command's words which one is a server, and a hop or budget of its own for the note.

## Amendment (2026-12-31): projects without open chats

Archiving the last chat blocked `chat_new` even though the user could still start a chat from the project header. A project now qualifies through an open or archived chat, or through the desktop sidebar. This includes folders added with **Add project…** before their first chat. Removing a project from the sidebar does not erase its chat history, so an archived chat can still identify it.

An archived chat supplies only its project, not a separate worktree path that may have been reused. Scratch, side and assistant chats supply neither. If no chat qualifies, the daemon checks the exact path against `sidebarProjects` in `app.json` at the time of the call. A missing or unreadable file grants nothing. The agent's trust check still applies.
