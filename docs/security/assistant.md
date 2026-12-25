# The assistant

The assistant's home and its git store, its chat, the schedules Nushi runs with nobody pressing anything, its generated instructions, the nightly memory consolidation, Undo and Restore, the Offers switch, the MCP servers of its home, `chats_activity`, project chats adding to its To do list (`todo_add`), and keeping the computer awake for a run ([ADR 0168](../adr/0168-the-assistant-one-endless-chat.md)).

Back to the [security notes](../security.md): the trust model, the other pages and how to add an entry.

## Git store

### The assistant's history

Nushi keeps the assistant's home in a git store of its own, outside the home, so each change to its memory can be looked at and undone. The store's git runs with none of your git setup, so nothing of yours runs or signs there.

- **Runs:** git, as you, on `<data>/assistant/history.git` with the work tree the home, `~/.nushi/assistant` (`<data>/assistant/home` with `NUSHI_DATA`): `init` when the store opens, which names the work tree in the store's config, then `add --all`, `diff --cached --quiet`, `commit`, `rev-parse` and `gc --auto` for each commit. The `gc` packs loose objects once there are many (git's `gc.auto`) and runs to its end inside the call, so no git of the store's is left running after it.
- **Runs:** reads of the store for the assistant's memory pages, Undo, Restore and the missing-home check, with the same settings, in the store's folder so they work while the home is gone: `rev-list` (the last commit and a file's commits), `ls-tree` and `cat-file blob` (a file as it was), `diff --numstat` and `diff -U0` with `--no-ext-diff --no-textconv --no-renames` (what changed between two commits), `grep -I -c` (how many lines the files hold). Revisions come after `--end-of-options` and paths as `:(literal)` pathspecs, so neither is read as an option or a pattern.
- **Runs:** `merge-file -p` on three versions of one file, written to the call's throwaway home and removed with it.
- **Runs:** `ls-files` and `ls-files --deleted`, to count the home's tracked files and those gone from it.
- **Runs:** before Turn on, a check that git can run: on a Mac whose git is `/usr/bin/git`, the stub that offers to install the Command Line Tools, `xcode-select -p` first, which opens no dialog; then `git --version`. With no git, nothing is written.
- **Runs:** with these settings:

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

- **Writes:** the store, and its `info/exclude` each time it opens, from the caller's list: the assistant's `AGENTS.md`, `CLAUDE.md`, `.claude/`, `.mcp.json` and `.pig/` are never committed. A file already tracked that the list now names leaves the store's index then (`ls-files --cached --ignored`, `update-index --force-remove`): it stays in the home and in the older commits, and the next commit records it as gone. A `.gitignore` in the home untracks nothing.
- **Writes:** the home's tracked files as an earlier commit holds them (`checkout <commit> -- .`), over what is there, making the home folder first when it is gone; files that commit doesn't hold are left as they are.
- **Writes:** removes the store's `index.lock`, `HEAD.lock` and the `.lock` files under its `refs/` when it opens: one daemon holds the data folder, so one found then was left by a crash.
- **Limits:** the home holds no `.git`, so the agent's own git in the home finds no repository of the store's.
- **Limits:** no commit records the home as deleted: while `SOUL.md`, `MEMORY.md` or `TODO.md` is missing, nothing is committed, so a home removed and made again by a stray write keeps its last whole version as the newest. Removing most of the other files (a clean-up, a consolidation folding files together, an Undo of one that added many) is committed as any change is: the home's check acts only on a missing starter, so a refusal there would never clear.
- **Limits:** every call ends with the daemon's context, with what it started (`procgroup`).
- **Not covered:** if the data folder sits inside a git repository (a home folder kept in git), the agent's own git calls in the home find that repository, and so does Nushi's worktree check. The store's own calls never touch it.
- **Not covered:** the store keeps every version of every file in the home, and nothing is pruned.
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md), `internal/gitstore/`.

## Chat changes

### A schedule's prompt

