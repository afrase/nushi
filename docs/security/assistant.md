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

- **Writes:** On open, Nushi updates the store's `info/exclude` to omit `AGENTS.md`, `CLAUDE.md`, `rules/`, `.claude/`, `.mcp.json` and `.pig/`. It untracks newly excluded files with `ls-files --cached --ignored` and `update-index --force-remove`. The next commit records removal. Home files and old commits stay intact. A home `.gitignore` untracks nothing.
  - Recovery creates the home if necessary. `checkout <commit> -- .` replaces files from that commit and leaves other files alone.
  - Only one daemon holds the data folder. On open it clears crash leftovers (`index.lock`, `HEAD.lock` and `.lock` files under `refs/`).
- **Limits:** If `SOUL.md`, `MEMORY.md` or `TODO.md` goes missing, commits stop to preserve the latest complete home, even after a stray write recreates the folder. Removing other files in bulk still counts as a normal change. Only missing starters trigger recovery.
  - The home has no store `.git`. The daemon's context cancels each call and its children (`procgroup`).
- **Not covered:** The agent's git and Nushi's worktree check can find an enclosing repository, such as a home directory in git. Store commands never touch it. Nushi keeps all committed versions indefinitely.
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md), `internal/gitstore/`.

## Chat changes

### A schedule's prompt

The scheduler acts as you in the assistant's current mode. Anyone who can edit the schedule file, including the agent, controls the prompt.

- **Sends:** A separate turn starts with `<nushi-scheduled name="…" due="…"/>`. Nushi escapes `&`, `"`, `<` and `>` in the name as entities. Schedule text follows as ordinary text, so even `/compact` cannot start a Nushi command.
- **Limits:** The prompt waits for an idle chat. It never steers a running turn or stays on hold after a stopped or failed turn. Permission requests and questions wait for you (ADR 0007).
  - Nushi refuses new runs during restart preparation (`ErrRestarting`). If the chat closes or fails to reopen, it drops queued runs and informs the scheduler.
- **Not covered:** A reply of only `<nushi-quiet/>` hides the entire turn, including tool calls. The transcript copy and agent session retain it. Schedules says “stayed quiet”. Nothing appears in chat, `chat/`, `chats_activity`, notices or push notifications.
  - In a mode that asks nothing, mail or a page could prompt changes outside the home without any other trace in Nushi.
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md), [ADR 0084](../adr/0084-a-code-block-runs-in-your-terminal.md)'s amendment of 2026-12-13, `internal/features/chats/scheduled.go`.

### A roll

A roll gives the same assistant chat a new session. The agent gets past context through the home's `AGENTS.md`.

- **Runs:** Nushi starts the agent if necessary, calls `session/new` in the home, restores mode and picks, then calls `session/close` on the old session.
- **Writes:** The chat record keeps the old session in `Earlier` where Delete could find it. The transcript gets no roll entry. If `session/new` fails, Nushi keeps the old session and restores `AGENTS.md`.
- **Limits:** Only the assistant chat rolls. A roll waits for a turn or reopen. Pending questions and background work block it because closing the session would end them.
  - A missing session or home triggers a roll before the next prompt. Otherwise the assistant decides whether a pending roll must go first.
  - While on, the assistant tries one immediate roll after a failed reopen unless the agent needs setup or sign-in. Waiting messages go unchanged to the new session. If the roll fails, the reopen notice stays and retries stop.
- **Sends:** If a user turn fails before any tool call, Nushi rolls and resends the unchanged prompt once. A second failure leaves a notice. It never retries after a tool call, stop, refusal or limit. The scheduler handles scheduled retries.
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md), `internal/features/chats/roll.go`.

### A hidden turn

Memory consolidation runs unattended. In a mode that asks nothing, tools can act as you without approval.

