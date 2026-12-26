# 0174. An agent archives and deletes chats

Status: accepted, 2026-12-26. Builds on [0158](0158-an-agent-reads-the-other-chats.md) (reading other chats) and [0170](0170-agents-start-chats-and-message-other-chats.md) (starting, messaging and renaming them); amends the latter's telling of an ended turn, and [0015](0015-delete-takes-the-agents-history.md)'s rule that only the user deletes a chat.

## Context
Agents start chats and name them, and the user puts each one away by hand. "Archive the ones that are done" is a request an agent has the context for, as are "delete the test chats" and "archive this chat when you're finished".

## Decision
- **An agent may do to a chat what the user may, at once, by the same code.** The two are treated the same: no delay, second look or approval that the user's own action doesn't have. The harness's own ask is the gate ([0007](0007-harness-owns-permissions.md)).
- **One guard is the agent's alone.** The user sees what runs in a chat before archiving it, and an agent doesn't. So a chat where something runs or waits is left alone and the answer says what: a turn, a question, a queued message, background work, a program in its terminal, any of these in its side chat, or another chat's answer it waits for. `stop` true ends all that. It never goes past a session that is opening, as for the user, nor a folder in the middle of a git step such as a branch switch, which the user's own Archive does pass.
- **The guard runs in the hold of the chat's lock that marks it archived.** A message sent at that moment either holds the chat or is refused by an archived one, and is never cut off. Terminals and other chats are looked at just before, as no two unrelated chats' locks are taken together.
- **`chats_archive {ids?, archived?, stop?}`** takes 20 chats, so a tidy-up is one call and one question to the user. The answer lists what changed, with what an archive takes off (the pin) and whether the user had not seen the last answer, and what was left, with why. A call that changed nothing fails with the same words. No further chat is begun after 90 seconds, since MCP calls end at two minutes.
- **A chat archives itself once its turn has ended as done.** The archive would cut the turn short, so it is a wish, held in memory and looked at once. A failed or stopped turn, one that a token or request limit or a refusal cut off, or a message of the user's drops it silently, and `archived` false takes it back. Where a background task has just ended, the agent's answer to it is waited for first, 30 seconds at most. The guard then runs again, and what holds the chat is written into it, since the agent is no longer there to be told. An agent whose turn's end can't be told is refused. A side chat can't archive the chat beside it.
- **Brought back, a chat sleeps**, where it has a copy of its transcript and its agent is a program. Twenty chats brought back start no twenty agents. The user's own Unarchive opens the chat as before, as the user is about to look at it.
- **`chats_delete {ids, stop?}` deletes for good at once**, by the user's own Delete with no worktree chosen: the agent's history, the scratch folder with its files, Nushi's record and copy. The same guard, 20 chats and 90 seconds hold. One that fails leaves the chat, its side chat with it, and is told in the words the app would show. It is a tool of its own, as harnesses ask by the tool and its annotations. A chat can't delete itself, nor the chat beside a side chat.
- **Worktrees and branches stay, and the answer names them** with the other chats that work there, archived ones too: git removes them, but only Nushi knows of those chats. It also says how many files went with a scratch folder, and what the delete couldn't take: the history of an agent that can't delete it, or a copy that wouldn't go.
- **`chats_update {ids?, pinned?, color?, model?, effort?, stop?}`** is the rest of what the user does to a chat from outside it. Each change is made on its own, the stop first, since some agents take no other model in a turn. One that fails is told and doesn't keep the others from being made. `was` in the answer has the values before, as the arguments that put them back.
  - A model and effort are named and looked up as in `chat_new`, refused with the list of what the agent offers, and are that chat's own picks: they never become the agent's remembered ones. A sleeping chat wakes, as only an open session says what its agent offers. An agent that changes nothing in a turn (Freehand) leaves the chat as it was. The user's change would wait for the turn's end there, but the agent is told and can ask again.
  - `stop` stops the running turn alone, and the queue is held, as after the user's Stop. A chat can't stop its own turn. The assistant's chat and archived ones are left alone.
- **Who did it is written in the chat** ("Archived by “Shop tidy”.", and "Stopped by “Shop tidy”." in place of "Stopped"). Pins, colors and models get no line. An agent that calls the tools from code of its own (Freehand, OpenCode) shows only a command there, so what it archived or deleted is written into its chat too.
- **A chat that waited to hear of a turn the agent's archive, delete or stop ended is told that it failed** (`notify`, 0170), unless it is the one that asked. After the user's own archive it still hears nothing.
- Every session has the three tools but a hidden one. `chats.agentsMessageChats` doesn't matter to them, nor do the hop limit and the budget: no agent is sent anything. The assistant's chat can't be archived, deleted or changed.
- Their annotations are what they do: `destructiveHint` true for `chats_delete` alone, `idempotentHint` true for `chats_archive` and `chats_update`, `openWorldHint` false for all three.

## Consequences
- In a mode that asks nothing, an agent that follows words it read somewhere can archive every chat, and with `stop` end their work. That much can be undone, but for the ended work. It can delete them all as well, and nothing brings those back.
- The wish is lost when the daemon restarts in the turn. The chat then stays open.
- A chat of an agent with no copy, or one in the daemon's process (Deshi), reopens when brought back.

## Alternatives considered
- One tool with an action argument: archiving and deleting differ in what a harness should ask.
- A week in Archived before an agent's delete is final: the user's own delete has no such net, and the two are treated the same.
- Archiving at once in the turn that asks: the answer and the last words would be lost.
- A wait until the chat is quiet: the agent would hold a call open, or a chat would vanish long after anyone asked.
- More of the user's actions as tools: the mode is a right the user gives (0170), and prompts and questions are the user's to answer (0007). Rewinding and compacting take away what the other agent knows. Git removes worktrees and branches, and a new chat in a worktree (0170) covers most of a fork or a move.