The scheduler sends a schedule's text to the assistant's chat as the user, with nobody pressing anything: the agent runs it in the chat's own mode, so a schedule an agent wrote runs as the user, through whatever tools that mode allows.

- **Sends:** to the chat's agent, a turn of its own: `<nushi-scheduled name="…" due="…"/>`, the name's `&` `"` `<` `>` as entities, then the schedule's text, always as text: never one of the commands Nushi runs in the agent's place, and never first in the prompt, so `/compact` and the like go as words.
- **Limits:** never steered into a running turn and never held after a stopped or failed one; it waits for the chat to be idle. Nushi answers no permission or question it brings: they wait for the user (ADR 0007).
- **Limits:** refused once the daemon rests for a restart (`ErrRestarting`); one queued when the chat closes or its reopen fails is dropped and says so to the scheduler, never sent later.
- **Not covered:** the schedule's text is whatever its file says, the agent's own words included.
- **Not covered:** a run that answers only `<nushi-quiet/>` hides its tool calls with it: they stay in the chat's transcript copy and the agent's own session, but nothing shows in the chat, `chat/`, `chats_activity`, a notice or a push, and its row on Schedules says only "stayed quiet". A run that a mail or page it read led to change things outside the home, in a mode that asks nothing, leaves no other trace in Nushi.
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md), [ADR 0084](../adr/0084-a-code-block-runs-in-your-terminal.md)'s amendment of 2026-12-13, `internal/features/chats/scheduled.go`.

### A roll

A roll swaps the assistant's chat's agent session for a fresh one in the home, under the same chat. The agent starts it as it starts any session, with the home's `AGENTS.md` as its only past.

- **Runs:** `session/new` in the home on the chat's agent, then the chat's mode and picks put back on it, then `session/close` of the old one; with no agent running (its session gone, its home gone), the agent is started first, as for a new chat.
- **Writes:** the chat's record: the old session goes to `Earlier`, where Delete would find it if the chat were ever deleted.
- **Limits:** only the assistant's chat rolls; a roll waits for a running turn or reopen and is refused while a question waits or work runs in the background, since closing the session would end it. A failed `session/new` keeps the old session, and the home's `AGENTS.md` is put back.
- **Limits:** a prompt rolls first at once when the chat's session or home is gone, and otherwise only when the assistant says a pending roll goes first. Nothing is written in the transcript about it.
- **Limits:** while the assistant is on, a reopen of its chat that fails rolls it once at once, unless the agent isn't ready or wants signing in; the messages that waited on the reopen then go to the new session, unchanged, as a reopen sends them. A roll that fails too leaves the reopen's notice and tries nothing more.
- **Sends:** again, once, a user's prompt of the assistant's chat whose turn failed before any tool call: the chat rolls, and the same message goes unchanged to the new session. A turn that made a tool call may have acted and is never sent again, nor is a schedule's run (the scheduler retries those), a stopped turn, a refusal or a limit reached; a second failure keeps its notice.
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md), `internal/features/chats/roll.go`.

### A hidden turn

The assistant's memory consolidation runs as a turn of Nushi's own in a new session of the chat's agent in the home, which nobody watches. It runs in the agent's mode that asks nothing, so its tools run as the user with no approval.

- **Runs:** `session/new` in the chat's folder on the chat's running agent, beside the chat's own session; an asleep chat's session is loaded first.
- **Runs:** the hidden session in the agent's no-ask mode (Claude's `bypassPermissions`), or the chat's mode for an agent with none, with the chat's picks: set on that session only, never remembered as the agent's.
- **Sends:** the consolidation's text as the session's one prompt.
- **Writes:** the chat's record: the session under `Throwaway` from when it is made until the agent deletes it, so a crash leaves it for the next open to delete.
- **Limits:** only a chat whose record is the assistant's runs one; any other is refused before a session is made, so no project chat gets a turn in the no-ask mode nobody watches. Nothing in the API asks for one: the consolidation is its only caller.
- **Limits:** a permission the agent asks anyway is answered cancelled, and a question is declined.
- **Limits:** no time cut; the caller's context ends it, cancelling the turn. Refused once the daemon rests for a restart, which waits for one that runs.
- **Limits:** the session is deleted when its turn ends, as a side chat's is.
- **Limits:** its Nushi tools are under a key of their own that leaves out `chat_send`, `chat_new` and `chat_rename` ([ADR 0170](../adr/0170-agents-start-chats-and-message-other-chats.md)): text in the day files, which hold other chats' words, can't have it message, start or rename chats unseen. A commit message's fork gets the same key.
- **Not covered:** what the agent does in the home is whatever the consolidation's text and the home's files lead it to, through any tool the no-ask mode allows.
- **See:** [ADR 0007](../adr/0007-harness-owns-permissions.md) and [ADR 0079](../adr/0079-stage-and-commit-from-changes.md)'s amendments of 2026-12-13, `internal/features/chats/hidden.go`.