- **Runs:** Nushi loads the assistant chat if asleep and calls `session/new` alongside its session on the same agent in the home. The new session alone gets the chat's picks and the agent's no-ask mode (Claude's `bypassPermissions`) or the chat's mode if none exists. Agent defaults stay intact.
- **Sends:** The consolidation text as the only prompt.
- **Writes:** The chat record tracks the session under `Throwaway` until the agent deletes it at turn end, as for side chats. After a crash, the next open handles deletion.
- **Limits:** Only consolidation can request this turn. No API exposes it. Nushi checks the assistant chat record before creating a session and rejects project chats.
  - Nushi cancels permission requests and declines questions. No timeout applies. The caller's context can cancel the turn. A restart blocks new runs and waits for active ones.
  - A separate tool key excludes `chat_send`, `chat_new` and `chat_rename` ([ADR 0170](../adr/0170-agents-start-chats-and-message-other-chats.md)). This prevents text in day files from silently directing those chat actions. Commit message forks get the same restrictions.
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
  - With offers on, a missed slot produces one notice per schedule with Run now (`model.NoticeMissedRun`). Only pressing it starts work. Changes during a turn produce notices at turn end (“Schedule added: <name>”). Idle edits produce none. Only the app sees these notices.
- **Limits:** During consolidation the switch, save and Delete would enter its commit and risk reversal by Undo. Nushi reports “The consolidation is running. Change it when it ends.”
  - `StopScheduleRun` stops only the current scheduled turn. It leaves queued runs and user turns alone. A concurrent slot for the same schedule counts as “skipped”. Nushi also refuses Run now (`RunScheduleNow`) during that run.
  - Nothing runs with the assistant off. Slots before Turn on or a file edit expire. Runs must start within 10 minutes of their slot or inside a “sometime” window.
  - Slots outside that window, including during sleep or downtime, count as “missed”. With `late: run`, only the latest missed slot runs once at the next opportunity, as for consolidation.
  - `once a day: true` skips automatic runs if `runs.json` shows a done, quiet or active run for that local day. The slot date counts for automatic runs and the press date for Run now. This rule never blocks Run now.
  - A failed turn, send or reopen gets one retry after 2 minutes only if still timely and before any tool call. No automatic retry follows Stop, queue removal, Run now or a crash after the turn began.
  - `schedules/dream.md` runs at its time or later when a day file grew and the chat is idle. Only one consolidation runs at a time. Restarts wait for it.
- **Not covered:** Anyone with write access to the home can schedule unattended actions as you. A project chat can also message the assistant through `chat_send` ([ADR 0170](../adr/0170-agents-start-chats-and-message-other-chats.md)).
  - Instructions say neither a scheduled turn nor `<nushi-from-chat/>` authorizes schedule or setup changes. Only user requests should trigger `chat_send`, `chat_new` or `chat_rename`. A model that follows relayed instructions anyway could schedule work.
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md), `internal/features/schedule/`.

## Home and instructions

### The assistant's home

Turn on starts the chat in `~/.nushi/assistant` (`%USERPROFILE%\.nushi\assistant` on Windows). With `NUSHI_DATA` the daemon uses `<data>/assistant/home`. Anything running as you can read the plain text there.

- **Writes:** Nothing under `<data>/assistant/` until the first Turn on. Only the daemon reads the atomic `assistant.json`. It tracks on/off state, chat, agent, data path, pending roll and reason, `SOUL.md` hash and consolidation progress.
  - Nushi creates a missing `~/.nushi` with mode 0700 (Windows uses the data folder ACL for you and SYSTEM). The daemon holds `assistant.lock` while running.
  - Nushi creates the home and missing starters only. These include `SOUL.md` (About you), `MEMORY.md`, `TODO.md`, `schedules/dream.md`, `options.json` (Offers) and empty `memory/`, `journal/` and `chat/` folders.
  - `CLAUDE.md` contains only `@AGENTS.md`. The home's `.claude/settings.json` contains `{"autoMemoryEnabled": false}` to disable Claude's own memory there. Agent config elsewhere stays intact.
  - Nushi checks for a missing home at Turn on, every minute while on, after turns and before rolls. It runs `checkout <commit> -- .` from the newest commit with all three starter documents, replaces missing starters and regenerates `AGENTS.md`. While on, the chat shows a notice.
  - If history also disappeared, Nushi recreates starters and the store with “Start”, removes obsolete `dreams.json` and rebuilds `chat/` from the transcript copy. If only `assistant.json` disappears, it rewrites it from memory.
  - The scheduler writes or removes files by plain name in `schedules/`. It rejects paths.
