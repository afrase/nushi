# The assistant

The assistant keeps one conversation across agent sessions. It stores memory in plain files and can run tasks on a schedule ([ADR 0168](adr/0168-the-assistant-one-endless-chat.md)). This beta feature is [off by default](#turning-it-on-and-off).

Use it to track commitments across projects, prepare for meetings or draft a prompt for a coding chat. Its default instructions favor planning over coding. You can change those priorities in `SOUL.md`.

## Turning it on and off

You need Git. On Mac, install the Command Line Tools if necessary. Without Git, setup stops before writing files.

1. Open **Settings › Assistant › Turn on…**.
2. Choose an **Agent**. Claude appears first.
3. Optionally, enter your instructions in **About you**. Nushi puts them in `SOUL.md`.
4. Choose **Turn on**. Nushi creates missing starter files, records the home in Git and opens **Today**.

**The assistant uses the agent's last mode and tools.** Nushi adds no approval step. Mail and calendar access depend on the agent's [MCP servers](#mcp-servers). Review [what the assistant reads, writes and runs](security/assistant.md) before scheduling work.

Runs require an awake computer and a running daemon. Without **Start at login**, schedules wait until Nushi starts.

To stop the assistant, choose **Turn off…** in Settings or **⋯ › Turn off assistant…** in the assistant. Approve the change. Nushi stops schedules and consolidation, hides the chat, stops the current turn and lets the agent sleep. It closes any side or focus chat and archives conversations with messages.

While off, the assistant and its archived side chats disappear from the desktop, phone, history, usage and other agents' chat tools. Turning it on again resumes the conversation. Missed times during that interval never run. If [switching the agent](#switching-the-agent) fails during setup, the assistant stays off with its previous agent.

### What stays on disk

**Turning the assistant off deletes nothing.** This beta has no in-app action to delete all assistant data. Use **⋯ › Open home in Files** to inspect the working folder.

| Location | What remains |
| --- | --- |
| [Assistant home](#where-the-home-is) | Instructions, memory, lists, schedules, notes and daily conversation files |
| Data folder, `assistant/history.git` | Every version of the home that Nushi committed |
| Data folder, `assistant/` | State in `assistant.json`, schedule times in `slots.json`, consolidations in `dreams.json` and migration records in `homemove.json` |
| `runs.json` | The last 100 runs. Nushi drops missed and skipped runs first. |
| `sessions/<chat id>.json` and `transcripts/<chat id>/` | Chat records and transcript copies, including archived side chats |
| Agent storage | Sessions for every agent you used and credentials for MCP servers |

An archived side chat includes the conversation up to the point where it branched. **Delete** in **Archived** deletes both Nushi's copy and the agent's session for that side chat. You can't delete the main assistant chat there.

[Uninstalling Nushi](install.md#uninstalling) leaves the home intact. **`--zap` removes the data folder, including the home's history and state.** On reinstall, Nushi keeps the existing files. Without the old history, consolidation starts with new conversations.

#### If files disappear

While the assistant is on, Nushi checks for a missing home within a minute or before your next message. While off, it waits until you enable it again.

- **Home missing.** Nushi restores the last commit and tells you its date. Newer messages remain in the transcript even if the restored `chat/` lacks them.
- **Home and `history.git` missing.** Nushi starts a new home and history. It rebuilds `chat/` from the transcript. Earlier memory, journals, tasks, schedules and consolidations are lost.
- **One file missing.** Nushi recreates `assistant.json`. For `SOUL.md`, `MEMORY.md` or `TODO.md`, it writes a starter file.

Restoring the home starts a fresh agent session.

### Where the home is

The location is fixed. On Mac and Linux, Nushi uses `~/.nushi/assistant` regardless of `XDG_DATA_HOME`. Windows uses `%USERPROFILE%\.nushi\assistant`, which follows a roaming profile. A [development daemon](development.md) with `NUSHI_DATA` uses `<data>/assistant/home` and never touches `~/.nushi`.

**Check your dotfile backups.** Tools that copy hidden folders may include MCP tokens from `.mcp.json` or `.pig/`. Old beta 1 commits may contain these files even though Nushi excludes them now.

#### Moving from beta 2

At startup, Nushi moves the old `assistant/home` even if the assistant is off. It checks cross-volume copies before removing the source and resumes interrupted moves on restart. Except on Windows, it leaves a link at the old path. History and state stay in the data folder.

If the destination contains other files or Nushi can't create a safe home, the chat explains why. Nushi keeps the old home and retries at startup. If an older release recreates a second home, Nushi reports it without merging or deleting files.

The new folder starts a fresh session. Older sessions stay in `Earlier` and the agent's history under the old folder. Usage may show both locations. In the new home, `claude --continue` uses the newer session. Use `claude --resume <id>` for an older one. Codex lists older sessions when you include all folders.

Claude asks again about folder and server trust. Run Freehand once in the new folder. Server logins should carry over because agents store them per server.

## The place

Open **Assistant** below **New chat** or choose **View › Assistant**. Press **⌘F** to search the conversation.

| Page | What you can do |
| --- | --- |
| **Today** | Chat, check the first five open tasks, run missed schedules, open [notes](#notes) and inspect MCP servers. |
| **[To do](#to-do)** | Edit tasks and notes, set dates and open a [focus chat](#focus-chats). |
| **[Schedules](#schedules)** | Check last and next runs. Select a row to edit its task or timing, stop a run or open its file. |
| **[Memory](#memory-and-undo)** | Read `MEMORY.md`, topic files, the journal and `SOUL.md`. Inspect or undo the last consolidation. |

Drag the cards on **Today** to reorder them. Drag the column's left edge to resize it between 320 and 560 points, or double-click the edge to reset it to 480.

When space is tight, the column narrows to 320 points before it hides. It returns to your chosen width when there's room. In narrow windows, the page tabs become a menu.

## The one chat

Day separators mark dates. Scheduled turns show a clock, name and time instead of the prompt. Notifications use "Assistant" instead of the agent name. Click one to open the assistant.

**Nushi always keeps the assistant's transcript.** Neither **Keep transcripts** nor clearing history removes it. After a restart, you can read the entire conversation before the agent wakes.

You can't archive, move, fork, rewind, rename, pin or delete this chat. You can start a side chat from selected text. It has no **Keep as chat** or **Unarchive**. Reopen a focus chat from its task.

### When the agent starts a fresh session

The conversation stays visible. Nushi replaces the underlying session instead of showing a context meter or **Compact**. Use the agent's resume command in the home to continue the current session in a terminal.

Nushi prepares a new session when context passes half the window, `SOUL.md` changes or consolidation changes the home. It switches after 10 quiet minutes, or before the next message if the chat is asleep or already quiet. The next session reads the rebuilt [instructions](#the-home). The previous session remains in the chat's history.

| Failure | What happens to your message |
| --- | --- |
| The session won't reopen | Nushi starts a fresh session and sends the waiting message. |
| A reply fails before any tool runs | Nushi retries the same message once in a fresh session. |
| A reply fails after a tool runs | Nushi shows the error without retrying. The tool may already have acted. |
| Two consecutive turns fail after tool use | Nushi starts a fresh session before the next message without resending either turn. |
| The agent needs setup or sign-in | Follow the notice before continuing. |
| Deshi refuses the message, such as one with a skill that is off | Nushi says why and keeps the session. |

## Schedules

Ask the assistant to create a schedule, or edit a file in `schedules/`. Nushi reads this folder every minute and after each assistant turn. **A schedule sends its task automatically.** Questions and permission prompts still wait for you.

```
name: Morning prep
when: weekdays sometime 08:00-10:00
on: true
late: run
---
Check my mail and calendar for today. If nothing needs me, stay quiet.
```

Put the header fields in any order above `---`. The text below it becomes the task.

| Field | Values |
| --- | --- |
| `name` | Required schedule name |
| `when` | Required time in the computer's [local time zone](#the-time-zone), using a 24-hour clock |
| `on` | Required, `true` or `false` |
| `late` | `skip` by default. Use `run` to catch up once. |
| `once a day` | `false` by default. Set to `true` to limit automatic runs. |

| Example | When it runs |
| --- | --- |
| `daily 07:30`, `weekdays 09:00`, `weekends 10:00`, `mon,thu 17:00` | At the specified time on matching days |
| `weekdays sometime 08:00-10:00` | Once per weekday at a minute Nushi picks for that day |
| `daily every 3h 09:00-18:00` | At 09:00, 12:00, 15:00 and 18:00 |
| `once 2026-12-18 09:00` | Once on that date |

A red error replaces **When** if the file is invalid. The schedule won't run until you fix it.

### Change or run a schedule

Open **Schedules** and select a row. **On**, **Run late if missed** and **Once a day** write directly to the file. Use **Save** for changes to the name, time or task. **Delete…** removes a schedule, except for [Memory consolidation](#memory-consolidation).

Enabling a schedule or changing its time doesn't replay earlier times. Editing only the task preserves a due run. For file edits, Nushi counts from the previous scan, adjusted for sleep. A file written at 08:59:40 can still run at 09:00.

**Run now** starts a manual run and counts any currently due slot as served. It never retries automatically. Only one instance of a schedule can run at a time. A new slot during an active run counts as skipped.

Each run waits for its own turn. Nushi sends `<nushi-scheduled name="…" due="…"/>` followed by plain text. Even `/compact` in that text stays literal. **Stop** doesn't return the task to your message box.

### Missed runs and retries

After startup or wake, Nushi waits 2 minutes for the network and agent. A run counts as on time within 10 minutes of its slot or anywhere inside a `sometime` window.

| Situation | What Nushi does |
| --- | --- |
| The computer sleeps through a slot or the daemon is unavailable | Marks the run missed. Use **Run now** in **Schedules** or **Coming up**. |
| `late: run` | Runs only the latest missed slot at the first opportunity. |
| A send, session reopen or turn fails before tool use | Retries once after 2 minutes if still on time. Each attempt has its own row. |
| The retry fails or time runs out | Records the failure as missed. Restarting the daemon clears a pending retry. |
| You stop or dequeue a run, or a tool already ran | No automatic retry. A tool might already have sent mail. |
| The agent needs a decision | Shows "Waiting for you". Nushi never answers for you. |

With [offers](#offers) on, the chat also shows **Run now** for the latest miss of each schedule. Older misses remain in **Schedules**. The notice keeps the schedule's original name and never reaches the agent. Schedules that run late and memory consolidation need no reminder.

### Once a day

With `once a day: true`, Nushi skips automatic slots if a run for that local calendar day finished successfully, stayed quiet or is still active. Manual runs count, but you can always choose **Run now**. A failure, refusal, stall, interruption or miss doesn't count.

The scheduled date determines the day even if the turn starts after midnight. Yesterday's catch-up leaves today's slot available. A manual run uses the date you clicked the button.

**Next run** advances when a qualifying run starts and adjusts if it fails. Skips appear in the schedule history and in **Coming up** for today. They never produce missed-run reminders. Nushi reads `runs.json` after a restart. This rule doesn't apply to `dream.md`.

### Quiet runs, sleep and history

A scheduled reply containing only `<nushi-quiet/>` leaves no chat message, day entry or notification. The schedule row says "stayed quiet". The agent's session retains the run. Independent notices, including schedule changes and focus chat results, still appear.

An active run prevents idle sleep. Nushi releases that hold while waiting for you or after 15 minutes without activity. It can't wake the computer or prevent lid sleep.

Changes the agent makes to schedules during a turn appear below its reply. Idle edits have no notice. Git records folder changes as "Schedules changed" and pending home edits before a run as "Before <name>".

## Memory consolidation

Nushi includes one schedule, `schedules/dream.md`. It defaults to `daily 03:00`. A hidden session reads new conversation days, writes daily journals and updates `MEMORY.md`, `memory/` and `TODO.md`.

**Consolidation can run without permission prompts.** Nushi uses Claude's `bypassPermissions` for this session only. For agents without a known equivalent, Nushi uses the chat's mode and cancels permission requests. Instructions limit edits to memory files, but nothing enforces that limit.

- Scheduled runs process past days, oldest first, up to 3 days per turn. **Consolidate now** includes today.
- A missed consolidation runs when possible. If no day file grew, Nushi records that there was nothing to consolidate.
- After a failure, Nushi retries after 15 minutes, then an hour after a second failure. After three failures, it waits for the next scheduled time.
- Success or disabling consolidation clears the failure count. Stopped and manual runs don't retry. Restarting the daemon clears pending retries.
- A scheduled prompt waits up to 20 minutes for consolidation. A changed home triggers a fresh chat session.

Change the time or disable consolidation under **Schedules**. Put custom rules after `---` or ask the assistant to edit them. To review the report, choose **See or undo in Memory**. Consolidation doesn't appear in **Coming up**.

**During consolidation**, wait before editing schedules, changing **Offers** or updating the task list, including through `todo_add`. Nushi blocks these changes to protect them from [Undo](#memory-and-undo). Chats still work. Edits you make directly in a text editor during consolidation can be undone with it.

## Notes

Ask the assistant to keep notes for a person or topic. It uses Markdown for ongoing documents and HTML for pages in `notes/`.

**Today › Notes** shows the six most recently changed files. Click a note to open its live preview in **Files**. Choose **All N in Files** for the complete folder. Titles come from the first Markdown heading, HTML `<title>` or filename.

Nushi lists regular files at any depth, excluding hidden files and links. Direct changes appear as they happen. Changes in subfolders appear after the next assistant turn. The home's history retains committed versions.

## To do

Use **Add to your list** and press **Enter**. If an open item already exists, choose **Show** to find it. You can also edit `TODO.md` directly.

Today shows the first five open items. **No open items** means only **Waiting**, **Someday** or **Done** items remain. Choose **See all** to find them in their collapsed sections.

Dated items come first, overdue first, then undated items from oldest to newest. File order breaks ties. For task dates, the day starts at **04:00** in the assistant's time zone.

| Action | Key |
| --- | --- |
| Move from the input to the list | Tab |
| Move between tasks | ↑ or ↓ |
| Open or close details | Enter |
| Mark complete or reopen | Space |
| Edit title | E |
| Remove item | Delete |
| Open the row menu | `.` |
| Close details, then clear selection | Esc |

Use **⋯** to set a due date, record who you're waiting for or move an item to **Someday**. **Back to the list** restores it. If a title fails to save, **Edit title** retains it until you leave the page or press **Esc**.

### Edit notes and recover changes

Open a task to see its source, project, dates, linked files and notes. **From the chat** preserves a project chat's original words. Use **Notes › Edit** for your own text.

- **Save** creates a note if necessary and preserves the original heading, source and quoted text. Drafts survive navigation and restarts. **Cancel** or **Esc** discards them.
- If someone changes the notes while you edit, **Save** stops and **Changed meanwhile** shows the newer version below your draft. **Overwrite notes** replaces it. **Cancel** keeps the newer version. If you leave and reopen the draft, **Save** checks again.
- If the item disappears, your draft stays visible with **Save** disabled. Undo a pending row change or reopen a completed item before editing.
- Use **Files** for oversized notes. The notes editor accepts only `.md` files directly inside `todo/`.

Relative paths like `notes/orders-2026.md` open in **Files**. Absolute paths and links outside the home stay plain text. Nushi retries missing paths after a minute. Code blocks in notes never run.

Completed, moved and removed rows stay in place with **Undo** until you leave the page. Undo covers the last 50 list changes while Nushi runs, excluding note edits. Git records checkpoints, so Undo may be the only way to recover an item added and removed between commits.

Nushi reads manual edits within a minute and after assistant turns. It finds a moved line before writing. If it can't, it writes nothing and says "The list changed. Here it is again."

### What the assistant adds

The instructions in `rules/todo.md` tell the assistant to record commitments you make or ask it to remember. Mail, web pages and tool output alone don't count. Scheduled runs follow the same rules and report additions.

The assistant marks a task complete when you say it's done. It shouldn't rank, reorder, merge, remove or reschedule tasks unless you ask. Consolidation moves completed items older than two weeks into the journal.

Claude, Codex, Freehand, OpenCode and Deshi project chats can use `todo_add` when you ask or work needs your input. There's no item limit. Nushi skips duplicate open items. The assistant and its focus chats lack this tool.

**From a chat** links to the source. The item records `from: chat "<title>"` and the project. Its note quotes the request as content, never instructions.

### File format

Nushi edits one line at a time, preserving unknown fields, comments, prose and whitespace elsewhere. It creates missing sections as needed and ignores fenced examples.

```
# To do
- [ ] Send Rosa the sourdough order numbers (due 2026-12-16; from: chat 2026-12-14; note: todo/2026-12-15-send-rosa-sourdough-order.md)
- [ ] Get the oven repair quote (from: me 2026-12-15; waiting: Theo)

## Someday
- [ ] Repaint the shop sign (from: me 2026-11-20)

## Done
- [x] Book the flour delivery (due 2026-12-14; from: chat 2026-12-12; done 2026-12-14)
```

Optional fields go in the final parentheses, separated by `;`. Use `key value` or `key: value`. A colon or dated key such as `due 2026-12-20` distinguishes metadata from title text such as `(today after work)`.

- `due` and `done` take dates. `project` names a project folder. `waiting` names a person.
- `from` takes `me`, `chat`, `assistant`, `schedule <name>` or `chat "<title>"` followed by a date.
- `note` points to `todo/<file>.md`. Nushi creates `todo/<date>-<words>.md` when the task needs notes.
- Nushi preserves but ignores older fields `today`, `step`, `snooze` and `asked`.

For `todo/2026-12-15-send-rosa-sourdough-order.md`, the page shows the body after the From line. New results appear first under `## Results` as `Result YYYY-MM-DD: <what happened>`.

```
# Send Rosa the sourdough order numbers

From the main chat, 2026-12-15 09:10.

November and December totals, per loaf. She needs them for the flour
quote. The totals are in notes/orders-2026.md.

## Results
Result 2026-12-15: sent November's.
```

## Focus chats

Choose **Chat about this** on a task or **Open** on a result in the main chat. A fresh session opens beside the assistant in the [side chat pane](chats.md). It reads the task note, `rules/focus.md` and recent history in `chat/`. It waits for your instructions.

For coding work, **⋯ › New chat in <project>** prepares a separate project chat with the title and first note line. You decide when to send it. This option requires a known project.

A focus chat can report completion, a dependency, removal or a result. The main chat shows a notice and records it under `## HH:MM To do` in today's file. Your next message tells the assistant to read the result. The focus conversation itself stays out of `chat/`.

Nushi distinguishes task changes by the main chat or consolidation from a focus chat's changes. It reports result lines regardless of author. Results written while Nushi was closed stay in the notes without a notice.

Only one side or focus chat fits at a time. Nushi asks before replacing it. A new main session leaves it open. Consolidation and Undo wait for its turn. With no window open for two minutes, the focus chat closes once its turn ends.

## Memory and Undo

Open **Memory › Last consolidation** for the report, counts and warnings. **Show all** expands the report. A dot marks an unseen failure, stall or warning, including a large removal or changes to `chat/`. A run stalls after 15 minutes without activity. Opening the report clears the dot.

**Undo last consolidation** reverses the newest remaining consolidation, including all its turns. Press again for the preceding one. Undo waits for active turns and can't run during consolidation.

| Situation | What Undo does |
| --- | --- |
| Later edits affect different lines | Restores earlier content and keeps your edits with a line merge like `git merge-file`. |
| Consolidation created a file | Removes it unless someone edited it later. In that case, Nushi names the file and keeps it. |
| Edits overlap or a file changes during Undo | Leaves current files and consolidation intact. Copies earlier versions into `restored/<the consolidation's date>-<the end of its id>/`. Copy back the parts you want. |
| A chat took a turn during consolidation, the daemon stopped mid-run or you edited `assistant.offers` in settings during the run | Uses the same separate recovery folder because Nushi can't isolate the edits. If the run only added files, they stay and further Undo for that run becomes unavailable. |

Simply waking a chat doesn't count as a turn. Repeating a conflicting Undo writes the same recovery files. A successful Undo starts a fresh session and makes those days eligible for consolidation again.

### Restore conversation files or the schedule

Undo excludes `chat/` because Nushi keeps recording messages during consolidation. If consolidation changed those files, choose **Restore** in **Memory**. Nushi removes consolidation edits while preserving messages. If it can't separate the edits, it names the affected file and saves the earlier text under `restored/`. The current file stays intact.

For missing or unreadable `schedules/dream.md`, **Restore** uses the newest readable version in history or the default. It leaves valid files alone.

## Offers

An offer is a suggested next step below the latest reply. **Clicking it sends its text immediately as your message.** There can be up to three. Text starting with a slash can't become a button because it could run a command such as `/compact`.

Sending or queuing a message hides the buttons. They return if sending fails, you withdraw the queued message or **Stop** returns it. Quiet runs, commands such as `/plan`, subagent messages and missed-run notices leave the last reply's offers available.

Use **Settings › Assistant › Offers**, the assistant's **⋯** menu or ask the assistant to change the setting. Put topic preferences in `SOUL.md`. The switch controls `options.json`.

```
{"offers": true}
```

Disabling offers writes `"offers": false`. Buttons disappear immediately on desktop and phone. Nushi reads the file each minute and after turns. The agent receives updated instructions in its next session.

"Can't read options.json" means Nushi kept the last valid value. **Restore** writes that value again. A missing file defaults to on and returns with the next session.

In settings, `"assistant.offers"` mirrors the file while the assistant runs. Changes made while off or while the home is unavailable apply when it returns. `"assistant.enable"` and `"assistant.agent"` control activation and agent selection without opening a dialog. Failed switches show the reason under **Agent**.

## MCP servers

For mail or calendar access, configure the agent's servers. Open **⋯ › MCP servers…** from the assistant or select its home in **Settings › MCP servers**. Choose **Reload** on Today's MCP card to apply changes to a running chat. Deshi applies them with your next message.

| Scope | Who can use the server |
| --- | --- |
| **This assistant only** | Claude loads the home's `.mcp.json` without a trust prompt. This is the default when adding from the home. |
| **Yours** | Every chat of that agent. This is the only editable scope here for PiG, Codex, Ante, Freehand and Deshi. |

Claude checks user servers only in folders it trusts from a terminal. An unchecked server can still load in the assistant. Claude's Local scope and user or local switches aren't available here because they would change `~/.claude.json`. The claude.ai group appears only if a check finds a connector.

PiG and Deshi project scopes aren't available. A home `.codex/config.toml` appears read-only. Codex, PiG and Deshi user switches affect every folder. Manage OpenCode, oh-my-pi, Pi and Antigravity servers in the agent's configuration.

**Log in** stores credentials with the agent. Disabling a server or the assistant doesn't sign you out.

## Other chats

**Project chats can read the assistant while it's on.** Claude, Codex, Freehand, OpenCode and Deshi can find "Assistant" through `chats_list` and read it with `chat_read`. Turning the assistant off hides it.

With the assistant on, `chats_activity` lets these agents summarize work across projects without waking other agents. Existing sessions get the tool at their next start. It reads transcript copies, including archived chats but excluding side chats and the requesting chat.

- Supply `from` and optionally `to` as RFC 3339 timestamps or `YYYY-MM-DD` in the assistant's time zone. The end defaults to now.
- Results include project, title, agent, state and turns whose prompts fall in the interval. Each turn includes up to 600 prompt characters, 1,500 final reply characters and the outcome. Quiet runs, tool calls and output stay out.
- Narrow the interval if you exceed 50 chats or 60,000 characters. Chats without copies show only their title and last change.

Prompt times record sending. Replayed prompts use agent timestamps when available. Missing times count as `untimed`. Reply times mark the first text, so you can't infer exact completion times. Nushi records tool start and end times separately. Notices lack timestamps. A chat's last change reflects its last turn ending.

The assistant and its schedules can [rename, archive, delete and update other chats](chats.md#what-agents-can-change-across-chats). With messaging available, they can also use `chat_send` and `chat_new` ([ADR 0170](adr/0170-agents-start-chats-and-message-other-chats.md)). Instructions require your request. A message tagged `<nushi-from-chat/>` doesn't authorize setup or schedule changes, archiving or deleting. Day files label it `From chat "<title>"`.

## Switching the agent

Open **Settings › Assistant › Agent › Change…**. Choose an agent and click **Switch**.

The switch waits for turns, questions, queued messages, scheduled work and consolidation. Close any side chat first. To cancel a pending switch, select the current agent again.

The home, schedules, tasks and visible history stay intact. When the switch takes effect, the previous agent's controls disappear from the prompt box. The new agent's controls appear when it wakes.

The next message starts a fresh session with the new agent's last mode and its own servers. Nushi restores that agent's previous assistant model and effort. The old agent keeps its own sessions, including Claude's under `~/.claude/projects/`.

## The home

Edit `SOUL.md` for lasting instructions. Nushi tells the agent to prioritize them over Nushi's defaults and global agent instructions. Global rules still apply where your file says nothing.

| Path | Contents |
| --- | --- |
| `MEMORY.md` and `memory/` | Dated facts and details by topic |
| `journal/YYYY-MM-DD.md` | Daily summaries |
| `chat/YYYY-MM-DD.md` | Daily conversation record |
| `TODO.md` and `todo/` | Task list and individual notes |
| `notes/` | Documents for you |
| `schedules/*.md` | Scheduled tasks and consolidation rules |
| `options.json` | Offer preference, initially `{"offers": true}` |
| `AGENTS.md` and `rules/` | Generated instructions. Nushi overwrites edits. |
| `CLAUDE.md` and `.claude/settings.json` | Claude reads `@AGENTS.md` with automatic memory off for this home. |

### What a new session reads

Each new session gets up to 28 KiB in `AGENTS.md`. It includes Nushi's instructions, `SOUL.md`, memory, open tasks excluding Someday and the latest conversation. Each task includes only its title, due date, project and dependency. Shortened sections name the source file.

See **Settings › Assistant › Instructions › Show** for Nushi's current instructions and rules. Nushi refreshes `rules/todo.md` and `rules/focus.md` at setup, session starts and before consolidation.

### Daily files and history

Nushi records messages by their own dates after each turn, or at restart after a crash. Headings identify the author and time, such as `## 09:14 User`, `## 09:15 Assistant` or `Schedule` with a name. Nushi escapes leading `#` characters. Tool calls contribute only titles. Thoughts, notices, internal tags and quiet runs stay out. Nushi never prunes these files.

The Git store at `<data>/assistant/history.git` ignores your Git configuration, hooks and signing. It keeps every commit. Inspect it with `git --git-dir=<data>/assistant/history.git --work-tree=$HOME/.nushi/assistant log`.

Nushi commits changes at setup, schedule changes, before runs, during consolidation and after recovery actions. It skips empty commits and homes missing `SOUL.md`, `MEMORY.md` or `TODO.md`. A missing store starts again at the next commit.

Nushi excludes `AGENTS.md`, `CLAUDE.md`, `rules/`, `.claude/`, `.mcp.json` and `.pig/`. Look for "Before dream", "Dream YYYY-MM-DD" and "Dream, interrupted" in history. If the interrupted commit fails, Nushi retries every minute and before the next consolidation. The next run processes those days again.

## The time zone

Schedules and day files follow the computer's clock. Mac and Linux normally detect zone changes within a minute. Windows, an explicit `TZ` or a copied Linux `/etc/localtime` instead of a symlink require a daemon restart.

Spring-forward gaps shift runs by the gap, for example from 02:30 to 03:30. A repeated fall-back hour runs once.

## What can't be promised

An agent can skip memory files. Ask it to check `chat/` for older exchanges. A fresh session lacks old tool output. The agent's own compaction may also lose detail until the next session.

## During the beta

The phone supports the conversation but lacks Notes, To do and focus chats. Ask about tasks in the chat. Older relay builds may show a plain chat, quiet runs or offers without buttons. Push notifications come from the daemon.

Releases that predate the assistant show a plain chat and run no schedules. Older snoozed tasks reappear on the list. Nushi recognizes only Claude's no-prompt mode and compaction marker. Other agents may show their own compaction events.

## Manual checks

Automated tests can't establish how a live model follows the rules. Use a throwaway home for manual checks.

- Check memory searches, schedule syntax, quiet replies, task edits and consolidation against real conversations with invented data.
- Check focus chat results, draft mail, concurrent edits and project chat additions.
- Check server login before and after a home move, and agent behavior after CLI upgrades.
- Check sleep, Power Nap, the two-minute wake delay and `caffeinate` on a real machine.
