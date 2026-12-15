# 0168. The assistant: one endless chat in its own place

Status: accepted, 2026-12-13. Builds on [0008](0008-chats-belong-to-the-agent.md) (the agent's history), [0027](0027-what-lives-only-in-memory.md) (each kind of state in its own file) and [0136](0136-usage-in-the-daemons-sqlite-database.md) (`nushi.db`).

## Context
A coding chat ends when its task does. An assistant that knows the user for months needs a chat that never ends, memory that outlives any one session, and work that runs on a schedule with nobody pressing anything, above all a nightly pass that tidies that memory. People who never want it must never see it. Every agent kind loads a folder's `AGENTS.md`; only Claude takes ACP's `systemPrompt`, and keeps the first one it recorded on resume.

## Decision
- **Opt-in, in its own place**: the assistant is off until turned on in Settings › Assistant. While off, no row, place, menu entry, phone row, folder or daemon work exists, and every list the daemon serves leaves its chat out.
- **One chat, rolled under it**: one ordinary chat record marked `Assistant`, never archived, moved, forked, rewound or deleted. At quiet moments Nushi swaps in a fresh agent session under it (a roll), as Rewind to the first message already does, and keeps the old one in `Earlier`. No context meter, compaction mark or session seam shows.
- **Its home**: `<data>/assistant/home` (`~/.nushi/assistant` since the amendment of 2026-12-14), the chat's folder and the agent's working folder: `SOUL.md` (the user's own instructions), `MEMORY.md` and `memory/`, `TODO.md`, `schedules/`, `journal/` and `chat/`. It is not a scratch folder and the scratch clean-up never touches it.
- **Nushi's instructions in a generated `AGENTS.md`**, rebuilt at each roll and at no other time: Nushi's part, then `SOUL.md`, which wins where they differ, then memory, open items and the latest conversation, 28 KiB at most. One file reaches every agent kind with no per-agent work.
- **Day files**: Nushi appends each turn's settled messages to `chat/YYYY-MM-DD.md` at the turn's end. The agent searches them; nothing said is lost across rolls.
- **A git store outside the home**: `<data>/assistant/history.git`, its work tree the home, run with none of the user's git setup, keeps every version Nushi committed.
- **Schedules are files the agent writes**: `schedules/<name>.md`, a header (`name`, `when`, `on`) and the text sent at each run. Nushi reads them on each tick and turn end and runs them with no approval, in the chat's own mode. A scheduled turn is a bare `<nushi-scheduled/>` tag plus the schedule's text; a run with nothing to say answers `<nushi-quiet/>` and stays hidden.
- **The dream is the only built-in schedule**: `schedules/dream.md`, nightly by default, tidies memory in a hidden session; its body is the user's dream rules, and it is retimed or turned off like any other schedule.
- **State in files, one writer each**: `assistant.json` (on, the chat, the agent, picks per agent), `slots.json` (the scheduler's slots), `runs.json` (the last 100 runs) and `dreams.json` (every dream, for Undo), all under `<data>/assistant/`, written atomically. No `nushi.db` table: a second migration would shut an older daemon out of the file.
- **Features stay apart by convention**: the schedule and assistant features meet only through interfaces wired in `internal/daemon`. depguard's `only-wiring-imports-features` excludes `internal/features/**`, so nothing checks it.

## Consequences
- The assistant chat's transcript copy is always kept and never cleared: `chat/` keeps every word in plain text anyway, and without it Today would show only the talk since the last roll.
- A schedule an agent writes runs unattended as the user, through tools the agent's mode allows: the price of no approval, said in the security notes.
- `AGENTS.md` changes only at a roll, so a live session never sees it change under it; a change to `SOUL.md` or memory marks a roll pending.
- A home whose data folder sits inside a git repository lets the agent's own git find that repository.

## Alternatives considered
- **A built-in morning brief**: any routine the user wants is a schedule the agent writes; Nushi ships the dream only.
- **Schedules in the data folder** (`schedules.json`): the agent could not write or read them, so asking for a schedule would need a tool.
- **A chat per run**: splits the one conversation; every scheduled prompt lands in the one chat.
- **ACP `systemPrompt`**: Claude only, and frozen at the first one recorded until a compaction.
- **A folder watcher on `schedules/`**: a tick and each turn's end read the folder, which is enough at a minute's resolution.

## Amendment (2026-12-13): beta 2
- **Rolls at once**: a failed reopen, and a failed prompt that ran no tool, roll with no quiet wait, and that prompt goes again, unchanged, to the new session; two failed turns in a row that ran tools roll at once and resend nothing.
- **The agent can be switched**: the switch is the roll; each earlier session in `Earlier` keeps its own agent, and the picks are kept per agent in `assistant.json`.
- **Memory page and Undo**: Undo steps back one dream run by a line merge of each file it changed; `chat/` is left to Restore, and a clash puts the files from before the run in `restored/` and changes nothing in place. Restore brings back `dream.md` or `chat/` as they were before a run.
- **Offers**: `<offer>` lines in a reply, drawn by the app as buttons, switched by the home's `options.json` and carried as `Assistant.offers_off`. Only under the chat's latest reply, until a message is sent after it (amended 2026-12-14: they had stayed under every reply, a pressed one checked); a quiet run is no message, and one that leaves the chat unsent gives them back. The app draws the rule from the items, holding its own send's mark only until the echo, so the daemon keeps no state for it.
- **Missed runs**: one notice per schedule in the chat, with Run now, and none while offers are off. A failed prompt run is tried once more within its 10 minutes; the dream again after 15 minutes and after an hour.
- **The zone** is read on every tick, so schedules follow a time zone change.
- **Other chats**: `chats_activity` reads a day's work across chats from Nushi's copies, listed while the assistant is on.
- **MCP servers** come through the agent's own config; for Claude, a server for the assistant alone goes in the home's `.mcp.json`.
- **Hidden while off**: the assistant's events reach no client and send no push while it is off.

## Amendment (2026-12-14): the home in ~/.nushi/assistant
- **Where**: the home is `~/.nushi/assistant` (`%USERPROFILE%\.nushi\assistant` on Windows), from one function, `HomeFolder`. The git store and the state files stay in `<data>/assistant`. A daemon whose data folder `NUSHI_DATA` names keeps the home inside it, so a dev run, a test or a live check never reaches the real one. No setting.
- **Why not the data folder**: the home is the person's memory, edited by hand and meant to outlive Nushi; uninstalling, `--zap` included, leaves it, and a Nushi installed again takes it up, its day files counted as dreamed. ADR 0016 turned down `~/.nushi/worktrees` as harder to find and clean up; worktrees are Nushi's working copies, the home is the person's own.
- **The move**: the daemon moves a beta 2 home once as it starts, before anything of the assistant runs: a rename on one volume, else the old home set aside, copied, verified and renamed into place, with a journal of its own (`homemove.json`, not `assistant.json`, which beta 2 rewrites without fields it doesn't know) so a crash at any point finishes at the next start. The old place is left as a link to the new one on macOS and Linux, so beta 2 started again works in the new home. A home at both places is left unmerged; one that can't move stays in use until a start can move it; one whose places can't be put right pauses the assistant.
- **The chat moves as a roll**: its record takes the new folder, the old session goes to `Earlier`, and the next prompt opens a fresh session, as agents key sessions by folder. Nothing is written into an agent's own config to carry trust, approvals or sessions over. The record's folder is checked at every start, so a copied data folder's record follows its own home too.
- **One user, one home**: `~/.nushi/assistant.lock` is held while a daemon uses it; a second Nushi on another default data folder (Linux's `XDG_DATA_HOME`) keeps its old home or is paused.
- **Temporary**: the move goes once the next stable release has been out for a few weeks (docs/roadmap.md).

## Amendment (2026-12-14): notes
- **Notes are files in `notes/`**: what the assistant writes for the user (meeting notes as Markdown, a tracking page as HTML) goes in the home's `notes/`, one file per person or topic, kept up to date; two lines of Nushi's instructions say so. The git store tracks them like the rest of the home.
- **Today lists them**: a Notes widget in Today's column, from `ListAssistantNotes` (the Mac's only): regular files under `notes/` at any depth, newest change first, read through the home's `os.Root`, at most 2,000 entries looked at and 4 KiB of each listed note read for its title. It is read again at each turn's end and on the Files pane's watches of the home (for `notes/` made, removed or made again) and of `notes/`; a click opens the note in the Files pane.
- **Only `notes/`**: other files the agent leaves in the home are not listed. Telling them from Nushi's and the memory's files needs a list of the home's own names kept in step with every new one, and a stray scratch file would show as a note.
- **Later**: a Notes page and a chip under a reply that wrote a note (spec, "things the assistant makes").

## Amendment (2026-12-14): To do and focus chats
- **`TODO.md` stays the source**: plain Markdown, hand-editable, the only store of the list. Keys in an item's last parentheses (`due`, `from`, `project`, `today`, `step`, `waiting`, `snooze`, `note`, `asked`, `done`), sections `# To do`, `## Someday`, `## Done`, parsed only in Go. No `todo.json`: picks are `today:` keys, a focus chat's link is its record's `Todo`, an item's source chat is its note's From line. The day starts at 04:00 in the assistant's zone.
- **The guard**: Nushi writes one line at a time and keeps every other byte. A change names the list's hash, the line's index and its exact text; when the hash moved it finds the same line nearest its index, then the item by its `note`, else it refuses ("The list changed"). The file is read again just before the rename and the change starts over when it moved. Undo of the last 50 changes is kept in memory; the home's history isn't committed per change.
- **Today's three**: Nushi's rule at the day's first check, or the dream before the day starts (it weighs the conversation and the calendar), only while no item carries that day's `today:`; the rule never runs during a dream, so the first pick of a day wins and picks never change by themselves.
- **Focus chats**: Do it and Open give an item a fresh session of the assistant's agent in the side chat's slot, not a fork, so agents that can't fork have them too; Do it no longer sends anything into the main chat. Their result flows back as a notice in the main chat (never sent to the agent), a `## HH:MM To do` line in `chat/`, and a bare hidden tag before the user's next message. An item with a project opens a New chat there with the item in the box, unsent.
- **`todo_add`**: project chats add through Nushi's MCP tool, listed only while the assistant is on and never for its chat or its focus chats. The text and the agent's note are quoted in the item's note in a fence they can't close, under a line of Nushi's; 200 and 2,000 characters, 3 items a chat and 10 a day.
- **`rules/` files**: the long To do and focus rules are `rules/todo.md` and `rules/focus.md`, written whole by Nushi with `AGENTS.md` and never committed; Nushi's part points at them in three lines. `AGENTS.md` is capped at 28 KiB and memory keeps at least 8,000 bytes when every part is long; the rules in it would have taken that room. Open items in `AGENTS.md` are one short line each.
- **The Today column is resizable** (320 to 560, 380 at first, kept in `paneWidths`); ADR 0092's fixed details panel is for chats and stays.
- **Later**: reminders and pings, messages between the assistant and project chats, a board, and To do on the phone.

## Amendment (2026-12-15): Do it removed
- **Do it is gone**: the button that opened an item's focus chat and started it on the item at once (`<nushi-todo-do/>`), on the page's rows and Today's card. The request: "I would just ask the ai about it or I would open the todo and chat with that context." Asking the assistant in the main chat, or opening the item and saying what to do, covers it, so a second way in that sends on its own isn't worth its button.
- **Open is the way in**: it opens the item's focus chat with nothing sent; the user's first message carries the item's tag as before. Undo after a change made in place has a slot of its own, so Open never moves.
- **A project item's new chat** (the item in a new project chat's box, unsent) moves to the row's ⋯ as "New chat in <project>".
- **The wire**: `OpenTodoFocusRequest.do` and `Item.todo` are reserved (API 175); an older app's flag is read past and opens the chat with nothing sent.

## Amendment (2026-12-15): the dream kept off Today
- **The dream is the assistant's own upkeep**: its notes are for debugging or curiosity, not an upfront feature. Today's Last night card is gone (it also pasted the report as raw text, so its `**` and backticks showed), and Coming up no longer lists the dream's row. The dream stays on Schedules as before.
- **Its detail lives on Memory**: the newest run's time, worded as it was ("Tidied today at 09:13" for a catch-up run, "Failed today at 03:04" for one that failed, never "last night"), its counts, lines and warnings, the off or broken file with Turn on or Restore, and its report drawn as Markdown, folded to a few lines with Show all.
- **One upfront sign**: a dot on the Memory tab when the dream failed, stalled, or its newest run warns in the needs tone, its tooltip saying why; none for an ordinary run. It goes once the Memory page has shown that run, and the last few runs seen are kept in the app's `app.json` (`dreamSeen`), so it stays gone after a relaunch and an older warning seen before doesn't bring it back. No daemon or API change.

## Amendment (2026-12-15): To do as a plain list
- **It's a list, nothing more**: "It's just a list of things I need to do." Today's three (Nushi's morning pick and the dream's), first steps, Later and snoozing, the stale question and the sidebar's count of picks left are gone: what to do and when is the user's. "Not now" is a later due date or Someday. The list has one order, due date first (late ones lead), then the undated by their `from` date, then file order; Today's card shows its first five.
- **Older keys are retired, not removed**: `today`, `step`, `snooze` and `asked` still parse as keys, so an older line keeps its title, and are kept as written, never shown or written new. An item an older beta snoozed shows again.
- **An item is a title and a body**: "A todo item should have a title and body." The body is the item's note file (`note:`), not indented lines in `TODO.md`, so the line writer, Undo and `AGENTS.md`'s open items stay one line an item, and the note keeps a version of its own. Nushi's head (the title and From line) and a chat's quoted words stay as written; the app edits only what follows, through ChangeTodo's `body` op, which names the note's version as listed and is refused when it moved, while the dream runs, and for a `note:` outside `todo/`. Not in the list's Undo. API 176.
- **A click opens it**: the row opens its detail in place, with the notes drawn as Markdown and an Edit box; Open is gone from the row, and the focus chat opens from Chat about this.
- **Paths in the home are links**: a path in the title, the notes or a chat's words that resolves inside the home links to the file; absolute paths, `..` and links out stay text, and a code block in a note never runs.
- **The assistant follows**: it adds only what the user said they will do or asked it to remember, ticks only what they said is done, and never ranks, picks, reorders, re-dates, merges or removes unasked; the dream likewise, and offers no longer suggest adding to the list. A title is short; the why and the files, each named by its path and what it is, go in the note. `todo_add` keeps its argument names.
- **Turned down**: the body as indented lines under the item in `TODO.md` (a rewrite of the line writer and Undo, for hand edits in one file); a second column or full page for the opened item; a three-way merge of a stale save (showing the changed notes before a second Save needs no daemon code); unquoting a chat's words on the first save (it would turn another chat's text into the user's own in the assistant's eyes).