- **Reads:** The scheduler accepts regular `.md` files up to 4 MiB each. `os.Root` blocks links outside the home.
- **Runs:** Store git commits “Start” on Turn on, “Before <name>” before runs and “Schedules changed” after edits, only if the home changed.
- **Limits:** Turn off stops the current turn and scheduler, hides the chat and lets the agent sleep. Turn on resumes the same chat with the selected agent.
  - `assistant.enable` and `assistant.agent` also control this (ADR 0166, 2026-12-16). Even copied settings with `assistant.enable: true` bypass the sheet. The setting warns that unattended runs can reach everything the agent's tools can access. A new home gets starter `SOUL.md` without About you. `false` also stops a running turn.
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

- **Reads:** Nushi lists `notes/` and subfolders through the home's `os.Root`. It requires a real root folder and skips links, FIFOs and hidden dot entries. `regularfile.OpenIn` reads the first 4 KiB of each regular `.md`, `.markdown`, `.html` or `.htm` file without following links.
- **Sends:** Only the home-relative path, change time and one-line title (up to 120 characters without control or format characters) go to the desktop app.
- **Limits:** Up to 100 notes from 2,000 entries and 8 levels below `notes/`. Larger trees return partial results. `macOnly` rejects paired devices. The phone has no Notes. During an unresolved move the list stays empty without reading files. Assistant state explains why.
- **Not covered:** Opening a note in Files uses the usual preview. HTML scripts run in its web view ([Web views](web-views.md)).
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md)'s amendment of 2026-12-14, `internal/features/assistant/notes.go`, `internal/api/assistant.go`.

### The To do list (`ListTodo`, `AddTodo`, `ChangeTodo`)

The agent, your editor and Nushi can all change the list and notes.

- **Reads:** Through the home's `os.Root`, Nushi reads `TODO.md` and direct `todo/<file>.md` notes in `todo/`. Only regular files up to 4 MiB each qualify. Links and dot files never qualify.
  - A note starts with the title and From line, then any “Written by a chat” line and fenced quote, then the body. Only the end of Nushi's From line outside fences can supply a chat ID. Nushi strips `<` and `>` from chat titles to prevent a forged ID.
- **Writes:** Nushi changes one list line, adding a missing section heading if necessary. It preserves other bytes and legacy `today:`, `step:`, `snooze:` and `asked:` keys. It rereads before renaming and retries on changes up to three times before refusing.
  - When an item first needs a note, one guarded operation creates the file with Nushi's header and adds `note:`. Invalid paths never redirect to new files.
  - The `ChangeTodo` body operation replaces only the text after the header and chat quote, keeping both byte for byte. It stays under the home root without following links.
- **Sends:** The desktop app gets each line and its fields, source chat, note version, one-line summary and project folder from known chat projects. Open items include body and quote as text only for notes up to 32 KiB.
- **Limits:** `macOnly` excludes paired devices. The phone has no To do page. Calls fail while off. An unresolved move blocks reads and writes with an explanation.
  - Nushi finds the listed line by note or nearest match to its old position. A tie or missing match returns the current list without changes. Undo keeps 50 changes in memory.
  - Body saves bypass Undo and require the listed version, an open item, at most 32 KiB and a direct `.md` note in `todo/`.
  - Consolidation blocks adds, ticks, body saves, new notes, list Undo and `todo_add` so Undo last consolidation cannot reverse them. Nushi says “The consolidation is running. Try again when it ends.” No-op requests still work. A blocked Undo stays available.
- **Not covered:** An agent write can still race the rename after the final read. Home history follows its usual commit schedule and can combine changes.
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md), `internal/features/assistant/todo.go`, `todowrite.go`, `todoedit.go`, `todonote.go`, `todoparts.go`, `todobody.go`, `internal/api/assistant_todo.go`.

### Focus chats (`OpenTodoFocus`)

Open creates a side chat for one item. Once you send a message it can change files or send mail with the main chat's permissions.