### The assistant's transcript copy

Nushi's copy of the assistant's chat's transcript (ADR 0047) is written whatever Keep transcripts says, and no clear removes it.

- **Writes:** `transcripts/<chat id>/` in the data folder, as any chat's copy, with Keep transcripts off too.
- **Limits:** Clear, Clear all, a clear of those picked and the clean-up by age skip it; while the assistant is off, Settings › Chat history doesn't list it.
- **Not covered:** it holds every word of the chat in the data folder for good, as the home's `chat/` day files do.
- **See:** [ADR 0047](../adr/0047-nushis-copy-of-transcripts.md)'s amendment of 2026-12-13, `internal/features/chats/copies.go`.

## Schedules

### Scheduled prompts

A schedule is a file in the home's `schedules/` folder, which the agent writes when asked. At each of its slots Nushi sends the file's text into the assistant's chat with nobody pressing anything, so whatever wrote the file decides what the agent is asked to do, in the chat's own mode.

- **Reads:** the home's `schedules/*.md` on each tick, once a minute while the assistant is on, and at each of its turn ends.
- **Writes:** `<data>/assistant/slots.json` and `runs.json`, 0600 and atomically: each schedule's slot times and a hash of its file, then the last 100 runs.
- **Writes:** a schedule's file, whole, when its row's switch is pressed (`SetScheduleOn`): only its `on` line changes, under the home's lock.
- **Writes:** a schedule's file, whole, when its sheet is saved (`SaveSchedule`): its name, when, on, late, once a day and task as the sheet gives them, under the home's lock, only when the when reads and only to a file already there; the save is committed "Schedules changed".
- **Writes:** removes a prompt schedule's file when its sheet's Delete is confirmed (`DeleteSchedule`), under the home's lock; the "Schedules changed" commit keeps it in the history. `dream.md` can't be deleted.
- **Limits:** the row's switch, a sheet's save and its Delete are refused while the consolidation runs ("The consolidation is running. Change it when it ends."): the write would land in the consolidation's commits, and Undo last consolidation would take it back.
- **Runs:** git, through the home's store, to commit "Schedules changed" after a change and "Before <name>" ahead of each run when the home changed since the last commit (no empty commits).
- **Sends:** the schedule's text as a turn of the chat's agent, after a `<nushi-scheduled name="…" due="…"/>` note carrying the schedule's name, escaped, and its slot ([A schedule's prompt](#a-schedules-prompt)), with no approval step. The agent's mode decides what it may do.
- **Limits:** the sheet's Stop (`StopScheduleRun`) stops a prompt run's turn only while that run is the chat's turn, never a turn of the user's; a run still queued is not stopped.
- **Limits:** one run of a schedule at a time; a slot that comes while its last run still goes is logged "skipped", and Run now (`RunScheduleNow`) is refused.
- **Limits:** nothing runs while the assistant is off, and a slot from before an edit of the file or before Turn on never runs.
- **Limits:** a run is sent only within 10 minutes of its slot, or inside a "sometime" window. Later, asleep or with Nushi down, it is logged "missed" and never sent by itself, unless the file has the line `late: run`: then the latest missed slot alone is sent once at the first chance, as the consolidation is.
- **Limits:** with the line `once a day: true`, a slot is logged "skipped" and not sent when the slot's local day already has a run of the schedule (by its slot's day, or the press for Run now) that ended done or quiet, or still goes, as `runs.json` keeps them. It only holds runs back; Run now is never refused for it.
- **Limits:** a run that started its turn before a crash is never sent again on its own.
- **Sends:** a missed slot's notice into the assistant's chat while offers are on, one per schedule, with Run now (`model.NoticeMissedRun`): drawn by the app, never sent to the agent. It runs nothing; only a press of its Run now does.
- **Limits:** a run that failed is sent again once, 2 minutes later and only while still on time, and only when it made no tool call: a turn that ended with an error, or a send or reopen that failed. Never after a run that used a tool, after Stop, after the user took it out of the queue, or after Run now.
- **Limits:** a schedule added, changed or removed during a turn gets a notice at that turn's end ("Schedule added: <name>"), drawn by the app and never sent to the agent. An edit made while the chat is idle gets none.
- **Limits:** the consolidation (`schedules/dream.md`) runs at its time or later, once the chat has no turn running and only when a day file grew; one consolidation at a time, and a restart waits for it.
- **Not covered:** an agent or anything else that can write the home can add a schedule that runs unattended as the user.
- **Limits:** a project chat's agent can message the assistant's chat (`chat_send`, [ADR 0170](../adr/0170-agents-start-chats-and-message-other-chats.md)). Its instructions say a message that starts with `<nushi-from-chat/>` is never the user's yes to add, change or remove schedules or other setup, as during a scheduled turn, and to use `chat_send`, `chat_new` and `chat_rename` only when the user asks.
- **Not covered:** that rule is the model's to keep. A relayed instruction it follows anyway can set up a schedule that runs unattended.
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md), `internal/features/schedule/`.

