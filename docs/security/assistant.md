# The assistant

[Security notes](../security.md) · [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md)

## Git store

### The assistant's history

Nushi keeps git history outside the assistant's home so you can review and undo memory changes. Store commands run as you without your git settings, hooks or signing keys.

- **Runs:** Before Turn on, Nushi checks `git --version`. For the Mac `/usr/bin/git` stub it first calls `xcode-select -p` to avoid the Command Line Tools installation dialog. Without git it writes nothing.
  - On open, `init` sets the work tree of `<data>/assistant/history.git` to `~/.nushi/assistant` (`<data>/assistant/home` with `NUSHI_DATA`).
  - Each commit uses `add --all`, `diff --cached --quiet`, `commit`, `rev-parse` and `gc --auto`. At the `gc.auto` threshold `gc` packs loose objects. Nushi waits for completion.
  - Memory, Undo, Restore and recovery read from the store directory even without the home. `rev-list` finds the latest commit and file history. `ls-tree` and `cat-file blob` read earlier files. `grep -I -c` counts lines.
  - `diff --numstat` and `diff -U0` compare commits with `--no-ext-diff --no-textconv --no-renames`. Revisions follow `--end-of-options` and paths use `:(literal)` to prevent option or pattern interpretation.
  - `ls-files` and `ls-files --deleted` count tracked and missing files. `merge-file -p` compares three file versions in the call's temporary home. Nushi removes them with that folder.
  - Every call uses these settings.

  ```
  GIT_DIR, GIT_WORK_TREE     the store and the home
  every GIT_* variable       dropped from the environment first
  GIT_CONFIG_GLOBAL          /dev/null (NUL on Windows)
  GIT_CONFIG_NOSYSTEM=1
  GIT_CONFIG_COUNT=0
  HOME, XDG_CONFIG_HOME      an empty temp folder, removed after the call
  core.hooksPath             /dev/null, and commit --no-verify
  commit.gpgsign=false       and commit --no-gpg-sign
  core.fsmonitor=false
  log.showSignature=false
  maintenance.auto=false     no maintenance detached after a commit
  gc.autoDetach=false
  core.fsync=all             every write on disk as the call ends,
  core.fsyncMethod=batch     as the home's own files are
  GIT_OPTIONAL_LOCKS=0
  GIT_NO_LAZY_FETCH=1
  LC_ALL= LANGUAGE= LC_MESSAGES=C
  author and committer       Nushi <nushi@localhost>
  init --template=           no sample hooks
  ```

- **Writes:** On open, Nushi updates the store's `info/exclude` to omit `AGENTS.md`, `CLAUDE.md`, `rules/`, `.claude/`, `.mcp.json` and `.pig/`.
  - It untracks newly excluded files with `ls-files --cached --ignored` and `update-index --force-remove`. The next commit records removal. Home files and old commits stay intact. A home `.gitignore` untracks nothing.
  - Recovery creates the home if necessary. `checkout <commit> -- .` replaces files from that commit and leaves other files alone.
  - Only one daemon holds the data folder. On open it clears crash leftovers (`index.lock`, `HEAD.lock` and `.lock` files under `refs/`).
- **Limits:** If `SOUL.md`, `MEMORY.md` or `TODO.md` goes missing, commits stop to preserve the latest complete home, even after a stray write recreates the folder.
  - Removing other files in bulk still counts as a normal change. Only missing starters trigger recovery.
  - The home has no store `.git`. The daemon's context cancels each call and its children (`procgroup`).
- **Not covered:** The agent's git and Nushi's worktree check can find an enclosing repository, such as a home directory in git. Store commands never touch it. Nushi keeps all committed versions indefinitely.
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md), `internal/gitstore/`.

## Chat changes

### A schedule's prompt

The scheduler acts as you in the assistant's current mode. Anyone who can edit the schedule file, including the agent, controls the prompt.

- **Sends:** A separate turn starts with `<nushi-scheduled name="…" due="…"/>`. Nushi escapes `&`, `"`, `<` and `>` in the name as entities.
  - Schedule text follows as ordinary text, so even `/compact` cannot start a Nushi command.
- **Limits:** The prompt waits for an idle chat. It never steers a running turn or stays on hold after a stopped or failed turn. Permission requests and questions wait for you (ADR 0007).
  - Nushi refuses new runs during restart preparation (`ErrRestarting`). If the chat closes or fails to reopen, it drops queued runs and informs the scheduler.
- **Not covered:** A reply of only `<nushi-quiet/>` hides the entire turn, including tool calls.
  - The transcript copy and agent session retain it. Schedules says “stayed quiet”. Nothing appears in chat, `chat/`, `chats_activity`, notices or push notifications.
  - In a mode that asks nothing, mail or a page could prompt changes outside the home without any other trace in Nushi.
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md), [ADR 0084](../adr/0084-a-code-block-runs-in-your-terminal.md)'s amendment of 2026-12-13, `internal/features/chats/scheduled.go`.

