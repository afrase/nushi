# Logs and what is kept

[Security notes](../security.md)

### An agent's last stderr line in its quit notice

- **Reads:** When an agent exits, Nushi checks its last 50 stderr lines for an error.
- **Sends:** The quit notice or startup error includes the last error-like line, or the last eligible line if none looks like an error. The line reaches the saved chat and phone.
- **Limits:** Nushi skips key lines and bridge DEBUG lines, applies the log masking rules below and limits the result to 300 bytes.
- **Not covered:** Echoed prompts and unrecognized key formats can still reach both destinations.
- **See:** [ADR 0038](../adr/0038-logs-you-can-debug-from.md), [`internal/secrets`](../../internal/secrets/).

### Agents' stderr in the log

- **Reads:** Nushi collects stderr from each agent.
- **Writes:** The launcher creates `nushid.log` with mode 0644 through `>>`. The daemon uses 0600 when it creates the file. The folder mode is 0700.
- **Limits:**
  - `internal/secrets` masks the same known formats as tool inputs. It also masks the client token by value.
  - Secret-like names trigger masking in `NAME=value`, `NAME: value`, `"key": "value"` and single-quoted equivalents. Python's exact `KeyError: 'NAME'` retains only the name.
  - After a private key `BEGIN` line, Nushi omits up to 200 lines through `END`.
- **Not covered:** Echoed prompts and secrets in other formats can remain in the log.
- **See:** [ADR 0038](../adr/0038-logs-you-can-debug-from.md), [`internal/secrets`](../../internal/secrets/).

### Browser tab addresses in `app.json`

- **Writes:** `app.json` (0600) stores Files tree browser addresses in clear text until the tab closes or the chat disappears.
- **Limits:** Up to 10 addresses per chat, 1,024 characters per address, 50 chats and 64 KB total.
- **Not covered:** Addresses can contain secrets such as dev server tokens in query strings.
- **See:** [ADR 0027](../adr/0027-what-lives-only-in-memory.md) (its amendment of 2026-12-02).

### Where the window was

- **Writes:** To restore the window, `app.json` (0600) stores the following in clear text, including paths, hashes, issue keys and typed JQL.

| Scope | Saved state |
| --- | --- |
| Window | Last chat and view, last 50 places visited |
| Settings › MCP servers and Skills | Folder paths |
| Each chat | Open tab, panes and terminal tab |
| Changes | File path, selected commit hashes and diff line per chat |
| Related worktree | Key and path per chat after reading its diff |
| Files | Open folder paths and browser addresses per chat (limits above) |
| Files changed | Selected file path for the last 50 pull requests |
| GitHub | Host, repository and number |
| Jira | Site, issue keys, saved search name and up to 2,048 characters of typed JQL |

- **See:** [ADR 0027](../adr/0027-what-lives-only-in-memory.md) (its amendment of 2026-12-02).

### Drafts on the phone

- **Writes:** The phone stores draft text and reply cards in IndexedDB beside the device key.
- **Not covered:** Scripts on the app origin can read drafts.
- **See:** [ADR 0062](../adr/0062-drafts-kept-on-disk.md).

### Drafts on disk

- **Writes:** Nushi stores chat drafts in clear text in `drafts.json` and `drafts/`. Files use mode 0600 inside the 0700 data folder.
  - Drafts include text, file mentions, attachment paths, quoted reply cards and images.
  - A focus chat draft also includes the To do note and chat ID.
- **Limits:** Sending the message or deleting the chat clears the draft. An archived chat keeps its draft until then.
- **See:** [ADR 0062](../adr/0062-drafts-kept-on-disk.md).

### Desktop drafts before a chat exists

[`LocalDrafts`](../../app/lib/composer/local_drafts.dart) stores drafts only on this device. The desktop app restores them automatically after the first frame.

- **Reads:** The app reads saved drafts and their images at startup. Each explicit retry scans for drafts again without rereading open drafts. `AttachedFile.at` checks each linked file's size without reading its contents. This can access a mounted network volume.
- **Writes:** `local-drafts/<id>/draft.json` contains the prompt, file references, image names, folder, worktree request, agent, model and effort in clear text.
  - The app saves each draft after 500 ms without changes. It tries pending saves and discards when it becomes inactive, hides or quits.
  - For a first Send, the store immediately saves a new request ID and a second copy of the plain text, destination and agent choices in the same record.
  - The store writes images to `local-drafts/<id>/drafts/<image>` before it atomically renames the complete record to `draft.json`.
  - On macOS and Linux, the store sets mode 0600 on files before renaming them and 0700 on new folders. It leaves existing folder permissions unchanged.