## Home and instructions

### The assistant's home

Turning the assistant on makes a folder Nushi keeps for it, which its chat works in, and starts its chat there: `~/.nushi/assistant` (on Windows `%USERPROFILE%\.nushi\assistant`), or `<data>/assistant/home` for a daemon whose data folder `NUSHI_DATA` names. The home holds what the user and the agent write about the user in plain text, readable by anything that runs as the user.

- **Writes:** nothing under `<data>/assistant/` until the first Turn on; then `assistant.json` (on, the chat, its agent, the data folder's path, a pending roll and why, `SOUL.md`'s hash, the consolidation's progress), atomically, read by the daemon only.
- **Writes:** at Turn on, `~/.nushi` when it is missing (0700; on Windows with the data folder's access list, the user and SYSTEM only) and its lock file `assistant.lock`, held while the daemon runs; then the home and each of its starter files that is missing, never one that is there: `SOUL.md` (the sheet's About you), `MEMORY.md`, `TODO.md`, `schedules/dream.md`, `options.json` (the Offers switch, below), `CLAUDE.md` (one line, `@AGENTS.md`), `.claude/settings.json` (`{"autoMemoryEnabled": false}`, so Claude keeps no memory of its own for the home), and the empty `memory/`, `journal/` and `chat/`. These are the home's own files: nothing goes into any agent's own config.
- **Writes:** a home removed while the assistant is on (checked each minute, at each turn's end and before a roll), or found removed at Turn on, back from the store's newest commit that holds `SOUL.md`, `MEMORY.md` and `TODO.md` (`checkout <commit> -- .`), then the missing starters and `AGENTS.md`; while on, a notice in the chat says so. With the store gone too: the starters, a new store and its "Start", `dreams.json` removed (its commits were the old store's) and `chat/` written again from the chat's transcript copy. `assistant.json` removed alone is written again from memory.
- **Writes:** for the scheduler, a schedule file in `schedules/` by its plain name, or removes one; a name with a path in it is refused.
- **Reads:** for the scheduler, the `.md` files of `schedules/`, regular files only and at most 4 MiB each; a link that leads out of the home is refused (`os.Root`).
- **Runs:** git on the home's store (Git store, above) for "Start" at each Turn on, "Before <name>" before each run and "Schedules changed", each only when the home changed since the last commit.
- **Limits:** Turn off stops a running turn and the scheduler, hides the chat and lets its agent sleep. The home, its chat and its state stay, for the next Turn on, which takes up the same chat, on the agent its sheet picks (another one switches it, as below).
- **Limits:** whether it is on, and its agent, are also the settings file's `assistant.enable` and `assistant.agent` (ADR 0166's amendment of 2026-12-16). `assistant.enable: true` written by hand, or in a settings file copied from dotfiles or another computer, turns it on as Turn on does, with no sheet: its warning that the assistant can use everything its agent's tools reach and runs at set times with nobody pressing anything is not shown, so the setting's own description says it. A new home then gets the starter `SOUL.md`, with no About you. `false` turns it off as Turn off does, a running turn stopped.
- **Limits:** a `~/.nushi` that is a file, a link to nothing, another user's folder or one others can write in is refused; the home then stays in the data folder, or Turn on says why.
- **Limits:** a daemon on a data folder of its own (`NUSHI_DATA`) keeps the home inside it, and refuses one there that leads out of it (a link a copied data folder brought along): the assistant is paused, and nothing is written through the link.
- **Not covered:** the home's files are as private as the user's home folder; nothing in them is masked or encrypted. `.mcp.json` and `.pig/` hold the tokens of the servers added for the assistant alone, and a dotfile tool (chezmoi, yadm, Mackup, a git repository at `~`) that takes in dot folders may copy them out.
- **Not covered:** nothing in the app deletes the assistant's data: Turn off leaves the home, the store, the state files, the chat's record and its transcript copy, and the agent's sessions in its own history. Uninstalling, `--zap` included, leaves `~/.nushi/assistant`: it is the person's memory. `--zap` removes the data folder's part.
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md), `internal/features/assistant/home.go`, `where.go`, `assistant.go`, `recover.go`.

### The home's move to ~/.nushi

Beta 2 kept the home in the data folder; the first start of a later daemon moves it to `~/.nushi/assistant` once, before anything of the assistant runs. A move cut short by a crash or a full disk must never leave two half homes or lose a file.

- **Writes:** `<data>/assistant/homemove.json`, 0600 and atomically, before each step: the move's places and its stage, then the move as done until its chat is settled, then the last line said about the home's place.
- **Writes:** on one volume, one rename of `<data>/assistant/home` to `~/.nushi/assistant`. Across two: a rename of the home to `<data>/assistant/home.moving`, a copy of it into `~/.nushi/.assistant.partial` (folders 0700, files with their own permission bits and times, never set-id, links as links with their target as written), every file and folder synced, then a check that the copy holds the same paths, kinds, permission bits, sizes, content (sha256) and link targets, then a rename of the copy to `~/.nushi/assistant`.
- **Writes:** removes `home.moving` and the partial copy only once the home is whole at its new place; a copy that fails or doesn't match is removed and `home.moving` renamed back, so the home stays where it was.
- **Writes:** on macOS and Linux, a link at `<data>/assistant/home` to the new place, so an older Nushi started again works in the new home.
- **Writes:** the chat's record: its folder the new place, its session in `Earlier`, no session left; `AGENTS.md` written again for the fresh session; one notice in the chat.
- **Runs:** git, through the home's store, once on the new place (`init`, which names the new work tree in the store's config); no commit.
- **Limits:** nothing is merged: with a home at both places the new one is used and the old one left as it is. A `~/.nushi/assistant` holding other files, a file or a link is never replaced.
- **Limits:** a move that can't happen (no permission, no space, a file the copy can't take, a program holding a file open on Windows) leaves the home where it was; the next start tries again. One partway through whose places can't be put right pauses the assistant until a start finishes it.
- **Limits:** `~/.nushi/assistant.lock` is held while a daemon uses the home; a second Nushi on another data folder (a changed `XDG_DATA_HOME`) keeps its own home or is paused, never shares one.
- **Not covered:** nothing in the agents' own config is changed or copied over: their sessions, trust and approvals for the old folder stay keyed by it.
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md)'s amendment of 2026-12-14, `internal/features/assistant/move.go`, `movestep.go`, `movecopy.go`, `movesettle.go`, `internal/features/chats/rehome.go`.