### A roll

A roll gives the same assistant chat a new session. The agent gets past context through the home's `AGENTS.md`.

- **Runs:** Nushi starts the agent if necessary, calls `session/new` in the home, restores mode and picks, then calls `session/close` on the old session.
- **Writes:** The chat record keeps the old session in `Earlier` where Delete could find it. The transcript gets no roll entry. If `session/new` fails, Nushi keeps the old session and restores `AGENTS.md`.
- **Limits:** Only the assistant chat rolls. A roll waits for a turn or reopen. Pending questions and background work block it because closing the session would end them.
  - A missing session or home triggers a roll before the next prompt. Otherwise the assistant decides whether a pending roll must go first.
  - While on, the assistant tries one immediate roll after a failed reopen unless the agent needs setup or sign-in.
  - Waiting messages go unchanged to the new session. If the roll fails, the reopen notice stays and retries stop.
- **Sends:** If a user turn fails before any tool call, Nushi rolls and resends the unchanged prompt once.
  - A second failure leaves a notice. It never retries after a tool call, stop, refusal or limit. The scheduler handles scheduled retries.
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md), `internal/features/chats/roll.go`.

### A hidden turn

Memory consolidation runs unattended. In a mode that asks nothing, tools can act as you without approval.

- **Runs:** Nushi loads the assistant chat if asleep and calls `session/new` alongside its session on the same agent in the home.
  - The new session alone gets the chat's picks and the agent's no-ask mode (Claude's `bypassPermissions`) or the chat's mode if none exists. Agent defaults stay intact.
- **Sends:** The consolidation text as the only prompt.
- **Writes:** The chat record tracks the session under `Throwaway` until the agent deletes it at turn end, as for side chats. After a crash, the next open handles deletion.
- **Limits:** Only consolidation can request this turn. No API exposes it. Nushi checks the assistant chat record before creating a session and rejects project chats.
  - Nushi cancels permission requests and declines questions. No timeout applies. The caller's context can cancel the turn. A restart blocks new runs and waits for active ones.
  - A separate tool key excludes `chat_send`, `chat_new`, `chat_rename`, `chats_archive`, `chats_delete` and `chats_update` ([ADR 0170](../adr/0170-agents-start-chats-and-message-other-chats.md)). This prevents text in day files from silently directing those chat actions. Commit message forks get the same restrictions.
- **Not covered:** The prompt and home files can still direct the agent to use any tool its mode allows.
- **See:** [ADR 0007](../adr/0007-harness-owns-permissions.md) and [ADR 0079](../adr/0079-stage-and-commit-from-changes.md)'s amendments of 2026-12-13, `internal/features/chats/hidden.go`.

### The assistant's transcript copy

- **Writes:** Nushi always saves the transcript under `transcripts/<chat id>/` in the data folder (ADR 0047), even with Keep transcripts off.
- **Limits:** Clear, Clear all, selective clearing and age cleanup skip it. Settings › Chat history hides it while the assistant is off.
- **Not covered:** The transcript retains the entire conversation indefinitely. The home's `chat/` day files also persist.
- **See:** [ADR 0047](../adr/0047-nushis-copy-of-transcripts.md)'s amendment of 2026-12-13, `internal/features/chats/copies.go`.

## Schedules

### Scheduled prompts

- **Reads:** Nushi checks `schedules/*.md` every minute while the assistant is on and at each turn end. The agent can write these files on request.
- **Writes:** Atomic 0600 files hold slot times and file hashes (`<data>/assistant/slots.json`) and the last 100 runs (`runs.json`).
  - Under the home lock, `SetScheduleOn` rewrites the file changing only `on`. `SaveSchedule` replaces an existing file with the sheet's name, when, on, late, once a day and task. It requires a valid time specification.
  - After confirmation, `DeleteSchedule` removes a prompt schedule. It cannot remove `dream.md`.
- **Runs:** Git commits “Schedules changed” after edits (including deletions) and “Before <name>” before runs. It skips empty commits.
- **Sends:** At each slot the agent gets `<nushi-scheduled name="…" due="…"/>` with the escaped name and slot, then the text without another approval step. The chat's mode controls actions. See [A schedule's prompt](#a-schedules-prompt).
  - With offers on, a missed slot produces one notice per schedule with Run now (`model.NoticeMissedRun`). Only pressing it starts work.
  - Changes during a turn produce notices at turn end (“Schedule added: <name>”). Idle edits produce none. Only the app sees these notices.
- **Limits:** During consolidation the switch, save and Delete would enter its commit and risk reversal by Undo. Nushi reports “The consolidation is running. Change it when it ends.”
  - `StopScheduleRun` stops only the current scheduled turn. It leaves queued runs and user turns alone. A concurrent slot for the same schedule counts as “skipped”. Nushi also refuses Run now (`RunScheduleNow`) during that run.
  - Nothing runs with the assistant off. Slots before Turn on or a file edit expire. Runs must start within 10 minutes of their slot or inside a “sometime” window.
  - Slots outside that window, including during sleep or downtime, count as “missed”. With `late: run`, only the latest missed slot runs once at the next opportunity, as for consolidation.
  - `once a day: true` skips automatic runs if `runs.json` shows a done, quiet or active run for that local day.
  - The slot date counts for automatic runs and the press date for Run now. This rule never blocks Run now.
  - A failed turn, send or reopen gets one retry after 2 minutes only if still timely and before any tool call.
  - No automatic retry follows Stop, queue removal, Run now or a crash after the turn began.
  - `schedules/dream.md` runs at its time or later when a day file grew and the chat is idle. Only one consolidation runs at a time. Restarts wait for it.
- **Not covered:** Anyone with write access to the home can schedule unattended actions as you. A project chat can also message the assistant through `chat_send` ([ADR 0170](../adr/0170-agents-start-chats-and-message-other-chats.md)).
  - Instructions say neither a scheduled turn nor `<nushi-from-chat/>` authorizes schedule or setup changes, and `<nushi-from-chat/>` no archiving or deleting. Only user requests should trigger `chat_send`, `chat_new`, `chat_rename`, `chats_archive`, `chats_delete` or `chats_update`. A model that follows relayed instructions anyway could schedule work or delete chats.
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md), `internal/features/schedule/`.