- **Sends:** Failure warnings in the [app log](#the-apps-log-lines) can reach the daemon. They can include local draft IDs, counts and error codes. They omit draft contents, paths and exception text.
- **Limits:**
  - The store has no fields for account credentials. The app sends no draft contents to the daemon.
  - Restoring or saving a draft creates no chat, agent session, scratch folder, branch or worktree.
  - The store refuses to replace or delete an existing record if its contents differ from the last version it read or wrote.
  - Clearing or discarding a draft removes its record unless a first Send is pending. The original prompt stays on disk even if you edit or clear the text.
  - Only a matching request ID can clear the pending copy. Saving or restoring it sends no message.
  - Cleanup targets only recognized image and temporary filenames for that draft. It leaves linked files alone.
  - The store keeps missing image names until the caller removes them. For open drafts, the app checks for those images again only on relaunch.
  - `load()` lists IDs in `unread` for records it cannot restore, including records with unknown fields. It leaves those records and unrecognized files untouched.
- **Not covered:**
  - Failed autosaves and discards remain pending in memory. If the app quits before a retry succeeds, edits can disappear or a discarded draft can return.
  - `writeWhole` flushes the file before renaming it but does not flush the directory. A power loss can undo the rename.
  - The record and images do not form a single transaction. An interrupted save can leave unused images on disk.
  - The store does not serialize simultaneous writers. Another writer can change the record after the check.
  - The store does not encrypt drafts. Anyone with access to these files can read sensitive text, paths and images.
- **See:** [ADR 0062](../adr/0062-drafts-kept-on-disk.md), [`DesktopDrafts`](../../app/lib/composer/desktop_drafts.dart), [`AttachedFile.at`](../../app/lib/composer/attached_files.dart).

### The app's log lines

- **Writes:** The app sends logs to the daemon when available. Otherwise it writes the same format to `app.log` in the data folder.
- **Limits:**
  - The app replaces the home path with `~` in every value and excludes messages and other user-written text.
  - Messages have a 2 KB limit and stacks a 16 KB limit. The first 16 attributes by name get 256 bytes each.
- **Not covered:** App lines bypass secret masking. The app uses its client token only in a header.
- **See:** [ADR 0038](../adr/0038-logs-you-can-debug-from.md).

### Usage database

- **Reads:** The daemon uses the agent's end-of-turn report. For Pi and PiG the bridge takes the session price from `get_session_stats` when present. For missing amounts, it can look up API rates locally in the [public model list](running-agents.md#deshis-connections). It stores no prompts, answers or tool text.
- **Writes:** Each turn adds one row to `nushi.db` through `modernc.org/sqlite`.
  - The daemon creates the file with mode 0600 in the 0700 data folder before SQLite opens it. The `-wal` and `-shm` files inherit its permissions.
  - Rows contain end time, chat ID, agent, model, project folder, four token counts, reported cost and currency, and a separate USD estimate when available. Worktrees use the repository folder.
- **Sends:** `GetUsage` serves only the local app through the socket (macOnly). Paired phones cannot request this report. Changing the date range requests a new report. Changing the daily metric, grouping or sort order uses the same response and saves no preference. Ordinary chat updates include that chat's running estimate, even when the rates give zero.
- **Limits:** Nushi never prunes rows. Removing a chat leaves its usage without a title. Changing prices or disabling the public list leaves previous estimates intact.
  - If opening or writing fails, the daemon logs the error without row data. Chats continue without usage tracking.
- **See:** [ADR 0136](../adr/0136-usage-in-the-daemons-sqlite-database.md), [`internal/database`](../../internal/database/).

### Deshi spending and context inspection

The desktop can show private project paths, instructions, messages and tool results, including text that compaction removed from the current context.

- **Reads:** Deshi reads its own session logs. The idle Context card asks for counts. `InspectSession` uses an open chat ID. `GetDeshiSpending` reads all saved sessions on demand, including command-line chats, for totals by folder and provider. The desktop requests these totals and activity only when you select **View costs**.
  - Opening **Tools** reads shared skills, MCP settings, saved sign-in status, cached definitions and the host's current tool list. It does not start, probe or sign in to an MCP server.
- **Writes:** Deshi records the USD estimate and price source with a request when available. Deshi also records catalogue detail, explicit skill loads, clipping and connection timing in its log. Nushi keeps the numeric estimate for a live turn in the [usage database](#usage-database), the running estimate with the chat, and category counts in `context.json`. It keeps no extra copy of inspected text.
- **Sends:** Both inspection calls are local only (`macOnly`). The usual chat updates include the numeric estimate. The inspection makes no model or tool requests.
- **Limits:** The first report names each turn and retained item by the first 100 characters of its message or command. The app requests the whole text only after **View**, with a specific log record and section. Each page holds at most 32,768 bytes of plain UTF-8. The inspector omits image data, provider payloads and private reasoning.
  - Activity includes names, paths, times and counts. Arguments and outputs stay out of these totals. Capability reports omit connection settings. Tool schemas are limited to 32 KiB each and 1 MiB combined, with clipping marked.
- **Not covered:** Skill descriptions, tool definitions, source names, the first 100 characters of messages and commands, and retained text can contain secrets. The inspector does not redact them.
- **See:** [ADR 0173](../adr/0173-an-agent-in-the-daemons-own-process.md), [inspection calls](../../internal/api/inspection.go).

### Account limits an agent reports

The daemon keeps how much of their limits Claude's and Codex's accounts have used. The figures show how much someone works, and must not say whose account they are.

- **Reads:** What an agent tells with a turn (`_meta._claude/rateLimit`, `_account/limits/update`) and answers when asked (`_session/planUsage`, `_account/limits`): windows, use, reset times, limit names and a digest that tells one login from another.
- **Writes:** `nushi.db` keeps the last row per window under the usage database rules, with when it was seen. The digest stays in memory. A sign-out or another login deletes the agent's rows.
- **Runs:** With no Codex chat awake, one `codex app-server` in an empty private folder ([running agents](running-agents.md#codexs-account-limits-without-a-chat)).
- **Sends:** Nothing of Nushi's own. The agent asks its service with its own login: every 5 minutes at most while the limits show, every 15 as turns end, and once more after a window resets or the login changes. Nushi never starts a sign-in for it.
- **Limits:**
  - Nushi reads no credential store and holds no token for this.
  - `GetAccountLimits` and `GetUsage` answer only the local app (macOnly). Usage reads `GetAccountLimits` when it opens, then each minute and on `limits_changed` until it closes. Paired devices aren't told of `limits_changed`.
  - Logs name the agent and the error, at the first failure of a row. codex-acp-go cuts the service's own reply out of it.
- **Not covered:** Anyone who can read the daemon's memory can test a guessed email against the digest.
- **See:** [ADR 0183](../adr/0183-account-limits-are-asked-of-the-agents.md), [`internal/features/usage/refresh.go`](../../internal/features/usage/refresh.go), [`internal/api/limits.go`](../../internal/api/limits.go).

### Remote access files that can't be read

Malformed remote access data invalidates all pairings. Every phone must pair again.

- **Reads:** The daemon checks `remote-key.json`, `devices.json` and `vapid.json`.
- **Writes:**
  - Invalid JSON, a wrong top-level type or an invalid nested value triggers a byte-for-byte backup as `<name>.unreadable-<time>` (0600). Partial keys could otherwise remain usable.
  - The daemon generates a Noise key and rendezvous ID and empties `devices.json`. It replaces the VAPID key only for a malformed `vapid.json`.
  - Logs contain only file names. The `reset` field of `remote-key.json` retains those names until the next pairing.
- **Sends:** Clients receive only names in `Remote.was_reset`. The Mac lists them in Settings › Remote access.
- **Limits:** An actual read failure stops the daemon and leaves the file untouched.
- **See:** [ADR 0010](../adr/0010-json-files-for-sessions.md) (its amendment), [ADR 0034](../adr/0034-noise-between-phone-and-daemon.md) (its 2026-11-22 amendment), [`internal/features/remote/reset.go`](../../internal/features/remote/reset.go).

### The daemon's JSON files

- **Reads:** The daemon checks these files in the data folder.

  ```
  settings.json
  agents.json
  trusted.json
  remote.json
  github.json
  jira.json
  jira-writes.json
  ```

- **Writes:** For invalid JSON or a wrong top-level type, the daemon moves the original bytes to a sibling `<name>.unreadable-<time>` (0600). It logs only the name and treats the original as empty.
- **Limits:** An incompatible nested value, for example after a downgrade, takes its default. The next write omits that value and preserves the rest.
  - Permission or disk errors prevent writes. The refusal identifies the file.
- **See:** [ADR 0010](../adr/0010-json-files-for-sessions.md) (its amendment), [`internal/atomicfile/aside.go`](../../internal/atomicfile/aside.go).

### The settings file

Review `User/settings.json` before copying it from another machine. Like VS Code, Nushi lets you edit this file or link it from dotfiles. It can change remote access and supply instructions to Deshi.

- **Reads:** At startup and every second, the daemon reads the regular file in the data folder, following links. The limit is 1 MiB.
- **Writes:** Only the daemon writes settings for the app. One lock serializes edits against the current text. Writes follow links to their targets.
  - New files use 0600 and folders use 0700. The daemon refuses read-only files, dangling links and link loops.
  - `jsonsettings.EditCommented` edits individual keys, preserving order, comments and unknown keys. Setting a default removes the key.
- **Limits:** Only keys from `internal/usersettings/list.json` control behavior. Unknown keys and comments remain inert. Invalid types or out-of-range values retain their keys but use defaults.
  - Nushi never uses this file to store credentials, tokens, accounts, grants, trusted folders or allowed sites.
  - Only the local socket accepts `WatchSettings`, `ReadSettingsText`, `EditSettings` and `SaveSettingsText` (`macOnly`). Settings never enter the shared event stream or reach the phone or relay.

#### Saving and opening the file

- `EditSettings` checks up to 200 edits and applies all or none. For migrations, it skips invalid `if_missing` values and logs only their keys.
- Broken JSON leaves the last valid settings active. Key edits fail with the line number.
- The Settings JSON view uses `SaveSettingsText` to save up to 1 MiB atomically through the same writer and lock, including invalid JSON.
- The daemon compares SHA-256 with the version the view opened. A mismatch prevents the whole save. An external editor can still overwrite newer edits with stale text.
- Opening the JSON view or using Open in… creates a missing file containing `{}` through an empty `EditSettings` call.
- Only a click runs these commands. Open in… beside Save offers Your editor (`/usr/bin/open -t`) and Show in Finder (`open -R`). The Open file toast action uses `open -t`.

#### Migration and compatibility

- At startup the daemon checks for `settings-moved.json` without reading its contents. If absent, it imports nondefault values for missing keys from the old `settings.json`.
- If migration fails, the daemon retries at restart or when the text changes. It leaves the old file untouched meanwhile. The marker (0600) records only the destination path.
- After migration the daemon never imports those values again. It reads the old file only if the new one is invalid at startup. It mirrors changes to six daemon settings there for older versions.
- The app mirrors each setting in `app.json`. On first connection it sends only nondefault values for missing keys. Newly supported settings follow the same rule once each.

#### Remote access and the assistant

At startup, the daemon imports the legacy values below only when it can read the settings file and the corresponding key is absent.

| Settings | Source and updates |
| --- | --- |
| `remote.enable` and `remote.relay` | Import an enabled switch and relay from `remote.json`. Remote access controls save changes before applying them. The daemon mirrors them in `remote.json`. |
| `assistant.enable` and `assistant.agent` | Import an enabled switch and listed agent from `assistant.json`. Turn on, Turn off and agent changes require a successful save first. |
| `assistant.offers` | Import a disabled switch from the assistant home's `options.json`. While active, the assistant copies the setting back there. See [The Offers switch](assistant.md#the-offers-switch). |

- The daemon applies assistant changes on a separate goroutine because startup can take seconds. After a failed Turn on, it retries only on a file change or daemon restart.
- The Offers switch, Restore and agent edits can change `options.json`. The daemon copies new values to settings. After a refusal, it retries on the next change it can read.
- A copied `remote.enable: true` keeps the machine awake and listening at the configured relay. The file carries neither `remote-key.json` nor `devices.json`.
- Only locally paired devices can connect. The Mac normally asks for Allow. [Token holders can bypass the prompt](remote-and-phone.md#approving-a-pairing-on-the-mac).
- A copied relay address can redirect connections. The relay cannot read the Noise channel. An address outside `ws://` or `wss://` leaves remote access enabled but disconnected with an explanation.

#### What shared settings reveal

Menu choices can expose these values when you share dotfiles.

| Key | Stored data |
| --- | --- |
| `github.inbox.hidden`, `github.inbox.owners` | GitHub hosts, owners and repositories you hide or select |
| `jira.lists.assignee` | Jira host and the selected person's name and account ID |
| `sidebar.projectSorts` | Project folder paths for custom sort orders |

`deshi.prompt` (32,000 characters) and `deshi.instructions` (8,000 characters) store the templates, not their results. While editing, the app keeps drafts in memory and sends them to the local daemon for syntax checks and previews. Neither operation writes to the settings file or chat log. Only use settings you trust. [Deshi](running-agents.md#deshi-in-the-daemon) saves the expanded text in each new chat and sends it to the model provider. Deshi can run commands without asking.

- **See:** [ADR 0166](../adr/0166-settings-in-one-json-file.md), [`internal/usersettings`](../../internal/usersettings/).

### Chat records that can't be read

- **Reads:** The daemon checks `sessions/<id>.json`. It leaves unreadable records in place.
- **Limits:** ListChats omits the chat and returns its ID in `unreadable` for read failures, malformed JSON, wrong top-level types or missing or mismatched IDs.
  - The app retains drafts, review comments and preferences for these chats.
  - Invalid nested values count as unset. The chat still appears.
- **See:** [ADR 0010](../adr/0010-json-files-for-sessions.md) (its amendment).

### How the app writes its files

- **Writes:** `writeWhole` writes complete files with mode 0600. `privateDir` creates folders with mode 0700.

| File | Contents |
| --- | --- |
| `app.json` | Window state |
| `reviews.json` | Review comments and quoted lines |
| `context.json` | Latest context breakdown per chat, excluding agent Markdown |
| `drafts.json` and its images | Chat drafts |
| `local-drafts/<id>/draft.json` and its images | [Desktop drafts before a chat exists](#desktop-drafts-before-a-chat-exists) |
| `comment_drafts.json` | Unposted GitHub and Jira text |
| `pulls/` | Pull requests as received |

- **See:** [`file_mode.dart`](../../app/lib/native/file_mode.dart), chmod through FFI in [`file_mode_macos.dart`](../../app/lib/native/file_mode_macos.dart), [`context_cache.dart`](../../app/lib/chats/context_cache.dart).

### App files that can't be read

- **Reads:** `readKept` handles `app.json`, `reviews.json`, `drafts.json` and `comment_drafts.json`.
- **Writes:** The app renames malformed files to `<name>.unreadable-<time>` in the same folder and continues without them.
  - For individual invalid records, such as a review or draft, it copies the original first. It immediately saves the remaining records to avoid another backup at startup.
- **Limits:**
  - Permission or disk errors leave files untouched. The app keeps changes in memory and retries reading before each save. Once readable, it merges pending changes with existing data.
  - On Mac and Linux, a toast identifies each file once after a rename, backup or read failure.
  - While a backup of `drafts.json` remains, cleanup preserves older draft images. It can still remove newer ones.
- **See:** [`file_mode.dart`](../../app/lib/native/file_mode.dart), [`kept_trouble.dart`](../../app/lib/settings/kept_trouble.dart).

### Spell check

- **Sends:** As you type in the composer, comments, reviews or replies, Nushi sends distinct prose words to the macOS spell checker. Nushi sends nothing off the Mac.
- **Writes:** Selecting Add to dictionary saves the word in the macOS dictionary shared by all apps.
- **Limits:** Settings › General enables spell check by default. Ignore lasts until the app quits.
  - Nushi checks only the first 20,000 characters. It excludes paths, URLs and text in backticks. It never submits the entire prompt.
- **See:** [ADR 0083](../adr/0083-spell-check-is-the-macs-own.md).

### Theme files

- **Reads:** At startup and on folder changes, the app reads `*.json` in the data folder's `themes` directory.
- **Writes:** New from uses `writeWhole` to create a file (0600) in that folder (0700).
- **Runs:** Only clicking Show folder or New from runs `/usr/bin/open` on the folder or file.
- **Limits:** The app accepts up to 50 regular files of 64 KB each without following links. It reads only colors and reports unknown keys or invalid values without using them.
  - Theme contents cannot execute commands, open resources or send data.
  - The phone uses Nushi's theme. It stores no theme and ignores older IndexedDB theme IDs.
- **See:** [ADR 0086](../adr/0086-color-themes.md), [`theme_files.dart`](../../app/lib/settings/theme_files.dart).

### Font names

Any process running as you can change `app.json`. Nushi checks family names for App font, Code font and the terminal before use. The Terminal previews use fixed sample text. They don't start a shell, read terminal output or save the selected preview.

- **Reads:** The app reads stored names or lists system fonts through NSFontManager on Mac and `fc-list` on Linux.
- **Limits:** Only Settings and the text engine use these names. A name never serves as a path, opens a font file or reaches a command.
  - `isFamilyName` requires one line of at most 100 printable characters without leading or trailing spaces.
  - It rejects control and format characters, including escapes and directional overrides that could disguise a name.
  - Menus omit invalid names and private system families. Invalid stored names and missing fonts fall back to the bundled font.
- **See:** [ADR 0114](../adr/0114-app-and-code-fonts.md), [`fonts.dart`](../../app/lib/settings/fonts.dart).