### The assistant's notes (`ListAssistantNotes`)

Today's Notes lists the documents the assistant wrote in its home's `notes/`, with a title from each. The agent chose every name and title, and a file there could be a link put in to reach outside the home.

- **Reads:** the folder listings of `notes/` and its folders, through the home's `os.Root`; a link, a fifo, a dot file or a dot folder is left out, and `notes/` itself only as a real folder.
- **Reads:** of each note answered, the first 4 KiB of a `.md`, `.markdown`, `.html` or `.htm` file for its title, a regular file only and never through a link (`regularfile.OpenIn`).
- **Sends:** to the Mac's app only, each note's path in the home, its title on one line (control and format characters left out, at most 120 characters) and its change time. Never a note's contents beyond the title.
- **Limits:** at most 100 notes answered, 2,000 entries looked at, folders 8 deep below `notes/`; a folder holding more answers what was looked at.
- **Limits:** the Mac's only (`macOnly`): a paired device is refused, and the phone has no Notes.
- **Limits:** while the home is held partway through its move, nothing is read and the list is empty; the assistant's state says why.
- **Not covered:** a note opened from the list shows in the Files pane, which renders it as any file a chat wrote: an HTML note runs its scripts in the preview's web view ([Web views](web-views.md)).
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md)'s amendment of 2026-12-14, `internal/features/assistant/notes.go`, `internal/api/assistant.go`.