## Home and instructions

### The assistant's home

Turn on starts the chat in `~/.nushi/assistant` (`%USERPROFILE%\.nushi\assistant` on Windows). With `NUSHI_DATA` the daemon uses `<data>/assistant/home`. Anything running as you can read the plain text there.

- **Writes:** Nothing under `<data>/assistant/` until the first Turn on. Only the daemon reads the atomic `assistant.json`. It tracks on/off state, chat, agent, data path, pending roll and reason, `SOUL.md` hash and consolidation progress.
  - Nushi creates a missing `~/.nushi` with mode 0700 (Windows uses the data folder ACL for you and SYSTEM). The daemon holds `assistant.lock` while running.
  - Nushi creates the home and missing starters only. These include `SOUL.md` (About you), `MEMORY.md`, `TODO.md`, `schedules/dream.md`, `options.json` (Offers) and empty `memory/`, `journal/` and `chat/` folders.
  - `CLAUDE.md` contains only `@AGENTS.md`. The home's `.claude/settings.json` contains `{"autoMemoryEnabled": false}` to disable Claude's own memory there. Agent config elsewhere stays intact.
  - Nushi checks for a missing home at Turn on, every minute while on, after turns and before rolls.
  - It runs `checkout <commit> -- .` from the newest commit with all three starter documents, replaces missing starters and regenerates `AGENTS.md`. While on, the chat shows a notice.
  - If history also disappeared, Nushi recreates starters and the store with “Start”, removes obsolete `dreams.json` and rebuilds `chat/` from the transcript copy. If only `assistant.json` disappears, it rewrites it from memory.
  - The scheduler writes or removes files by plain name in `schedules/`. It rejects paths.
- **Reads:** The scheduler accepts regular `.md` files up to 4 MiB each. `os.Root` blocks links outside the home.
- **Runs:** Store git commits “Start” on Turn on, “Before <name>” before runs and “Schedules changed” after edits, only if the home changed.
- **Limits:** Turn off stops the current turn and scheduler, hides the chat and lets the agent sleep. Turn on resumes the same chat with the selected agent.
  - `assistant.enable` and `assistant.agent` also control this (ADR 0166, 2026-12-16). Even copied settings with `assistant.enable: true` bypass the sheet.
  - The setting warns that unattended runs can reach everything the agent's tools can access. A new home gets starter `SOUL.md` without About you. `false` also stops a running turn.
  - Nushi rejects a `~/.nushi` file, broken link, folder another user owns or folder others can write. It keeps the home in the data folder or explains why Turn on failed.
  - With `NUSHI_DATA`, a home link outside that folder pauses the assistant. Nushi never writes through it.
- **Not covered:** No masking or encryption protects home files beyond home directory permissions. Dotfile tools (chezmoi, yadm, Mackup or git at `~`) can copy assistant-only server tokens from `.mcp.json` and `.pig/`.
  - The app offers no data deletion. Turn off keeps the home, store, state, chat record, transcript copy and agent sessions. Even uninstall with `--zap` leaves `~/.nushi/assistant`. `--zap` removes the data folder portion.
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md), `internal/features/assistant/home.go`, `where.go`, `assistant.go`, `recover.go`.

