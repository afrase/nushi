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

Claude and Deshi can add a preview to an option, such as code, a layout or a picture. It appears beside the options, or below them in a narrow window. The phone shows a picture's description. Deshi can also ask without offering options.

**A message to Deshi while it waits takes the question back.** The message box says so and its button reads **Send instead**.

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

Open **Changes** beside **Chat**. Choose the scope before reviewing files.

| Scope | What you see |
| --- | --- |
| **Uncommitted** | Working changes in the chat folder. Stage and commit here. |
| **Branch** | Changes since the branch diverged from its base or the base's upstream, whichever came later. A rebase onto `origin/main` works even if local `main` lags. |
| **Commits** | Read-only changes for selected commits. |

Folder chats start with uncommitted changes. Worktree chats normally start with the branch. **Push** sends the chat's branch from any scope in its own folder.

### Review another worktree

Use the menu at the left of the bar to select [related worktrees](adr/0081-related-worktrees.md) or **Other worktrees** in the same repository. Other worktrees compare against the default branch. You can comment there, but staging and committing require the chat's own folder.

**Reading a diff can run repository filters.** Select a worktree, choose a scope or click **Reload** to read it. After a turn, **Changed** prompts you to refresh. Nushi remembers a previously viewed worktree and reads it again when restoring Changes after a restart.

If the agent committed in a separate worktree and the chat has no changes or commits of its own, choose **Show its changes**. The **Commits in** row identifies the worktree. This shortcut excludes merged worktrees and work by subagents or workflows.