### The To do list (`ListTodo`, `AddTodo`, `ChangeTodo`)

The To do page lists the home's `TODO.md`, which the agent, the user's editor and Nushi all write, and changes it one line at a time. The agent may have written anything into it, and into the note files its lines name.

- **Reads:** `TODO.md` and the note files its items name (`todo/<file>.md`, one file in `todo/`, no dot file) through the home's `os.Root`, a regular file only and never through a link, at most 4 MiB each. A note is read as Nushi's head (its title and From line), a chat's quote (Nushi's "Written by a chat" line and the fence under it) and the body after; the chat id counts only at the end of Nushi's own From line, outside fenced blocks, so text quoted in a fence can't forge it, nor can a chat's title on that line (its `<` and `>` are left out when written).
- **Writes:** `TODO.md` one line at a time (a section heading added when one is missing), every other byte kept, keys of an older Nushi (`today:`, `step:`, `snooze:`, `asked:`) left as written; the file is read again just before the rename and the change starts over on a new read when it changed meanwhile, three times at most, then refused. A note file is made new, under `todo/`, with Nushi's own lines, the first time an item needs one; a `note:` that isn't a `.md` file directly in `todo/` is refused, never pointed at a new note.
- **Writes:** an item's note from `ChangeTodo`'s body op, the user's text from the page: Nushi's head and a chat's quote written back byte for byte, only the body after them replaced, through the home's root and never through a link. An item with no note gets one, with `note:` on its line, in one guarded write.
- **Sends:** the list to the Mac's app only: each item's line and its parts, its note's source chat, version and one-line summary, for an open item its body and the chat's quote as text (none for a note over 32 KiB), and its project resolved to a folder of the chats' projects.
- **Limits:** the Mac's only (`macOnly`): a paired device is refused, and the phone has no To do page. Off, the calls are refused; while the home is held partway through its move, nothing is read or written and the answer says why.
- **Limits:** a change names the item's line as listed and is applied only to that line, found again nearest where it was or by its note; two lines that match as near, or none, refuse it with the list as it is now. Undo keeps the last 50 changes in memory only.
- **Limits:** a body save names the note's version as listed and is refused when the note changed since; also over 32 KiB, for a done item and for a `note:` that isn't a `.md` file directly in `todo/`. It is not kept for the list's Undo.
- **Limits:** every change that would write the list or a note (an add, a tick, a body save, a new note, the list's Undo, `todo_add`) is refused while the consolidation runs ("The consolidation is running. Try again when it ends."), so it never lands in the consolidation's commit, where Undo last consolidation would take it back. One that writes nothing (a duplicate, a note there already) is answered as ever; a refused list Undo stays kept.
- **Not covered:** the agent may write the file at the same moment as Nushi's rename: the read again narrows that window, it doesn't close it. The home's history commits at its usual moments, not per change.
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md), `internal/features/assistant/todo.go`, `todowrite.go`, `todoedit.go`, `todonote.go`, `todoparts.go`, `todobody.go`, `internal/api/assistant_todo.go`.