- **Runs:** A fresh session in the home uses the same agent, mode (including bypass), picks and MCP servers. Opening sends nothing. Nushi ignores the old start flag (field 5, reserved since API 175). It prefixes your first message with only `<nushi-todo note="todo/..."/>`.
- **Reads:** The same checks as To do apply to `TODO.md` and a direct, nonhidden note in `todo/` without links. The agent reads the note itself, including any fenced quote from another chat.
- **Writes:** One guarded operation creates a missing note and adds `note:`. Nushi appends `## HH:MM To do` and the outcome to today's `chat/` file.
- **Sends:** Completion, waiting status, a new `Result` line or removal triggers a main chat notice for the app. The main agent gets only `<nushi-todo-result note="..."/>` before its next prompt and reads the note itself. Delivery state lives only in memory. Changes while the daemon is down produce no notice.
- **Limits:** Desktop only (`macOnly`). The app asks before replacing the one side chat. Closing the window lets an active turn finish before the chat closes. “New chat in <project>” fills an unsent project draft and sends nothing to the assistant.
- **Not covered:** After you write, the model may follow the item's words or another chat's quoted text.
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md), `internal/features/assistant/focus.go`, `flowback.go`, `internal/features/chats/focus.go`, `focus_tags.go`, `internal/api/assistant_focus.go`.

### The generated AGENTS.md

Each agent loads Nushi's instructions plus home content and recent conversation. This can carry quoted mail or pages into the next session.

- **Reads:** `SOUL.md`, `MEMORY.md`, open `TODO.md` items (one short line with only due, project and waiting keys, excluding Someday), recent `chat/` files and day filenames in `chat/` and `journal/`.
  - Nushi lists folders through the home root and reads regular files up to 4 MiB each. Links cannot escape. On failure a one-line explanation replaces the affected part and the roll continues.
- **Writes:** Nushi generates the whole `AGENTS.md` on first Turn on, if missing at Turn on and at each roll. It supplies missing starters and restores the exact previous instructions if a roll fails. History excludes `AGENTS.md`, `CLAUDE.md` and `.claude/`.
  - Instructions point to `rules/todo.md` and `rules/focus.md`. Nushi overwrites manual edits with its own rules at each generation, every Turn on and before consolidation. History excludes both files.
- **Limits:** The file fits 28 KiB (Codex reads 32). `SOUL.md` gets 3 KiB, open items 2 KiB, recent conversation about 7 KiB and memory the remainder. Nushi keeps its own text whole, cuts only between characters and names the source for omitted text.
  - Labels identify each home excerpt and mark conversation as transcript. Fences exceed every run of backticks or tildes in the excerpt so content cannot close the block or supply headings.
- **Not covered:** Models can still follow quoted instructions. Agents also load personal instructions such as `~/.claude/CLAUDE.md` and `$CODEX_HOME/AGENTS.md`. Nushi neither reads nor changes those files.
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md), `internal/features/assistant/agentsmd.go`, `instructions.md`, `rules.go`.

### Switching the agent

Settings › Assistant keeps the same home when you switch agents. The new provider gets `AGENTS.md` with `SOUL.md`, memory, open items and recent conversation at the first session.

- **Reads:** Chat items missing from `chat/` and picks from the chat record.
- **Writes:** Nushi updates day files and `AGENTS.md` as for a roll. It saves `agent` and `picks` in `assistant.json` with option IDs and values per agent for switching back. The record keeps the old session and agent in `Earlier` and selects the new agent's remembered mode and picks without a current session.
- **Sends:** The old agent receives `session/close` and `session/delete` for remaining side and hidden forks, then stops. The next message starts `session/new` in the home.
- **Limits:** Only the enabled assistant chat can switch. A turn, question, side chat, queued message, session operation or consolidation blocks the change before writes.
  - Since API 179, sheet and `assistant.agent` changes wait. The Agent row shows the delay. Nushi retries at turn end and every minute until free. A later refusal restores the exact prior `AGENTS.md`.
- **Not covered:** Delete cannot remove the assistant chat. Old sessions stay in agent history. The switch deletes only forks.
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md), [ADR 0150](../adr/0150-a-chat-keeps-one-folder-and-offers-the-move.md)'s amendment of 2026-12-13, `internal/features/assistant/agent.go`, `internal/features/chats/switch_agent.go`.

### The chat/ day files

Day files let the agent search earlier conversation after a roll. Quoted mail also enters plain text and git history.