### The home's move to ~/.nushi

Before assistant work starts, the first daemon after beta 2 moves the old home out of the data folder.

- **Writes:** Before each step, Nushi atomically records paths and stage in `<data>/assistant/homemove.json` (0600). It keeps completion state until the chat settles, then the latest location message.
  - On one volume Nushi renames `<data>/assistant/home` to `~/.nushi/assistant`. Across volumes it renames the source to `<data>/assistant/home.moving` and copies it to `~/.nushi/.assistant.partial`.
  - Folders use 0700. Files keep times and permissions except set-id bits. Links keep their original targets. Nushi syncs all files and folders, then compares paths, types, permissions, sizes, sha256 content hashes and link targets.
  - After verification Nushi renames the copy to `~/.nushi/assistant` and removes `home.moving` and any partial copy. On failure or mismatch it discards the copy and restores the source name.
  - macOS and Linux leave a compatibility link at `<data>/assistant/home` for older versions. Nushi updates the chat folder, moves the old session to `Earlier`, clears the current session, regenerates `AGENTS.md` and adds one notice.
- **Runs:** Store git `init` updates the work tree once without a commit.
- **Limits:** If both homes exist, Nushi uses the new one and leaves the old one alone. It never overwrites unrelated files, a file or a link at the destination.
  - Permission, space, copy or Windows open-file errors leave the old home in place for another attempt at startup. An incomplete move that cannot recover pauses the assistant until startup succeeds.
  - The daemon holds `~/.nushi/assistant.lock` during use. Another daemon with a different data folder (for example after an `XDG_DATA_HOME` change) keeps its own home or pauses.
- **Not covered:** Agent settings stay untouched. Existing sessions, trust and approvals still refer to the old path.
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md)'s amendment of 2026-12-14, `internal/features/assistant/move.go`, `movestep.go`, `movecopy.go`, `movesettle.go`, `internal/features/chats/rehome.go`.

### The assistant's notes (`ListAssistantNotes`)

The agent chooses note names and titles in Today's Notes.

- **Reads:** Nushi lists `notes/` and subfolders through the home's `os.Root`. It requires a real root folder and skips links, FIFOs and hidden dot entries.
  - `regularfile.OpenIn` reads the first 4 KiB of each regular `.md`, `.markdown`, `.html` or `.htm` file without following links.
- **Sends:** Only the home-relative path, change time and one-line title (up to 120 characters without control or format characters) go to the desktop app.
- **Limits:** Up to 100 notes from 2,000 entries and 8 levels below `notes/`. Larger trees return partial results. `macOnly` rejects paired devices.
  - The phone has no Notes. During an unresolved move the list stays empty without reading files. Assistant state explains why.
- **Not covered:** Opening a note in Files uses the usual preview. HTML scripts run in its web view ([Web views](web-views.md)).
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md)'s amendment of 2026-12-14, `internal/features/assistant/notes.go`, `internal/api/assistant.go`.

### The To do list (`ListTodo`, `AddTodo`, `ChangeTodo`)

The agent, your editor and Nushi can all change the list and notes.

- **Reads:** Through the home's `os.Root`, Nushi reads `TODO.md` and direct `todo/<file>.md` notes in `todo/`. Only regular files up to 4 MiB each qualify. Links and dot files never qualify.
  - A note starts with the title and From line, then any “Written by a chat” line and fenced quote, then the body.
  - Only the end of Nushi's From line outside fences can supply a chat ID. Nushi strips `<` and `>` from chat titles to prevent a forged ID.
- **Writes:** Nushi changes one list line, adding a missing section heading if necessary.
  - It preserves other bytes and legacy `today:`, `step:`, `snooze:` and `asked:` keys. It rereads before renaming and retries on changes up to three times before refusing.
  - When an item first needs a note, one guarded operation creates the file with Nushi's header and adds `note:`. Invalid paths never redirect to new files.
  - The `ChangeTodo` body operation replaces only the text after the header and chat quote, keeping both byte for byte. It stays under the home root without following links.
- **Sends:** The desktop app gets each line and its fields, source chat, note version, one-line summary and project folder from known chat projects.
  - Open items include body and quote as text only for notes up to 32 KiB.
