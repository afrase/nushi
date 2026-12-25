# Chats, transcripts and history

Agents' transcripts, Nushi's copies, searching sessions, Claude's workflows, chat images, and agents reading and messaging other chats.

Entries run from the most exposed to the least.

Back to the [security notes](../security.md): the trust model, the other pages and how to add an entry.

### Messaging other chats (`chat_send`, `chat_new`)

A beta, on by default. Every chat that gets Nushi's tools can send a message to any open chat, and start a chat in a project that has one. The message runs as instructions in the other chat, with that chat's agent, mode and rights.

- **Sends:**
  - `chat_send`'s and `chat_new`'s text, as written, to the other chat's agent and its provider, after a bare `<nushi-from-chat id="…" title="…"/>` tag naming the sender. No words of Nushi's.
  - With `notify`, a turn of the sender's own holding only `<nushi-chat-ended id="…" title="…" end="done"/>`, once the other chat's turn has ended and nothing more runs there.
  - The text never goes through Nushi's own commands: a `/` at its start reaches the agent as text, after the tag.
- **Runs:**
  - A turn in the other chat, in that chat's mode: a chat in a sandboxed or asking mode can send words to a chat in Bypass permissions, which runs them unasked (see [running agents](running-agents.md#agents-messaging-other-chats)).
  - `chat_new` starts the agent's CLI in the folder, as New chat does, in its remembered mode, and on its remembered model and effort unless the call names others. So an agent can pick a dearer model than the user last did; the permission prompt and the row name the one asked for. It can't pick a mode or a worktree.