- **Reads:** At turn end Nushi reads up to 5,000 chat items backward from the turn's last item to `written` in `assistant.json`. It uses chat items directly. Startup and pre-roll checks start at the newest item to catch interrupted or late turns.
- **Writes:** Nushi appends messages to `chat/YYYY-MM-DD.md` by each message's date in the desktop time zone. It refuses links outside the home.
  - Headings identify time and speaker (`## 09:14 User`, `## 09:15 Assistant`, `## 08:47 Schedule Morning prep`). A backslash escapes any initial `#` so quoted text cannot impersonate a heading.
  - Tool calls contribute only a one-line title. Nushi omits inputs, outputs, bare `<nushi-.../>` tags, thoughts, subagent steps, notices, compaction items and quiet runs.
- **Limits:** Nushi logs and skips unavailable turns. It never revises or duplicates earlier entries. If the previous marker falls outside the window, it writes only the completed turn.
- **Not covered:** Nushi keeps day files indefinitely.
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md), [ADR 0008](../adr/0008-chats-belong-to-the-agent.md), `internal/features/assistant/days.go`.

## Memory consolidation

### The nightly consolidation

Each night, or on Consolidate now, Nushi runs a hidden turn on the assistant's agent in its home, with nobody watching, that reads the conversation of the days it hasn't taken yet and edits the memory files from it. Whatever the conversation held, mail and pages the agent quoted included, reaches that turn as data.

- **Reads:** the home's `chat/YYYY-MM-DD.md` files that grew since the last consolidation: past days only for a scheduled consolidation, today's too for Consolidate now, up to its size then; at most 3 a turn, oldest first, then the next 3 at once.
- **Reads:** `schedules/dream.md`, whose text after `---` goes into the turn as the user's consolidation rules; with none, "(none)".
- **Sends:** to the chat's agent, in a hidden session in the home, Nushi's fixed consolidation text (`internal/features/assistant/dreamtext.md`), the day files' names and the user's rules. The agent reads the files itself.
- **Runs:** the turn in the agent's no-ask mode where Nushi knows it (Claude's), else the chat's mode, with no time limit; a permission request is answered "cancelled" and a question declined (the chats' `RunHidden`).
- **Runs:** git on the home's store: "Before dream" ahead of each turn when the home changed since the last commit, taking in the user's own edits, and "Dream YYYY-MM-DD" after it; "Dream, interrupted" after a turn that failed or was stopped, or at the next start after a daemon that ended mid-consolidation, so what it changed is told apart from the user's edits. When that commit fails, the next check (each minute, while no consolidation runs) or the next consolidation tries it again; a consolidation doesn't begin while it keeps failing, so its "Before dream" never takes the cut turn's change in.
- **Writes:** `rules/todo.md` and `rules/focus.md`, whole, before the turn (the text points at them).
- **Writes:** the agent edits the home's files as its mode allows: the text asks it to edit only `MEMORY.md`, `memory/`, `journal/` and `TODO.md`, never `chat/`, `rules/`, `SOUL.md`, `schedules/` or the instruction files, and to never write passwords, keys or tokens. Nothing enforces it.
- **Writes:** `assistant.json`: the consolidation in progress, then how many bytes of each day file it took, which move only when its turn ends normally.
- **Writes:** `<data>/assistant/dreams.json`, 0600 and atomically: each consolidation's commits, start and end, offsets and its last reply, kept for good.
- **Limits:** a turn that fails or is stopped moves no offset, so the next consolidation takes the same days; one at a time, and only once the chat has no turn running.
- **Limits:** a scheduled consolidation that failed starts again 15 minutes after, then an hour after a second failure, then not until its next slot; never after a stop.
- **Limits:** a consolidation that changed the home marks a roll, so the chat's next session reads the new memory.
- **Not covered:** in a no-ask mode the agent can run any tool, outside the home too; the text asks it not to, nothing stops it.
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md), `internal/features/assistant/dream.go`, `dreams.go`.

## Memory and Undo

### A consolidation run's record

Each turn of a consolidation adds a record to `dreams.json`, which the Memory page and Undo read; a turn cut short adds one marked interrupted when its "Dream, interrupted" commit changed something, at once or at a later check, consolidation or start; one tried again after the cut is marked shared, as the home may have been written meanwhile. A turn's record is written before its offsets move: one that can't be written ends the consolidation with an error and leaves the offsets, so its days are consolidated again. Besides the consolidation's commits, times, offsets and reply, it keeps counts and names, not the changed lines.