- **Limits:** `macOnly` excludes paired devices. The phone has no To do page. Calls fail while off. An unresolved move blocks reads and writes with an explanation.
  - Nushi finds the listed line by note or nearest match to its old position. A tie or missing match returns the current list without changes. Undo keeps 50 changes in memory.
  - Body saves bypass Undo and require the listed version, an open item, at most 32 KiB and a direct `.md` note in `todo/`. After a conflict, **Overwrite notes** targets the newer version shown below the draft. Reopening a draft checks the original version again.
  - Consolidation blocks adds, ticks, body saves, new notes, list Undo and `todo_add` so Undo last consolidation cannot reverse them.
  - Nushi says “The consolidation is running. Try again when it ends.” No-op requests still work. A blocked Undo stays available.
- **Not covered:** An agent write can still race the rename after the final read. Home history follows its usual commit schedule and can combine changes.
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md), `internal/features/assistant/todo.go`, `todowrite.go`, `todoedit.go`, `todonote.go`, `todoparts.go`, `todobody.go`, `internal/api/assistant_todo.go`.

### Focus chats (`OpenTodoFocus`)

Open creates a side chat for one item. Once you send a message it can change files or send mail with the main chat's permissions.

- **Runs:** A fresh session in the home uses the same agent, mode (including bypass), picks and MCP servers. Opening sends nothing.
  - Nushi ignores the old start flag (field 5, reserved since API 175). It prefixes your first message with only `<nushi-todo note="todo/..."/>`.
- **Reads:** The same checks as To do apply to `TODO.md` and a direct, nonhidden note in `todo/` without links. The agent reads the note itself, including any fenced quote from another chat.
- **Writes:** One guarded operation creates a missing note and adds `note:`. Nushi appends `## HH:MM To do` and the outcome to today's `chat/` file.
- **Sends:** Completion, waiting status, a new `Result` line or removal triggers a main chat notice for the app.
  - The main agent gets only `<nushi-todo-result note="..."/>` before its next prompt and reads the note itself. Delivery state lives only in memory. Changes while the daemon is down produce no notice.
- **Limits:** Desktop only (`macOnly`). The app asks before replacing the one side chat. Closing the window lets an active turn finish before the chat closes.
  - “New chat in <project>” fills an unsent project draft and sends nothing to the assistant.
- **Not covered:** After you write, the model may follow the item's words or another chat's quoted text.
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md), `internal/features/assistant/focus.go`, `flowback.go`, `internal/features/chats/focus.go`, `focus_tags.go`, `internal/api/assistant_focus.go`.

### The generated AGENTS.md

Each agent loads Nushi's instructions plus home content and recent conversation. This can carry quoted mail or pages into the next session.

- **Reads:** `SOUL.md`, `MEMORY.md`, open `TODO.md` items (one short line with only due, project and waiting keys, excluding Someday), recent `chat/` files and day filenames in `chat/` and `journal/`.
  - Nushi lists folders through the home root and reads regular files up to 4 MiB each. Links cannot escape. On failure a one-line explanation replaces the affected part and the roll continues.
- **Writes:** Nushi generates the whole `AGENTS.md` on first Turn on, if missing at Turn on and at each roll.
  - It supplies missing starters and restores the exact previous instructions if a roll fails. History excludes `AGENTS.md`, `CLAUDE.md` and `.claude/`.
  - Instructions point to `rules/todo.md` and `rules/focus.md`. Nushi overwrites manual edits with its own rules at each generation, every Turn on and before consolidation. History excludes both files.
- **Limits:** The file fits 28 KiB (Codex reads 32). `SOUL.md` gets 3 KiB, open items 2 KiB, recent conversation about 7 KiB and memory the remainder.
  - Nushi keeps its own text whole, cuts only between characters and names the source for omitted text.
  - Labels identify each home excerpt and mark conversation as transcript. Fences exceed every run of backticks or tildes in the excerpt so content cannot close the block or supply headings.
- **Not covered:** Models can still follow quoted instructions. Agents also load personal instructions such as `~/.claude/CLAUDE.md` and `$CODEX_HOME/AGENTS.md`. Nushi neither reads nor changes those files.
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md), `internal/features/assistant/agentsmd.go`, `instructions.md`, `rules.go`.

### Switching the agent

Settings › Assistant keeps the same home when you switch agents. The new provider gets `AGENTS.md` with `SOUL.md`, memory, open items and recent conversation at the first session.

- **Reads:** Chat items missing from `chat/` and picks from the chat record.
- **Writes:** Nushi updates day files and `AGENTS.md` as for a roll. It saves `agent` and `picks` in `assistant.json` with option IDs and values per agent for switching back.
  - The record keeps the old session and agent in `Earlier` and selects the new agent's remembered mode and picks without a current session.