- **Limits:**
  - The caller is the chat whose key the tools server holds (ADR 0043). A side or focus session's key is its own: its calls are its chat's, `notify` is refused there, and no message reaches a side chat. Nushi's own sessions that nobody sees (the assistant's memory consolidation, a commit message's fork) have a key of their own that gets neither tool.
  - A chat can't message itself (a side chat's chat counts as itself).
  - Never into an archived chat, or one the user stopped or whose last turn failed, until the user writes there. Never handed into a running turn: it waits in the queue.
  - The 10th message between chats in a row is refused, counted from a turn the user or a schedule started; so is the 101st `chat_new` or `chat_send` call for everything one such turn leads to. Both in memory only.
  - 1 to 20,000 characters, text only. Text that starts with `<nushi-` or `[Nushi]`, blanks before it aside, is refused, so the tag that marks a message can't be forged (a replay reads the leading tags, and Nushi's old note sentences, as Nushi's). So is text holding one of Claude's own tags (`<system-reminder>`, `<command-name>` and the others its replay takes out), which a replay would drop from what the user sees.
  - `chat_new` only in a folder or repository an open chat has (not archived, scratch or the assistant's), on a ready agent. ADR 0023's check runs for that agent: code of the folder's own nobody trusted is refused, asking for the user.
  - `chat_new`'s model and effort must be ones the new chat's agent offers, checked on its open session before the message goes; any other is refused and leaves no chat. They never become the agent's remembered ones. Its title is one line of 80 characters at most, with no control or bidi characters, that doesn't start as Nushi's own words.
  - The setting off (`chats.agentsMessageChats`) unlists both tools and drops every queued message from a chat and every pending ended turn.
  - The assistant's instructions say a message from a chat is never the user's yes to change its schedules or setup.
  - Logs name the tool, the calling chat and the outcome; the receiving chat's own log says its turn started, and an ended turn not told names both chats' ids. Never the text or a title (ADR 0038). A refused model or effort logs as fixed words, with neither the name asked for nor the agent's list or reason, which only the calling agent gets.
- **Not covered:**
  - The gate is the harness's own ask before each call. Both tools carry MCP annotations `destructiveHint` and `openWorldHint`, so a harness that decides by them asks in its asking modes.
  - Bypass permissions, Codex's Full access or "don't ask again" sends unasked.
  - Checked on a fake model on 2026-12-17: Codex 0.172.0 asks you in Read-only and Workspace access, leaves it to its reviewer model in Auto review (its default), and asks nothing in Full access; Claude Code 2.1.347 asks you in Manual and Accept edits and leaves it to its classifier in Auto ([running agents](running-agents.md#agents-messaging-other-chats)).
  - Freehand and OpenCode call them from code and never ask ([ADR 0068](../adr/0068-an-agent-opens-a-preview.md)'s amendment of 2026-12-08). Deshi has no permission prompts, so it never asks either.
  - Text another chat read (a file, a web page) can carry instructions that ride a message into a third chat. The hop limit and budget bound how far, not what one message does.
- **See:** [ADR 0170](../adr/0170-agents-start-chats-and-message-other-chats.md), `internal/features/otherchats/send.go`, `newchat.go`, `internal/features/chats/from_chat.go`.

### Renaming a chat (`chat_rename`)

Every chat that gets Nushi's tools can set the title of any open chat, its own included, as your Rename does. Text an agent read could have it give a chat a misleading name; the title is all that changes.

- **Runs:** nothing. No agent is told or started, and no message is sent.
- **Limits:**
  - Open chats only: an archived chat, a side chat and the assistant's chat are refused. Nushi's own sessions that nobody sees don't get the tool.
  - One line of 1 to 80 characters, with no control, format or bidi characters, that doesn't start with `<nushi-` or `[Nushi]`: a title is told to other agents in `<nushi-from-chat title="…"/>`, where it is escaped.
  - The answer and the call's row have the old title, so it can be put back. A chat's own title that breaks the rule above (a whole first prompt) is told cut to it, and given back takes the name off.
  - Logs name the tool, the calling chat and the outcome, never a title.
- **Not covered:**
  - A name you typed that breaks the rule above is told whole, but only you can put it back.
  - The setting for messages (`chats.agentsMessageChats`) doesn't turn it off, and a request may make any number of renames.
  - Its MCP annotations say it isn't destructive and reaches nothing outside Nushi, which is true, so a harness that asks by them may not ask, even in its asking modes. Freehand, OpenCode and Deshi never ask.
- **See:** [ADR 0170](../adr/0170-agents-start-chats-and-message-other-chats.md)'s amendment of 2026-12-22, `internal/features/otherchats/rename.go`, `title.go`.

### Reading other chats (`chats_list`, `chat_read`)

A beta. Every chat that gets Nushi's tools (Claude's, Codex's, Freehand's, OpenCode's and Deshi's) can list every chat open in Nushi, across projects, and read them. Another chat's text can carry planted instructions, and its secrets reach the reading agent's provider.

- **Reads:**
  - `chats_list` gives each chat's id, title, agent, model, folder, state and when it last changed.
  - `chat_read` reads any open chat but these: the calling chat itself, an archived chat, a side chat.
  - A read gives the user's and the agent's messages and each tool call's title.
  - A read never gives a tool's input or output, thoughts, images or files.
  - It reads the chat as it stands. A chat that is asleep or let go is read from Nushi's copy (`chats.Transcript`).
  - A chat with no copy that isn't open reads as nothing.
- **Writes:**
  - A read never wakes, reopens or marks the chat seen.
  - Logs name the tool, chat and outcome. Never an id read, a title or text (ADR 0038).
- **Sends:**
  - What one chat holds reaches the reading agent and its provider.
  - A secret typed or shown in a chat is sent unmasked.
  - Reason: the reading agent could read the agents' own transcript files on disk as well, so a mask here would close no path.
- **Limits:**
  - 40,000 characters at a time, the newest first.
  - Of a newest message longer than 40,000 characters, only its end.
  - The caller is the chat whose key the tools server holds (ADR 0043). A side chat's caller is its chat.
  - While the assistant is on, a third tool, `chats_activity`, reads archived chats too: see [the assistant's page](assistant.md#other-chats).
  - The calls are only on the socket's `/tools/`, never on a paired device's channel.
  - The tool's description and the read's heading say to treat the text as information.
- **Not covered:**
  - The gate is meant to be the harness's own ask before each call, as for any MCP tool.
  - The tools list no annotations, and Nushi adds no allow rule.
  - So Bypass permissions, Codex's Full access or "don't ask again" means reads go unasked.
  - That Codex, and Claude in modes other than its default, ask before these calls is expected. It is not yet checked on a real run.
  - Until it is, treat any mode that runs MCP tools unasked as letting an agent read every open chat.
  - Freehand, OpenCode and Deshi never ask: their models read any open chat, and send what they read to their providers, with nothing asked ([ADR 0068](../adr/0068-an-agent-opens-a-preview.md)'s amendment of 2026-12-08; Deshi has no permission prompts).
  - The same goes for instructions planted in what that agent reads.
  - Another chat's text is another agent's output plus whatever it read: files, web pages, tool output. So it can carry instructions.
  - A model may not treat the text as information, whatever the description and heading say.
- **See:** [ADR 0158](../adr/0158-an-agent-reads-the-other-chats.md), [ADR 0043](../adr/0043-an-mcp-server-of-nushis-own-for-a-chats-tools.md), [ADR 0038](../adr/0038-logs-you-can-debug-from.md), `internal/features/otherchats/`.

### Nushi's transcript copies

Nushi keeps each chat's transcript as shown, in its data folder. Anything running as you can read it, as it can read Claude's own transcripts.

- **Writes:**
  - `transcripts/<chat id>/` in the data folder. Folders 0700, files 0600.
  - Kept: prompts, the agent's text, tool calls' output and diffs, images.
  - Kept: tool calls' raw input, an MCP tool's arguments too, 8 KB each at most.
  - Kept: a raw output the content didn't show, 8 KB at most.
  - A command's input past 8 KB is kept again up to 64 KB (`LongInput`), masked the same. It serves the related worktrees' rule alone.
  - `LongInput` is kept for a subagent's command, or for the chat's own agent's command that says worktree. This is [ADR 0081](../adr/0081-related-worktrees.md)'s amendment of 2026-12-01.
  - Clearing removes the chat's folder.
  - Deleting a chat removes its folder last, after the chat's record.
  - A folder that can't be removed then stays, listed in Settings › Chat history, and the delete says so.
  - A crash's temporary files go at the next start.
  - Logs hold counts, sizes and chat ids only. `TestNothingPrivateLogged` checks a copy written, merged and cleared.
- **Reads:**
  - A rewind's fork may name an agent message id that came from the copy.
- **Sends:**
  - Clients get the copy as they get transcripts, a paired phone too.
  - `LongInput` is never sent to a client.
  - Never sent to an agent, except through another chat's `chat_read` (see Reading other chats above).
- **Limits:**
  - The input is masked where it looks secret, as the row shows it (`internal/secrets`, as the log).
  - Every value under a key named like a secret is masked, however deep. Numbers and bools too.
  - A key that is, whole, only a count of tokens, a tokenizer or a key's path keeps its value shown (`secrets.NotSecret`). Case, `_` and `-` aside.
  - Known token shapes are masked anywhere, keys included.
  - Only what is kept of an input is masked (`secrets.MaskInputHead`).
  - A secret a cut falls in is masked up to the cut, as the whole input's mask hides it or more.
  - Every path goes through an `os.Root` of the folder.
  - Each path is named from a checked chat id or an image's SHA-256. A link planted there leads nowhere.
- **Not covered:**
  - A tool call's title isn't masked. It is the agent's own words and often its command.
  - Copies written before `secrets.MaskInputHead` (2026-12-03) keep what they had.
  - Anything running as you can read the copies.
- **See:** [ADR 0047](../adr/0047-nushis-copy-of-transcripts.md), `internal/transcripts/`, `internal/e2e/logs_test.go`.

Key names and the mask:

| Key name | Value |
| --- | --- |
| `max_tokens`, `input_tokens`, `token_count`, `tokenizer`, `keyPath` | shown |
| `API_KEY_MAX_TOKENS`, `my_tokenizer_api_key` (holds such a name) | masked |

### A chat's images by hash (`GetChatImage`)

Returns one image of a chat to a client, the phone's and the Mac's (not macOnly). A crafted request could try to reach a file, another chat's image or a path.

- **Reads:**
  - Only that chat's own items, matched by the SHA-256 of the image's bytes.
  - An image the chat holds as a reference, per [ADR 0105](../adr/0105-an-awake-chat-holds-its-images-as-references.md), is read from that chat's own copy.
  - That file is `transcripts/<chat id>/images/<hash>`, read through the copies' `os.Root`.
  - The hash used is the one its item names, never the request's string as a path. Its length is checked.
- **Sends:**
  - Nothing a client couldn't already get inline from `GetChat`.
  - The hashes and sizes it now sees (`image_refs`) say nothing more than the bytes did.
- **Limits:**
  - A hash that isn't 64 lowercase hex digits is refused before any lookup.
  - So the request never names a file, another chat's image or a path.
  - An image over 32 MB isn't sent.
- **Writes:**
  - The log has the call, and nothing else of it.
  - When a held image's file can't be read: a warning with its hash and the OS's error, which names its file (`<chat id>/images/<hash>`). No bytes of it.
- **See:** [ADR 0099](../adr/0099-the-phone-fetches-a-chats-images-on-their-own.md), [ADR 0105](../adr/0105-an-awake-chat-holds-its-images-as-references.md), `internal/api/images.go`, `internal/transcripts/images.go`.

### Images an awake chat holds by reference

An awake chat holds an image over 64 KB that its copy has by its hash. It reads the file back when the image is needed.

- **Reads:**
  - The file is found by the hash the chat's own item names, and checked for its length.
  - Read for `GetChatImage`, for a message sent again and for a fork's copy. A client that takes images inline gets a held one as a reference, never read back (since 2026-12-09).
- **Sends:**
  - A message sent again goes to the agent, as it did when first sent.
- **Limits:**
  - Only images over 64 KB are held this way.
- **See:** [ADR 0105](../adr/0105-an-awake-chat-holds-its-images-as-references.md), [ADR 0047](../adr/0047-nushis-copy-of-transcripts.md).

### Searching sessions started elsewhere (`SearchAgentSessions`)

Only when a client asks, the daemon reads the content of Claude's transcripts and Codex's rollouts to find a text. Not macOnly, as listing them isn't.

- **Reads:**
  - Claude: the top-level `<id>.jsonl` files of its config folder's `projects/` (`$CLAUDE_CONFIG_DIR` or `~/.claude`).
  - A folder's search reads only that folder's project folder, named as Claude names it. So no path from the request is opened.
  - Codex: `$CODEX_HOME/sessions/**/rollout-*.jsonl`, never `archived_sessions/`.
  - `sessions` itself may be a link, which is followed. No link below it is followed.
  - Read-only. Only regular files found by listing those folders, streamed line by line.
- **Sends:**
  - At most 50 sessions: each one's id, title, folder, time, a count and about 170 characters around the first hit.
  - The text around the hit comes only from the user's and the agent's own text. Never tool output, thinking or instructions.
  - Nothing leaves the machine but that answer, to the client that asked (a paired phone too).
- **Writes:**
  - Nothing is kept or indexed.
  - The log has the agent, how many were found and how long it took. Never the text searched for or anything found.
- **Limits:**
  - A line over 8 MB is passed over unread.
  - 10 s a search at most.
  - At most 50 sessions in an answer.
- **See:** [ADR 0035](../adr/0035-open-sessions-started-elsewhere.md)'s amendment, `internal/api/agents.go`, `internal/codex/search.go`.

### Copies made ahead of Claude's cleanup

With Keep transcripts on, the daemon starts an agent on its own, no client asking, to read a session's history. Claude's sessions expire, so this keeps a copy before Claude cleans them up.

- **Runs:**
  - Only for a chat of an agent whose sessions expire (Claude), that has no copy, and whose session its files still have.
  - It starts the chat's agent as a reopen does: the user's CLI, in the chat's folder, with the chat's environment, mode and picks.
  - It asks the agent to `session/load` the chat's own session, and sends nothing else.
  - No prompt is sent, so no model call and no tokens.
  - The agent is stopped after.
- **Writes:**
  - The replay is written as the chat's copy, as a reopen's is.
  - The log says which chat opened and why, never its text.
- **Limits:**
  - At most three chats an hour.
  - One at a time, after the hourly check of gone sessions.
  - Never for a chat whose copy the user cleared, until it is used again.
  - Never while copies are off.
- **See:** [ADR 0047](../adr/0047-nushis-copy-of-transcripts.md)'s amendment of 2026-11-25, `internal/features/chats/ahead.go`.

### Claude's workflows: the model's text shown

A Workflow run's labels and summaries are the model's text. Nushi shows them as plain text and masks what looks secret.

- **Reads:**
  - Labels, phase titles and details, the run's name and summary, the agents' previews, a step's input and title.
- **Limits:**
  - Shown as plain text, cut short.
  - Masked as a chat's tool call is (`secrets.MaskInput`).
  - A secret's shape is masked.
  - NAME=value pairs are masked when the name ends in a word for a secret, whole.
  - They are also masked when the name holds such a word after another character.
  - In a step's input, every value under a key named like a secret is masked.
- **See:** [ADR 0127](../adr/0127-claudes-workflows-show-in-the-chat.md), `internal/claudehistory/workflows.go`.

NAME=value pairs and the mask:

| Name | Masked | Why |
| --- | --- | --- |
| `password=`, `MY_TOKEN=`, `apiKey=` | yes | ends in a word for a secret, whole |
| `SECRET_KEY=`, `private_key=` | yes | a key after secret or private |
| `my_secretary=` | yes | holds a word for a secret after another character |
| `secretary=`, `tokenizer=`, `credentialsFile=` | no | |

### Claude's workflows: files an agent wrote

The files a run's agents wrote (`Workflow.written`, the Artifacts widget's) are paths an agent chose, as a chat's own calls' are. The app also checks whether their folders exist.

- **Reads:**
  - The daemon opens none of these files for the list.
  - The app reads one only as it reads any artifact of the chat's.
  - The app looks whether the folder of each listed path exists, to leave out a removed worktree's files. It opens nothing in it.
  - That covers the chat's own paths and a workflow's, inside the chat's folder or out of it.
  - The folder look is synchronous, on the UI's thread, at an agent-chosen folder.
  - The phone looks at nothing.
- **Limits:**
  - Paths are shown as plain text, cleaned.
  - A relative path is kept only when it stays inside. None leads out with `..`.
  - A path inside the chat's folder is named relative to it.
  - The folder look is once per distinct folder, and again each minute while the widget shows.
- **See:** [ADR 0127](../adr/0127-claudes-workflows-show-in-the-chat.md).

### Claude's workflows: the run's files

While a Workflow call's run goes, and when a client opens its pane, the daemon reads the run's files. A crafted id or a planted link could point it outside the session, so every name is checked.

- **Reads:** files in the chat's session folder of Claude's projects folder (`$CLAUDE_CONFIG_DIR` or `~/.claude`):

  | File | How it is read | Limits |
  | --- | --- | --- |
  | `subagents/workflows/<run>/journal.jsonl` | as it grows, from where it last read | lines past 8 MB passed over; 64 MB at most in all |
  | `workflows/<run>.json` | | 16 MB at most |
  | `workflows/scripts/*-<run>.js` | once: its time, and its start for its `export const meta` literal | its first 256 KB |
  | running agents' `agent-<id>.jsonl` | its time | |
  | each listed agent's `agent-<id>.jsonl` | for the run's tokens (see below) | lines past 8 MB passed over; 256 MB at most |
  | each listed agent's `agent-<id>.meta.json` | for its worktree (see below) | a regular file, 64 KB at most |
  | `subagents/workflows/<run>/agent-<id>.jsonl` | for the pane, one agent's transcript, as it grows, from where it last read | lines past 8 MB passed over; 256 MB at most; its last 400 steps kept |

- **Runs:** nothing. The script's `export const meta` (the phases it plans) is read as data and never run.
- **Writes:** nothing. Nothing new is asked of Claude.
- **Limits:**
  - The meta takes only strings, numbers, booleans, arrays and objects. Anything else in it is no meta.
  - The session's id must be shaped as Claude's.
  - The run's and task's ids must be as Claude writes them (`wf_…`). They are checked before they name a file.
  - An agent's id must be one the run's own journal or snapshot lists.
  - Every file is opened inside the session's folder (`os.Root`). No link or `..` leads out.
  - A file opens only as a regular file, without following a link.
  - The paths the call's result names (`transcriptDir`, `scriptPath`) are never used.
- **See:** [ADR 0127](../adr/0127-claudes-workflows-show-in-the-chat.md), `internal/claudehistory/workflows.go`.

### Claude's workflows: agents' tokens and file paths

For the run's tokens, the daemon reads each listed agent's `agent-<id>.jsonl`. It also keeps the paths the agent's file tools wrote, which are the agent's choice.

- **Reads:**
  - As the file grows, from where it last read.
  - Every few seconds while that agent runs, and once after it or its run ended.
  - The run's end is judged with no snapshot too.
  - Only two things are kept, and nothing else of the file.
  - Kept: an assistant line's token counts.
  - Kept: the paths of its file tools' calls whose results weren't errors.
  - Each path comes from its tool's own field only: Write's, Edit's and MultiEdit's `file_path`, NotebookEdit's `notebook_path`.
  - A call that also sets another of these fields or `path`, or names its file by one of them, counts for nothing.
- **Sends:** the run's newest 1000 paths.
- **Limits:**
  - Lines past 8 MB passed over; 256 MB at most.
  - A path is at most 4 KB, with no NUL and no line break (LF, CR, NEL, U+2028, U+2029).
  - An agent keeps at most 1000 calls waiting for their result. Past that, the oldest are let go.
  - An agent keeps at most 2000 paths while it runs.
  - Once it ended, it keeps none waiting and its newest 1000 paths.
- **See:** [ADR 0127](../adr/0127-claudes-workflows-show-in-the-chat.md), `internal/claudehistory/workflows.go`.

### Claude's workflows: agents' worktrees

The daemon reads each listed agent's sidecar `agent-<id>.meta.json` for the worktree the agent was started in.

- **Reads:**
  - A regular file, read as a chat's subagents' are.
  - When the agent is first read, and again while it names no worktree, until the agent ended.
  - Only `worktreePath` is kept, and only when `spawnedWithWorktree` is true.
- **Writes:** the path is kept on the call's item in the daemon and in its copy.
- **Sends:** nothing. The path is never sent to a client and never opened.
- **Limits:**
  - The file: 64 KB at most.
  - The path: absolute, cleaned, at most 4 KB, with no NUL and no line break.
  - A run's first 256 paths are kept.
- **See:** [ADR 0127](../adr/0127-claudes-workflows-show-in-the-chat.md), `internal/claudehistory/workflows.go`.

### Claude's transcripts in Go (`claudeagent/sessions`)

A port of the Python Agent SDK's helpers. `claudeacp` calls it to load, list, fork, delete and title sessions, and to tell a resume claude quit on from a session that is gone. `Fork` and `Delete` write in Claude's config folder, so a bad name could hit another file.

- **Reads:**
  - Claude's transcripts in its config folder's `projects/`.
  - Every name comes from a session id that must be a UUID (no path in it), or an `agent-<id>.jsonl` found there.
- **Runs:**
  - `git -c core.fsmonitor=false worktree list --porcelain` in the session's folder, as the SDK does.
  - Reason: to find a session started in another worktree.
- **Writes:**
  - `Fork` writes a new transcript, 0600. Its folder is 0700 if new.
  - `Fork` uses `O_EXCL`, so it never writes over another transcript.
  - It writes beside the source, or in a given folder's project folder.
  - `Delete` removes `<id>.jsonl` and the `<id>/` folder beside it (subagents' transcripts).
  - A link there is removed, not followed.
- **Limits:**
  - The `git` call: 5 s at most.
  - The module's version is pinned by `go.sum`.
- **See:** `claudeagent/sessions` of the module `github.com/afrase/claude-acp-go`.

### A side chat closed is kept

Closing a side chat that has messages, with its ×, archives it. The agent does not delete it.

- **Writes:**
  - The side chat stays, archived, in the agent's history and in a transcript copy of its own.
  - It stays until the archived chat is deleted.
  - Its Undo deletes that session after forking it back into a side chat.
- **Limits:**
  - A side chat without messages, and one ended any other way, is still deleted by the agent.
- **See:** [ADR 0115](../adr/0115-closing-a-side-chat-archives-it.md).

### Tasks a stop cut short

While a chat's agent runs, its record keeps its background tasks. The chat's next reopen shows one notice naming them.

- **Writes:**
  - The chat's record, under `sessions/` in the data folder, 0600, as the rest of the record.
  - Kept: tasks that run, or that ended with their result not yet answered.
  - Each task's kind (`command`, `subagent`, `workflow`) and title as the transcript shows it.
  - The title is a command's description, else its command, on one line, secrets masked.
  - The next reopen shows one notice naming them, and clears them.
  - The transcript's copy keeps that notice like any notice.
- **Sends:** nothing to the agent. No message is sent and nothing is added to a prompt.
- **Limits:**
  - A title: at most 120 bytes, then cut to 40 characters.
  - At most 8 tasks, and a count of the rest.
  - Nothing of their output.
