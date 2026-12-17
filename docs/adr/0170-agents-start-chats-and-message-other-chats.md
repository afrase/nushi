# 0170. Agents start chats and message other chats

Status: accepted, 2026-12-17, as a beta. Supersedes [0158](0158-an-agent-reads-the-other-chats.md)'s turned-down "tool that starts a chat" and its amendment of 2026-12-13 that nobody starts a chat; builds on [0043](0043-an-mcp-server-of-nushis-own-for-a-chats-tools.md), [0168](0168-the-assistant-one-endless-chat.md)'s scheduled turns.

## Context
An agent can read the other chats (0158) but can't act on them: the user still copies a brief from the assistant into a project chat, or opens a chat by hand for work an agent split off. The request: let agents start chats and send messages to other chats, the assistant included, while keeping loops, fan-out and forged marks out.

## Decision
- **Two tools in the same set** (`internal/features/otherchats`): `chat_send {id, text, notify?}` and `chat_new {text, project?, agent?, notify?}`. Both return at once; neither waits for a turn. `chats_list` already gives ids, agents and folders.
- **A message is a turn of its own**, sent as a schedule's is: a bare `<nushi-from-chat id="…" title="…"/>` text block, then the other agent's words as written, never through Nushi's own commands. Never steered into a running turn (steering drops the tag), never ahead of a held queue, refused into a chat the user stopped or whose last turn failed until the user writes there. It leaves the chat's Updated alone until its turn ends. The item carries `FromChat` (API 180), read back from the tag on a replay; Send now keeps it. `chattext` heads it `From chat "<title>"`, never User.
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
