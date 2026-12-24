# 0020. Rewinding forks the session at a message through a vendor extension

## Context
"Rewind to here" cuts a chat back to just before one of its messages, as Claude Code's CLI does. ACP v1 has no way to do that: `session/fork` (unstable) copies a whole session. claude-agent-acp 0.94.0 can fork up to a message, but only for JetBrains AIR, through vendor meta on `session/fork`: `_meta.jetbrains.air.fork = {version: 1, messageId}`, where `messageId` is the ACP `messageId` of one of the agent's messages; the fork keeps the conversation up to that message, it included.

## Decision
- Nushi rewinds by forking the chat's session at the agent's last message before the chosen one (on the chat's own agent process), or, before the first message, by starting a new session. The chat keeps its id and gets the new session id; the old session stays in the chat's earlier sessions, so Delete deletes it too (as for moves, [0014](0014-moving-a-chat-forks-it.md)).
- The vendor meta and the check for the adapter (`agentInfo.name`) live in `internal/claude` (`ForkAt`), which `main` hands to the chats feature as part of its `Dialect`. codex-acp 2.2.2 honors the same meta for any client and cuts after the whole turn that has the message (`internal/codex`'s `ForkAt`). Other agents don't get the action.
- Files aren't rewound: ACP doesn't expose Claude's file checkpoints. The confirmation says so.

## Consequences
- An adapter update can drop or change the meta without notice; rewinding then fails with the adapter's error and the chat stays as it was.
- A message the agent sent without a `messageId` can't be a fork point, so the message after it isn't offered.
- Drop the vendor meta when ACP has a standard way to fork or truncate at a message.

## Alternatives considered
- Rewriting Claude's transcript file: more of Claude's private format than [0014](0014-moving-a-chat-forks-it.md)'s copy, and the session id would stay the same while its content changed under any terminal that has it open.

**Note (ADR [0077](0077-each-harness-is-a-type.md)):** `Dialect` and `Kind`'s function fields are now the interfaces of `features/chats/harness.go`, met by each agent's `Harness` type.

**Note (2026-11-25):** the `agentInfo.name` check is gone; what of this still holds with Claude's Go agent is in [0066](0066-claude-through-nushis-go-agent.md)'s amendment of that day.

**Note (2026-12-25, [0173](0173-an-agent-in-the-daemons-own-process.md)):** Deshi's chats go back in place: no fork and no new session id. They also go back to after a step of the agent's, and a rewind can be undone.