- **Sends:** The old agent receives `session/close` and `session/delete` for remaining side and hidden forks, then stops. The next message starts `session/new` in the home.
- **Limits:** Only the enabled assistant chat can switch. A turn, question, side chat, queued message, session operation or consolidation blocks the change before writes.
  - Since API 179, sheet and `assistant.agent` changes wait. The Agent row shows the delay. Nushi retries at turn end and every minute until free. A later refusal restores the exact prior `AGENTS.md`.
- **Not covered:** Delete cannot remove the assistant chat. Old sessions stay in agent history. The switch deletes only forks.
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md), [ADR 0150](../adr/0150-a-chat-keeps-one-folder-and-offers-the-move.md)'s amendment of 2026-12-13, `internal/features/assistant/agent.go`, `internal/features/chats/switch_agent.go`.

### The chat/ day files

Day files let the agent search earlier conversation after a roll. Quoted mail also enters plain text and git history.

- **Reads:** At turn end Nushi reads up to 5,000 chat items backward from the turn's last item to `written` in `assistant.json`.
  - It uses chat items directly. Startup and pre-roll checks start at the newest item to catch interrupted or late turns.
- **Writes:** Nushi appends messages to `chat/YYYY-MM-DD.md` by each message's date in the desktop time zone. It refuses links outside the home.
  - Headings identify time and speaker (`## 09:14 User`, `## 09:15 Assistant`, `## 08:47 Schedule Morning prep`). A backslash escapes any initial `#` so quoted text cannot impersonate a heading.
  - Tool calls contribute only a one-line title. Nushi omits inputs, outputs, bare `<nushi-.../>` tags, thoughts, subagent steps, notices, compaction items and quiet runs.
- **Limits:** Nushi logs and skips unavailable turns. It never revises or duplicates earlier entries. If the previous marker falls outside the window, it writes only the completed turn.
- **Not covered:** Nushi keeps day files indefinitely.
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md), [ADR 0008](../adr/0008-chats-belong-to-the-agent.md), `internal/features/assistant/days.go`.

## Memory consolidation

### The nightly consolidation

Nightly runs and Consolidate now use a hidden turn to update memory from conversation, including quoted mail and pages.

- **Reads:** The agent reads `chat/YYYY-MM-DD.md` files that grew since the last run, oldest first in consecutive batches of up to 3 per turn.
  - Scheduled runs cover past days. Consolidate now includes today up to its current size.
- **Sends:** The agent gets `internal/features/assistant/dreamtext.md`, the filenames and the user's rules after `---` in `schedules/dream.md`, or “(none)” without rules.
- **Runs:** `RunHidden` uses the agent's no-ask mode where available (Claude), otherwise the chat's mode. It has no timeout, answers permission requests with “cancelled” and declines questions.
  - Git commits “Before dream” for any prior changes, including yours, then “Dream YYYY-MM-DD” after the turn. Failure or Stop triggers “Dream, interrupted”. A daemon crash defers that commit until startup.
  - If the interrupted commit fails, Nushi retries every idle minute or before the next consolidation. It blocks consolidation until success to keep those edits out of “Before dream”.
- **Writes:** Nushi replaces `rules/todo.md` and `rules/focus.md` before the turn.
  - Instructions ask the agent to edit only `MEMORY.md`, `memory/`, `journal/` and `TODO.md` and never record passwords, keys or tokens. They exclude `chat/`, `rules/`, `SOUL.md`, `schedules/` and instruction files.
  - `assistant.json` tracks progress. Only normal completion advances each day file's byte offset. Failed or stopped turns leave the same days for next time.
  - Atomic `<data>/assistant/dreams.json` (0600) retains commits, start and end times, offsets and final replies indefinitely.
- **Limits:** One consolidation at a time starts when the chat is idle. Scheduled failures retry after 15 minutes, then an hour after a second failure, then at the next slot.
  - Stop cancels retries. Home changes trigger a roll so the next session reads updated memory.
- **Not covered:** Instructions alone limit edits. In no-ask mode the agent can use tools outside the home without approval.
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md), `internal/features/assistant/dream.go`, `dreams.go`.

## Memory and Undo

### A consolidation run's record

Memory and Undo use one record per turn. Nushi saves the record before advancing offsets. A failed save ends consolidation with an error so the same days run again.

- **Reads:** Under the home lock, Nushi compares “Before dream” and “Dream YYYY-MM-DD” (or “Dream, interrupted”) with `diff --numstat` and `diff -U0`.
  - It uses `grep -I -c` for initial counts and `cat-file blob` for both versions of changed `chat/` files.
  - `ListDreams` groups `dreams.json` turns by run under the same lock.
  - For the newest run it compares the first “Before dream” with the final commit, excluding `chat/`. Memory shows up to 200 lines of 400 bytes each.