**Move chat here** replaces **Push** in another worktree. It uses the same [move rules](#worktrees) as the Environment widget. Moving resets the scope. You can't move into a removed worktree.

A removed worktree stays visible only while selected. **Removed** or **Merged, removed** identifies it. Its commits remain readable only while Git retains them.

### Navigate and stage

The file tree starts with keyboard focus. You can’t reassign these keys.

| Keys | Action |
| --- | --- |
| ↑ and ↓ | Select a file or folder. Selecting a file shows its diff. |
| Home and End | First and last file |
| ← and → | Collapse or expand. Move to the parent or first child when appropriate. |
| Enter | Toggle the selected folder |
| Space | Toggle staging for the row |
| Tab | Move to the diff |

Check a file or folder to stage it. A dash means partial staging. Clicking it stages everything. For individual changes in a changed text file, hover over a block or use Tab. Choose **Stage** or **Unstage**. Only Git's index changes ([ADR 0079](adr/0079-stage-and-commit-from-changes.md)).

If no block buttons appear, stage the file as a whole. This applies to new, deleted, renamed, unmerged, large, binary or filtered files, links and submodules. It also applies when staged content changed again or the diff hides changes such as line endings.

If only the index changed, Nushi refreshes and retries once. If the file text changed, Nushi refuses the operation and reloads the diff.

### Commit and push

Write a message under the files. When Claude or Codex is idle, **✨** can draft one from the staged changes and chat context. This leaves no chat entry and never replaces text you type meanwhile.

Press **Commit** or **⌘⏎** to commit the staged files shown. Nushi uses your `git commit` identity, `commit.*` settings, hooks and GPG or SSH signing. Signing or hook failures stop the commit. Text entered during a commit stays for the next one.

If the index changes or includes files outside the chat folder, review the staged files again. Nushi refuses to commit a different set and warns when the agent could still change files.

**Push (n)** shows commits missing from the remote as of the last fetch. **Publish** creates a remote branch. Except for the default branch, publishing requires commits beyond the branch base.

Nushi runs the equivalent of `git push` only for the branch shown, including your credential helper, SSH agent and pre-push hook. It never force-pushes or sends tags or submodules. It checks the current branch again before pushing.

1. A separate push destination in `branch.<name>.pushRemote` or `remote.pushDefault` takes priority.
2. Otherwise Nushi uses the same-named upstream branch.
3. Without an upstream, it chooses the only remote or `origin` and sets tracking.

Use a terminal for detached HEAD, a local or differently named upstream, multiple remotes without `origin` or custom `remote.<name>.push` refspecs.

Nushi asks before pushing the remote's default branch, using its fetched HEAD or falling back to `main` or `master`. The host enforces other protection rules. Hover over **Push failed** for Git's error. A successful push lets Nushi [find the chat's pull request](github.md#a-chats-pull-request).

### Comment on a diff

Choose **View › Show Diffs Unified** for deletions above insertions in one column. The [layout preference](adr/0107-unified-diff.md) applies to Changes, tool calls and pull requests. New or deleted files, narrow views and the phone always use one column.

On desktop, drag over code to copy it without line numbers, diff markers or hidden lines. Double-click a word, triple-click a line or Shift-click to extend. Use the line numbers for comments.

1. Click a line number or the blue **+**. Drag across numbers to select several lines.
2. Write a comment. Selecting different lines moves the draft with its text.
3. Choose **Send to agent** to collect comments from all views in the chat box. With a side chat, use **▾ › Send to side chat** to collect them there instead.
4. Check the cards before sending. Multiple cards have matching numbers in your draft and the agent's text (`<!-- reply 2 -->`).

**Comments go to the selected chat's agent**, even for files in a different worktree. Cards identify the folder and branch. Nushi keeps comments separate across branches and worktrees, including replacements at the same path.

Removing a draft card or its queued message removes the comment. An unsent comment follows its lines or appears above the file if the lines disappear. A draft keeps its original quote and warns when outdated. Comments on missing files or other scopes appear above the list.

After the agent changes commented lines, open the sent count above the diff to review them. Sent comments on changed or committed files disappear when the turn ends. Changing or removing another worktree can also retire its sent comments.

## Previews and artifacts

Press **⇧⌘E** for **Files** or **⌘P** for **Open file**. Choose **Preview** on a tool row or open **Artifacts** in the details panel for files the agent wrote. A file stays current as it changes.

| File | Preview |
| --- | --- |
| Markdown | Rendered document. With two or more headings, use the left rail to jump between sections. |
| Images and PDF | Supported images and documents. See [Linux differences](install.md#on-linux). |
| HTML and SVG | A web view that can load neighboring assets, scripts and network resources. External links open in your browser. |
| CSV | First 500 rows. [Find](#find) searches all rows. |
| Code, text, JSON, YAML and logs | Source with syntax highlighting when available |
| [Mermaid](#mermaid-diagrams) | Diagram and source |

Click the path above a file to copy it. Nushi copies paths relative to the chat folder or uses the full path outside it. **View source** (`</>`) switches a rendered file to text. **View preview** switches back.

### Files and tabs

**⇧⌘Y** toggles the tree. Use **⋯** for tree position, indentation guides, preview tabs, whitespace, wrapping and tab size. **Expand** fills the chat area. **Collapse** or Esc restores it. Click the current filename to reveal it in the tree.

With **Preview tabs** on, a single click in the tree opens an italic tab. The next single click replaces it. Double-click, press Enter, edit or pin the file to keep its tab. Closing a file removes its tab. Hiding the pane keeps the tabs. Only the visible tab has a live view, so HTML reloads when you return. The phone shows one full-screen preview.

- Use the arrows to move and fold folders. Enter opens the selection. Folders show up to 500 entries.
- **Search files…** looks inside closed folders too. It favors name prefixes, then name or path matches, then letters in order. For example, "trvw" finds `tree_view.dart`. The best 200 results appear. Esc clears the search.
- The eye shows ignored files. `.git` stays hidden. **Open file** skips ignored and known binary files.
- Nushi dims unsupported archives, executables, libraries, fonts, media, databases, Office files, some image formats and `.DS_Store`. It doesn't rename or move files here.

For unfamiliar names like `scripts/deploy`, `LICENSE`, `.envrc` or `.editorconfig`, Nushi checks for valid UTF-8 and no NUL in the first 8 KB. It chooses highlighting from the `#!` line, such as `#!/bin/bash` or `#!/usr/bin/env python3`, then the filename, such as `Dockerfile` or `Gemfile`.

### Read source and inspect changes

**Word wrap** starts on. Toggle it with **⌥Z** in read-only source. With wrapping off, use Shift and the wheel or a trackpad to scroll horizontally. The phone remembers its choice until reload. Rendered content, diffs and code in messages always wrap.

**Tab size** accepts 2, 4 or 8 columns, initially 4. **Show whitespace** marks spaces and tabs without changing copied or saved text. **Scroll past end** lets the last line reach the top.

A green dot marks a changed file and its parent folders. The comparison uses the branch base, the point before the chat's own commits or the last commit (ADR 0131). Outside Git, dots mark files the chat wrote. Nushi skips nested repositories.

**Blame** shows the last author and age for each run of lines using [`git blame`](security/git.md). Hover for the subject, author, date and short ID. Click to open the commit in **Changes**. If it's outside the available commits, Nushi copies the ID instead.

Blame applies across chats and sessions until disabled. Enabling it in a preview opens the source. Uncommitted and unsaved lines have no author. Nushi explains missing results for ignored, untracked, linked or nontext files and files above 1 MiB or 10,000 lines.

### Edit and save

On Mac, click in the source and type. **⌘S** saves. Moving input to another file, chat, terminal, app or text field also saves. Menus, Find, the palette and selecting rendered text don't trigger a save. There's no timer.

A dot marks unsaved text. Nushi preserves the byte order mark, line endings and final newline. Pasted text follows the file's line endings. Go files, Makefiles and mostly tab-indented files use tabs. Other files use spaces. **⌘Z** and **⇧⌘Z** undo and redo.

The editor requires writable UTF-8 text that can round-trip unchanged. Files over 1 MiB, mixed endings, lone carriage returns, multiple hard links or ownership and permission restrictions can prevent editing. The phone never edits files.

| Notice | What to do |
| --- | --- |
| **Merged a change from disk** | Nushi combined edits to separate lines. Your text remains unsaved. Choose **Compare** to inspect it. |
| **Changed on disk** | Edits overlap or touch neighboring lines. **Compare** shows both. **Overwrite file** keeps your version. **Discard my edits** keeps the disk version. |
| **Deleted on disk** | **Save** recreates the file. **Discard** drops your edits. |
| **Read-only: it’s over 1 MiB.** | Copy any unsaved text you need. |

With no unsaved edits, Nushi loads external changes directly. Undo can't cross a disk change. Closing the tab, pane or app, deleting a chat or disabling the assistant attempts a save first. If saving fails, you can cancel or discard.

After a save, each agent whose chat folder contains the file receives a tag such as `<nushi-edited path="a.go"/>` with its next message. A daemon restart clears pending tags.

### Quote a file

Select source or rendered Markdown and choose **Quote**. Add a comment and press Return. The card waits in the message box while you select more passages. **Q** opens the comment box in read-only source or a Markdown preview. Esc closes it.

Source quotes include the exact selection, path and line numbers. Rendered Markdown quotes include the path and Markdown without line numbers. **Quote in reply** in the source menu adds the card without a comment. Neither action is available without a message box.

Right-click source to copy text or a path with a line number (`docs/roadmap.md:12`), toggle blame, reveal the file or open your editor. Editable files also offer Cut, Paste and Find.

### Artifacts

Artifacts are files intended for viewing rather than source review. **Artifacts…** in the palette works even when the details panel doesn't fit.

The widget lists five files. **Show more** expands to 50. **Show all in Artifacts…** opens the full list.

1. Pinned files for this chat appear first.
2. Recent files include the last turn's writes, the open file and files opened in the last hour.
3. Remaining files follow, newest first.

For long transcripts, Nushi includes up to 1,000 recent writes from older unloaded messages (`GetChatResponse.older_written`, API 154). A file only shown there appears when the relevant messages load.

Claude workflow writes join the same list (`Workflow.written`, API 156). Hover to see the last workflow that changed a file. Shell commands can create files without registering them as artifacts.

A missing file shows **Gone** while its folder exists. Removing the folder, including a worktree under `.claude/worktrees/<name>`, hides those entries. The phone can't check paths. It groups older files separately and has no artifact pins.

### Browser tabs

Use the globe in the chat header or **New browser tab** in the palette. Hiding the browser keeps its tabs. Closing the last tab ends them. Each page loads again when you return. Nushi keeps logins separate from Safari.

The address field accepts addresses, without search. **⌘L** focuses it. **⌘R** reloads the page.

- `example.com` uses HTTPS. Type `http://` explicitly for a public HTTP site.
- `localhost:3000`, `3000`, `192.168.1.20` and `.local` names use HTTP.
- Entering `file:///Users/me/notes.md` or `/Users/me/notes.md` opens **Files**. Pages can't navigate to file links. Mail links open Mail.

Local chat links open in a new built-in tab when there's room. Other sites open in your default browser. Disable **Settings › General › Open local links in built-in browser** to use your browser for both.

**External sites can't access your computer or local network by default.** Local pages always have access. To visit a local address from an external page, type the address yourself.

| Browser menu | Effect |
| --- | --- |
| **Save screenshot** | Saves the visible area as PNG. |
| **Local network access** | Allows or blocks the current external site. Reload after a change. An allowed site can access `localhost` and your network. |
| **Manage allowed sites…** | Add a host or URL, remove a site or clear the list. |
| **Clear browsing data** | Clears all built-in browser cookies, storage and cache. It signs you out and clears preview storage. Your default browser keeps its data. |

### Dev servers

**Servers** reads `.agents/launch.json` and `.claude/launch.json` in the chat folder. Nushi watches the last eight folders whose menus you opened. Use **▶** to start or **■** to stop. A responding server opens in a tab.

| Entry | Behavior |
| --- | --- |
| No port | Nushi tries 3000. "No answer on guessed port 3000" means you may need to specify the port. |
| `"nushi": {"noTab": true}` | Starts without opening a tab. Click the name to open one. |
| `"nushi": {"noPort": true}` | Runs a worker without a port, `PORT` or a connection check. |

**Logs** shows live output, state and port. Scroll up to pause following. Output can't accept input, open links, change the title or write to your clipboard. The daemon retains logs in memory for running servers and the last five completed servers per folder.

Running servers delay daemon updates. **Restart now** during an update restarts eligible servers with fresh logs and no new tabs. Changed entries or folders the agent no longer trusts stay stopped. Ordinary restarts, crashes and logout don't restart servers.

### What agents can open and run

**Opening HTML runs the page.** Claude and Codex use their own permission prompts for `show`. A standing approval lets pages open without prompting again. Freehand, OpenCode and Deshi ask nothing. Freehand's and OpenCode's calls appear as `freehand mcp call nushi show …` or an `execute` script.

The agent can show a supported artifact or a local page. Nushi opens it beside the visible transcript when space permits. If you're elsewhere, the latest preview waits for your return. In narrow windows or on the phone, open previews manually.

These five agents can also use `preview_list`, `preview_start`, `preview_stop` and `preview_logs`. A server name can contain up to 64 letters, digits or `: _ . -` characters (ADR 0095). Use **Servers** for entries marked **Agent can't name it**. Claude and Codex show the command when asking to start a server. Freehand, OpenCode and Deshi can start one without asking.

### What agents can read across chats

Claude, Codex, Freehand, OpenCode and Deshi have two beta tools for other chats ([security](security/chats-and-transcripts.md), [ADR 0158](adr/0158-an-agent-reads-the-other-chats.md)).

- `chats_list` lists open chats across projects with ID, title, agent, model, folder, state and last change. It excludes the requesting chat, archived chats and side chats.
- `chat_read` reads the latest 40,000 characters and can request older text. It includes messages and tool titles, excluding tool inputs, results, thoughts and images. It neither wakes a sleeping chat nor marks it seen.

**The requesting agent and its provider receive the text, including any secrets you typed.** Another chat can contain misleading instructions. Claude and Codex use their own prompts. Freehand, OpenCode and Deshi can read without asking. Enabling the [assistant](assistant.md#other-chats) also makes its conversation and activity tools available.

### Messages between chats

Disable **Settings › General › Chats › Agents can message chats** to block `chat_send` and `chat_new`. This also drops pending messages from other chats. It leaves reads and renames available ([security](security/chats-and-transcripts.md#messaging-other-chats-chat_send-chat_new), [ADR 0170](adr/0170-agents-start-chats-and-message-other-chats.md)).

- `chat_send` gives another open chat its own turn. A busy chat queues it behind the current turn. A stopped or failed chat requires your input first.
- `chat_new` starts a chat in the sender's folder or another project with an open chat. It uses a ready agent and remembered settings. The sender can specify a supported model and effort without changing your defaults. An unsupported choice or untrusted folder prevents startup.
- `chat_rename` changes an open chat's title, including the sender's. It can't rename an archived chat or the assistant. A rename may happen without a prompt.

Click **From** to open the sender. A received message can't be rewound, recalled with ↑ or returned to your draft by **Stop**. With `notify`, the sender gets a new turn once the recipient finishes its work. It can read the answer with `chat_read`.

Nushi limits consecutive exchanges to 10 until you send a message or a schedule runs. A single request allows at most 100 messages and new chats combined. Agent permission settings apply. Freehand, OpenCode and Deshi can act without asking.

### Links and images

A recognized file path in an agent message, such as `lib/a.dart:12`, opens a preview if the file belongs to the folder or the chat wrote it. A bare extensionless path may stay plain text.

Markdown links also accept absolute paths, `~/`, `file://`, `file://~/…` and paths relative to the chat folder. **A relative link using `../` can leave the folder.** Nushi decodes escapes such as `%20` and strips line suffixes such as `:12` and `#L12`. File links require a chat. Unsupported schemes such as `sandbox:`, `attachment:` and `javascript:` open nothing.

Hover to inspect the destination. The tooltip preserves the complete web host and port, escapes non-ASCII hosts and warns about omitted usernames. Long paths may shorten.

Markdown images such as `![Menu](out/menu.png)` and HTML `<img>` use the same file lookup. Remote images wait for **Load image**. Missing or unsupported sources and files over 20 MB show a reason. The phone shows text for local images in messages.

### Mermaid diagrams

Preview `.mmd` or `.mermaid` files directly. A ```` ```mermaid ```` block in a message or Markdown preview renders when complete. Use **Diagram** or **Source** to switch views. Invalid diagrams show source and an error.

On the phone, use **Show diagram** or open the file full screen. Nushi bundles Mermaid at build time (`make mermaid`). Viewing a diagram requires no network download.

## Worktrees

A worktree gives a chat a separate checkout and branch. **New worktree…** creates `.worktrees/<two words>` on `nushi/<two words>` ([ADR 0016](adr/0016-a-worktree-per-chat.md)).

Use **Worktree** in the details panel or the chip below an empty chat. Choose **None** for the repository's main folder, create a worktree or select an existing one. A normal new chat starts in its selected folder.

### Move a chat

Moving restarts the agent in the new folder. A chat with messages needs an agent that supports moving sessions. OpenCode requires 2.4.5 or later. For oh-my-pi, use the path omp expects, such as `/tmp/x` instead of `/private/tmp/x`. Avoid symlinks.

**Wait for active work before moving, rewinding, keeping a side chat or renaming a branch.** This includes questions, permission prompts, workflows, subagents, background commands and Claude Monitor. After a background task ends, Nushi can wait up to 30 seconds for an agent response. Moving can end an oh-my-pi command left running after **Stop**.

Claude's own **EnterWorktree** doesn't move the chat. Choose **Move chat here** on its latest call before Claude exits that worktree. Archived chats, side chats and the phone lack this action ([ADR 0150](adr/0150-a-chat-keeps-one-folder-and-offers-the-move.md)).

A moved conversation on an existing remote branch can find its pull request if the branch isn't the remote default. Nushi uses the last fetched state.

### Branch names and switching

Once a turn ends with a chat title, Nushi names the branch after it, such as `nushi/bump-go-1-27-3`. A push or manual rename prevents this. The folder name stays unchanged.

Use **Rename branch…** in a worktree or switch branches from **Environment** in the repository folder. Switching requires every chat sharing the checkout, including side chats, to be idle. None can start a turn until Git finishes.

Your next message tells the agent about the change. The agent's history retains `<nushi-branch-renamed from="…" to="…"/>`, `<nushi-branch-switched …/>` or `<nushi-moved folder="…" branch="…"/>`. A terminal resume can show these tags.

### Identify related worktrees

The **Worktrees** widget tracks subagents, Claude workflows and worktrees the agent explicitly creates with commands such as `git worktree add ../report-export`. Select a row to inspect its diff, changes and commits ahead in [Changes](#changes-and-review-comments).

Nushi recognizes Claude's `isolation: 'worktree'` and file tool writes. It may miss shell-only workflow edits, scripts that hide the `worktree` command or relative paths from unrelated directories. It doesn't claim worktrees you made by hand. A subagent or workflow can take over a row the main agent created.

A removed worktree stays visible only while selected. Reusing a folder for another checkout doesn't transfer old comments. Nushi uses the worktree's `.git` file to distinguish them ([ADR 0081](adr/0081-related-worktrees.md)).

**Merged** means Git finds the commits on the chat branch or base. For squash merges, Nushi can check GitHub after removal if you signed in to that host. It rechecks an open pull request at most hourly. Otherwise the row says **Removed**.

## Terminals

Press ⌃\` to show the terminals under a chat. Each new tab starts in the chat’s folder. It uses your login shell. On [Windows](adr/0132-terminals-on-windows-run-on-conpty.md), it uses the Windows Terminal default profile or falls back to PowerShell.

| Action | Mac | Linux |
| --- | --- | --- |
| Open or close a tab | ⌘T or ⌘W | Ctrl+Shift+T or Ctrl+Shift+W |
| Select a tab | ⌥⌘1–9 | Alt+1–9 |
| Find in scrollback | ⌘F | Ctrl+Shift+F |
| Select all, including scrollback | ⌘A | Ctrl+Shift+A |
| Clear | ⌘K | Ctrl+Shift+K |

Double-click and drag to select words, triple-click and drag for lines, or hold ⌥ for a block. ⇧-click extends the selection. Hold ⇧ while dragging if the program uses the mouse.

[The daemon runs the shells](adr/0022-the-daemon-owns-terminals.md). You can quit the app and reconnect to a running command. The daemon keeps the last 1 MB of output in memory. [Cleared text stays hidden](https://github.com/afrase/nushi/issues/122) when you reconnect.

A daemon restart ends the shells. Nushi [saves tab details](adr/0027-what-lives-only-in-memory.md) in `terminals.json`, including names, order and folders. It discards output, input and environment variables. When you use a restored tab, Nushi starts a new shell without repeating the command. Linux restores the last working folder. Other systems use the original folder. If that folder is gone, the shell starts in the chat’s folder.

Archiving or deleting a chat closes its terminals.

### Running a code block

On Mac, select ▷ after the agent finishes a `bash`, `sh`, `shell`, `zsh`, `console` or `terminal` block. **This runs the commands in your shell.** Nushi uses the previous or visible tab if it’s at a prompt. Otherwise it opens a tab in the chat’s folder.

Nushi strips leading `$ ` and `% ` prompts. In a `console` block, it skips lines without a prompt. Bash runs the lines one at a time. Select `>_` to see the terminal or ✕ to send ⌃C.

**Check the output card before you send your next message.** It includes the command, exit code and last 400 lines of output, up to 32 KB. Failed commands count too. Select the card to inspect it or ✕ to remove it. Running the block again replaces the card. [Nothing goes to the agent until you send](adr/0084-a-code-block-runs-in-your-terminal.md).

A stopped or unfinished command adds no card. If a completed command has no card, check shell integration. Nushi needs OSC 133 marks to detect the end of a command. Fish 4 supplies them, as do zsh and bash with shell integration.

## Sleep

[Sleep](adr/0032-idle-chats-sleep.md) stops the agent. Send a message to resume the session or choose **Wake** to reopen it without a prompt. By default, a chat sleeps after 30 idle minutes if it can do so safely. You can change the interval in Settings.

Sleep, Archive and Reload ask before stopping background tasks. When the chat reopens, a notice lists interrupted tasks and results the agent hadn’t handled. Claude Code tells its model on your next message.

If the agent is still stopping after automatic sleep, your message waits. After manual sleep, wait for the agent to stop before sending.

After a daemon restart, all chats start asleep. Opening a chat wakes it if you used it within the past hour or the sleep interval, whichever is shorter. Older chats display the [saved transcript](adr/0103-an-asleep-chat-lets-go-of-its-transcript.md) until you send a message or choose **Wake**. A chat without a copy must wake to show its history. The assistant always keeps a copy and waits until you use it.

## History

The agent owns the session. You can resume it in a terminal.

**Open a session from elsewhere.** In **New chat**, select → or the agent’s **Sessions** to [open an existing session](adr/0035-open-sessions-started-elsewhere.md). Typing filters the listed titles. **More** loads older sessions. For Claude and Codex, pause or press Enter to search all sessions under **What was said**. This searches messages and replies, excluding tool output and thinking.

**Read earlier messages.** By default, Nushi keeps a [read-only transcript](adr/0047-nushis-copy-of-transcripts.md). It never sends that copy to the agent.

- After Claude compacts a session, the copy supplies earlier messages. If you edit or rewind the session elsewhere, Claude’s version takes over where the two differ.
- Deshi keeps the whole session after compaction. If a request fails because the chat may be too long, **Compact without the model** sends nothing.
- Select **Compacted here** to read the summary the agent kept.

**Manage copies** in **Settings › Chat history**. Search by title or folder, sort by size or last use, or filter for archived chats, missing sessions or copies left after deletion. Selections persist across pages. Clear individual copies, a selection or all copies. You can also set expiry to 30, 90 or 365 days.

Turning off **Keep transcripts** lets you keep or delete existing copies. Both choices keep your chats. **If the agent deleted a session, its copy may be the only transcript left.**

**Missing sessions.** At startup, Claude Code [deletes old sessions](adr/0015-delete-takes-the-agents-history.md) according to `cleanupPeriodDays`, which defaults to 30 days. With **Keep transcripts** on, Nushi can briefly reopen up to three uncopied Claude chats per hour, oldest first. It sends no prompt and uses no tokens. It can only copy what Claude still has. Clearing a copy prevents another automatic copy until you use that chat again.

If Claude deletes a session, Nushi keeps the chat, worktree, branch and scratch files. You can read any saved copy, **Start a new chat here** or choose **Delete…**. Check the notice for files, changes or commits before deleting.

For an archived Codex session, run `codex unarchive <id>` and select **Try again**.

## The assistant's chat

The [assistant](assistant.md) works in its own home. Its [single chat](adr/0168-the-assistant-one-endless-chat.md) continues across agent sessions and agent changes. You can’t clear its transcript, archive, move, fork, rewind, rename, pin or delete the chat. Scheduled prompts wait until the chat is idle. **Stop** discards the scheduled prompt. A missed run offers **Run now**.

## Notifications

On Mac, **Settings › General › Notifications** controls each notification type, sound and the Dock badge. Sound starts off. The badge counts chats that need you.

Nushi shows notifications when another app or chat is in front. Open a chat to clear its notifications.

- A question or permission request clears when the agent no longer needs an answer. If the agent stops, the card expires. Answer any new request on its new card.
- A completion waits two seconds in case the agent continues. A failed turn or crash shows the error. Stopping a turn sends no notification.
- A [Claude workflow](adr/0141-a-workflow-shows-its-plan.md) reports its result once. Stopped workflows use the failure setting.
- A quiet scheduled run in the [assistant's chat](assistant.md) sends no notification to the Mac or phone.
