# Chats

Each chat pairs one [agent](agent-setup.md) with one folder. Start with [New chat](#starting-and-arranging-chats), or jump to [shortcuts](#keys), [messages](#writing-a-message), [changes](#changes-and-review-comments), [files](#previews-and-artifacts), [worktrees](#worktrees) or [terminals](#terminals).

## The window

With no chat open, choose **New chat**, **Open a folder…** or a recent folder. Before your first chat, recent folders come from Claude sessions.

Use **⌘\\** to hide or show the sidebar. Hover over the sidebar button or left edge to see it temporarily. Click the button to keep it open. **⌘K** still works when the sidebar is hidden. For layout, fonts and colors, see [Themes](#themes).

The sidebar footer links to GitHub, Settings and any configured Jira site. You can also open Jira with **⌘J** before setup. Click today's spend for **Settings › Usage** or the memory figure for a breakdown by awake chat. Spend counts turns that ended since midnight.

After a restart, Nushi restores the active view, navigation history, tabs, panes and reading positions. It remembers open folders, cursors, expanded transcript items, selected diffs and review files. Find bars close. If the current chat disappears, Nushi returns to the previous view.

### Settings

Press **⌘,** to open or close [Settings](adr/0087-settings-is-a-modal.md). **Esc** or a click outside returns to your work. A green dot marks a connected GitHub or Jira account.

Choose **JSON** to edit `User/settings.json` in the data folder ([ADR 0166](adr/0166-settings-in-one-json-file.md)). **Settings** returns to the previous page. If an older daemon prevents editing, choose **Restart now**.

- **Default settings** lists every setting, its purpose and its default. A changed row's **⋯** menu lets you reset it, find it in the file or copy its ID or JSON.
- **Open in…** opens the file in your editor or reveals it in Finder. Nushi creates an empty file if necessary.
- **Save** or **⌘S** writes the entire file. Leaving with unsaved changes prompts you to save, discard or cancel. A notification that takes you elsewhere preserves the draft.
- **Problems** links to errors, warnings and unknown keys. A syntax error blocks row edits and leaves the last valid settings active. Choose **Edit as JSON** to fix it. Invalid values use their defaults. Unknown keys stay in the file.
- **Changed on disk** appears when another program changes a file you've edited. **Compare** shows both versions. **Overwrite file** replaces the disk version you compared. **Discard my edits** loads the disk version.

Nushi checks for external edits every second, including through symlinks. Row edits preserve comments and order. Only nondefault preferences need entries. Resetting a setting removes its key.

**Copying settings can enable remote access, Start at login or the assistant.** The file excludes credentials, device pairings, trust decisions, allowed sites, drafts, window state and agent or assistant files. Older releases use compatibility copies in `app.json` and `settings.json`. Updating again replaces changes made there. The phone doesn't use the file.

### Reading a transcript

Long chats open at the latest messages and load older parts as you scroll up. Pins, search and rewind can fetch earlier messages directly ([ADR 0026](adr/0026-the-transcript-lays-out-every-item.md)). If loading fails, choose **Try again**.

**Jump to latest** resumes automatic scrolling. Amber means the agent needs you. Nushi remembers the top visible message and your position within it across restarts ([ADR 0154](adr/0154-a-transcripts-place-kept-as-an-anchor.md)). A chat that needs you opens on **Chat** at the bottom. Rewinding past your saved position also returns you to the bottom.

Hover over a message for its timestamp and [actions](adr/0076-messages-as-bubbles-with-actions-on-hover.md). One check means sent. Two mean the agent answered. A faint message awaits the daemon. A failed send returns the text to the box.

**Pin** marks an agent reply in the left margin. Open the rail to jump to **Session start** or a pin. Claude's fast model supplies titles for Claude pins. The phone can follow pins but can't create them. Forks inherit pins for retained messages. Rewind drops pins for removed messages. Without transcript copies, a pin disappears when the agent drops its message ([ADR 0085](adr/0085-pinned-messages-kept-by-the-daemon.md)).

### Copy text

- **Copy message** copies Markdown. Use `/copy` for the agent's latest reply or `/copy 2` for the preceding one ([ADR 0075](adr/0075-copy-is-nushis-own-command.md)).
- **⌘C**, Vim `y` and **Copy** preserve Markdown structure across selections. Text entirely inside one formatted element copies as plain text. **⇧⌘C** copies the visible text, with tabs between table cells.
- Swap the defaults under **Settings › General › Chats › Copy selected text as**. The phone offers both formats and defaults to Markdown. Markdown previews, GitHub and Jira use the same rules ([ADR 0161](adr/0161-a-selection-copies-as-markdown.md)).

If Nushi can't match rendered text to its Markdown, it copies what you see. Copying a nested code block retains its inner fences ([ADR 0155](adr/0155-code-blocks-written-inside-code-blocks.md)).

### Answer a question

Click or tap an option to select it. Click again to clear it. **Send** or Return submits the answer. For several questions, Return advances to the next question and finally the submission review.

**A number key can submit a single-choice answer immediately when the text box is empty.** With text present, the number only selects. Use ↑ and ↓ to move, Space to toggle multiple choices and Esc to clear a pick.

Without a selection, text in **Other** is your answer. With a selection, the agent determines how it uses the text.

| Agent or question | What the agent receives |
| --- | --- |
| Claude and Codex single choice, Ante any choice | Your selection with a note (`Field.note`, API 150) |
| OpenCode and oh-my-pi single choice | Either your selection or your text (`Field.replaces`, API 153). Typing clears the pick. Selecting excludes text marked "Not sent:". |
| Other questions that accept both | Your selection plus another answer |

Click a completed question to inspect its options, answers and notes without resending anything. You can also inspect skipped or cancelled questions. Text-only questions have no options to expand.

### Plans, tools and timing

The latest unfinished [plan](adr/0135-the-plan-pinned-over-the-composer.md) stays above the message box across turns. Click its summary or press Enter to toggle the steps. The phone starts collapsed. Completed and superseded plans appear in the transcript.

Nushi sets `CLAUDE_CODE_ENABLE_TODO_TOOLS=1` unless your shell sets it. Use `CLAUDE_CODE_ENABLE_TODO_TOOLS=0` to disable Claude's task list. In Claude, `/plan` switches to plan mode. `/plan <what to plan>` also sends the text, even in plan mode ([ADR 0088](adr/0088-claudes-plan-runs-in-the-daemon.md)). Use Nushi's controls for terminal-only commands such as `/rewind`, `/resume` and `/permissions`.

| Time | What it measures |
| --- | --- |
| Turn | Active work. "Waiting for you" pauses the clock until you answer all prompts. Daemons before API 160 include waits. |
| Tool | Time after permission. Calls under a second, denied calls, replays and unknown end times have no duration. A group spans its first start to last finish. |
| Subagent | Active time excluding waits. Claude's final `totalDurationMs` and `totalTokens` replace estimates when available. Background agents may lack token totals. |

Open a tool row to see output and diffs. The [transcript layout](adr/0111-surfaces-and-floating-panes.md) distinguishes failed calls and unanswered prompts. **Reduce Motion** in system accessibility settings disables animated transitions.

### Details and background tasks

Choose **Show details** from the palette or use the header button. Drag a card title to reorder it. Click the triangle to fold it. The [details panel](adr/0092-the-details-panel-is-claude-codes-rail.md) needs a chat area at least 804 points wide.

[Side panes](adr/0123-side-panes-right-of-the-rail.md) can temporarily hide the panel or earlier panes. Widen the window or reopen the pane to see it again. One oversized pane overlays the chat.

**Context** shows usage and, for Claude, a breakdown by category. Expand tools, agents, memory files or skills for details. **Compact** sends `/compact` when the agent supports it and is idle.

Claude's **Auto-compact at** sends `/autocompact` and saves the choice per model. Choose **Auto**, 1M, 500k, 400k or 300k. Environment overrides, disabled compaction or a smaller context window can prevent changes. A project override may keep a different size. Freehand usage comes from session files and depends on known model limits and prices.

**Background tasks** lists running tasks, elapsed time and **Stop**. Expand finished tasks for earlier results. A [Claude workflow](adr/0127-claudes-workflows-show-in-the-chat.md) shows its phase, progress, agents, tokens and time. Claude reports no workflow cost.

Open the [workflow card](adr/0139-the-workflow-card-says-each-thing-once-and-opens-in-place.md) to see phases. The desktop **Workflow pane** also shows individual steps, refreshed every 3 seconds while active. A failed refresh keeps the previous steps. A workflow with no file activity for an hour counts as stalled. On the phone, use the chat menu to stop it.

## Themes

Use **Settings › Appearance** for **System**, **Light** or **Dark** mode, a theme and **Centered** or **Full width** layout. Published themes keep their original colors even where contrast is lower. The phone uses Nushi's palette in the phone's mode.

Under **Fonts**, choose **App** for interface text and **Code** for monospaced content. Defaults are IBM Plex Sans and JetBrains Mono. Mac also offers **System**. Missing fonts fall back to bundled fonts, which the phone always uses. Terminals have separate font and size settings ([ADR 0114](adr/0114-app-and-code-fonts.md)).

### Customize a theme

Choose **New from** to copy the current theme with all tokens. **Show folder** opens `themes` in the data folder (`~/Library/Application Support/Nushi/themes` on Mac). Save a JSON edit to see it immediately ([ADR 0086](adr/0086-color-themes.md)).

```json
{
  "name": "Midnight",
  "from": "nord",
  "dark": { "base": "#1B1F27", "accent": "#5E81AC", "syntax.keyword": "#81A1C1" },
  "light": { "accentSoft": "#D2DEEC" }
}
```

`name` defaults to the filename. `from` selects the built-in theme for unspecified colors. Choose `nushi` (default), `vivid`, `solarized`, `nord`, `catppuccin`, `tokyo-night`, `gruvbox`, `dracula` or `one-dark`.

Use `#RRGGBB` or `#AARRGGBB` in `dark` and `light`. Alpha comes first. See `theme/tokens.dart` or an exported theme for the complete list.

- Surfaces include `window`, `base`, `raised`, `lifted`, `segment` and `line`. Older themes derive missing surfaces from `base`, `raised` or `text`.
- Other tokens include `codeBlock`, `subagentAccent`, `needs`, `avatars.<blue|teal|violet|amber|rust|magenta|slate|green>`, `syntax.<keyword|string|comment|…>`, `terminal.<black|red|…|brightWhite>` and `diff.<insertedLine|deletedWord|…>`.
- `githubGood` and `githubGoodSoft` fall back to `done` and `doneSoft`. Nushi ignores obsolete outline and tint keys.

Settings lists JSON errors, unknown tokens and invalid colors. Valid entries still apply. Contrast warnings identify color pairs below 4.5:1 for text, 3:1 for marks or 2:1 for the terminal's current search hit.

## Starting and arranging chats

Press **⌘N** or click **+** beside a project. Choose an agent or press Enter for the last one. Its [mark](user/agent-marks.md) identifies the chat. New chats inherit the agent's last supported choices. Each chat keeps its own model, effort and mode across sleep and restarts.

**Check the trust card before starting.** It lists hooks, MCP servers and extensions that can run in the folder. For pull requests, Nushi checks the head after checkout and asks every time for a fork. Leaving the prompt declines it.

### Changes while the agent works

A picker applies supported changes immediately. A clock and **Queued** mean the change must wait for a turn, reopen or move. Ultracode also waits for background tasks and side chats ([ADR 0060](adr/0060-a-chat-keeps-its-picks.md)).

Choose another value to replace a pending change. Choose the current value to cancel it. Nushi applies pending changes before the next queued message. Messages don't enter a running turn while a setting waits for that turn to end. A background task or side chat holding Ultracode alone doesn't block messages.

**Stop** and sleep preserve pending changes. Restarting the daemon clears them. If the agent refuses a value, Nushi restores the active value and explains why.

### Chats without folders

**No folder** gives the chat a private `scratch/<chat id>` directory in the data folder. Archiving removes it only if empty and unused by a fork. Even `.DS_Store` keeps it. Nushi also clears unused empty scratch folders at startup.

Reopening or using a terminal or `!` command recreates an empty folder as needed. **Deleting a chat can delete its scratch files.** Review the dialog first ([ADR 0067](adr/0067-forking-a-chat-makes-a-new-chat.md)).

### Arrange the sidebar

**Arrange** controls [grouping, ordering and sections](adr/0089-sidebar-sections-are-the-macs.md). Nushi remembers your choices. The phone uses its own order.

| Control | Choices |
| --- | --- |
| **Group by** | Project (default), Date, Status, Agent, Worktree or None |
| **Sort by** | Manual within projects, Last updated, Date created or Name. Choose ascending or descending order. |
| **Show** | Status, Agent, Branch or Jira key, Project and Time. Time starts hidden. |
| **View all** | Opens **Settings › Chat history** |
| **Reset to defaults** | Resets grouping, sorting and row details. Your sections stay. |

Drag headers to reorder projects and sections. In **Manual**, drag chats within their project. New chats start at the top. **Archived** normally lists recently archived chats first. Other global sorts apply there too.

Use **⇅** on a project to override the sidebar sort or choose **Sidebar’s sort** to restore it. Overrides live in `sidebar.projectSorts` by folder, with `"ascending"` for the alternate direction ([ADR 0120](adr/0120-each-project-sorts-its-own-way.md)).

- **⌘D** pins or unpins a chat. Drag pins to reorder them. Unpin restores project placement. Archiving unpins. The phone shares pins and colors.
- **New section** creates a group below Pinned. Drag a chat into it or choose **Move to section**. This unpins the chat. Removing it or deleting the section returns it to the regular groups.
- **Color** in a chat menu marks its row. Forks and saved or archived side chats inherit the color.

### Projects and tiles

With Project grouping, the first chat in a folder creates its project. **Add project…** creates an empty one. Projects remain after the last chat leaves. **Remove from sidebar** works only when no active chats remain, including pins and section members. It forgets the project's placement, tile and sort. A new chat there restores the project.

Right-click the header or [tile](adr/0112-project-tiles.md) and choose **Change tile…**. A custom image takes precedence over an emoji or two-character mark. Otherwise Nushi uses a repository icon or initials. It assigns distinct colors for up to eight projects.

- Choose a PNG, JPEG, GIF or WebP up to 16 MB. Drag to frame it. Use **Zoom** or **Reset framing**.
- For animation, trim with the handles and preview with **Play**. Hover plays the selected frames unless Reduce Motion is on or Nushi is in the background.
- Nushi keeps a copy in `tiles` and leaves the original unchanged. Replacing or removing the image, resetting the tile or removing the project deletes the copy.
- Automatic icons use small, roughly square PNG or JPEG files. Nushi checks common icon, logo, app icon and favicon paths. It skips SVG and `.ico`.

### Project rail

Enable **Settings › Appearance › Project rail** with Project grouping. The rail needs a sidebar at least 250 points wide and a window about 810 points wide. In smaller windows, all projects appear instead.

Select a tile to filter chats, sections and archived items. Its badge counts chats that need you. **All projects** clears the filter. Drag tiles to change project order. Opening another project's chat normally selects that project.

**Pinned from every project** starts on. With it, opening another project's pin keeps your current filter. Disable it to show only pins from the selected project.

## Keys

On Linux, use Ctrl in place of ⌘ unless the table gives a different shortcut.

| Action | Mac | Linux or Windows exceptions |
| --- | --- | --- |
| Toggle sidebar | ⌘\ | |
| Open a visible chat, pins first | ⌘1–9. Hold ⌘ to show numbers. | |
| Back or forward across chats, GitHub and Jira | ⌘[ or ⌘] | Linux Alt+Left or Alt+Right |
| Previous or next sidebar chat | ⌥⌘↑ or ⌥⌘↓ | Linux Ctrl+Page Up or Ctrl+Page Down |
| Next or previous tab | ⌃Tab or ⌃⇧Tab, also ⇧⌘] or ⇧⌘[ | Ctrl+Tab or Ctrl+Shift+Tab, also Ctrl+Shift+] or Ctrl+Shift+[ |
| Chat, Changes or Pull request | ⌃⌘1–3 | Linux Ctrl+Alt+1–3, Windows Ctrl+Shift+1–3 |
| Close focused file, browser tab or terminal | ⌘W | |
| Save file | ⌘S | |
| Command palette | ⌘K or ⇧⌘P | |
| [Find](#find) | ⌘F | |
| [Next typo](#spell-check) | ⌘; | Linux F7 |
| Open file | ⌘P | |
| Toggle Files or its tree | ⇧⌘E or ⇧⌘Y | |
| Wrap read-only source | ⌥Z | |
| Fold or unfold a read-only block | ⌥⌘[ or ⌥⌘] | Ctrl+- or Ctrl+= |
| Toggle line comments in the new editor | ⌘/ | Ctrl+/ |
| Go to line or line and column (`12:5`) in the new editor | ⌃G | Ctrl+Shift+G |
| Stop a turn | Esc, or ⌃C in [Vim mode](#vim-mode-in-the-transcript) | Ctrl+C in Vim mode copies a selection first |
| Rewind with Vim mode off | Esc twice | |

When no text field has focus, typing a character appends it to the message box. Navigation, shortcuts, menus, selections and focused editors or terminals keep their own keys ([ADR 0121](adr/0121-type-to-write.md)).

### Change shortcuts

Open **Settings › Keyboard shortcuts**. Search by action, group or key, including `cmd k` or `ctrl+tab`. Click a row and press a shortcut. Esc cancels.

Use a function key or a shortcut with ⌘, ⌃ or ⌥ (Ctrl or Alt on Linux). Nushi explains reserved keys and conflicts. **Take it** removes the binding from the previous action. **No key** clears a binding. **Reset** restores it. Fixed shortcuts appear at the end of the list.

Alternate shortcuts for tabs and the palette require the default primary binding and an unclaimed alternate key. Only overrides appear in `keyboard.shortcuts`. **Problems** flags invalid edits ([ADR 0146](adr/0146-you-choose-your-own-keys.md), [ADR 0166](adr/0166-settings-in-one-json-file.md)).

A focused [terminal](#terminals) keeps its own shortcuts. On Mac, other ⌘ shortcuts reach Nushi. On Linux and Windows, most Ctrl shortcuts belong to the shell. Use Ctrl+Shift+P for the palette. Chat and tab navigation, sidebar controls and Ctrl+Shift+B, Ctrl+Shift+E and Ctrl+Shift+Y still work.

## Vim mode in the transcript

Enable **Settings › General › Vim mode** on desktop ([ADR 0157](adr/0157-vim-keys-in-the-transcript.md)). Press Esc in the message box to enter Normal mode. If a completion menu is open, the first Esc closes it. The cursor returns to its last visible position or starts on the newest visible message or top line.

**Use ⌃C to stop a turn in Vim mode.** Esc no longer stops work. Use the chat menu or palette to rewind.

| Action | Keys |
| --- | --- |
| Move by character or screen line | `h` `l` or `j` `k`, or arrow keys |
| Move by word | `w` `b` `e` or `ge`. Use `W` `B` `E` or `gE` for whitespace boundaries. |
| Line start, first nonblank or end | `0` `^` `$` |
| Find a character on this line | `f` `t` `F` `T`. Repeat with `;` or `,`. |
| Block, start or end of loaded text | `{` `}`, `gg` or `G` |
| Scroll half or full page | ⌃D ⌃U, ⌃F ⌃B or Page Down and Page Up. Ctrl+F remains Find on Linux and Windows. |
| Top, middle or bottom visible line | `H` `M` `L` |
| Center the current line or move it near the top or bottom | `zz` `zt` `zb` |
| Open, close or toggle a fold in Normal mode | `zo` `zc` `za` or Enter to toggle |
| Search, next, previous, word at cursor | `/` `n` `N` `*` |
| Visual, Visual line, swap selection ends | `v` `V` `o` |
| Select a word or block | `iw` `aw` `iW` `aW` `ip` `ap` |
| Select inside or around quotes or brackets | `i"` `a"` `i(` `a(`. Other quote and bracket pairs work too. Backticks must be visible. |
| Copy a selection or a line | `y` or ⌘C in Visual, `yy` or `Y` in Normal |
| Reply or ask a side chat about a selection | `r` or `s` |
| Return to Normal | Esc or ⌃[ |
| Return to the message box | `i` `a` `A` `I` or click the box |

Prefix a motion with a count, such as `3j` or `2f,`. Folds ignore counts. Esc cancels an unfinished key sequence. Amber indicates an unavailable action. Click a waiting question to use its number keys. Operators and registers aren't available.

Search wraps in both directions. Enter moves to the next match. Esc preserves your position. Searching in Visual extends the selection. A click moves the cursor. Dragging or double-clicking returns to mouse selection.

### Customize Vim keys

In **Settings › Keyboard shortcuts**, search for a binding such as `gg` or `ctrl d`. Enter one or two keys, such as `zg`. Pause or press Enter to keep a single key. Changes apply immediately through `vim.bindings`, for example `{"down": ["n"]}`.

A binding can't duplicate or start another binding in the same mode, start with 1–9 or use the stop key. Entering Vim mode and stopping a turn require single Control shortcuts. Esc can also enter Vim mode. Rebinding either action releases its old behavior.

Arrows, page keys, Enter for folds, copy shortcuts, digits and the second keys of text objects stay fixed.

## The palette

Press **⌘K** or choose **View › Command Palette…**. In a terminal, use **⇧⌘P** because **⌘K** clears the terminal. Type a chat title or action. The palette lists pinned chats first, recent chats next and archived chats last. Only available actions appear, with shortcuts and recent choices first.

### Side chats

Press **⇧⌘B** to ask a question in a separate conversation with the current chat's context. The side chat inherits mode, model and effort. Changes there affect only that side chat. **Context** lists its usage separately.

- **⇧⌘B** or **−** hides the pane without ending the chat. A dot marks ongoing work or an unseen result.
- Open a task card to inspect a side chat's subagent or workflow. Stop and reply actions there apply to the side chat. The task pane hides with it.
- **Keep as chat** creates a separate sidebar chat with the same conversation and settings.
- **×** ends the session. A side chat with messages appears in **Archived**. **Undo** restores it within 10 seconds if its parent remains available and the slot is free.

After two minutes without an open window, the side chat stops running. It can reopen with the main chat after an update, including its draft ([ADR 0027](adr/0027-what-lives-only-in-memory.md)). If the parent is asleep, **⇧⌘B** wakes it. If the agent lost the session, Nushi archives the conversation when possible.

Archiving, deleting, manually sleeping, reloading or moving the main chat ends its side chat. An assistant [focus chat](assistant.md#focus-chats) uses the same space. **Close and open** stops the previous chat before replacing it. Reopen a focus chat from its task.

### Reply to selected text

Select text and choose **Reply** or press **R**. Your comment and the Markdown quote join the next message. **Side chat** asks separately. Neither action depends on clipboard preferences. The toolbar follows the selection as you scroll.

On the phone, press and hold to select. Tapping the transcript dismisses an empty reply box. A nonempty reply keeps its original quote even if you change the selection.

## Find

Press **⌘F** to search the focused view. Enter moves forward through matches, Shift+Enter goes back and Esc closes search.

| View | Search order and scope |
| --- | --- |
| Chat | Newest first. Searches messages, thoughts, notices, question text, tool titles and output, including folded rows. Excludes diffs, plans, form controls, attachments and images. |
| Terminal | Newest scrollback first. Use ↑ for older matches and ↓ for newer ones, as in chat. |
| Changes | File paths and both sides of each diff. Enter continues into the next file. |
| Files | Top to bottom in the visible text. Includes rendered Markdown, editor text, source, CSV headers and all CSV rows. |
| Mac web views | Visible page text in HTML previews or browser tabs (ADR 0143). |

Chat search ignores case. New output doesn't displace your current match. Folded rows show match counts. Search covers the [whole conversation](adr/0144-find-counts-the-whole-chat.md), including messages Nushi hasn't loaded yet. Rendering Markdown can change a count. If the daemon fails, **Searching loaded messages** offers **Load all**.

Large files and diffs count in batches of 10,000. Navigation still reaches every match. For CSV matches past the 500 visible rows, the search bar gives the row number.

## When a turn fails

Read the agent's error at the end of the chat. Nushi doesn't automatically resubmit a failed ordinary chat turn. The recovery button depends on how far the agent got.

- **Continue** sends "Continue." if the agent produced work, including thoughts, tool calls, plans or questions. An error message alone or activity from an earlier subagent doesn't count.
- **Try again** resends your last message with images to its original recipient, including a subagent, if nothing came back.
- In **Deshi**, both actions resume the recorded message without sending another copy.

Neither action rewinds files or clears your draft. The button stays while the error is the last item in an active chat. It becomes unavailable during work or rewind. After restart, the notice requires a transcript copy.

### What happens to queued messages

Stopping a turn or reaching an error holds the queue. Your recovery action or next message goes first. A successful model turn releases the remaining messages, even after sleep or a folder move. Local commands such as Claude's `/context` or **Compact** don't release them.

If an agent accepted a message mid-turn, earlier work still counts toward **Continue**. If it refused the message, Nushi keeps it for the next turn and sends nothing else into the current one.

An agent may retry its own model request. Deshi shows a countdown and replaces partial output. Freehand's **Retried** marker counts attempts. Repeated text can remain. The marker survives a restart only in Nushi's transcript copy.

## Writing a message

| Action | Default | **Enter starts a new line** on |
| --- | --- | --- |
| Send while idle | ⏎ or ⌘⏎ | ⌘⏎ |
| Queue during a turn | ⏎ | ⌘⏎ |
| Stop and send immediately | ⌘⏎ | ⇧⌘⏎ |
| Insert a line | ⇧⏎, ⌥⏎ or ⌃⏎ | Also ⏎ |

Change this in **Settings › General** ([ADR 0147](adr/0147-enter-starts-a-new-line.md)). The same line keys work in replies, review comments and subagent boxes. An open completion menu takes Enter first. Return on the phone always sends.

**Queue** can deliver a message during the current turn if the agent accepts it. Otherwise it waits. Use **Stop and send** when the new instruction should interrupt the current turn.

### Files and photos

Use **+ › Add files or photos** (⌘U), drop files onto the chat or paste with ⌘V. Use **Mention a file** or `@` for paths and folders. **Slash commands** inserts `/` and lists commands.

| Limit | Amount |
| --- | --- |
| Files per message | 10 |
| Desktop file | 100 MB |
| Images combined | 20 MB. Agents may reject messages above about 22 MB. |
| Phone upload | 8 MB per file, 100 MB retained per chat. Oldest files go first. |

Supported images travel as images. Other desktop files travel as [links to their current locations](adr/0091-attached-files-go-as-links.md). Claude asks before reading outside the chat folder. If an agent can't accept a pasted picture, Nushi warns you. A copied URL or text with a picture representation pastes as text.

The phone uploads complete files to the daemon's data folder. They stay until deletion of the chat or eviction at the limit. If an [older daemon](adr/0004-connect-over-unix-socket.md) refuses uploads, update it on the Mac.

Click a sent file chip to open a supported file inside the chat folder. Other chips reveal the file in Finder. Files already mentioned in the message don't need a separate chip.

### Markdown and code boxes

The composer [previews Markdown](adr/0160-the-box-draws-markdown-and-hides-its-markers.md) without changing the text it sends, copies or undoes. Move the cursor beside formatting to reveal hidden markers. Heading, quote and list prefixes stay visible. Escaped markers, URLs and code keep their literal meaning. You can use `**bold**`, `*italic*`, `~~strike~~` and `[link](url)`. Commit messages don't use this preview.

A new line continues list numbering or bullets at the same indentation. A blank item ends the list. **⌘Z** undoes the line and its marker together. Pasted text stays unchanged.

To create a [code box](adr/0169-a-code-box-in-the-prompt-box.md) in a desktop chat or side chat, start a line with at least three backticks or tildes. Optionally add a language. Press the **new line** shortcut. **Plain Enter sends by default**, even inside code.

- Nushi adds a closing fence and preserves both fences in copied and sent text. Pasting nested blocks lengthens the outer fence as needed ([ADR 0155](adr/0155-code-blocks-written-inside-code-blocks.md)).
- Press ← at the start of the code to edit its language. Known names include `ruby`, `rb`, `python`, `py` and `sh`. Highlighting waits for a pause above 2,000 characters and stops above 20,000.
- Tab indents four spaces. Shift+Tab removes an indent. New lines keep their indentation. File suggestions stay off inside the box.
- Use ↑ or ↓ at the first or last line to leave the box. Typing the closing fence on the last line also exits. Backspace removes an empty box. Cutting through a fence restores plain text.

Phone, command, reply and comment boxes use ordinary fences. So do blocks nested in quotes or lists.

### Run a command with !

**A leading `!` runs a shell command immediately**, even during a turn ([ADR 0148](adr/0148-a-message-starting-with-bang-runs-a-command.md)). In the desktop main chat, check **Runs in** before pressing **Run** or the send shortcut. A leading space keeps the message literal. A lone `!` does nothing. The phone and side chats send `!x` as text.

Nushi opens a separate terminal in the chat folder. Your shell runs with `-l -c`, so interactive-only aliases from `.zshrc` or `.bashrc` may be missing. Other attachments stay in the draft. Review the [output card](#running-a-code-block) before your next message.

## Spell check

**Settings › General › Check spelling while typing** starts on. Nushi uses the system checker on Mac and Windows, and enchant with Hunspell, Nuspell or Aspell on Linux. Underlines appear once you leave a word. They never block sending.

Click or right-click an underlined word. In the composer, **⌘;** or Linux **F7** finds the next typo and returns the cursor afterward. Select a suggestion with ↑, ↓ and Enter or press 1–4. Esc closes the menu. **⌘Z** undoes a correction.

**Ignore** lasts until you quit. **Add to dictionary** updates the system dictionary or Linux's `$XDG_CONFIG_HOME/enchant/<language>.dic`.

Nushi checks the first 20,000 prompt characters. It skips code, paths, URLs, names, short words, identifiers and words the agent used in this chat. It checks hyphenated words in parts. Comments, reviews, replies and pull request descriptions use spelling checks. Subagent fields, question notes, pull request titles, commit messages and Jira transitions don't.

## Rewind

**Rewind changes conversation history only. Files stay on disk.** The agent forgets the selected message and everything after it. The message returns after any existing draft text.

Choose **Rewind** on one of your messages. With Vim mode off, press Esc twice quickly for a searchable list, newest first. **Selecting a message in that list rewinds immediately.** The chat menu and palette work in either mode.

Stop active work before rewinding. **Stopping…** stays until the agent finishes. If cancellation fails, Nushi explains why. The daemon's `CancelTurn` request may return after 5 seconds while the turn continues. **Sleep** or **Archive** stops the agent. A return of your message waits without a timeout and locks only the requesting device's box.

### Stop before an answer

If the agent hasn't answered, **Stop** returns your message. Work by a background subagent from an earlier turn doesn't count as an answer. After input during a running turn, subagent steps count as current work.

A running subagent, command or workflow can prevent automatic rewind. Nushi returns the message but warns that the agent still has it. Codex and Ante also can't rewind to messages sent within a turn.

### Deshi

Use **Rewind to here** on a reply or right-click a command to return to just after that step. There's no confirmation. **Undo** restores the conversation until you continue. It also removes the returned draft if unchanged. Choose **Continue** to proceed without a new message. Background work continues.

## Fork

Choose **Fork chat** for a separate conversation, or **Fork from here** on an agent reply to include only messages through that point. Deshi also offers the latter on commands. The agent must support the requested fork.

**Both conversations share files, folder and worktree.** The [fork](adr/0067-forking-a-chat-makes-a-new-chat.md) inherits the agent, mode, model and effort. Its title ends in "(fork)". During a turn, only finished work transfers. Freehand requires the turn to end first.

A running workflow stays with the original chat. Its copied card points back there. This also applies to saved or archived side chats. Archiving a side chat stops workflows it started itself.

**Undo** is available for 10 seconds, until another fork replaces the notice or the new chat receives work. It deletes the fork's record, transcript and [agent session](adr/0015-delete-takes-the-agents-history.md) where supported. Freehand and oh-my-pi keep their sessions. The original chat and shared worktree remain. A failed deletion leaves the fork in the sidebar.

## Changes and review comments

**Changes**, beside Chat, is the chat's diff viewer: its folder's uncommitted changes, or its branch's for a worktree chat (Uncommitted, Branch and Commits pick which). In Uncommitted you can stage and commit; Branch and Commits only read. Push, in the bar of every scope, sends the chat's branch. Branch counts from where the branch left its base or the base's upstream, whichever is later, so a branch rebased onto a newer `origin/main` than the local `main` shows only its own work.

When a chat's subagents work in worktrees of their own, a menu at the left of the bar picks the chat's folder or one of those **related worktrees**. One of them has no staging or commit box, but takes review comments as the chat's folder does ([ADR 0081](adr/0081-related-worktrees.md)). They're its own, apart from the chat's even on a file of the same path, and from another worktree made since at the same folder, and Send to agent gives them to the chat's agent, the subagent having usually exited, with a line naming the worktree's folder and branch. Its diff is first read when you pick it, click a scope or press Reload, because that runs the repository's filters: after a turn ends the view says **Changed** and waits for you. Once read, it shows again when you come back to Changes, and after a relaunch it is read again when the chat's Changes shows; one you picked but never opened comes back as the chat's folder. A removed worktree isn't listed in the menu or the Worktrees widget, but for the one Changes shows: it stays, in muted ink, until another is picked, its commits still read while git keeps them, and the bar says "Removed" or "Merged, removed" after its name. Nushi doesn't keep them for you: when git has collected them, the view says they're gone. When the chat's own agent made a worktree beside the chat's and committed there, while the chat's folder has no changes in the scope shown and no commits of its own, the view says so where the diff would be ("This chat's commits are in feed-pagination, another worktree.") with **Show its changes**, which picks it, and the Changes widget adds a **Commits in** row naming it. A subagent's or a workflow's worktree doesn't count, nor a merged one. **Move chat here** beside it, and in the bar's Push place while any related worktree shows, moves the chat into that worktree as picking it in the Environment widget does, its question included; off while the agent works or waits on you, or once the worktree is removed. After a move Changes shows the chat's folder again, the scope picked for the old folder forgotten, so it opens on Branch when the new folder's branch has commits, and the worktree it now runs in leaves the menu's rows and the Worktrees widget; the menu stays, reading Chat's folder. Under **Other worktrees** the menu lists the rest of the repository's, the main folder first. One of them is read the same way, on a pick, against the default branch, and takes review comments as a related one does: they go to this chat's agent, never to another chat working there, under a line naming the folder and branch. They're kept by both, so a worktree made again at the folder, or switched to another branch, has none of them; those not sent stay listed above the files, and the line says the branch the folder is on now, or that the worktree was removed since. One you're still writing stays open as the branch changes. Once the agent claims that worktree, or the chat moves there, they show on the related worktree's or the chat's own files.

- The list has the keys as the tab opens: ↑ and ↓ go through its rows, folders too (a file's shows its diff, a folder's leaves the diff as it is), Home and End to the first and last file; ← folds a folder (on a file, the folder holding it, and goes to that folder's row; on a folded one, up to the folder above), → opens one (on an open one, goes to its first row), ⏎ folds or opens the folder the keys are on, Space ticks the checkbox of the row they're on, and Tab goes to the diff. The keys are never on a row a fold hid: folding the folder that holds them, by a click too, puts them on its row. Like the Files pane tree's, these keys are fixed: they aren't in Settings › Keyboard shortcuts.
- Each file and folder has a checkbox to stage it whole. A dash means part of it is staged, by a terminal, by its blocks, or because it changed since: a click stages all of it.
- A text file modified in place stages one change block at a time (issue #82): under the pointer, or reached with Tab, each block of its diff has **Stage** at its top right, and a staged one wears a solid green **Staged** chip, which turns into **Unstage** under the pointer; a pressed one stays in sight, its spinner turning, until git answers. The blocks are the ones the diff draws; only the index is written, never the file. A new, deleted or renamed file, a binary or over-large one, a link, a submodule, an unmerged one, one a filter driver cleans (git-lfs), one staged and then changed again, and one whose staged change the blocks don't show (a last newline, CRLF taken to LF) stage only whole, and show no block buttons. If the file or what's staged of it changed since the diff was read, the press is checked again: an index that moved alone (the agent's `git add`, an earlier press) is read again and the press sent once more; a file whose text moved is refused with git's words, and the view reads it again ([ADR 0079](adr/0079-stage-and-commit-from-changes.md)).
- **Push** in the bar sends the chat's branch alone, as your `git push` would (your credential helper or ssh agent, your pre-push hook): to its push remote when `branch.<name>.pushRemote` or `remote.pushDefault` names one apart from its upstream's (a fork), else to its upstream of the same name, or with none to the only remote or `origin`, which it then tracks. It reads **Push (n)** with n commits the remote's copy lacks, **Publish** when the remote has none (off, its tooltip naming the base, when the branch has no commits past the base Branch counts from, but for the remote's default branch), and is off with nothing to push, all from the refs as last fetched. It is off too, saying why under the pointer, where it won't push: a detached HEAD, an upstream of another name or a local one, several remotes without `origin`, or a remote with push refspecs of its own (`remote.<name>.push`); push those in a terminal. A press sends the branch shown, and is refused if the folder has another checked out by then. It never forces, nor sends tags or submodules. The remote's default branch (its HEAD as fetched, else `main` or `master`) is pushed only after you confirm it; a host's other protected branches aren't known offline, so the host refuses those. A failed push turns the button into **Push failed** in red, git's words in its tooltip and in the failure toast, until you press it again or the branch moves. A push from the chat's Changes makes the branch the chat's own, so its pull request is found.
- Under the files, write a message and press Commit (⌘⏎). It commits what's staged, as `git commit` does: hooks and signing run, and what a failing hook says shows there, or in a toast if you've left Changes by then. What you type while a commit runs stays for the next one, and a message the agent writes never replaces what you typed meanwhile.
- The ✨ button asks the chat's agent to write the message from what's staged and why the chat did it, for Claude and Codex while the chat is idle. Nothing commits until you press Commit, and the chat shows no trace of it.
- A commit follows your git: your identity, signing (GPG or SSH), hooks and `commit.*` settings. If signing fails, nothing is committed.
- Commit takes the files shown staged when you press it. If others are staged by the time it runs (the agent's, say), what's staged changed since it was shown, or files outside the chat's folder are staged, it refuses: look them over and press it again. While the agent is working it warns that files may change ([ADR 0079](adr/0079-stage-and-commit-from-changes.md)).

**Side by side or unified.** The bar's view button (beside the list's tree or list), View › Show Diffs Unified or the palette shows diffs unified: one column, each change's deleted lines above its inserted ones, with both line numbers. It's one choice for every diff (Changes, tool calls, a pull request's Files), remembered. An added or a deleted file always shows in one column, since its other side is empty, and so does a diff too narrow for two panes and the phone's; the switch keeps your choice for the next file. Switching keeps the line you were on ([ADR 0107](adr/0107-unified-diff.md)).

- Select lines to write a review comment for the agent: a click on a line number, a drag across several, or the blue + at the start of the line under the pointer (a press on it is one on the line's number, so a drag from it selects lines too; not on the phone). With something unsaved in the box, a click on other lines moves the box there with its text, and Edit on another comment only says to finish or cancel it first.
- Select code with the mouse to copy it, in every diff (Changes, tool calls, a permission's card, a pull request's Files): a drag across the code (by character, across lines), a double click a word, a triple click a line, Shift-click extends; ⌘C (Ctrl+C on Linux and Windows) or the right-click menu's **Copy** copies it as shown, without line numbers or +/- markers, folded lines left out. A click in the code never opens a comment, and a comment box keeps its own ⌘C and Esc while you type in it. One selection at a time: code or lines. Not on the phone, where a drag scrolls.
- **Send to agent** puts the comments into the chat's box as reply cards, to send with your next message, and takes you back to the chat. Two or more cards in a message are numbered, in the box and the sent message, by the number in each card's mark in the text the agent reads (`<!-- reply 2 -->`), so its "#2" is the second card. It sends every view's, another worktree's after the chat's own under the line naming it. Beside a related worktrees' menu in a narrow window it reads **Send**.
- **Send to side chat.** While the chat has a side chat (open or hidden), Send to agent is a split button: pressed, it fills the chat's box as above; its ▾ offers **Send to chat** and **Send to side chat**, which puts the same cards (another worktree's named the same way) in the side chat's box instead, shows the side chat if hidden, and says so in a toast ("Added 2 to the side chat's box"). Over the box, a **Send to side chat** link sits beside Send to agent, and the palette and the chat's ⋯ have **Send review comments to side chat**, all only while there's a side chat. Sending while the side chat works is fine: the cards wait in its box. One that ended before its choice was picked takes nothing, and the toast says so. A card taken out of the side chat's box removes its comment, as from the chat's. With no side chat nothing changes, and Changes' bar keeps its look.
- Comments not sent yet show in the header ("Changes 2") and over the box, with Send to agent and Show.
- Taking a comment's card out of the box (or its queued message out of the queue) removes the comment: it doesn't come back with the next Send to agent.
- A sent comment whose lines the agent has since changed leaves the code: the diff says how many in a quiet pill above its first line, at the right ("2 sent"), whose list shows each with the lines it was on, to remove. A comment not sent stays on its lines, or above the file with the lines it was on when they're gone. The box of one you're still writing follows its lines too, and quotes them as you picked them; with them gone it stays where they were and says it's outdated.
- A comment on a file the view no longer shows (committed, reverted), or made in another view (another worktree is one, named by its branch, "(removed)" after it once it's gone), shows above the list with the lines it was on, to remove, or to edit while not sent. A sent one goes once the turn that took it has ended and its lines or its file changed, or the file was committed, or, in one of the **Other worktrees**, once that worktree was removed or is on another branch.

## Previews and artifacts

A file a chat's agent (or one of its subagents) wrote opens in the **Files pane** beside the chat, kept current as it changes (below: the pane holds the open files at its left and the folder's tree at its right):

- **Markdown**, rendered;
- **images**;
- **HTML pages and SVG** in a web view: the CSS, scripts and images beside them load, and the network too. A link out opens in your browser. Reload, and Open in browser;
- **PDF**;
- **CSV** as a table (its first 500 rows);
- **code and text** (JSON, YAML, logs, source files) as their source, highlighted. A tab reaches the next stop of four columns (**Tab size** in the Files pane's ⋯ or View › Tab Size: 2, 4 or 8), mid-line too, as it does where you edit the file; copying gives the tab itself. **Show whitespace** (the Files pane's ⋯, Settings › Appearance › Layout's Show whitespace in files, or View › Show Whitespace and the palette; off at first) marks each space with a faint dot and each tab with an arrow across it, in the source and while you edit; the marks are only drawn, never copied or saved.

In the pane's second row, over the file, its **path line** shows where it is, relative to the chat's folder (`docs / roadmap.md`; a file outside the folder from `~`). Click it to copy the path (as `docs/roadmap.md`, or the full path for a file outside the folder); "Copied" says it worked. Markdown, HTML, SVG, CSV and diagrams have the **source button**, `</>`, after the path: "View source" shows the file's text, and while it does the button is lit and says "View preview". On the Mac each file keeps showing its source or not, per chat, until Nushi quits.

**The outline.** A Markdown file with two headings or more has a rail of short dashes left of its text, one per heading, indented by level, the section you're reading long and in the accent color; it follows as you scroll. Point at the rail (on the phone, tap it) to list the headings by name; click one to scroll there (at once with Reduce Motion on). Moving the pointer away closes the list. The source has no outline.

**Editing a file.** On the Mac a file that shows as source (code and text, or the Source of Markdown, HTML, SVG, CSV and diagrams) is editable: click in it and type. There's no Edit button. It saves with ⌘S (File › Save) and when you click into somewhere else that takes typing: the prompt box, a terminal, another file or pane, another tab or chat, another app, or quitting. Opening a menu, the palette or a dialog, finding, or selecting text in the chat or a rendered file doesn't save; nothing saves on a timer. While a file has unsaved changes its tab's ✕ is a small dot (the ✕ comes back under the pointer), or the dot follows its name when it's the only file open. A file keeps its byte order mark, its line endings (LF or CRLF, as the file has them now) and its last line's newline or lack of one; pasted text takes the file's line endings. In a file indented with tabs (Go, a Makefile, or one whose lines mostly start with a tab) Tab types a tab and Return keeps the line's tabs; elsewhere they indent with spaces. ⌘Z and ⇧⌘Z undo and redo.

If the file changes on disk (the agent edits it, or you do in a terminal): with nothing unsaved its new text just shows. With unsaved changes, changes on other lines are merged into yours, which stay unsaved, and a line says **Merged a change from disk** with Compare. Changes to the same or neighbouring lines are a conflict: an amber dot, and **Changed on disk** with Compare (the disk's version against yours), **Overwrite file** and **Discard my edits**. Undo can't go back past a change from disk, so it can't quietly take the agent's work back. A file deleted while you had unsaved changes says **Deleted on disk**, with Save (writes it again) and Discard, also when it was **Changed on disk** before. One that grows past 1 MiB while you had unsaved changes keeps them on show, read-only under **Read-only: it’s over 1 MiB.**, so you can still copy them. Closing a tab, the pane or Nushi, deleting the chat and turning the assistant off save first; what can't be saved is never dropped without asking (Discard or Cancel).

**The source's right-click menu.** A right-click in a file's source in the Files pane, read-only or being edited, opens a menu: **Copy** (the selection), **Copy path** (the path as the path line copies it, with the selection's first line or else the line clicked: `docs/roadmap.md:12`), **Quote in reply** (the text selected as a reply card in the chat's box, with its file and line numbers, the text in a fence; the file stays in sight, and the card has no words of its own until you write the message), **Show blame** or **Hide blame** (as the bar's Blame button, wherever the file has Blame), **Show in Finder** (the platform's file manager) and **Open in your editor** (the default text editor). While editing it adds **Cut** and **Paste** and **Find…**, which opens the editor's find; a read-only source has no find of its own, so no Find. Copy, Cut and Quote in reply are off with nothing selected. The right-click leaves the selection as it was (it doesn't select the word under the pointer or move the caret), and the menu doesn't take the focus: the selection stays drawn, ⌘C and typing go to the text, and Esc closes the menu.

**Quote in a file.** Text selected with the pointer in a file's source in the Files pane, read-only or being edited, or in a Markdown file's preview there, has the transcript's toolbar over it with **Quote** (it answers nothing, so it isn't called Reply), which opens the transcript's reply box there: what you write goes into the chat's box as a reply card that quotes the text selected (exactly as selected, not its whole lines) with its file and line numbers, as Quote in reply's does, your words as the card's text. **Q** does what Quote does in a read-only file and in a preview; in one being edited it types. Esc closes the box and puts the focus back in the file; a click in the file closes the box, and a click that clears the selection or starts a new one takes the toolbar away. The toolbar stays through a scroll, a press on a source's scrollbar and a selection changed with the keys: it follows the selection while any of it shows and, once it has scrolled out of view, waits at the edge it went past (top or bottom, where it was across, and under the find bar while it's open), still quoting it; it's placed as it's drawn, so it never trails the text. A preview's quote is the selection as Markdown (as Copy as Markdown writes it) under the file's path, with no line numbers: the rendering's text written back as Markdown isn't the file's bytes, so lines matched from it could be wrong. You stay in the file to quote more of it: the box is beside it. Where the Files pane hides the chat (expanded, or over it in a narrow window), a toast says "Added to your message", or "Already in your message" when the same quote with no words of its own is there. An archived chat, or one whose agent no longer has its session, has no box, so neither Quote nor Quote in reply is offered there, as in the transcript. Typing in the box doesn't save a file being edited, as find doesn't.

After you save, the agent of every chat whose folder holds the file is told with its next message, by a bare tag before yours, no words of Nushi's: `<nushi-edited path="a.go"/>`, one a file. It isn't told after a daemon restart.

Read-only, with the reason above the text: a file that isn't text or isn't UTF-8, whose lines end in more than one way or that has a lone carriage return, over 1 MiB, with more than one hard link, read-only (not yours, or without its write permission), or anything that wouldn't save byte for byte. JSON shows as it is while it can be edited, not pretty-printed. The phone never edits.

**Browser tabs** show web pages beside the chat, such as the dev server the agent started, or any site: the globe in the chat's header (or New browser tab in the palette, or the + after the tabs while a browser tab is open) opens one, and pressed again hides the browser until you press it once more. Closing the browser (its ×, or a subagent's pane taking its place) keeps its tabs the same way: only closing its last tab ends them, and a hidden tab's page isn't loaded until it shows again; type an address and Return. `example.com` opens over https; `localhost:3000` (or just `3000`), an IP address such as `192.168.1.20` and a `.local` name over http; type `http://` for another site without https. The field searches nothing: what isn't an address gets a note. Back, Forward, Reload (⌘R) and the address (⌘L) are in its bar; out of the field it shows just the site, and the button at its right end opens the page in your browser. Links and redirects stay in the tab; a mail address opens Mail, and a page's link to a file doesn't load; typing a file's address (`file:///Users/me/notes.md`, or just `/Users/me/notes.md`) opens that file in the Files pane, opening the pane if it's closed. A site you sign in to stays signed in, in Nushi's own web store (not Safari's). A tab's page loads again each time you come back to it. A link you click in a chat (in a message or a tool call's output) to your Mac or your local network, such as a dev server, opens in a new browser tab; a link to any other site opens in your browser. To have your browser open local links too, turn off **Open local links in built-in browser** in Settings › General. In a window too narrow for the browser beside the chat they open in your browser. A website in a tab can't reach your Mac or your local network: its page can't load anything from `localhost`, `192.168.…` and the like, nor send the tab there (the tab says so; type the address to go). Your own local pages, such as a dev server, keep full access.

**Dev servers.** The Servers button on a browser tab's bar lists the dev servers of the chat's folder (its `.agents/launch.json` and `.claude/launch.json`), each with ▶ to run it or ■ to stop it, and lists them again when either file is made, edited, saved over or removed (the daemon watches the files of the last eight folders whose menu showed, through the system's file events); a server's page opens in a tab once it answers (in the tab already at it, which loads again if it couldn't reach the server). An entry can add `"nushi": {"noTab": true}`: its start opens no tab (its name still opens one), for a site you look at in your own browser. A worker that listens on no port takes `"nushi": {"noPort": true}`: it gets no port and no `PORT`, nothing checks one, and it shows as running while its program runs. When an entry names no port, Nushi guesses 3000 (as Claude desktop does); a server that doesn't answer on it shows "No answer on guessed port 3000" muted rather than as a warning, and its tooltip says how to name the port. A server whose program has started, running, failed or stopped, has **Logs** on its row, which opens its output in a drawer at the bottom of the browser pane, live and in its colours, with its name, state and port, ■ while it runs, and ✕ to close it; drag its top edge to resize it. It keeps to the latest line unless you scroll up. Nothing in the output can act on Nushi: you can't type into it, its links don't open, and its escape codes can't set the clipboard or a title. A failed server's tooltip shows its last lines and points to Logs for the rest. The output lives in the daemon's memory, from the server's start (a daemon restart loses it), and of the last five servers to end in a folder. A running server holds a daemon update, which waits for it. When you take the update anyway with **Restart now** on the update bar (or Restart daemon while the bar shows), the servers that ran start again in the new daemon, without opening tabs, as new runs with fresh logs; one whose entry changed meanwhile, or whose folder its chat's agent no longer trusts, isn't started, and its row says why. Restart daemon with no update waiting, a crash or a logout starts none again.

The browser's tabs are chips in the pane's title row (a file's tab is in the Files pane). At the row's right end, **Expand** (the two arrows) gives the browser the whole chat area, the conversation, its header and the terminal hidden behind it, until you press **Collapse**, press Esc (outside the page) or ⌃` (which shows the terminal too), hide the browser or switch chats. Its **⋯** menu, as Claude desktop's:

- **Save screenshot**: the part of the page in sight, as a PNG, where you choose to save it.
- **Open local links in built-in browser**: the same switch as Settings › General's.
- **Manage allowed sites…**: the sites you let reach your Mac and local network. Add one under Add URL (a host such as `example.com`, or a page's address; Return or + adds it; a local address needs no adding), take one off with its bin, or Clear all after a confirmation.
- **Local network access**: Blocked or Allowed for the site showing (a site you allow can load from `localhost` and your network, as your own pages can; reload the page after changing it). A page on your Mac or local network always has it, so it says Allowed and can't be changed. A new tab has none.
- **Clear browsing data**, under Cookies: after asking, removes every site's cookies, storage and cache from the browser tabs, which signs you out of the sites you signed in to there, and reloads the page. File previews keep no cookies, but their pages' storage goes too. Your own browser keeps its data.

**A file its name doesn't place** (a script with no extension such as `scripts/deploy`, `LICENSE`, a dotfile such as `.envrc` or `.editorconfig`, an unknown extension) opens from the Files pane, Open file and your message's chips, and the file viewer reads it: text (valid UTF-8, no NUL byte in its first 8 KB) shows as source, highlighted for the program its first line's `#!` names (`#!/bin/bash`, `#!/usr/bin/env python3`, node, deno, ruby, perl, lua, osascript and more), else by its name (`Dockerfile`, `Gemfile`, `.envrc` as shell), else plain. Anything else says "Can’t show this file: it isn’t text." with Show in Finder. Text is editable as any source is (below).

**Wrapping.** A source's long lines wrap at first. **Word wrap** in the Files pane's ⋯, ⌥Z once you've clicked in the source, View › Wrap Lines or the palette turn it off: long lines run on and the view scrolls sideways (with Shift and the wheel, or the trackpad), the line numbers staying put. It's one choice for every file's source, remembered. The phone's preview has the same button; its choice lasts until the page reloads. Rendered Markdown and pages, Changes and the code in messages always wrap.

**Artifacts** are the files made to be looked at: everything but code and text, which Changes shows. Open one from:

- its tool row's Preview (in a narrow row, such as a subagent's pane's, inside the opened row; a narrow row leaves out its `+n −m` too, which its diffs show);
- the Artifacts widget in the details panel, the open one marked. The palette's Artifacts… shows the panel and the widget, or lists them in a window too narrow for the panel.

Each list shows the files the chat wrote that way, in the same order, in a long chat those it wrote before the part you've scrolled to too (and so do the Files pane's marks of what the chat wrote): the daemon names what the items above the loaded part wrote with the chat (`GetChatResponse.older_written`, API 154; the 1000 changed last), and the app goes over what it has after them. A file only shown above the loaded part, never written, joins once its part loads.

1. those you pinned (the pin shows when the pointer is over a row; pins are kept per chat);
2. the recent: what the agent wrote in the last turn, the file open now, and those you opened in the last hour, newest first;
3. the rest, newest first.

The widget shows five, each its kind on the right (its folder and when it changed when the pointer is over it), then Show more, which opens up to 50; past those, Show all in Artifacts… lists every one in Artifacts…, whose rows show each file's whole name and, in the room left, its folder (cut from its start, so a deep worktree's keeps its end) and when it changed, or Gone. One rule for a file no longer there, wherever it is: if its folder is gone too, as a worktree removed once its branch merged (beside the chat's folder, or under it as Claude's `.claude/worktrees/<name>`), it isn't listed, each such folder looked at once and again a minute later, not per file; if its folder is still there, it stays a row, its name muted and in italics and "Gone" in its kind's place, with no pin on hover, its tooltip saying "Not there any more" (from the time the row reads anyway). Collapsed, it counts what it lists. The phone, which can't look, lists them all. While the pointer is over its rows they hold their order, so a click opens the row it's on; files that came meanwhile take their places once it leaves. The keyboard's focus holds nothing, so a row opened with Enter never freezes the list. The phone's Artifacts list shows the recent and folds the rest under "Older (n)" (with none of either, the three newest), without pins.

**A Claude workflow's files.** A workflow's agents write files no call of the chat names; each list takes them in too (`Workflow.written`, API 156), placed among the chat's own by when they changed, a file both wrote one row. They come every few seconds while the run goes, each once its write came back without an error, and one in a folder outside the chat's (a worktree beside it) opens as the chat's own do. A row a workflow wrote has no mark; its tooltip names the run on a line of its own ("Written by the workflow" and its name, or its id while it has none, as its card says) when that run changed the file last. The files of a workflow launched above the loaded part are listed, unnamed until its part loads. Not listed: a file a shell command made (as for the chat's own agent), a file Claude deleted, since Claude's file tools have none (the chat's own delete calls still take one out), and the files of a worktree removed since (above).

The open file's name, in the Files pane's top row, shows its path when the pointer is over it; a click shows the file in the tree, the folders above it opened, and the tree itself if it was hidden.

**An agent can open a preview itself.** Claude and Codex have a `show` tool, for a finished page, document or image. Their own permission prompt asks first, as for any MCP tool, and names the file; opening an HTML page runs it, so allowing the tool for good means pages open unasked. Freehand and OpenCode have it too and ask nothing: the file opens the same way, and the row is Freehand's command (`freehand mcp call nushi show …`) or OpenCode's script (`execute`), with no Preview. The file opens in the Files pane beside the chat if that chat's transcript is showing: in the pane if it's open, else the pane opens where it fits beside the chat (from a chat area of 860; in a narrower window the row's Preview opens it). If you're in another chat, in Changes or in a view, nothing moves: the latest file opens when you next come back to the transcript, and the row ("Showed report.html") keeps its Preview button either way. The phone doesn't open anything by itself; use the row's Preview. A file can be shown only if Preview could open it: an artifact, wherever it is. `show` also opens a page your Mac serves (a `localhost` address) in a browser tab, under the same rules; its row ("Showed http://localhost:5173") has Open. Claude and Codex can also list, start, stop and read the output of the dev servers in your folder's launch files, by name (`preview_list`, `preview_start`, `preview_stop`, `preview_logs`); one whose name they can't use (ADR 0095: only letters, digits and `: _ . -`, 64 at most) is marked Agent can't name it in the Servers menu, and only the menu starts it; their prompt to start one shows the command it runs, and its page opens beside the chat once it answers. Freehand and OpenCode have these tools too and start a server with nothing asked.

**An agent can read your other chats** (a beta). Claude and Codex have two more of Nushi's tools: `chats_list`, the chats open in Nushi across your projects (not archived ones, side chats or the chat asking), each with its id, title, agent, model, folder, state and when it last changed; and `chat_read`, one chat's transcript as text, for example to see what an Ante chat wrote. A read has the messages both ways and each tool call's title, never what a tool read or returned, thoughts or images: the newest 40,000 characters, with the way to ask for older text (a message longer than that comes as its end only). It reads the chat as it is, from Nushi's copy if it's asleep, and never wakes it, reopens it or marks it seen. Their own permission prompt asks first, as for any MCP tool; the calls show as ordinary tool rows, "chat_read (nushi)". Freehand and OpenCode have them too and ask nothing: what they read goes to their providers unasked. Another chat's text goes to this chat's agent and its provider as it is, a secret typed there included, and can hold instructions the agent should not follow ([security](security/chats-and-transcripts.md), [ADR 0158](adr/0158-an-agent-reads-the-other-chats.md)).

**An agent can message your other chats and start chats** (a beta). The same chats have `chat_send`, which sends a message to another open chat, and `chat_new`, which starts a chat with a first message. The other agent gets the message as a turn of its own, as if you had written there: the message shows under a filled **From** pill naming the chat that sent it (a click opens that chat), and the sidebar shows the chat working, then unread. A busy chat queues it behind the running turn (it's never handed into the turn), and the queued strip shows the same pill (a click on it opens the sender, not the message to edit); **Send now** keeps it. Such a message isn't yours: it has no Rewind, a Stop never puts it back in your box, ↑ in an empty box recalls your own last message, and the assistant's offers stay until its reply to it. A chat you stopped, or whose last turn failed, takes no such message until you write there. With `notify`, the sending chat gets a turn of its own once the other chat's turn has ended and nothing more runs there, shown as a small label ("Price labels finished, 14:02", the chat's name a link to it), and reads the answer with `chat_read`. In the sending chat the calls are named rows ("Messaged Fix the menu page", "Started a chat in bakery-site: Price labels"), the chat's name a link to it, a refused call's reason under its row; Freehand's and OpenCode's, made from code, show as their code. `chat_new` starts the chat in the asking chat's own folder (its worktree included) on its own agent, or in another project that has an open chat, on a ready agent named by its title; it runs in that agent's remembered mode and model, and your **New chat** default doesn't change. The agent gives the new chat a title, and can name a model and an effort for it: the permission prompt names them, the row shows them under it ("On opus at high effort"), and they're that chat's alone, never the ones your next chat starts on. A model or effort the agent doesn't offer is refused with the list of those it does, and starts no chat. A folder whose own code for that agent nobody trusted is refused, asking you to start the first chat there. Messages between chats stop at 10 in a row (your next message, or a schedule's run, starts again from none), and one request's messages and new chats stop at 100 in all. Your agent's own permission prompt asks before each call in its asking modes; Freehand and OpenCode ask nothing. The assistant starts a chat only when you ask. An agent can also rename a chat when you ask it to (`chat_rename`): any open chat, or its own, but not an archived one or the assistant's; the row says "Renamed Price labels to Rye labels", so you can put the old title back. Your agent may not ask before a rename, as it changes a title alone. **Settings › General › Chats › Agents can message chats** turns `chat_send` and `chat_new` off, not renames; turning it off also drops every message from a chat still waiting in a queue ([security](security/chats-and-transcripts.md#messaging-other-chats-chat_send-chat_new), [ADR 0170](adr/0170-agents-start-chats-and-message-other-chats.md)).

**File tabs.** A second file opens beside the first: with two or more, the Files pane's top row shows their names as tabs after Files, the first where the one file's name was, and nothing else moves. Every way of opening a file does this, the agent's `show` too, and a file already open goes to its tab. With **Preview tabs** on (the pane's ⋯, View › Use Preview Tabs; on at first), a click in the tree opens a provisional tab in italics, which the next click's file replaces in its place; a double click on its row, its tab or its name, an edit, a pin, ⏎ in the tree or any other way of opening it keeps it. Click a name to show it. Its ✕ closes it, on the tab showing or under the pointer (the one file's ✕ is after its name); the next one shows, and closing the last leaves the pane open, its viewer blank. The pane's × hides it and keeps its tabs, as ⇧⌘E does. Names too long for the row shrink, then the row scrolls. Tabs aren't kept once Nushi quits, nor is a Files pane only a file's opening opened. Only the tab showing has a view, so an HTML page starts again when you come back to it. The phone has no tabs: it opens previews full screen.

**Files** (⇧⌘E, the folder button in the chat's header, View › Files or the palette) opens the Files pane beside the chat, as Claude desktop's: the open files at its left (blank with none open: "Open files appear here") and a tree of the chat's folder (its worktree, for a worktree chat) at its right, at the window's edge; opening a file never moves the tree. Every way of opening a file opens the pane on it. Nushi remembers it per chat. The tree's edge drags; as the pane narrows the open file gives width first, then the tree. The second row's right end has Claude desktop's three buttons: **Collapse all folders**, the tree shown or hidden (**Hide file tree**, ⇧⌘Y; the open file takes its room, and the pane keeps its width) and **⋯**: Go to file or search (⌘P), Show file tree, File tree position (Automatic, the window's edge, or Left or Right; also View › File Tree Position), Collapse all folders, Preview tabs, Word wrap, Indent guides (a faint line down each indent level, on at first; a level is what the file indents by, 2 or 4 spaces as it may be, or a tab), Show whitespace, Scroll past end (a source scrolls on until its last line is at the top; off at first), Tab size. Each is one choice, the same in the ⋯, the View menu and the palette. **Expand** gives the pane the whole chat area, as the browser's does; **Collapse** or Esc gives it back. The button is lit while the pane shows; from Changes or Pull request it goes back to the chat with the pane open. In a header too narrow for its buttons, Show files is in the chat's ⋯ with the terminal's and the details'.

- Folders open with a click or →, and close with a click or ←; ← on a file closes its folder and goes to it, as in Changes; ↑↓ move, ⏎ opens. The tree keeps up as files come and go, and keeps what's open and selected.
- A file opens in the pane's viewer as an artifact does, in a tab of its own. Only a file whose name says it's binary is dimmed and doesn't open: archives and disk images (`.zip`, `.tar`, `.gz`, `.dmg`, `.jar`…), executables, libraries and object files (`.exe`, `.dylib`, `.so`, `.o`, `.pyc`, `.wasm`…), fonts, audio and video, databases (`.sqlite`, `.db`), Office documents, images the file viewer doesn't draw (`.ico`, `.tiff`, `.heic`, `.psd`…), and `.DS_Store`. Files aren’t renamed or moved here; a file opened in the viewer can be edited there.
- A file that differs from what its change marks count from (the branch's base, before the chat's own commits, or the last commit; ADR 0131) has a green dot, whoever changed it, and so do the folders holding one, closed or not: a dotted file opens with marks or says why not, and a marked one is dotted. It keeps up as files change, a turn ends or a commit is made. In a folder that isn't a git repository the dot marks the files the chat wrote, as there's nothing to compare with. A repository inside the folder isn't looked into.
- **Blame** (the clock button in the path line's row, or in its ⋯ when the row is narrow, and Show blame or Hide blame in the source's right-click menu; issue #78) shows who last changed each line, as `git blame` has it, in a gutter left of the line numbers: on each run's first line its author's name (cut to the gutter's one width) and how long ago, as a list's narrow column says it ("3h", "5w", "11mo"), in muted text, a hairline between runs; "Not committed" for lines no commit has, an unsaved edit's too. In a narrow pane, where the full gutter would leave the code less than about 320 points, it shows each run's age alone ("new" for lines not committed) and the name is in the hover; its width hangs on the pane's alone, so the code moves only as Blame turns on or the pane is resized. Hovering a name shows the commit's subject, the whole name, the date and the short id; a click opens the commit in Changes' Commits, or, when Commits doesn't list it (older than the branch's commits or its last 50, another repository's), copies its id and says so. Once on it stays on, for every file the Files pane shows, in every chat and across restarts, until it's turned off (an app preference, `filesBlame`); it's asked only for the file a tab shows, and a file without it (an image, a PDF, not text) shows and asks none. Turning it on in a rendered view shows its source; the rendering shows no Blame and asks none, Blame staying on for the next source. It's asked again as the file changes on disk or the chat commits, never while off, and says "Blaming…" in the path line while it takes a moment, or, where the change marks have no word of their own there, why there's none: "Not in a git repository", "Ignored by git", "Not committed yet" (untracked), "New file: not committed yet" (staged, never committed), a link, not text, over 1 MiB or 10,000 lines, or "Couldn’t blame" with git's words. Changes' file list has Blame in a file's right-click menu, which opens it so, a rendered file at its source. What the daemon runs and sends: [security/git.md](security/git.md)'s Blame.
- What git ignores is left out; the eye at the end of the tree's filter shows it, dimmed. `.git` never shows.
- A folder with more than 500 entries shows the first 500 and "N more".
- **Search files…** over the tree finds any file in the folder by name, in folders not opened too: the start of its name first, then anywhere in its name or path, then its letters in order ("trvw" finds `tree_view.dart`). The matches show as a tree, the best one picked; ⏎ opens it, Esc clears the search. It shows the best 200; past those it says "Some entries may not be listed. Keep typing to narrow.".

**Open file** (⌘P, File › Open File…) opens any file in the chat's folder that git doesn't ignore, but those the Files pane dims, matched as you type.

**Paths in messages.** A path in an agent's message, in code or plain text (`lib/a.dart:12` too), that names a file that previews by its name (one with no extension, such as `scripts/deploy`, stays a word), in the chat's folder or one the chat wrote, opens it too. It's underlined when the pointer is over it; on the phone it opens the full-screen preview.

**Links in messages.** A Markdown link always does something when clicked, in any agent's message, a tool call's output, the assistant's pages and a quote. A web page opens as below (Browser tabs); a mail address opens Mail. A link to a file, by a `file://` address (`file:///Users/me/bakery/out/desktop.html`), an absolute path, a path from `~/` (`file://~/…` too: the home folder of the Mac the daemon runs on) or a path relative to the chat's folder (its worktree's, in a worktree chat; `../` leads out of it), opens it as a path does, wherever the file is, in the Files pane on the Mac and the full-screen preview on the phone, with its escapes (`%20`) read and a line after it (`:12`, `#L12`) left off. A file that isn't there says so in a toast (Can't open "out/desktop.html": no such file.). A link of any other kind (`sandbox:`, `attachment:`, `javascript:`) opens nothing: a toast names it and says Nushi opens only web, mail and file links. Outside a chat (Jira, GitHub) a file's link says it opens from its chat. The pointer resting on a link shows where it goes in a tooltip, after the usual wait: a web address with its scheme, whole host and port, only its path cut in the middle when long (a host past ASCII shows escaped, and a user name before the host is left out, a second line saying so); a file's path, relative inside the chat's folder, else from `~`; any other target as written. A press, a scroll or the pointer leaving the link takes it away; the phone has no hover. Vim mode's cursor doesn't show a link's target.

**Images in messages.** An image in an agent's message (`![Menu](out/menu.png)`, or an HTML `<img>`) is found as a link is: by a path relative to the chat's folder (its worktree's, in a worktree chat), a path from `~/`, an absolute path or a `file://` address. One from the web waits for a click on Load image. One that can't show stays as its words and says why: `[image: Menu (no such file: out/menu.png)]`, a file over 20 MB, an address that's neither the web's nor a file's (`sandbox:`). The phone shows the words for a file: it shows in the desktop app.

### Mermaid diagrams

Mermaid diagrams draw where they appear:

- A `.mmd` or `.mermaid` file previews as its diagram, with the source button.
- A ```` ```mermaid ```` block in an agent's message or a Markdown preview shows as the diagram, with Diagram and Source in its bar. It's drawn once complete; one that doesn't parse shows its source and the error.
- On the phone a file's diagram shows full screen, and a message's block has Show diagram.

Mermaid comes with Nushi (`make mermaid` fetches the pinned copy at build time), never from the network.

## Worktrees

A chat in a git repository can run in a worktree of its own, `.worktrees/<two words>`, on a new branch `nushi/<two words>` ([ADR 0016](adr/0016-a-worktree-per-chat.md)).

- **Where a chat runs** is one menu in two places: the details panel's Worktree row, and the chip under the box of a chat without messages. It always has the same rows: **None** (the repository itself), **New worktree…**, then the repository's worktrees by folder name with their branches, the chat's checked. Picking one moves the chat there. This is per chat: every new chat starts in the folder itself. In a worktree the Branch row is its branch and Rename branch…; in the repository's own folder it's the menu that switches branches.
- **Move chat here.** When Claude enters a worktree itself (its EnterWorktree tool), the chat stays where it is, and the call's row offers **Move chat here**: the same move as picking the worktree from the Worktree row, its question included. Only the chat's latest such call offers it, and only while the chat isn't in that worktree: a later ExitWorktree, or the move, ends it. While the agent works or waits on you the button stays, disabled, until it's done. Archived chats, side chats and the phone don't offer it ([ADR 0150](adr/0150-a-chat-keeps-one-folder-and-offers-the-move.md)).
- **Moving a chat** stops its agent and starts it again in the new folder, so it waits for the agent: a move is refused, saying why, while a turn runs, while the agent works on its own (or is about to: a background task just ended by itself, and its answer is due within 30 seconds) or waits on a prompt or question you haven't answered (the move would drop it), while a subagent or a background command (Claude's Monitor watch too) runs in the background, and while a workflow runs. A rewind waits the same way, and so do Keep as chat and Rename branch…. A chat with messages moves only with Ante, Claude, Codex, Freehand, oh-my-pi, OpenCode, Pi and PiG, whose sessions fork into the new folder; another agent's refuses, saying so, and stays where it was. An OpenCode chat moves only with opencode 2.4.5 or newer: an older one refuses, naming the version it needs, and nothing is left behind. An oh-my-pi chat moves only to a folder spelled as omp names it, its real path (`/tmp/x`, not `/private/tmp/x`; not through a link): another spelling is refused, naming the one to use, as omp would refuse to reopen the chat there. oh-my-pi's background commands keep its turn running until they end, so a move waits for them; one left running by a Stop isn't seen, and moving the chat ends it, as sleep does. A chat with messages moved where its branch is already on the remote (as last fetched), and isn't the remote's default branch, takes that branch as pushed, so its pull request is found.
- **The branch's name.** Once a turn ends with the chat titled, the branch is named after the chat (`nushi/bump-go-1-27-3`), unless it was pushed or renamed. A quiet line in the transcript says so. The folder keeps its name.
- **Rename branch…** (the pencil beside the branch in the details panel) names it yourself, while the agent isn't working or waiting on you.
- **Switching the branch** of a chat's folder (the Environment widget) is refused while that chat, one of its side chats, or another chat in the same checkout works; while git switches, none of them, side chats included, starts a turn.
- **The Worktrees widget** lists the worktrees the chat's subagents work in that are still there, and those a workflow's subagents work in: one Claude gave a subagent of its own (a script's `isolation: 'worktree'`), or one they wrote or edited a file in with Claude's file tools, the chat's own folder aside; and those the chat's own agent makes with a command that says `worktree` and names its folder (`git worktree add ../report-export`). A subagent's claim comes first, then Claude's word, then the run that wrote there first, then the chat's own agent's command, and a row stays whose it was, but one the chat's agent made: it goes to a subagent or a workflow that works there later. Not listed: a worktree the chat's own agent only works in or entered, or made by a script or a command that doesn't say `worktree`, or from a folder other than the chat's or the repository's top by a path relative to that one (from the top, `cd ~/code/atlas && git worktree add .worktrees/report-export` is found, as is a `~/` path); one made by hand outside the chat; and one a workflow's subagent uses only through shell commands. Each row shows its branch, then a mark for its subagent or, for a workflow's, its run (the latest Workflow call loaded with that run's id, so a resumed run's): the running dot while it runs, an amber warning mark while a run is stalled (its card says "no activity"), then how it ended. Its place is kept but empty on a removed worktree's row (below) until its work ends, when its call isn't loaded, and on a row the chat's own agent made, which no subagent or run works in, so the branch never moves. Then what it changed and its commits ahead ("+12 −3, 4 files, 2 ahead"), and "Merged" once it is; five, then the rest under "N more". One that is gone isn't listed, as in the Changes menu ([ADR 0081](adr/0081-related-worktrees.md)'s amendment of 2026-12-11), but for the one Changes shows, until another is picked: it is in muted ink, its name, its counts and its mark (a muted check or failure mark, whose shape says how its work ended), and ends "Removed" or "Merged, removed". With only gone ones the widget isn't shown, as with none. A worktree whose folder was deleted without `git worktree remove` is gone too (git lists it as prunable). One made again at a removed one's folder on another branch, or not after its last commit, is a row of its own once a subagent names it after the old one went (a step still running when Nushi saw it go counts as after, but not one that ended before the new worktree was made, such as the one that removed it; the old subagent's steps come last; in a chat rewound past that, what its subagents did since the rewind, also after a restart), even with no look between (Nushi tells by the worktree's `.git` file): the old one stays removed, a record apart with its own comments, not listed. The count beside the folded widget says how many it lists. Its tooltip is its folder, and for a workflow's the run's name under it. A click on a row opens it in Changes. "Merged" means git shows its commits on the chat's branch or base, or, for a squash merge, which git can't see, that GitHub has its branch's pull request merged: asked once the worktree is removed (and again now and then while that pull request is still open, at most hourly), when the repository is on a GitHub host you're signed in to. Otherwise a worktree that's gone reads "Removed". The same branch shows on the subagent's line and in Background tasks.
- **The agent is told** with your next message, in a bare tag before yours, no words of Nushi's (`<nushi-branch-renamed from="…" to="…"/>`; a switch is `<nushi-branch-switched …/>`, a move `<nushi-moved folder="…" branch="…"/>`), and the line then ends ", told the agent". The agent's history keeps that tag as part of your message (a session from before 2026-11-23 keeps the sentence Nushi sent then), so a terminal resume shows it.

## Terminals

⌃\` (or the terminal button in the chat's header) shows the chat's terminals, in tabs under it, in the chat's folder ([ADR 0022](adr/0022-the-daemon-owns-terminals.md)).

- The daemon owns them, so they keep running when the app quits and reopens. A daemon restart ends their shells, but their tabs come back in the same order, with the names you gave them and their folders: on Linux the folder each shell was in, elsewhere the one it opened in (a folder gone since opens the chat's). Nothing starts until a tab is shown or typed into: then a new shell starts there, its first line a dim "Restored after Nushi restarted. Earlier output wasn't kept." A command that was running isn't run again. A tab you closed, and those of a chat archived or deleted, don't come back. The daemon keeps only each tab's chat, id, name and folder, in `terminals.json` in its data folder; never its output, what was typed or run, or the environment ([ADR 0027](adr/0027-what-lives-only-in-memory.md)'s amendment).
- ⌘K clears a terminal for good: the daemon keeps the last 1 MB of its output for when the app attaches again (it reopens, or its link drops and comes back), and keeps where you cleared it too, so the app clears again at the same place and shows only what came after (API 159; [issue #122](https://github.com/afrase/nushi/issues/122)). Restarting the terminal starts it afresh, and a daemon restart ends it.
- The shell is your login shell; on Windows, the one Windows Terminal's default profile opens, else PowerShell ([ADR 0132](adr/0132-terminals-on-windows-run-on-conpty.md)). Archiving or deleting the chat closes its terminals.
- A drag that goes past the top or bottom edge scrolls and keeps selecting from where it began, while output arrives too; held there, still or not, it goes on scrolling, faster the further past (as in Terminal), until it comes back inside, is let go or reaches the first or last line; a double-click drag selects whole words, a triple-click drag whole lines, and ⌥ a block. In a program that reads the mouse a drag is the program's, as in Terminal; ⇧ makes it a selection.
- ⇧-click extends the selection, however far the view scrolled between, as in Terminal: a click after its start moves its end there, one before its start moves its start there, and the rest stays; after a double or triple click it grows by whole words or lines, and a block by the rectangle that holds the click. With no selection it selects from the last click (else the cursor). It selects a run of text unless it extends a block or ⌥ is held; a click with ⌘ still opens a link. In a program that reads the mouse ⇧-click selects too, unless the program asked for ⇧-clicks as well.
- ⌘T opens another, ⌘W closes one, ⌥⌘1 – ⌥⌘9 pick one, ⌘F finds in its scrollback, ⌘A selects all of it, scrollback too (⌘C copies it), and ⌘K clears it. On Linux Ctrl+Shift+T, Ctrl+Shift+W, Alt+1 – Alt+9, Ctrl+Shift+F, Ctrl+Shift+A and Ctrl+Shift+K, since Ctrl and a letter is the shell's.

### Running a code block

A shell block in the agent's message (` ```bash `, `sh`, `shell`, `zsh`, `console`, `terminal`) has ▷ beside Copy, on the Mac, once it has finished streaming ([ADR 0084](adr/0084-a-code-block-runs-in-your-terminal.md)).

- **▷ types the block into the chat's terminal**, as if you had: the tab it ran in last or the one the panel shows, while its shell is at a prompt; if that tab is busy (or there's none), a new tab in the chat's folder. The panel stays as it is. A leading `$ ` or `% ` is taken off; in a `console` block the lines without one are output and are left out. Several lines go in as one paste, so the shell runs them together (into bash, one by one).
- **While it runs**, ▷ is a spinner; under the pointer it's ✕ ("Running, click to cancel"), which sends ⌃C. A line under the block shows the newest line of its output, and `>_` opens the terminal on its tab. When it ends, the line keeps its last output and its exit (`exit 0`, or the code in red), and ▷ runs it again.
- **Its output goes with your next message**: a run that ends on its own, failed or not, puts a card in the box ("Output of `make check`, exit 2, 42 lines"; a failed exit in red, with a mark, on the failed state's fill); click it to see what goes. Your message carries the command and the last 400 lines (32 KB at most) after your text, or alone, as bare tags, no words of Nushi's: the ones Claude Code writes for its own `!` command (`<bash-input>`, `<bash-stdout>`, `<bash-stderr>`), plus `<bash-exit-code>`, which current Claude Code no longer writes ([ADR 0084](adr/0084-a-code-block-runs-in-your-terminal.md)'s amendment). In the transcript your message shows each as a card: the command and its exit, its output folded until you click it. A Claude session that ran `!` in a terminal shows its commands the same way. ✕ on the card drops it; running the block again replaces it. Nothing is sent by itself. A run you stop (✕, or ⌃C in the terminal) sends nothing, nor does one still running, such as a server.
- **Where it starts and ends** comes from the shell's marks (OSC 133), which fish 4 sends, and zsh or bash with shell integration. Without them the line under the block follows the terminal's newest output, ▷ shows running while the terminal runs a program, and no card comes: the end can't be told.
- The line under each block stays while the app runs, across chats; it isn't saved.

## Sleep

A chat whose agent isn't needed can sleep: its agent stops, the chat stays, and the next message wakes it (`session/load`), or Wake does, which takes Sleep's place in the chat's menu while it sleeps: it reopens the session and sends nothing, the chat showing that it opens as any reopen does (and, if it can't, the notice that says why with what helps: Try again, Move… when its folder is gone, Agents… (Settings › Agents) when its agent isn't ready). Chats sleep on their own after 30 idle minutes when nothing would be lost (Settings changes the time), or from a chat's menu ([ADR 0032](adr/0032-idle-chats-sleep.md)). A sleeping chat recedes in the sidebar and on the phone: no dot in its row (the dot's place stays, so titles keep in line), its title and agent's mark faint and the title in italics, its state in words on hover; the open one keeps the open chat's title, and one with a turn's end unseen keeps its green dot and its title. Its header says Asleep beside a moon. Sleep, Archive and Reload ask first while the chat's background tasks run, since they stop with its agent, whether or not the chat is open. When the chat next opens after its agent stopped that way (or crashed, or Restart now stopped the daemon), one notice at the transcript's end names the tasks that were running, and those that had ended before the agent answered them ("1 background task was running when the agent stopped: Watch the build."); for Claude it adds "The agent is told with your next message.", as Claude Code tells its model itself. Nushi sends nothing. Whatever wakes a chat whose agent is still stopping waits until that agent has ended (it's killed after the stop's 5 seconds), so two agents never write one session: a message to a chat that slept on its own waits queued, one to a chat put to sleep from its menu is refused until its agent has stopped, and an agent that can't be stopped leaves the chat saying so, with Try again.

After Nushi restarts (an update, a reboot), every chat is asleep. Showing one used within the hour before the restart (or within the sleep time, if that's shorter) reopens it, so the chat you were in is ready; an older one stays asleep until you send it a message or pick Wake, so looking through old chats starts no agents. A chat without a transcript copy (Keep transcripts off, or its copy cleared) reopens when shown, since only its agent can show its history then. The assistant's chat always has one, so it stays asleep until it's used, Keep transcripts off or not. A side chat that was open comes back beside its chat as the chat reopens.

An asleep chat's transcript stays in its copy rather than in Nushi's memory ([ADR 0103](adr/0103-an-asleep-chat-lets-go-of-its-transcript.md)): it reads the same, a page a little slower, and comes back whole as the chat wakes. So does an archived chat's once no window or phone shows it. While a chat's transcript is on its way, or fills in up to the place it was left at, it says **Loading the chat…** with a spinner, and how much is ready once that is known ("Loading the chat… 40%"); a quick open shows nothing, and a load that fails says why there as it tries again.

## History

A chat's history is its agent's: a chat reopens from the agent's session, and resumes in a terminal from it.

**Sessions started elsewhere.** In the New chat dialog, → (or an agent's Sessions) lists that agent's sessions that aren't chats, such as one started in a terminal; opening one makes it a chat ([ADR 0035](adr/0035-open-sessions-started-elsewhere.md)). Its field filters the titles listed so far as you type (More lists older ones). For Claude and Codex, a pause in typing or Enter also searches what was said in every session, yours and the agent's words (not tool output or thinking), and lists those that mention it under "What was said", with the words around the first mention. Nushi's notes to the agent (the `<nushi-…/>` tags before a message, and the sentences sent before 2026-11-23) are left out of the titles listed and of what's searched, as the chat leaves them out; a session named by its first prompt when that was a note alone is Untitled.

**Nushi's copy.** Nushi also keeps its own read-only copy of each chat's transcript as it was shown, for what the agent no longer replays (Settings › Chat history, on by default; [ADR 0047](adr/0047-nushis-copy-of-transcripts.md)). The copy is never sent to the agent.

- After `/compact` (or Claude compacting on its own), Claude replays only what follows. A reopened chat shows the earlier part from the copy, with "Compacted here" where Claude's history starts again; a click shows the summary Claude kept.
- After `/compact` in a Deshi chat, or Compact on the Context card, the whole chat stays, since Deshi keeps all of it. A line **Compacted here** shows, on a click, the summary it goes on from. When a request fails and the chat may be too long for the model, the notice also offers **Compact without the model**, which sends nothing.
- If the session changed elsewhere (rewound or edited in a terminal), Claude's version shows from where they differ, after a divider.

**Settings › Chat history** lists every chat's copy in a table: title, folder, agent, size, last used; 25 to a page, the pages under it.

- Sort by size, last used or title; search by title and folder.
- Filter to archived chats, those whose agent no longer has them, or deleted chats' leftovers.
- Clear one (a row's Clear), those picked (click, ⇧-click a range, ⌘-click; picked rows stay picked on other pages), or all; or have them cleared on their own after 30, 90 or 365 days.
- A row's title opens its chat.
- When you turn off **Keep transcripts**, choose **Keep copies** or **Delete copies**. Your chats stay. If the agent deleted its session, the copy is the only saved transcript.

**Sessions the agent deleted.** Claude Code deletes sessions older than `cleanupPeriodDays` (30 days by default, in Claude's settings) when it starts ([ADR 0015](adr/0015-delete-takes-the-agents-history.md)).

- Nushi makes the copy of a chat that has none before Claude deletes its session: a chat last used before Nushi kept copies, or while Keep transcripts was off. After its hourly check, it opens up to three such chats an hour, longest unused first, one at a time, as a reopen does: Claude replays the session from its own files (no prompt, no tokens), the replay becomes the copy, and the chat goes back to sleep. Its dot shows it reopening for that moment; nothing else changes (no notification, no done mark, no usage, no move in the sidebar). It never does this with Keep transcripts off, nor for a chat whose copy you cleared, until you use that chat again. For a chat Claude has compacted, that copy starts at Claude's summary: the earlier part is no longer in Claude's files.
- Nushi never removes such a chat: only you delete a chat. It finds the session gone when you open the chat, or when the session's file is gone from Claude's history (it looks as the daemon starts and each hour while it runs, starting nothing), and marks the chat.
- A chat with a copy stays read-only, its transcript the copy. One without a copy shows its title, its folder and a notice saying Claude no longer has the session. Both have Delete… and Start a new chat here (in its folder).
- Nothing of it is touched: its worktree and branch, its scratch folder. When its worktree has uncommitted changes or commits, or its scratch folder has files, the notice says so, and Delete… asks what to do with them.
- A Codex session you archived isn't gone: run `codex unarchive <id>`, then Try again.

## The assistant's chat

The [assistant](assistant.md)'s chat is an ordinary chat with a few differences ([ADR 0168](adr/0168-the-assistant-one-endless-chat.md)). It lives in its own place, not in the sidebar's lists, and works in the assistant's home. It never ends: Nushi swaps a fresh agent session in under it at quiet moments (a roll), so it has no context meter and no Compact, and shows no "Compacted here", history divider or line where a session starts. It can't be archived, moved, forked, rewound, renamed, pinned or deleted, so its menus and messages leave those out. Its transcript copy is always kept, and no clear in Settings › Chat history removes it. Schedules send prompts into it with nobody pressing anything, each as its own turn that waits for the chat to be idle and that Stop never puts back in the box; a run with nothing to say stays hidden. The nightly memory consolidation is a hidden turn of Nushi's own: a new session of the chat's agent in the home, in the agent's mode that asks nothing, that nobody watches and that is deleted when it ends, so nothing of it shows in the chat. Its replies may end in offers, drawn as buttons under the reply, and a missed run leaves a line with Run now; Settings › Assistant moves it to another agent as the same chat.

## Notifications

The Mac notifies you, in the phone's words, with the chat's title under each:

- when a chat needs you ("Claude needs you", "Claude has a question");
- when a turn ends ("Claude finished", 2 s after; none if the agent goes straight on), a turn Claude takes on its own after a background task too;
- when a turn fails ("Claude's turn failed", with the error under the chat's title): an error ended it, or the agent quit or crashed mid-turn;
- nothing for a turn that was stopped, by you or by Nushi stopping the agent (Sleep, Archive, Delete);
- when a Claude workflow ends ("Claude's workflow finished", "…failed", "…stopped", with "Workflow: <name>" under the chat's title), once, as the daemon sees it end, never again on a reopen or a replay; finished goes by "A turn ends", failed and stopped by "A turn fails", and it takes a turn's end's place, so the "Claude finished" of the turn after it replaces it ([ADR 0141](adr/0141-a-workflow-shows-its-plan.md)).

Both the Mac and the phone go by the daemon's verdict on how the turn ended.

In the [assistant's chat](assistant.md) they name it, not its agent ("Assistant finished", "Assistant needs you"), and a click opens the Assistant place. A scheduled run that stayed quiet notifies nobody, on the Mac or the phone.

The Dock icon counts the chats that need you.

- A notification shows while Nushi isn't the app in front, or for a chat other than the one showing.
- A click opens its chat, and showing the chat clears its notifications. A "needs you" goes once the chat no longer does. A deleted chat's go with it, deleted while Nushi was away too.
- A prompt or question ends "cancelled" when its agent stops (sleep, a crash, the daemon's restart): the agent can't take an answer then. It asks again, with a new card, if it still wants one.
- macOS asks to allow them on the first one. Settings › General › Notifications turns each kind, the sound (off at first) and the badge on or off.

Nothing leaves the Mac.