- **Writes:** Atomic `<data>/assistant/dreams.json` (0600) stores filenames and counts without changed lines. Each record includes the run ID (start time plus 4 random bytes), dates, commits, times, offsets, reply and rules' sha256 hash.
  - Added, removed and prior tracked line counts exclude `chat/`. Flags indicate edits beyond Nushi's chat appends, possible concurrent writes and resulting Undo refusals.
  - During a turn `assistant.json` holds the run, start, days, rules hash and “Before dream”.
  - An interrupted turn gets a record if “Dream, interrupted” captures changes, immediately or at a later check, consolidation or startup. A delayed retry marks it shared because other writes may have intervened.
- **Limits:** If counting fails, Memory recalculates from history on each read without updating the record.
- **Not covered:** A hash identifies changes only. History keeps every version of `schedules/dream.md`.
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md), `internal/features/assistant/dream.go`, `dreamcount.go`, `dreams.go`, `memory.go`.

### Undo and Restore

Undo last consolidation targets the newest run still in place. Restore handles `chat/` and `schedules/dream.md` separately.

- **Reads:** Under the home lock, Nushi uses `diff --numstat` for changed files, `cat-file blob` for both versions and `rev-list` for schedule history.
  - It reads current files through `os.Root`. Links outside the home and files over 4 MiB count as conflicts.
- **Runs:** [Hardened git](#the-assistants-history) runs `merge-file -p` per file. A second pass with a random marker identifies Nushi's appends in `chat/`.
- **Writes:** The action waits for the current chat turn and never overlaps consolidation.
  - Under the home lock, Nushi rereads each file before atomic replacement (0600). If a file changed after planning, Undo rolls back its writes.
  - Undo excludes `chat/`. On conflict, earlier files go to `restored/YYYY-MM-DD-<the run id's last 8 characters>/`, one folder per run. The agent and consolidation can read this plain text like other home files.
  - History uses “Undo dream”, “Undo dream, kept aside”, “Restore chat/” and “Restore schedules/dream.md”. Nushi rolls back offsets in `assistant.json`, requests a roll and records Undo or the `restored/` path in `dreams.json`.
- **Limits:** During consolidation Nushi blocks To do and note edits, `todo_add`, the Offers switch and schedule sheet writes to keep them out of its commits.
  - A main or side chat prompt, a settings-file `assistant.offers` write or daemon shutdown during consolidation marks the run shared. Reopening a chat alone does not count.
  - Undo leaves shared files in place and saves every prior version in `restored/`. For additions alone it leaves the files and records refusal in `dreams.json` so the action disappears.
- **Not covered:** A new turn can write between the final check and replacement and lose that change.
  - Manual or external edits during consolidation can enter its commits unnoticed. Undo reverses those edits too. History keeps each committed version.
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md), [The assistant's history](#the-assistants-history), `internal/features/assistant/undo.go`, `restore.go`.

## Offers

### The Offers switch

The app turns trailing `<offer>` lines into buttons. The agent can change this setting itself, including in response to mail.

- **Reads:** While on, Nushi reads only `"offers"` from `options.json` each tick and after each turn. It requires a regular file up to 4 MiB inside the home.
- **Writes:** Nushi atomically replaces the file with `{"offers": true}` or the corresponding `false` value.
  - At Turn on or a roll it supplies the last known value if missing. The app switch, Restore and changes to `assistant.offers` also write it.
  - While off, Nushi defers writes. At Turn on a pending settings value overrides the file.
  - A blocked home or failed write leaves `offersOwed` in `assistant.json`. The next available check writes it before reading to prevent stale settings.
  - A change updates `offers` in `assistant.json` and requests a roll. A change from the file also updates `assistant.offers` in `User/settings.json`, even when the agent made it.
- **Sends:** Only a button press sends its text as your message. The daemon never parses or submits offers itself.
- **Limits:** Read errors preserve the last good value with an explanation. Nushi never replaces an unreadable file unasked.
  - During consolidation the app says “The consolidation is running. Change it when it ends.” Otherwise Undo could revert the switch and propagate the old value to settings.
- **Not covered:** Turning offers off omits “Next steps” from `AGENTS.md` and hides buttons. The agent may still write offer lines in replies and `chat/`.
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md), `internal/features/assistant/offers.go`.

## MCP servers

### The home's MCP servers

The assistant can reach mail and calendars through your servers or its own `.mcp.json`. Listing servers on the MCP page can start them.

- **Runs:** Only the enabled assistant's own agent bypasses the trust card for its home check (`claude mcp list` for Claude).
  - Real paths count, including links to the home. Other agents and checks while off follow ordinary trust rules.