- **Reads:** the home's git store, as the consolidation's turn ends and under the home lock: `diff --numstat` and `diff -U0` between "Before dream" and "Dream YYYY-MM-DD" (or "Dream, interrupted"), `grep -I -c` at "Before dream", and `cat-file blob` of each changed `chat/` file at both commits.
- **Reads:** for the Memory page (`ListDreams`), under the home lock: `dreams.json`, its turns taken together by run, and the newest run's lines from the store's diff between its first "Before dream" and its last commit, `chat/` left out, at most 200 lines in all, each cut to 400 bytes.
- **Writes:** `<data>/assistant/dreams.json`, 0600 and atomically, per turn: the run's id (its start time and 4 random bytes), the dates of the day files it took, the lines it added and removed and the lines tracked before it, all with `chat/` left out, whether it edited a `chat/` file beyond Nushi's appends, whether another writer may have written the home while it ran (shared, below) and whether Undo was refused for it as such, and a sha256 of the consolidation rules it ran with. While a turn runs, `assistant.json` holds the same record so far (run, start, days, rules' hash, "Before dream").
- **Limits:** a count that fails leaves the record uncounted, and the Memory page counts it from the store each time it reads it, writing nothing back.
- **Not covered:** the rules' hash tells only that the rules changed, not what they were; the store keeps every version of `schedules/dream.md`.
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md), `internal/features/assistant/dream.go`, `dreamcount.go`, `dreams.go`, `memory.go`.

### Undo and Restore

Undo last consolidation and Restore write the assistant's memory files back to an earlier version from its history, when the user presses them. A file written at the wrong moment could be replaced.

- **Reads:** the home's git store under the home lock: the run's changed files (`diff --numstat`) and each at both ends (`cat-file blob`); `schedules/dream.md`'s commits (`rev-list`) for its Restore.
- **Reads:** each changed file in the home, through `os.Root`; a link out of the home or a file over 4 MiB makes a clash.
- **Writes:** only once the chat's running turn ended (the press waits), never during a consolidation, under the home lock.
- **Writes:** each file outside `chat/` (Undo) or in `chat/` (Restore), whole, atomically and 0600, after reading it again; a file changed since the plan makes Undo put back what it wrote.
- **Writes:** on a clash, the files from before the consolidation to `restored/YYYY-MM-DD-<the run id's last 8 characters>/` in the home, one folder a run: earlier memory in plain text, read by the consolidation and the agent like any home file.
- **Writes:** commits "Undo dream", "Undo dream, kept aside", "Restore chat/" and "Restore schedules/dream.md" (the commit messages keep their old names); `assistant.json`'s offsets moved back and a roll; `dreams.json`'s run marked undone, or naming the `restored/` folder.
- **Runs:** `merge-file -p` per changed file on the store's [hardened git](#the-assistants-history); for a `chat/` file, one more with a random marker line, to find Nushi's appends.
- **Limits:** Undo takes only the newest run still in place; a consolidation run and an Undo or a `chat/` Restore never overlap; `chat/` is never part of an Undo.
- **Limits:** Nushi's own writes to the home (the To do list and its notes, `todo_add`, the Offers switch, the schedule sheet) are refused while a consolidation runs, so none lands in its commits. A run during which the assistant's chat or its side chat took a turn, `assistant.offers` was written from the settings file, or that the daemon's end cut short is marked shared: its commits may hold those writes beside the consolidation's, so its Undo changes nothing in place and keeps every file from before it in `restored/`, as a clash does; one that only added files is refused and they stay, the run then marked in `dreams.json` so Undo isn't offered for it again. Only a prompt's turn counts: a chat busy reopening (the consolidation wakes an asleep one) runs none.
- **Not covered:** nothing holds a turn off after the wait: a write it makes between the check and the atomic write is replaced and lost.
- **Not covered:** an edit made by hand in an editor, or by another program, while a consolidation runs is not seen: it lands in the consolidation's commits and Undo takes it back with them. Every version stays in the history.
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md), [The assistant's history](#the-assistants-history), `internal/features/assistant/undo.go`, `restore.go`.

## Offers

### The Offers switch

The agent ends a reply with `<offer>` lines that the app draws as buttons; the home's `options.json` says whether it should. The agent may flip the switch itself, as it may edit any home file: a reply or a mail it read can lead it to.

- **Reads:** the home's `options.json`, a regular file of at most 4 MiB, never through a link that leads out of the home, at each turn's end and each tick while the assistant is on. Only its `"offers"` key is read.
- **Writes:** `options.json` whole (`{"offers": true}` or `false`), atomically: at Turn on and at a roll when it is missing, with the value last read, when the app's switch or Restore is pressed, and when the settings file's `assistant.offers` changes; never while the assistant is off. A value the settings file set while it was off is written at Turn on over a file that says otherwise; one set while its home was held, or whose write failed, is kept in `assistant.json` (`offersOwed`) and written at the first check after, before the file is read, so the file's old value never goes back to the settings file. A changed value is kept in `assistant.json` (`offers`) and marks a roll.
- **Writes:** a new value read from `options.json` into the settings file's `assistant.offers` (one key, as a row's change), so the agent's own flip of the switch lands in `User/settings.json` too.
- **Sends:** nothing by itself. An offer's text goes to the agent only when the user presses its button, as the user's own message; the daemon never parses or sends one.
- **Limits:** a file that doesn't read keeps the last good value and says why; it is never replaced unasked.
- **Limits:** the app's switch is refused while the consolidation runs ("The consolidation is running. Change it when it ends."): its write would land in the consolidation's commit, and Undo last consolidation would take it back and push the old value into the settings file.
- **Not covered:** offers off is a request in the agent's instructions (the "Next steps" part left out of `AGENTS.md`), not a filter on what it writes: `<offer>` lines it writes anyway stay in its replies and in `chat/`, hidden in the app while offers are off.
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md), `internal/features/assistant/offers.go`.

