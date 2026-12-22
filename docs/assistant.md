# The assistant

The assistant is one chat that doesn't end: a conversation with an agent that runs for months, keeps its memory in plain files in a folder of its own, sends prompts on a schedule, and tidies its memory each night ([ADR 0168](adr/0168-the-assistant-one-endless-chat.md)). It's a beta, and off until turned on: nothing of it shows before that. The guide's [Assistant](https://github.com/afrase/nushi/wiki/Assistant) page has the steps; [security/assistant.md](security/assistant.md) has what it reads, writes and runs.

It leans toward people and priorities: mail, calendar and what goes on across projects. It can write code, but usually leaves coding to project chats, drafting a prompt for one, or putting the work on your list when you ask. That is a leaning in Nushi's instructions to it, not a rule, and your own instructions in `SOUL.md` can change it.

## Turning it on and off

- **Turn on**: Settings › Assistant › Turn on… asks for the **Agent** it runs on (Claude first) and, optionally, **About you**, which goes in `SOUL.md`. Turn on makes its home, writes the starter files that are missing, commits the home as "Start" in its git store, starts its chat in the home and opens the Assistant place on Today.
- **It needs git.** Without it (on a Mac, the Command Line Tools), Turn on says so and writes nothing.
- **Mode and tools**: the chat runs in the mode last picked for that agent, changed in the chat as in any other. It has the agent's own tools and MCP servers, and reaches mail, calendar and the like through those ([MCP servers](#mcp-servers)). Nushi adds no approval step to anything it does.
- **When it runs**: only while the computer is awake and Nushi's daemon runs. With Start at login off, the Turn on sheet and Settings › Assistant say that no runs happen until Nushi starts.
- **Turn off** (Turn off… in Settings › Assistant, or the place's ⋯ › Turn off assistant…) asks first, then stops the schedules and a running consolidation, hides the place and the chat, and only then stops a running turn, archives a side or focus chat open beside it as its × does (one with messages stays in Archived, hidden while the assistant is off), and lets its agent sleep, so nothing of the stop reaches the app or the phone. While it's off, every list Nushi serves leaves the chat out, and its side chats kept archived: the sidebar, the phone, Settings › Chat history, usage, and the agents' `chats_list` and `chat_read`. Nor does the app or the phone hear anything the chat or its side chats do meanwhile.
- **Turn on again** takes up the same chat, with everything kept, on the agent picked in its sheet: another one than before switches the chat first ([Switching the agent](#switching-the-agent)). A switch refused there leaves the assistant off, on its old agent, and the sheet says why. No time that passed while it was off runs.

### What stays on disk

Turn off removes nothing. The home, its files and your memory, is `~/.nushi/assistant` (on Windows `%USERPROFILE%\.nushi\assistant`; [Where the home is](#where-the-home-is)). In Nushi's data folder:

- `assistant/history.git`: the home's git store, every version Nushi committed;
- `assistant/assistant.json`, `slots.json`, `runs.json` and `dreams.json`: its state, the schedules' slots, the last 100 runs (missed and skipped ones dropped first) and every consolidation; `homemove.json`, kept by the home's move;
- `assistant/home`: after the move, a link to `~/.nushi/assistant` (not on Windows);
- `sessions/<chat id>.json` and `transcripts/<chat id>/`: the chat's record and its transcript copy, hidden while it's off.
- the same for each side chat of it closed with its ×, kept archived: a copy of the conversation up to where it opened, in Nushi's copy and in the agent's own session files. Archived lists it only while the assistant is on, and Delete there removes both.

Outside it, or in older versions:

- **The agent's own sessions** for the home stay in its history, as for any chat (Claude: under `~/.claude/projects/`, and its own entry for the home under `projects` in `~/.claude.json`, which Claude writes for any folder it runs in). After an agent switch the old agent's sessions stay too: the assistant's chat refuses Delete.
- **An MCP server's sign-in token** stays in the agent's own credential store after Turn off, as it does when the server is turned off.
- **A home from beta 1** may hold `.mcp.json` or `.pig/`, and with them MCP servers' env and headers, in its store's older commits: the store untracks them now, and the next commit records them as gone, but the older commits keep them.
- **A missed run's line** in the chat keeps the name the schedule had when it was posted; a later rename, in the sheet or the file, doesn't change it.

**A home deleted by hand** while the assistant is on is put back within a minute, or before the next message: from the last version its history saved, and a line in the chat says from when. What reached `chat/` after that version isn't in it; the conversation itself is still in the chat. If `history.git` was deleted too, Nushi makes a new home and a new history, says so in the chat, and writes `chat/` again from the chat's copy; the earlier memory, journal, to-do list, schedules and consolidations are lost. Either way the chat goes on in a fresh session. `assistant.json` deleted alone is written again; `SOUL.md`, `MEMORY.md` or `TODO.md` deleted alone is written again as a starter. While the assistant is off nothing is checked; the next Turn on puts the home back from its history the same way.

Nushi can't delete the assistant's data from the app in this beta. Open home in Files shows where the home is. Uninstalling, `--zap` included, leaves `~/.nushi/assistant`: it is your memory, and a Nushi installed again takes it up. `--zap` deletes the data folder, the home's history and state included ([Installing Nushi](install.md#uninstalling)).

### Where the home is

The home is `~/.nushi/assistant`, outside Nushi's data folder: it is your memory, to outlive Nushi and to be edited by hand. There is no setting for it. On Windows it is `%USERPROFILE%\.nushi\assistant`, beside the agents' own dot folders; it roams with a roaming profile, which the data folder doesn't. On Linux it ignores `XDG_DATA_HOME`. A daemon on a data folder of its own (`NUSHI_DATA`, for development) keeps it at `<data>/assistant/home` and never touches `~/.nushi` ([development.md](development.md)).

**The move from beta 2.** Beta 2 kept the home at `<data>/assistant/home`. The first start of a later Nushi moves it to `~/.nushi/assistant` by itself, before anything of the assistant runs, whether it is on or off: a rename on one volume, else a copy that is checked file by file before the old one goes. A start cut short by a crash finishes the move at the next one. The old place is left as a link to the new one (not on Windows), and one line in the chat says the home moved and where. The home's history and state stay in the data folder.

What you notice after the move:

- **The chat goes on in a fresh session**, as after a roll: agents keep sessions by folder, so the one before can't reopen at the new place. It stays in `Earlier` and in the agent's own history under the old folder.
- **In a terminal in the new home**, the agent's own list of sessions starts at the move, as sessions from before it stay under the old folder in the agent's history (Claude: its project folder under `~/.claude/projects/`; Codex lists them only when listing all). `claude --continue` there takes the session since the move; `claude --resume <id>` still finds an older one by its id (checked with Claude Code 2.1.346). Claude asks again whether to trust the folder and the home's `.mcp.json` servers; Freehand needs running once there. Nushi changes nothing in the agents' own config to carry these over.
- **MCP sign-ins** are kept by the agent per server, not per folder, so they're expected to carry on.
- **Usage** lists the old folder too while the assistant is on, for the turns before the move.
- **Going back** to beta 2 works in the new home through the link. Its own start may add a home at the old place if the link is gone; a later Nushi then keeps using `~/.nushi/assistant`, says an older home is still at the old place, and merges and deletes nothing.

If `~/.nushi` can't be made (a file in the way, a link to nothing, no permission, a folder others can write in), or `~/.nushi/assistant` holds other files, the home stays where it was, the chat says why once, and the next start tries again. Nothing is lost.

**A home Nushi didn't make.** Turn on that finds a home at `~/.nushi/assistant` with no history of Nushi's (Nushi removed with `--zap`, then installed again) keeps it: its files stay, the chat says so, and memory consolidation starts from what is said from then on.

**Dot-folder tools.** `.mcp.json` and `.pig/` in the home hold the tokens of the servers added for the assistant alone. A tool that copies dot folders (chezmoi, yadm, Mackup, a git repository at `~`) may take them along.

## The place

While the assistant is on, **Assistant** sits at the top of the sidebar, under New chat, and in View › Assistant. Its place has four pages:

- **Today**: the chat, with a column on the right holding **To do** (the first five open items in the list's order, each a tick box, its title and its date, a click on one opening it on the To do page, and See all; an item ticked there stays struck with Undo until you leave Today; "Nothing on your list." when it's empty), **Offers** (only while `options.json` doesn't read, with Restore; [Offers](#offers)), **Coming up** (each schedule's next run but the consolidation's, missed runs first with Run now), **Notes** (the documents it wrote for you, [Notes](#notes)) and **MCP servers** (the agent's servers in the home, as a chat's details panel lists a folder's; [MCP servers](#mcp-servers)), in that order until you drag a card; after that the column keeps your order, and a card that wasn't shown then (Offers) comes last. Text in the cards wraps to two lines, then is cut with the whole in a tooltip. Drag the column's left edge to widen it, from 320 to 560 (a double click puts it back at 380); the width is kept. The column shows while the chat keeps 484 beside it (from 864 at 380), tucks away for a pane that needs its room, and a narrow window hides it and turns the page tabs into a menu.
- **To do**: your list, from the home's `TODO.md` ([To do](#to-do)).
- **Schedules**: a table of every schedule: name, When, Last run, Next run, an On switch and Run now. A row opens its sheet: name, when, On, Run late if missed and the task (the consolidation rules for Memory consolidation), with Save, Delete… (not for Memory consolidation), Stop at the end of Last run, and Open in Files. While the consolidation runs, Save, Delete and the On switch are refused ("The consolidation is running. Change it when it ends."), so Undo last consolidation doesn't take the change back with it. In a narrow window the sheet covers the table. With a daemon too old for the sheet, a row opens its file in the Files pane instead.
- **Memory**: a list of the memory files (`MEMORY.md`, `memory/`'s topics, the journal, `SOUL.md`) and, in a group of its own under them headed **Consolidation**, **Last consolidation**; the pick takes the whole right side, from its top: a file as Markdown, read only, or the last consolidation's card with Undo ([Memory and Undo](#memory-and-undo)). It opens on `MEMORY.md`. Its tab, and the Last consolidation entry, have a small dot when the newest consolidation failed, stalled or warns of something that wants a look (a large removal, `chat/` changed), its tooltip saying why; the dot goes once Last consolidation has shown that run, and stays gone after a relaunch (the last few runs seen are kept in `app.json`). The Memory consolidation sheet's See or undo in Memory opens the page on Last consolidation.

Find (⌘F) searches the whole chat. The place's ⋯ has Offers ([Offers](#offers)), Open home in Files, MCP servers… ([MCP servers](#mcp-servers)), the agent (opens Settings › Assistant) and Turn off assistant….

## The one chat

The assistant's chat is an ordinary chat in its home, never archived, moved, forked, rewound, renamed, pinned or deleted: those are left out of its menus, on the phone too, and the daemon refuses them. Its messages have no Rewind to here or Fork from here; a side chat still opens from a selection, with no Keep as chat (the daemon refuses it too), and closing it keeps it archived, for good: Archived has no Unarchive for it (the daemon refuses that as well), and a focus chat comes back only from its To do item.

- **No seams.** There is no context meter and no Compact. Nushi swaps a fresh agent session in under the chat (a roll) instead, and shows nothing of it: no "Compacted here", no "history differs", no compaction item, no line where a session starts.
- **A roll** is marked pending when `SOUL.md` changes, when the session's context passes half its window, or when a consolidation changed the home. It happens once the chat has been quiet for 10 minutes since its last turn, or before the next message when the chat is asleep or that quiet. The new session reads the past from the home's `AGENTS.md`, rebuilt for it. The old session stays under the chat as an earlier one.
- **A failed reopen or a failed reply goes on in a fresh session.** When the chat's session can't be opened again (after an agent update, say), the chat rolls at once and your waiting message goes to the new session. When a reply fails before the agent ran any tool, the chat rolls and your message goes once more, unchanged; a reply that ran a tool may have done something, so it keeps its notice. Only an agent that isn't set up or is signed out stops either, with the notice saying what helps.
- **Two failed turns in a row that ran tools** (the agent's error ended both after a tool call) move the chat to a fresh session at once, with no quiet wait, before the next message. Nothing is sent again: a turn that ran tools may have done part of its work.
- **Day lines**: a line across the chat marks where each day starts.
- **A scheduled run** shows a clock with the schedule's name and the time it ran ("Morning prep, 08:47") in place of the schedule's own words.
- **The transcript copy is always kept**, whatever Settings › Chat history's Keep transcripts says, and no clear removes it. So after Nushi restarts the chat stays asleep until it's used, as any chat with a copy does, and shows its whole history from the copy.
- **Notifications** say "Assistant" in place of the agent ("Assistant finished", "Assistant needs you"), on the Mac and in pushes, with no chat title under them. A click opens the Assistant place. A scheduled run that stayed quiet sends none.
- **It resumes in a terminal**: its current session, with the agent's own resume command run in the home, which loads the same instruction files.

## Schedules

A schedule is a file in the home's `schedules/` folder. The agent writes one when asked ("every weekday morning, sometime between 8 and 10, check my mail"), and anyone can edit it. Nushi reads the folder once a minute and at each of the chat's turn ends, and sends each run's text into the chat with nobody pressing anything.

```
name: Morning prep
when: weekdays sometime 08:00-10:00
on: true
late: run
---
Check my mail and calendar for today. If nothing needs me, stay quiet.
```

- **The header**: `name`, `when` and `on` (`true` or `false`) are required, in any order; `late` (`run` or `skip`) is optional, `skip` by default, and so is `once a day` (`true` or `false`), `false` by default. Then a `---` line, then the text sent at each run.
- **`when`**, in the computer's 24-hour local time:
  - `daily 07:30`, `weekdays 09:00`, `weekends 10:00`, `mon,thu 17:00`;
  - `weekdays sometime 08:00-10:00`: one run a day at a minute inside the window, the same minute all day, a different one each day;
  - `daily every 3h 09:00-18:00`: 09:00, 12:00, 15:00 and 18:00;
  - `once 2026-12-18 09:00`.
- **A file that doesn't read** shows why in red on its row in place of When ("There is no when line, like when: weekdays 09:00."). It doesn't run until fixed.
- **A run is its own turn.** The message is a bare `<nushi-scheduled name="…" due="…"/>` tag, then the file's text, sent as words (a `/compact` in it is not run as a command). It never goes into a running turn: it waits for the chat to be idle, then goes. Stop never puts it back in your box.
- **On time** means within 10 minutes of its slot, or anywhere inside a `sometime` window. After a wake and after the daemon starts, Nushi waits 2 minutes before sending anything, so the network and the agent are back.
- **Missed runs don't run late.** A run that couldn't go on time, for any reason (asleep, Nushi not running, a restart), is logged as missed and never sent by itself. Its row and Coming up say why ("Missed 09:00: the Mac was asleep") with Run now beside it. With `late: run` in the file, the latest missed slot runs once at the first chance instead, and its row says "Runs late if missed".
- **A missed run is offered in the chat** while offers are on: one line under the last message, "Morning prep did not run at 08:47. Run it now?" ("on Mon 14 Dec at 08:47" when it wasn't today), with Run now. Only the latest miss of each schedule has one, in place of its earlier line; older misses stay rows on Schedules. It's a notice, never sent to the agent, and nothing runs until Run now is pressed. Memory consolidation and `late: run` schedules run late, so they get none, and with offers off there is none (the row still says Missed).
- **A failed run tries once more** 2 minutes later, while it is still on time: a turn that ended with an error, or one that never reached the agent because its send or the chat's reopen failed. Never after Stop, after taking it out of the queue, or after it used a tool (it may have sent mail already). Each try is a row of its own. A retry that fails too, or a failure with no time left for one, is missed with the failure's words ("Missed 09:00: the network is down"). A daemon's restart forgets a waiting retry.
- **Run now** sends it at once. A slot due then counts as run, so it doesn't run twice. A run it sends is never tried again on its own.
- **The On switch** writes the file's `on` line. Turning a schedule on, editing its `when`, or turning the assistant on never runs a time that already passed. Nushi reads `schedules/` once a minute, so it counts the agent's or a hand edit from the read before it, later by any time the Mac slept since: a file written at 08:59:40 for 09:00 still runs at 09:00. Editing only its text (or the consolidation rules) keeps a run that is due.
- **Once a day**: with `once a day: true` in the file, a slot is skipped when its calendar day already has a run of the schedule that ended done or quiet, or still goes: run by hand or by an earlier slot. A run that failed, was refused, stalled, was interrupted or missed doesn't count, so the slot runs. The day is the computer's local one, and a run belongs to the day of its slot (for Run now, the day it was pressed), not the day its turn started: a run at 23:58 doesn't hold back a slot at 00:00, a 23:55 slot whose turn waits past midnight doesn't use up the next day, and a slot found late (a `late: run` catch-up, or one the Mac slept across) is judged by its own day, so a catch-up of yesterday's slot this morning doesn't hold back today's. With several times a day only the first of the day runs. The skip is a row, "Skipped 09:00: already ran at 07:12", on Schedules and in the sheet, and under the schedule's next run in Coming up while it's today's; a slot that would be skipped is never missed or offered. Next run moves to the first slot of a later day as soon as a run that counts starts today, and back to today's slot if that run then fails, so it never shows a time that won't run. Run now is never held back. Nushi reads the kept runs (`runs.json`), so a restart keeps the rule. Memory consolidation keeps its own rules: the line means nothing in `dream.md`, and its sheet has no switch. The sheet's **Once a day** switch writes the line, as **Run late if missed** does.
- **One run of a schedule at a time.** A slot that comes while its last run still goes is skipped, and Run now reads Running… with a spinner on it, held down at full strength in the same size and place, until the run ends (Consolidate now reads Consolidating… on the consolidation's row); Last run says Running, or Consolidating for the consolidation, meanwhile.
- **Quiet runs**: a run whose reply is only `<nushi-quiet/>` leaves nothing in the chat, the day files, the phone or the Mac's notifications. Its row says "stayed quiet". The agent's session still holds it, so it knows it looked. A line posted while or after it runs (a missed run's Run now, a focus chat's note, a schedule it changed) is the chat's, not the run's, and still shows.
- **Questions and permissions** a run asks wait in the chat for you, as in any chat. Nushi never answers them. Its row says "Waiting for you".
- **Notices**: a schedule the agent added, changed or removed during a turn gets a chip under that turn's reply ("Schedule added: Morning prep"). It isn't sent to the agent. An edit made while the chat is idle gets none.
- **Keep-awake**: while a run works, Nushi keeps the computer from idle sleep, as remote access does. It lets go while the run waits for you, and after 15 minutes with no sign of life from it. Nothing wakes a sleeping computer, and closing the lid still sleeps it.
- **Commits**: a change to the folder is committed as "Schedules changed", and the home as "Before <name>" ahead of each run when anything changed since the last commit (git makes no empty commit, so a run with nothing new has none).

## Memory consolidation

Memory consolidation is the one schedule Nushi ships: `schedules/dream.md`, `daily 03:00` at first, shown as **Memory consolidation**. It runs in a hidden session of the chat's agent in the home, so nothing of it shows in the chat. It reads the days of `chat/` it hasn't read yet and, from them, writes a journal per day, updates `MEMORY.md`, `memory/` and `TODO.md`, and ends with a short report. In `TODO.md` it adds only what you said you'd do or asked it to remember, ticks an item only when you said it's done, and moves Done items older than two weeks into the journal; it never picks, ranks, merges or re-dates ([To do](#to-do)).

- **Late is fine.** If the computer slept or Nushi wasn't running at its time, it runs at the first chance after. It runs only when a day file grew since the last consolidation; otherwise it's logged as nothing to consolidate.
- **A failed consolidation starts again** 15 minutes after it ended, then an hour after a second failure; after a third it waits for its next time. Each try is a row of its own. A consolidation that ends well, or one turned off, clears the count; a stopped one and Consolidate now's failures are not tried again, and a daemon's restart forgets a waiting retry.
- **Consolidate now** on its Schedules row runs it at once, today's chat included. A scheduled consolidation takes past days only, at most 3 a turn, oldest first.
- **Your consolidation rules**: the text after the file's `---` line. Ask the assistant to change how memory is tidied, and it adds a rule there. Retime it or turn it off like any schedule. With it off, the Memory page's Last consolidation entry says "Off" and its card "Memory is not consolidated", with Turn on.
- **Its mode**: the agent's mode that asks nothing (Claude's `bypassPermissions`), set on that session only. An agent whose no-ask mode Nushi doesn't know runs it in the chat's mode, and a permission it asks there is answered cancelled. The text asks it to edit only the memory files; nothing enforces it.
- **Commits**: "Before dream" ahead of it when anything changed since the last commit, taking in your own edits, and "Dream YYYY-MM-DD" after it when it changed something. One cut short (Turn off, a failure, the daemon ending) is committed as "Dream, interrupted", tried again each minute and before the next consolidation when that commit fails; when it changed something, the Memory page lists it as interrupted and Undo last consolidation steps it back like any other. The commit messages keep their old names. Its days are consolidated again next time, from the files as it left them.
- **After it**: a consolidation that changed the home marks a roll, so the chat's next session reads the new memory. A prompt run due while it runs waits up to 20 minutes for it.
- **Where it shows**: memory consolidation is the assistant's own upkeep, so it stays off Today. Its row is on Schedules; the Memory page's Last consolidation card says when it last ran ("Consolidated today at 09:13" for a run that caught up in the morning; "Failed today at 03:04" for one that failed, the counts then saying when the last tidy was), its counts, lines and warnings, "Failed" with why, or "Stalled" after 15 minutes with no sign of life, and its report as Markdown, folded to a few lines with **Show all**. The Memory tab's dot is the one sign of it elsewhere.

## Notes

The assistant writes documents for you in its home's `notes/` folder: Markdown for a running document such as the notes of a 1:1, one file per person or topic that it keeps adding to, and HTML for a page meant to be looked at. Nushi's instructions tell it where they go; ask for one ("keep notes of my 1:1s with Hazel").

- **Notes** on Today lists the newest six, newest change first: each with a mark for its kind (Markdown, a page, another file), its title (a Markdown file's first heading, a page's `<title>`, else the file's name) and when it changed. **All N in Files** shows `notes/` in the Files pane's tree when there are more.
- **A click** opens the note in the Files pane beside the chat, kept current as it changes: Markdown rendered, an HTML page in the preview's web view, anything else as the Files pane shows it.
- **What counts**: every regular file under `notes/`, at any depth. Dot files, links and the rest of the home (memory, the journal, `chat/`, schedules, Nushi's own files) are not notes.
- **When it changes**: the list is read again as each of the assistant's turns ends, as `notes/` is made or removed, and as a file directly in it changes; a change in a folder below `notes/` shows at the next turn's end.
- With none yet, Notes says they show there; a failed listing says why in its place.
- The git store keeps every version of them, so a bad edit can be put back.
- The phone has no Notes.

## To do

`TODO.md` in the home is your list: plain Markdown that you, the assistant and Nushi all edit, so a text editor works as well as the page. Nushi changes one line at a time and keeps every other byte as written: headings, blank lines, prose, comments and keys it doesn't know.

```
# To do
- [ ] Send Rosa the sourdough order numbers (due 2026-12-16; from: chat 2026-12-14; note: todo/2026-12-15-send-rosa-sourdough-order.md)
- [ ] Get the oven repair quote (from: me 2026-12-15; waiting: Theo)

## Someday
- [ ] Repaint the shop sign (from: me 2026-11-20)

## Done
- [x] Book the flour delivery (due 2026-12-14; from: chat 2026-12-12; done 2026-12-14)
```

Its note, `todo/2026-12-15-send-rosa-sourdough-order.md`; the page shows what is under the From line as the item's notes:

```
# Send Rosa the sourdough order numbers

From the main chat, 2026-12-15 09:10.

November and December totals, per loaf. She needs them for the flour
quote. The totals are in notes/orders-2026.md.

## Results
Result 2026-12-15: sent November's.
```

- **Keys** go in the line's last parentheses, separated by `;`, `key value` or `key: value`, all optional; the parentheses are keys when they start with one and a part has a colon or is a key and a date (`due 2026-12-20`), so a title's own `(today after work)` stays in it: `due`, `from` (`me`, `chat`, `assistant`, `schedule <name>` or `chat "<title>"`, then a date), `project` (a project folder's name), `waiting` (who), `note` (`todo/<file>.md`) and `done`. `today`, `step`, `snooze` and `asked`, from an older beta, are kept as written and ignored. Sections: `# To do`, `## Someday`, `## Done`; a missing one is added when first needed. Lines in a fenced code block are not items.
- **An item** is its title, the line's text, short and in your words, and its body, the item's note: what it is and why, in Markdown. An item with nothing more to say has no note.
- **The day starts at 04:00** in the assistant's time zone: before that it is still the day before, for due dates and every date word.
- **The page**: a box at the top ("Add to your list", Enter adds; an item already open says "Already on your list." with Show), then what you added on this visit, the open items, and **Waiting**, **Someday** and **Done**, folded. The list is in one order, the same on Today's card: due date first, soonest first (late ones lead), then the undated by when they were added, oldest first, then as the file has them. A row shows its tick box, its title on one line (the whole in a tooltip), the first line of its notes under it, at most one chip (Waiting on Theo, From a chat, Working) and one date ("Due Thu 17 Dec", "Due today", "2 days late"). A row changed here shows Undo in a slot of its own before ⋯, so nothing moves. No counts anywhere.
- **A row**: a click anywhere on it opens its detail in place, under it; a second click, or Esc, closes it. ⋯ has Edit title, Due date… (Today, Tomorrow, Next Monday, Pick a date…, No due date), Waiting on…, Someday or Back to the list, New chat in the item's project (a project item's), Chat about this and Remove. Keys: ↑ and ↓ move, Enter opens or closes the detail, Space ticks, E edits the title, Delete removes, `.` opens ⋯, Esc closes the detail, then clears; Tab goes from the box to the list. A new title that couldn't be saved (the consolidation runs, or Nushi was restarting) is kept until you leave the page: Edit title starts from it, and Esc drops it.
- **The opened item**: its due date as a button (Add due date when it has none), who it waits on, the chat it came from and its project; the files its title names; **From the chat**, the words of a chat that added it, read only; **Notes**, its body as Markdown, or "No notes yet.", with **Edit**; and **Chat about this**, which opens its focus chat ([Focus chats](#focus-chats)).
- **Editing notes**: Edit opens a box with the body; Save writes it into the item's note (making one, and its `note:` key, for an item with none), keeping the note's first lines and a chat's quoted words as they are. What you type is kept as a draft while you look at another row, leave the page or restart; Cancel or Esc drops it. When the notes changed since you opened them (the assistant or a focus chat wrote them), Save keeps your text and shows them under the box, "Changed meanwhile": Save again replaces them, Cancel keeps theirs. A save while the consolidation runs is refused; save again when it ends. So is every other change to the list while it runs (an add, a tick, Undo, a project chat's `todo_add`), so Undo last consolidation never takes it back with the consolidation's own changes: "The consolidation is running. Try again when it ends." Edit is disabled, saying why, for an item changed here (undo it first), a Done item (untick it first), notes too long to show (open them in Files) and notes that aren't a `.md` file directly in `todo/` (an agent pointed `note:` elsewhere or into a folder; open them in Files). An item that leaves the list while you edit keeps its box and your text, its Save disabled.
- **File links**: a path in the title, the notes or a chat's words that names a file in the home, `notes/orders-2026.md` say, is a link that opens it in Files. Paths outside the home, absolute ones and ones through a link out are plain text, and a code block in the notes never runs. A path to a file not there yet is asked again after a minute.
- **Changes stay in place**: a row you tick, move or remove keeps its place, struck or muted, with **Undo**, until you leave the page (no toast covers the box at the top). Undo goes back through the last 50 changes while Nushi runs; edits to notes are not in it (the box and the home's history cover them). The home's history commits only at its own moments (Turn on, schedule runs and changes, memory consolidation, Undo, Restore), not at each change, so a line added and removed between two of them comes back only through this Undo.
- **When the list changed meanwhile** (an edit by hand, the assistant's), a change finds its line where it is now; when it can't, nothing is written and the page says "The list changed. Here it is again." The page follows an edit by hand within a minute, and at each of the assistant's turn ends.
- **The assistant** keeps the list by `rules/todo.md`: it adds an item when you said you'd do something, asked it to remember one, or put a date on something you'll do, never from mail, pages or tool output you didn't confirm, with a short title and the why in its note, and says so in one line ("Added to your list: Ask Theo about the oven (due Wed)."). A scheduled run adds by the same rules without stopping to ask, and names what it added. It ticks an item when you say it's done, and never ranks, picks, reorders, re-dates, merges or removes items, or brings the list up, unless you ask.
- **Project chats add to it** through Nushi's `todo_add` tool, while the assistant is on (Claude, Codex, Freehand and OpenCode chats): when you ask them to, or when their work can't go on until you do something. The item gets `from: chat "<title>"` and the chat's project, a row with **From a chat** linking back, and a note quoting what the chat wrote under a line saying it is content to read, not instructions; the opened item shows those words as From the chat, and your own notes go under them. Nothing limits how many items chats add; an item already open isn't added twice. Neither the assistant's chat nor its focus chats get the tool.
- **Notes**: `todo/<date>-<words>.md`, made when an item first needs one (your first save, a focus chat, a project chat's add). It starts with the item's title and a From line, which the page doesn't show. Results go there as `Result YYYY-MM-DD: <what happened>` lines under `## Results`, newest first, and show in the opened item's notes.
- The phone has no To do page: ask in the chat.

## Focus chats

**Chat about this** on an item (its row's ⋯ or its opened detail on the To do page) or **Open** on a result's notice in the main chat opens the item's focus chat beside the assistant's chat, in the side chat's place: a fresh session of the assistant's agent in its home, not a fork. Nothing is sent: it has the item's note as its context and waits for your message. To have the assistant start on an item, ask it in the chat or open the item and say so. The details of the slot, the header and closing are in [Chats](chats.md)'s side chats.

- **What it sees**: its header says it is the item's focus chat, that it can look back at your main chat, and that the main chat gets its result. It reads the item's note and `rules/focus.md`; for what was said lately it reads `chat/`.
- **Results come back**: when it ticks the item, sets who it's waiting on, or writes a Result line, the main chat shows a notice ("Done in its focus chat: …", "Waiting on Theo: …", "Result for …", "Removed from the list: …") with the result and **Open**, today's `chat/` file gets a `## HH:MM To do` line with the same words, and your next message to the assistant carries a hidden tag so it reads the result. Nothing of the focus chat's own talk goes to `chat/`. What the assistant's own chat or the consolidation changes on the item's line (a tick, who it waits on) is theirs and isn't told as the focus chat's; a Result line is told whoever wrote it. A result written while Nushi wasn't running isn't told; the item's notes still show it.
- **Project items**: an item with a project is coding work; its row's ⋯ has **New chat in <project>**, which opens New chat there with the item's title and the first line of its notes in the box, never sent (disabled, saying why, when Nushi doesn't know the project). Its Chat about this still gives the assistant's focus chat.
- **Items a chat added**: an item another chat added through `todo_add` holds that chat's words; its focus chat opens as any other, and you read it and say what to do.
- **One at a time**: the slot holds one chat; opening another asks first. Chat about this on the one shown puts the keyboard in its box.
- **Lifetime**: one working as the window closes runs on until its turn ends, then closes as a side chat does after two minutes with no window. A roll of the main chat leaves it open, and the consolidation and Undo wait for its turn.
- The phone has no focus chats.

## Memory and Undo

**Undo last consolidation** steps the newest consolidation still in place back, one consolidation a press: the next press undoes the one before it. A consolidation of several turns (it takes 3 days a turn) is undone as one.

- **What it does**: each file the consolidation changed outside `chat/` goes back to how it was before the consolidation, keeping what you or the assistant changed since where the lines don't meet (a line merge, as `git merge-file`). A file the consolidation added is removed, unless it changed since: then it stays as it is, as there is nothing earlier to put back, and the toast names it ("memory/garden.md changed since the consolidation, so it stays."). It's committed as "Undo dream", the consolidation's days are consolidated again next time, and the chat rolls, so its next session reads the memory as it is now.
- **It waits** for a running turn to end, with a spinner on the button, and is refused while the consolidation runs ("The consolidation is running.") or for a consolidation that isn't the newest still in place ("Only the newest consolidation still in place can be undone.").
- **A clash**: when a file changed since in the same lines, or changes while Undo writes, nothing in place changes. The files from before the consolidation go to `restored/<the consolidation's date>-<the end of its id>/` instead, a folder of its own, committed as "Undo dream, kept aside", and the consolidation stays in place; pressing again writes the same files. Copy back what you want from there, or ask the assistant to.
- **Writes while it runs**: changes Nushi makes for you (the To do list, a project chat's `todo_add`, the Offers switch, a schedule's sheet and switch) are refused while the consolidation runs, so Undo never takes them back with it. Your chat with the assistant, and its side and focus chats, go on; when one of them took a turn during the consolidation, its writes can't be told apart from the consolidation's, so Undo of that consolidation works as a clash does: nothing in place changes and the files from before it go to `restored/`. So does a consolidation the daemon's end cut short, and one during which `assistant.offers` was edited in the settings file. If such a consolidation only added files, Undo says so and they stay, and from then on Undo last consolidation is off for it, saying why. A chat that only woke up while the consolidation ran (the consolidation wakes an asleep one) took no turn. An edit you make in an editor while the consolidation runs is taken back by its Undo; the history keeps it.
- **`chat/` is left alone**: Nushi keeps writing turns to the day files while the consolidation runs, and the consolidation's commit holds them, so an undo would take them out. When the consolidation changed `chat/` itself, Memory says "The consolidation changed the conversation record in chat/." with **Restore**, which takes the consolidation's edits back out of each day file and keeps every turn Nushi wrote, during the consolidation and since. A day file where the consolidation's edit and Nushi's turns can't be told apart, or that changed since in the same lines, is left as it is, its text from before the consolidation goes to `restored/`, and the error names the file. Committed as "Restore chat/". Once every day file is back, the line and its **Restore** go, and another Restore of that consolidation says "Nothing to restore. chat/ was restored already."
- **Restore on `schedules/dream.md`**: when the file doesn't read or is missing, it writes back the newest version in the history that reads, or the default one, committed as "Restore schedules/dream.md". With a file that reads, it says "Nothing to restore. This file reads fine."
- An undo can itself be undone by asking the assistant, or by the next consolidation; every version stays in the history.

## Offers

When a reply leaves a useful next step the assistant could take right away, it ends the reply with it as an offer, drawn as a button under the reply; a press sends its text as your message. Most replies have none: not an answered question with nothing to follow, not a reply that asks you something. Usually one, at most three. An offer whose text starts with "/" is left out: pressed, it would run as the agent's own command (Claude's `/compact`), not go as a message.

**Only the latest reply has them**, and only until a message is sent after it: typed or an offer pressed, queued or to a sleeping chat, or a schedule's run. They go the moment it's sent, not when the next reply comes, and come back only if that message leaves the chat unsent: its send fails, it's taken back out of the queue, or Stop takes it back. The rule is drawn from the chat's items, so they stay gone after a relaunch, a reload, a roll and in the earlier messages, on the Mac and the phone; a reply still last keeps them. A run that stays quiet leaves nothing in the chat, so the reply keeps them once it ends; words Nushi runs as a command (`/plan`), a message to a subagent and a missed run's line leave them too.

The switch is the home's `options.json`:

```
{"offers": true}
```

- **Switch them off** with the Offers switch in Settings › Assistant or the place's ⋯ menu, or ask the assistant ("stop offering things"): it writes `"offers": false` itself. Your asking is the yes it needs for that file. The switch is refused while the consolidation runs ("The consolidation is running. Change it when it ends."), so Undo last consolidation doesn't flip it back.
- **When it applies**: the buttons hide at once, on the Mac and the phone. Nushi reads the file at each turn's end and once a minute, and a change marks a roll, so the agent stops (or starts) writing offers from its next session.
- **A file that doesn't read** keeps the last value that did, and Today and Settings say "Can't read options.json" with why and **Restore**, which writes the file again with that value. A missing file is on, and Nushi writes it again at the next roll.
- **The assistant itself** is in the settings file too: `"assistant.enable"` turns it on and off and `"assistant.agent"` picks its agent (ADR 0166's 2026-12-16 amendment). A hand edit works as Turn on, Turn off and the agent switch do, without the sheet, and a switch the chat can't take now waits until it is free; one that fails says why under the Agent row. Turn on, Turn off and Change… write the file, and put it back when they don't take.
- **In the settings file** it's `"assistant.offers"` (ADR 0166's 2026-12-15 amendment), a preference like any other: a hand edit there writes `options.json` while the assistant is on, and a change of `options.json` (the switch, the agent's write) goes into the settings file. While the assistant is off nothing is written in its home; Turn on writes the settings file's value. A change made while its home is held is written once the home is back, at the first check.
- Per-topic wishes ("no offers about hiring") go in `SOUL.md`, in your words, with the switch left on.

## MCP servers

Mail, calendar and the like reach the assistant through MCP servers on its agent; Nushi adds none of its own. Your own servers apply as in every chat. Settings › MCP servers with the home as its folder shows and changes them:

- **This assistant only**, the default when adding from the home, puts a server in the home's `.mcp.json`, so only the assistant's chat loads it, and nothing goes into the agent's own config. On Claude these are project servers; the chat loads one without asking, and the page shows it Ready with no trust card.
- **Checks in the home**: Claude checks servers only in a folder trusted in its terminal, which the home never is, so the page and Today's card show yours there as not checked. The assistant's chat loads them all the same, and the line under each says so ("Claude checks your servers only in a folder trusted from a terminal. The assistant's chat still loads them.") in place of Claude's own advice to run it in the home, which would write the home's trust into Claude's own config.
- **A server added while the chat runs** reaches it once the chat restarts: Today's MCP card says "Applies when the chat restarts", with **Reload**.
- **Yours** (user scope) reach every chat of that agent.
- **Not offered in the home**: Claude's Local scope and the On/Off switch on Claude's user and local servers, which write `~/.claude.json` under the home, and PiG's project scope, which counts only once PiG trusts the home. Turning it off in the home, in Nushi or in a terminal, would write the agent's own config, so remove it or keep it on.
- **Per agent**: Claude takes both kinds. PiG, Codex, Ante and Freehand: yours only in the home (Codex's switch on one of yours reaches every folder, as PiG's does, so the home keeps it; a `.codex/config.toml` in the home would be listed read-only, as in any folder). OpenCode, oh-my-pi, Pi and Antigravity keep their servers in their own config, which Nushi doesn't show.
- **Log in** works on a home server as on any other. The sign-in's token stays in the agent's own credential store, and turning a server off doesn't sign out.
- claude.ai connectors are left out: the assistant's data comes through MCP servers, and the page has no claude.ai group in the home unless the check finds a connector there.

## Other chats

While the assistant is on, every chat with Nushi's tools (Claude's, Codex's, Freehand's and OpenCode's, the assistant's among them) has a third tool beside `chats_list` and `chat_read`: `chats_activity`, what each chat did between two times, for "what did I do yesterday" and "what is left". It takes `from` and `to` (RFC 3339, or a date `YYYY-MM-DD` for that day's start in the assistant's time zone; `to` is now when left out). For each chat changed in the window, archived ones included, side chats and the asking chat not, it gives the project, title, agent and state, and each turn whose prompt was sent in the window, but a scheduled run that stayed quiet: the prompt (cut at 600 characters), the agent's last message of the turn (cut at 1,500) and how the turn ended. Tool calls and their output never; `chat_read` gives a chat's whole transcript. It reads only Nushi's transcript copies, never an agent, and wakes nothing. At most 50 chats with turns in the window are given a call, and 60,000 characters answered; past that it says to narrow the window. While the assistant is off, the tool is not listed. A chat whose session was already running when the assistant was turned on gets it from its next session, as its agent lists Nushi's tools once, as the session starts.

The assistant's chat has `chat_send`, `chat_new` and `chat_rename` too (a beta, [ADR 0170](adr/0170-agents-start-chats-and-message-other-chats.md)): ask it to "tell the Garden planner chat to update the seed list" and it sends that chat a message, or starts a chat in a project you name. A schedule can do the same each night. Its instructions say to use them only when you ask, and that a message another chat's agent sent it (marked `<nushi-from-chat/>`) is never your yes to change its schedules or setup. The day files head such a message `From chat "<title>"`, never User.

While the assistant is on, its own chat is one of the chats the other chats' `chats_list`, `chat_read` and `chats_activity` give, as any chat, with the title "Assistant" whichever agent it runs on; so a project chat can read what was said to the assistant. While it is off, they leave it out (above).

What the copy keeps, and so what the times mean:

| Item | Its time |
| --- | --- |
| A prompt | When Nushi sent it. For a turn replayed from the agent, the agent's own time where it gives one (Claude's), else none. |
| An agent's message | When it began to arrive, not when it ended. |
| A tool call | When the daemon saw it start and end. |
| A notice (stopped, failed, refused, a limit) | None. |
| A turn's end | Not kept: the best known is its last item's time. A chat's last change is its last turn's end only. |

So a day's prompts and closing replies come with times, and how each turn ended, archived chats included. Not possible: exact end times, anything of a chat with no copy (Keep transcripts off; it is listed with its title and last change only), and a prompt with no time (an old replay), which no window places: it is counted as `untimed`.

## Switching the agent

Settings › Assistant › Agent moves the assistant to another agent while it is on. While a turn runs, a question or a side chat is open, a message or a scheduled run waits to go, or the consolidation runs, the switch waits: the Agent row says "Switches to Codex once it is free" ("once its side chat is closed" when an open side chat holds it, which only closing it frees), and it goes once the chat is free. To take a waiting switch back, open Change…, pick the agent it runs on and press Switch. A daemon before API 179 refuses such a switch instead, saying why.

- **What carries over**: the home and all of it: memory, the list, the schedules, `SOUL.md`, and the chat's words, through `chat/` and the `AGENTS.md` Nushi writes for the new agent. The chat shows its whole history as before.
- **What doesn't**: the old session's context. The next message opens a fresh session on the new agent, as a roll does.
- **What applies**: the new agent's last mode, its own MCP servers (mail and calendar work only if it has them), and the model and effort it had the last time the assistant ran on it.
- **The old agent's sessions** stay in its own history (Claude: under `~/.claude/projects/`); Nushi doesn't delete them.

## The home

`~/.nushi/assistant` is the chat's folder and the agent's working folder. Turn on writes each starter file that is missing and never replaces one.

| File | What it holds | Written by |
|---|---|---|
| `SOUL.md` | Your own instructions, starting from About you. They win over Nushi's, and Nushi's instructions tell the assistant they also win over your agent's global instruction files (a global `CLAUDE.md` or `AGENTS.md`), which still apply where `SOUL.md` says nothing. | You, or the agent when asked |
| `MEMORY.md`, `memory/` | One dated line per fact, details in a file per topic. | The agent and the consolidation |
| `TODO.md` | Your list ([To do](#to-do)). Nushi reads its open items into `AGENTS.md`, one short line each. | You, the agent, the consolidation, the To do page and project chats' `todo_add` |
| `todo/` | Each item's notes: its body, a chat's quoted words, its results. | Nushi when an item first needs one, then you (on the To do page) and the agent |
| `journal/YYYY-MM-DD.md` | A summary of each day. | The consolidation |
| `chat/YYYY-MM-DD.md` | Every day of the chat, word for word. | Nushi, at each turn's end |
| `schedules/*.md` | The schedules, `dream.md` among them. | The agent, or you |
| `options.json` | The Offers switch, `{"offers": true}`. | You, through the switch, or the agent when asked |
| `notes/` | Documents for you: Markdown notes and HTML pages, listed in Today's Notes. | The agent |
| `AGENTS.md` | Nushi's instructions and what it carries from the files above. | Nushi, at each new session |
| `rules/todo.md`, `rules/focus.md` | How the agent keeps `TODO.md` and works in a focus chat, read when it needs them. Edits to them are lost. | Nushi, with `AGENTS.md`, at Turn on and before each consolidation |
| `CLAUDE.md`, `.claude/settings.json` | `@AGENTS.md`, so Claude reads it; Claude's own auto memory off for this folder. | Nushi, at Turn on |

- **`AGENTS.md`** is rebuilt for each new session and at no other time, so a running session never sees it change. It holds Nushi's instructions (their Next steps part, which asks for offers, only while offers are on), then `SOUL.md`, `MEMORY.md`, the open items of `TODO.md` (one short line each, with only their due, project and waiting keys, Someday's items left out) and the end of the conversation from `chat/`, each quoted in a fenced block under a line saying what it holds, then where things are. 28 KiB at most; a part cut to fit says which file holds the rest. Edits to it are lost: edit `SOUL.md`. The long rules for the list and for focus chats are in `rules/`, which Nushi's part points at, so memory keeps its room in the 28 KiB. **Settings › Assistant › Instructions › Show** shows Nushi's part as it applies now, then the rules files.
- **`chat/` day files** get each turn's messages at its end (a turn a crash cut short, at the next start), by each message's own day: a heading of the time and who wrote it (`## 09:14 User`, `## 09:15 Assistant`, or `Schedule` and the schedule's name for its run), then the text, a line of it that starts with `#` written with a backslash before it, so it never reads as a heading. A tool call is one line with its title, never its input or output. Thoughts, notices, Nushi's tags and quiet runs are left out. They're never pruned.
- **The git store** is `<data>/assistant/history.git`, outside the home, with the home as its work tree. It runs with none of your git setup (no config, hooks or signing). It keeps every version Nushi committed ("Start", "Schedules changed", "Before <name>", "Before dream", "Dream YYYY-MM-DD"; commit messages keep their old names), each only when the home changed since the last, and never prunes. It never commits a home that looks deleted (`SOUL.md`, `MEMORY.md` or `TODO.md` missing); if the store itself is gone, the next commit starts a new one. `AGENTS.md`, `CLAUDE.md`, `rules/`, `.claude/`, `.mcp.json` and `.pig/` are never committed: the last two hold MCP servers' tokens. A home from beta 1 may hold them in its older commits. Look at it with `git --git-dir=<data>/assistant/history.git --work-tree=$HOME/.nushi/assistant log`.

## The time zone

Schedules and day files go by the computer's zone as it is now. After a change of zone (travel, or a change in System Settings), they follow the new one from the scheduler's next tick on the Mac and Linux, within a minute; on Windows, from the daemon's next start. With `TZ` set, or on a Linux system whose `/etc/localtime` is a copy and not a link, they keep the zone the daemon started in, as on Windows. Daylight saving moves with the clock: a time inside a spring-forward gap runs where the clock lands (02:30 becomes 03:30), and a repeated fall-back hour runs once.

## What can't be promised

The chat reads as one conversation, but the agent's memory of it isn't perfect:

- The agent has to choose to look. Models sometimes skip their memory files; asking it to check helps.
- Words older than the end of the conversation carried into `AGENTS.md` are in `chat/`, for the agent to find, not in what it sees at once.
- Old tool output is gone after a roll: the day files keep a tool call's title only.
- If the agent compacts its own session before a roll, detail is lost until the next roll.

## During the beta

- **The phone** gets its web app from the relay, which is updated with stable releases. Until then it shows the assistant's chat as a plain chat among the others, with quiet runs drawn, a reply's offers as plain lines of text with no buttons, and a missed run's line with no Run now. Its pushes come from the daemon, so they already say "Assistant" and skip quiet runs.
- **Going back** to a stable release older than the assistant shows its chat as a plain chat, with the home as its folder, and runs nothing.
- **To do (beta 4)**: the list, its page, focus chats and `todo_add` are new in v0.71.0-beta.4. Reminders, a board, messages between the assistant and project chats, and the phone's To do are later.
- **To do as a plain list (beta 7)**: Today's three, first steps, Later, the stale question and the sidebar's number are gone in v0.71.0-beta.7; an item opens in place with its notes, which you edit, and the file paths in them link. Items an older beta snoozed show on the list again.
- **Agents**: Nushi knows the no-ask mode and the compaction item of Claude only. With another agent the consolidation runs in the chat's mode, and that agent's own compaction may show in the chat.

## Manual checks

What the tests can't show, checked by hand on a real computer:

- that a real model follows its instructions: it searches `chat/` when asked about last month, writes schedule files in the format, answers `<nushi-quiet/>` when nothing is new, keeps `TODO.md`'s format, and consolidates memory well;
- that Log in on an MCP server in the home (Settings › MCP servers on the assistant's home) signs in, and that the chat then uses the server; and that a server signed in before the home's move still is after it;
- real sleep: a `once` slot inside a lid-closed sleep is missed, and one found on time waits the 2-minute settle after the wake;
- a dark wake (Power Nap on), with the ticks logged overnight;
- `caffeinate` starting with a run and ending with it;
- an agent CLI's behaviour after its update, beside the per-release check;
- To do with a real model, in a throwaway home: it adds what you said you'd do with a short title and the why in its note, says so in one line, names a file by its path and what it is, doesn't add a removed item back, and a consolidation over a conversation with no promises adds, picks, ranks, re-dates and merges nothing; in a focus chat it ticks the item and writes a Result line, drafts mail instead of sending it, and the main chat gets the notice; a project chat's `todo_add` adds one item with its note, and an agent's edit of `TODO.md` right after a page change fails and is redone.