- **Limits:** This exception records no trust and shows no card. The home belongs to you and the assistant, whose chat already runs its servers.
  - The API rejects Local scope, PiG and Deshi project scope and switches for Claude user and local servers here.
  - Deshi would leave a project server out, since nobody is shown a card for the home. The others would change the agent's own config for it. Claude project switches write `.claude/settings.local.json` in the home.
  - History excludes `.mcp.json` and `.pig/` because environment and header values can include tokens. Consolidation cannot read them from new commits.
- **Not covered:** Pre-beta 2 commits may still contain these files after a later commit records removal.
  - Turn off leaves sign-in tokens in the agent's credential store. A server the assistant adds can start at the next check or session without review.
- **See:** [ADR 0021](../adr/0021-claude-config-is-the-mcp-source.md), [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md), `internal/api/mcp_home.go`, `mcp.go`.

## Other chats

### A day's work across chats (`chats_activity`)

While the assistant is on, Claude, Codex, Freehand, OpenCode and Deshi chats with Nushi tools can request activity across chats. While off, the tool disappears and calls return an unknown tool error.

- **Reads:** `chats.Activity` reads only Nushi transcript copies for chats that changed in the time window.
  - It takes prompts in that window, each turn's final reply and outcome. It skips tool inputs and outputs, thoughts, images and files.
  - This includes archived chats. It excludes the caller, side chats and chats hidden while the assistant is off. Without a copy it returns only title, folder and last change.
- **Writes:** No chat changes, discovery, wakeups, reopens, read marks or events. Logs contain tool, chat and outcome only, excluding window, title and text (ADR 0038).
- **Sends:** The requesting agent and provider receive unmasked prompts and closing replies, as with `chat_read`.
- **Limits:** Up to 600 characters per prompt, 1,500 per reply, 50 chats with matching turns and 60,000 characters per call.
  - Empty results do not count. The scan can reach every chat changed since the window began.
  - No annotations (ADR 0068). Harnesses that ask do so per call. Freehand, OpenCode and Deshi ask nothing.
- **See:** [ADR 0158](../adr/0158-an-agent-reads-the-other-chats.md)'s amendment of 2026-12-13, `internal/features/otherchats/activity.go`, `internal/features/chats/activity.go`.

### Project chats adding to the list (`todo_add`)

Project agents can add one item per call at your request or when work needs your input. Mail, issues or pages can influence what they put in files the assistant reads.

- **Writes:** Under the home lock Nushi appends one line to the To do section of `TODO.md`, rereads before renaming and preserves other bytes.
  - Fields include text, `due`, `from: chat "<title>" <day>`, `project: <the chat's project folder's name>` (except scratch chats) and `note:`.
  - Values exclude `;` and brackets. Titles fit one line and 80 characters. Nushi substitutes `'` for `"` and strips `<` and `>`.
  - A new file in `todo/` uses the text as title. Nushi adds a From line with the chat ID in an HTML comment for “From a chat”.
  - Nushi labels the optional agent note as content, naming the project instead of the agent's title. It strips control and format characters including bidi marks.
  - The fence exceeds every run of backticks or tildes. Headings, From and `Result` lines inside it have no structural effect.
- **Limits:** Nushi explains invalid input. Text must fit one line of 200 characters, notes 2,000 characters and `due` a valid date. A matching open item (ignoring case and spaces) returns without a write.
  - Only project or scratch chats can use this tool while the assistant is on.
  - Its own chat and focus chats share a grant that excludes it. An unfinished move or consolidation blocks writes. The agent should tell you instead.
  - No annotations (ADR 0068). The harness supplies the only approval step. Claude and Codex ask outside bypass modes. Freehand, OpenCode and Deshi ask nothing.
- **Not covered:** On 2026-12-17 Nushi dropped per-chat and daily caps after a requested fourth follow-up failed.
  - Despite tool instructions, size limits, quoting and any prompts, an agent can follow injected text and add many items. You can remove them. A model can still follow quoted text.
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md)'s amendments of 2026-12-14 and 2026-12-17, `internal/features/assistant/todotool.go`.

## Keep-awake

### Keeping the computer awake for a run

- **Runs:** Each schedule run or consolidation uses the remote access idle-sleep control until completion or daemon exit.
  - macOS runs `caffeinate -i -w <daemon pid>`. Linux wraps `tail --pid=<daemon pid>` in `systemd-inhibit --what=idle:sleep` with the reason “Remote access is on”. Windows uses `SetThreadExecutionState` on a daemon thread.
- **Limits:** Nushi releases the hold while waiting for you or after 15 minutes without activity. It reacquires the hold when work resumes. Repeated stops release each hold only once across all platforms (`keep-awake` twins).
  - The hold cannot wake a sleeping computer. Sleep can cause missed slots. Closing the lid or choosing Sleep still works.
- **See:** `internal/features/schedule/awake.go`, `cmd/nushid/keepawake_*.go`.