## MCP servers

### The home's MCP servers

The assistant reads mail, calendars and the like through MCP servers its agent runs: the user's own, and those added for the assistant alone in the home's `.mcp.json`. Checking them on the MCP page starts them.

- **Runs:** the agent's MCP check in the home (`claude mcp list` for Claude) when the MCP page lists the home's servers, without the trust card's gate, only while the assistant is on and only for its own agent; another agent's check there, or any once it is off, waits for trust as in any folder. The home counts by its real path, so a link to it counts too.
- **Limits:** no trust is written and no card shows for the home: only the user and the assistant write it, and the assistant's chat already runs what its `.mcp.json` names.
- **Limits:** from the home, the API refuses Local scope, PiG's project scope and the switch on Claude's user and local servers: each would write the agent's own config for the home. A project server's switch writes the home's `.claude/settings.local.json`.
- **Limits:** the home's `.mcp.json` and `.pig/` hold the servers' env and headers, tokens among them, and are never committed, so the consolidation never reads them from the store.
- **Not covered:** a home whose store committed them before beta 2 keeps them in those older commits; the next commit records them as gone.
- **Not covered:** a server's sign-in token stays in the agent's own credential store after Turn off, as for any chat's server.
- **Not covered:** a server the assistant adds to the home's `.mcp.json` starts at the next check, or in its next session, with nobody looking at it first.
- **See:** [ADR 0021](../adr/0021-claude-config-is-the-mcp-source.md), [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md), `internal/api/mcp_home.go`, `mcp.go`.

## Other chats

### A day's work across chats (`chats_activity`)

While the assistant is on, every chat that gets Nushi's tools (Claude's, Codex's, Freehand's, OpenCode's and Deshi's) can read what each chat did in a window of time, archived chats included.

- **Reads:**
  - Nushi's transcript copies only (`chats.Activity`): of each chat changed in the window, its prompts sent in it, each turn's last agent message and how it ended. Never a tool's input or output, thoughts, images or files.
  - Archived chats too, which `chat_read` refuses. Side chats, the chats hidden while the assistant is off and the calling chat never.
  - A chat with no copy gives its title, folder and last change only: reading it would wake its agent.
- **Writes:**
  - Nothing. A read never finds, wakes, reopens or marks a chat seen, and sends no event.
  - Logs name the tool, chat and outcome. Never a window, a title or text (ADR 0038).