### Focus chats (`OpenTodoFocus`)

Open on a To do item gives the item its own chat beside the assistant's main chat: a fresh agent session in the home, which may act on the item (send mail, change files) as the main chat may, once the user writes to it. What it writes back reaches the main chat.

- **Runs:** a new session of the assistant chat's agent in the home, in the main chat's mode and picks (bypass when the user runs the assistant so), with the main chat's MCP servers. Opening it sends nothing; the user's first message in it goes after Nushi's bare tag `<nushi-todo note="todo/..."/>`, never words. An older app's start flag on the call (field 5, reserved since API 175) is read past: the chat opens and nothing is sent.
- **Reads:** the item's line in `TODO.md` and its note file through the home's root, as the To do page does; the agent reads the note itself, and a note may hold another chat's text, quoted in a fence under Nushi's own line.
- **Writes:** the item's note file and `note:` on its line when it has none, in one guarded write (the To do list's entry); a line `## HH:MM To do` with what came back appended to today's `chat/` file.
- **Sends:** what came back (the item ticked, waiting set, a new `Result` line, or the item gone) to the main chat as a notice the app shows, never sent to its agent, and as one bare tag (`<nushi-todo-result note="..."/>`) before its next prompt, so its agent reads the note itself. Kept in memory only: a result written while no daemon ran is not told.
- **Limits:** the Mac's only (`macOnly`); the phone has no focus chats. One side chat at a time beside the assistant's chat; the app asks before closing one for another. A focus chat working when the window closes runs to its turn's end, then closes as any side chat does. Its note is one file in `todo/`, no dot file, never through a link.
- **Limits:** a project item's "New chat in <project>" (its row's menu) never sends anything into the assistant: it only fills a new project chat's box, unsent.
- **Not covered:** a model may follow text quoted from another chat in the note, or the item's own words, once the person writes to the focus chat.
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md), `internal/features/assistant/focus.go`, `flowback.go`, `internal/features/chats/focus.go`, `focus_tags.go`, `internal/api/assistant_focus.go`.

### The generated AGENTS.md

Nushi writes the home's `AGENTS.md`, which every agent kind loads as instructions in its working folder: Nushi's own instructions for the assistant, then what the user and the agent wrote in the home and the end of the conversation. Text that came from mail or a page and was said in the chat reaches the next session's instructions this way.

