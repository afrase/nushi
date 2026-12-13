# 0168. The assistant: one endless chat in its own place

Status: accepted, 2026-12-13. Builds on [0008](0008-chats-belong-to-the-agent.md) (the agent's history), [0027](0027-what-lives-only-in-memory.md) (each kind of state in its own file) and [0136](0136-usage-in-the-daemons-sqlite-database.md) (`nushi.db`).

## Context
A coding chat ends when its task does. An assistant that knows the user for months needs a chat that never ends, memory that outlives any one session, and work that runs on a schedule with nobody pressing anything, above all a nightly pass that tidies that memory. People who never want it must never see it. Every agent kind loads a folder's `AGENTS.md`; only Claude takes ACP's `systemPrompt`, and keeps the first one it recorded on resume.

## Decision
- **Opt-in, in its own place**: the assistant is off until turned on in Settings › Assistant. While off, no row, place, menu entry, phone row, folder or daemon work exists, and every list the daemon serves leaves its chat out.
- **One chat, rolled under it**: one ordinary chat record marked `Assistant`, never archived, moved, forked, rewound or deleted. At quiet moments Nushi swaps in a fresh agent session under it (a roll), as Rewind to the first message already does, and keeps the old one in `Earlier`. No context meter, compaction mark or session seam shows.
- **Its home**: `<data>/assistant/home`, the chat's folder and the agent's working folder: `SOUL.md` (the user's own instructions), `MEMORY.md` and `memory/`, `TODO.md`, `schedules/`, `journal/` and `chat/`. It is not a scratch folder and the scratch clean-up never touches it.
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
- **Offers**: `<offer>` lines in a reply, drawn by the app as buttons, switched by the home's `options.json` and carried as `Assistant.offers_off`.
- **Missed runs**: one notice per schedule in the chat, with Run now, and none while offers are off. A failed prompt run is tried once more within its 10 minutes; the dream again after 15 minutes and after an hour.
- **The zone** is read on every tick, so schedules follow a time zone change.
- **Other chats**: `chats_activity` reads a day's work across chats from Nushi's copies, listed while the assistant is on.
- **MCP servers** come through the agent's own config; for Claude, a server for the assistant alone goes in the home's `.mcp.json`.
- **Hidden while off**: the assistant's events reach no client and send no push while it is off.