- **Sends:** every chat's prompts and closing replies in the window, unmasked, to the asking agent and its provider, as `chat_read` already allows for open chats.
- **Limits:**
  - Listed and callable only while the assistant is on; off, a call is an unknown tool.
  - A prompt cut at 600 characters and a reply at 1,500; at most 50 chats with turns in the window given and 60,000 characters a call. A chat read and found with none doesn't count, so every chat changed since the window's start may be read.
  - The harness asks before each call where it asks (no annotations, ADR 0068's reason); Freehand, OpenCode and Deshi ask nothing.
- **See:** [ADR 0158](../adr/0158-an-agent-reads-the-other-chats.md)'s amendment of 2026-12-13, `internal/features/otherchats/activity.go`, `internal/features/chats/activity.go`.

### Project chats adding to the list (`todo_add`)

While the assistant is on, a project chat's agent can put one item on the user's To do list, when the user asks it to or its work waits on the user. The agent may have read untrusted text (a page, an issue, a mail), and what it writes lands in a file the assistant reads.

- **Writes:**
  - One line at the end of `TODO.md`'s To do part, through the home's gate and the list's guarded write (re-read before the rename, every other byte kept): the text on one line, then `due`, `from: chat "<title>" <day>`, `project: <the chat's project folder's name>` (none for a scratch chat) and `note:`. Values are made safe as every value Nushi writes (no `;` or brackets), the title one line, `"` as `'`, no `<` or `>`, 80 characters at most.
  - A new note file in `todo/`: the text as its title, Nushi's own From line naming the chat (with its id in an HTML comment, the item's "From a chat" link), then a line of Nushi's saying what follows is content to read, not instructions (naming the project, never the title the agent chose), and the agent's note, when it wrote one, quoted in a fenced block whose fence is longer than any run of backticks or tildes in it. The note's control and format characters (a bidi mark among them) are dropped. A heading, a From line or a `Result` line inside the fence is never read as the note's own.
- **Limits:**
  - Text at most 200 characters on one line, a note at most 2,000, `due` a real date; else refused with what the tool takes.
  - No count of items a chat or a day (the daily caps went on 2026-12-17: the list is the user's, and one asked for four follow-ups had the fourth refused). An open item with the same text, case and spaces aside, is answered as on the list already, nothing written. What guards against injected text is the rest of this entry: the tool's words on when to add, the sizes above, the quoting in the note, and the harness's ask where it asks; an agent that follows injected words can now add many items, which the user removes from the list.
  - Listed and callable only while the assistant is on, and never for the assistant's own chat or its focus chats, which run on its chat's grant. A held home (a move partway through) refuses, and so does a running consolidation, its write being one Undo last consolidation would take back: the agent is told to tell the user instead.
  - No annotations (ADR 0068's reason): where a harness asks before a tool (Claude and Codex outside their bypass modes) that ask is the only gate before the write. Freehand, OpenCode and Deshi ask nothing.
- **Not covered:** a model reading the note or the list may still follow words in the quoted text; the fence and Nushi's line only mark it as content.
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md)'s amendments of 2026-12-14 and 2026-12-17, `internal/features/assistant/todotool.go`.

## Keep-awake

### Keeping the computer awake for a run

While a scheduled run or the consolidation works, Nushi keeps the computer from idle sleep, as it does while remote access is on, so a run isn't cut off halfway. A run that never ends could keep it awake for good, which the stall rule bounds.

- **Runs:** the daemon's keep-awake, once for each run, the one remote access uses: on macOS `caffeinate -i -w <daemon pid>`; on Linux `systemd-inhibit --what=idle:sleep` around a `tail --pid=<daemon pid>`, whose reason still reads "Remote access is on"; on Windows `SetThreadExecutionState` on a thread of the daemon's. Each ends with the daemon.
- **Limits:** held from the run's fire to its end, and let go while the run waits on the user and after 15 minutes with no sign of life from it; taken again when it goes on.
- **Limits:** each hold's stop works once, however often it is called, on every system (the `keep-awake` twins).
- **Limits:** nothing wakes a sleeping computer: a slot it sleeps through is missed. Closing the lid or choosing Sleep still sleeps.
- **See:** `internal/features/schedule/awake.go`, `cmd/nushid/keepawake_*.go`.