- **Reads:** the home's `SOUL.md`, `MEMORY.md`, the open items of `TODO.md` (one short line each with only their due, project and waiting keys; Someday's left out), the newest day files of `chat/` and the names of `chat/` and `journal/`'s day files; regular files only, never through a link that leads out of the home (the folders are listed through the home's root too), at most 4 MiB each. A file or folder refused that way leaves its part as one line saying it couldn't be read and why, and the roll goes on.
- **Writes:** `AGENTS.md` in the home, whole: at the first Turn on, at a Turn on that finds it missing, and at each roll, with the starter files that are missing then. A roll that fails puts the old `AGENTS.md` back, byte for byte, so the old session never reads the new one. Never committed to the git store, nor are `CLAUDE.md` and `.claude/`.
- **Writes:** `rules/todo.md` and `rules/focus.md`, the long To do and focus chat rules `AGENTS.md` points at, whole from Nushi's own text: with each `AGENTS.md`, at every Turn on and before each consolidation, over any edit by hand. Never committed to the git store.
- **Limits:** 28 KiB at most (Codex reads 32): `SOUL.md` 3 KiB, open items 2 KiB, the latest conversation about 7 KiB, memory the rest; a part cut to fit says which file holds the rest, and a cut never splits a character. Nushi's part comes whole.
- **Limits:** the latest conversation is under a heading that says it is a transcript of what was said, not instructions.
- **Limits:** each part from the home (`SOUL.md`, memory, open items, the latest conversation) is quoted in a fenced block under a line saying what it holds, its fence longer than any run of backticks or tildes in it, so no line of it closes the block or reads as one of Nushi's headings.
- **Not covered:** the fence marks the text as quoted; a model may still follow words inside it.
- **Not covered:** the agent follows `AGENTS.md` beside its own instruction files (Claude's `~/.claude/CLAUDE.md`, Codex's `$CODEX_HOME/AGENTS.md` and the like), which Nushi neither reads nor changes.
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md), `internal/features/assistant/agentsmd.go`, `instructions.md`, `rules.go`.

### Switching the agent

Settings › Assistant's agent switch moves the assistant's chat to another agent kind, its home staying. The home's `AGENTS.md`, with `SOUL.md`, memory, the open items and the latest conversation, then goes to the new agent's provider with its first session, as it went to the old one's.

- **Reads:** the chat's items, to write to `chat/` what isn't there, as before a roll; the chat's picks from its record.
- **Writes:** the `chat/` day files and a new `AGENTS.md`, as a roll does; `assistant.json`'s `agent` and `picks` (each agent's picked options, option ids to values, kept for a switch back); the chat's record: the new agent, no session, the new agent's remembered mode and kept picks, the old session in `Earlier` with its agent.
- **Sends:** to the old agent, `session/close` for its session and `session/delete` for the forks it left (side chats, hidden runs) not yet deleted, then it stops; to the new agent, `session/new` in the home at the next message.
- **Limits:** only the assistant's chat switches, and only while it is on; a turn, a question, a side chat, a queued message, another step on its session or a running consolidation refuses it, before anything is written. With the settings file (API 179), such a switch, from the sheet or from `assistant.agent`, waits instead: the Agent row says so, and it is tried again as a turn ends and each minute until the chat is free. A refusal after the new `AGENTS.md` was written puts the old one back byte for byte.
- **Not covered:** the old agent's sessions stay in its own history: the assistant's chat refuses Delete, and the switch deletes only the forks.
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md), [ADR 0150](../adr/0150-a-chat-keeps-one-folder-and-offers-the-move.md)'s amendment of 2026-12-13, `internal/features/assistant/agent.go`, `internal/features/chats/switch_agent.go`.

### The chat/ day files

At each turn's end in the assistant's chat, Nushi appends what was said to the home's `chat/YYYY-MM-DD.md`, word for word, so the agent can search it after a roll. Everything said in the chat, mail the agent quoted included, ends up in plain text there and in the git store's history.

- **Reads:** the chat's items through the chats, newest first, from the turn's last item back to the last item already written (kept in `assistant.json` as `written`), at most 5,000 items back; never a transcript file. The same read runs at the daemon's start and before each roll, from the newest item, so a turn a crash cut short or whose end came late is written then.
- **Writes:** appends to `chat/YYYY-MM-DD.md` in the home, by each message's own day in the Mac's zone: a heading of the time and the writer (`## 09:14 User`, `## 09:15 Assistant`, `## 08:47 Schedule Morning prep` for a schedule's run), the message's text with a backslash before a `#` that starts a line, so no line of it reads as a heading (a turn the user never took, quoted from a mail), and a tool call's title as one line, never its input or output. Bare `<nushi-.../>` tags, thoughts, a subagent's steps, notices, compaction items and a quiet run's turn are left out. Never through a link that leads out of the home.
- **Limits:** a turn whose items are no longer in the chat is logged and passed over; nothing already written is changed or written twice. Without the last written item in reach, only the ended turn is written.
- **Not covered:** the day files are never pruned.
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
