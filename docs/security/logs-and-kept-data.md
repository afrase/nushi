# Logs and what is kept

The log's redaction, the daemon's and app's files on disk, drafts, window state, themes, fonts, usage and spell check.

Entries run from the most exposed to the least.

Back to the [security notes](../security.md): the trust model, the other pages and how to add an entry.

### An agent's last stderr line in its quit notice

When an agent quits, one line of its stderr goes into the chat. A secret of a shape the redaction pass does not know can ride along to the phone.

- **Reads:** the last 50 lines of the agent's stderr.
- **Sends:** one line, in the notice of an agent that quit, or in the error of a start it quit during.
  - So the line is in the chat's kept copy and on the phone.
- **Limits:**
  - The line is the last error-like line among the last 50.
  - If none is error-like, it is the last line.
  - It is never a key's line.
  - It is never a bridge's DEBUG line.
  - It is masked the same way as the log, below.
  - It is cut at 300 bytes.
- **Not covered:** a prompt, or a key of another shape, echoed in that line reaches the chat's kept copy and the phone.
- **See:** [ADR 0038](../adr/0038-logs-you-can-debug-from.md), [`internal/secrets`](../../internal/secrets/).

### Agents' stderr in the log

Agents' stderr is written to `nushid.log` after a redaction pass. A secret the pass does not recognize lands in the log as it is.

- **Reads:** each agent's stderr.
- **Writes:** `nushid.log`.
  - 0644 when the launcher's `>>` made it.
  - 0600 when the daemon made it.
  - The folder is 0700.
- **Limits:**
  - Known secret shapes are masked. These are the shapes in `internal/secrets`, the same ones tool calls' input loses.
  - A value named like a secret is masked, whatever the name.
  - Named forms masked: `NAME=value`, `NAME: value`, `"key": "value"`, and the same in single quotes.
  - In Python's exact `KeyError: 'NAME'`, only the name shows.
  - A private key's lines after its BEGIN line are left out, up to its END line.
  - That cut covers 200 lines at most.
  - The client token is masked by value.
- **Not covered:** a prompt, or a key of another shape, echoed on stderr lands in `nushid.log`.
- **See:** [ADR 0038](../adr/0038-logs-you-can-debug-from.md), [`internal/secrets`](../../internal/secrets/).

### Browser tab addresses in `app.json`

The Files tree's browser tabs are kept per chat. An address can carry what a page put in it, such as a dev server's token in its query.

- **Writes:** each browser tab's address, in clear, in `app.json` (0600).
- **Limits:**
  - 10 addresses a chat.
  - 1,024 characters each.
  - 50 chats.
  - 64 KB in all.
  - An address stays until its tab is closed or its chat goes.
- **Not covered:** a token a page put in an address sits in clear in `app.json` until then.
- **See:** [ADR 0027](../adr/0027-what-lives-only-in-memory.md) (its amendment of 2026-12-02).

### Where the window was

`app.json` keeps what the window last showed, so a relaunch opens in the same place. It holds paths, hashes, issue keys and typed JQL in clear.

- **Writes:** `app.json` (0600). It keeps:

  | What | Holds |
  | --- | --- |
  | The chat and view last shown | which chat, which view |
  | Folders Settings › MCP servers and Skills showed | paths |
  | Places visited | the last 50 |
  | Per chat: its tab, panes, terminal tab | which ones were open |
  | Per chat: the Changes view's file | a path |
  | Per chat: commits picked | hashes |
  | Per chat: related worktree shown, once its diff was read | its key, a path |
  | Per chat: the line its diff was read at | a line |
  | Each pull request's file under Files changed | a path, the last 50 |
  | The GitHub view | host, repository and number |
  | The Jira view | site, issue keys, saved search's name, the JQL typed |
  | Per chat: the Files tree's open folders | paths |
  | Per chat: the Files tree's browser tabs | addresses, see the entry above |

- **Limits:**
  - The JQL typed is 2,048 characters at most.
- **Not covered:** the JQL is what the user typed, kept in clear.
- **See:** [ADR 0027](../adr/0027-what-lives-only-in-memory.md) (its amendment of 2026-12-02).

### Drafts on the phone

The phone keeps what you are writing in a chat. Script on the app's origin can read it.

- **Writes:** draft text and reply cards, in IndexedDB, beside the phone's key.
- **Not covered:** IndexedDB is readable by script on the app's origin.
- **See:** [ADR 0062](../adr/0062-drafts-kept-on-disk.md).

### Drafts on disk

What you are writing in a chat is kept on disk until it is sent. It sits there in clear.

- **Writes:** `drafts.json` and `drafts/`, 0600, in the 0700 data folder. They hold:
  - text
  - mentioned files
  - attached files' paths
  - reply cards with their quotes
  - images
  - for a focus chat's box, its To do item's note and its chat's id
- **Limits:**
  - A draft stays until it is sent, or the chat is deleted or archived.
- **See:** [ADR 0062](../adr/0062-drafts-kept-on-disk.md).

### The app's log lines

The app logs through the daemon when it can, else to its own file. Its lines get no redaction pass.

- **Writes:** to the daemon's log while the daemon answers. Else to `app.log` in the data folder, written as the daemon would write them.
- **Limits:**
  - The home folder shows as `~` in every value.
  - The message is cut at 2 KB.
  - The stack is cut at 16 KB.
  - Only the first 16 attributes by name are kept, at 256 bytes each.
  - Never message text, or anything else you wrote.
- **Not covered:** no redaction pass runs on these lines. The reason: the app holds no secret but its client token, and that goes only into a header.
- **See:** [ADR 0038](../adr/0038-logs-you-can-debug-from.md).

### Usage database

As each turn ends, the daemon keeps a row for it. The row holds nothing the agent did not already report.

- **Reads:** what the agent reports at the end of a turn.
- **Writes:** a row in `nushi.db` in the data folder. SQLite, through `modernc.org/sqlite`.
  - The file is made 0600 before SQLite opens it.
  - Its `-wal` and `-shm` files take its permissions.
  - The folder is 0700.
  - A row holds:
    - when the turn ended
    - the chat's id and its agent
    - the model the agent named
    - its project folder
    - the turn's four token counts
    - its cost and currency, as the agent reported them
  - For a worktree, the project folder is its repository's.
- **Sends:** `GetUsage` serves it to this computer's app only.
- **Limits:**
  - Never a prompt, an answer or a tool's text.
  - Nothing the daemon doesn't have from the agent already.
  - `GetUsage` is macOnly: refused on every server but the local socket's. So a paired phone isn't given it.
  - Nothing of it leaves the machine.
  - Rows stay when a chat is deleted. A gone chat is shown without its title.
  - Nothing is pruned.
  - A database that won't open or write is logged: the error, never a row. Chats go on without usage.
- **See:** [ADR 0136](../adr/0136-usage-in-the-daemons-sqlite-database.md), [`internal/database`](../../internal/database/).

### Account limits an agent reports

An agent can report its own account limits, as Claude does. The daemon keeps the latest of each in the same database.

- **Reads:** Claude's `rate_limit_event`, passed on as `_meta._claude/rateLimit`: its status, window, utilization and reset time.
- **Writes:** the latest of each, in `nushi.db`, kept the same way as usage rows.
- **Limits:**
  - Nushi never asks a service for these limits.
  - Nushi holds no login or token for that service.
  - Served only through `GetUsage`, as above.
- **See:** [ADR 0136](../adr/0136-usage-in-the-daemons-sqlite-database.md), [`internal/api/usage.go`](../../internal/api/usage.go).

### Remote access files that can't be read

The daemon sets aside a broken remote access file and starts remote access over. Every phone must pair again, and none paired before can reach the daemon.

- **Reads:** `remote-key.json`, `devices.json`, `vapid.json`.
- **Writes:**
  - A file that doesn't parse is set aside as `<name>.unreadable-<time>`, 0600, byte for byte.
  - So is one whose whole value is of another shape.
  - So is one with a value inside of another shape. The reason: a key missing a field would half work.
  - Then: a new Noise key and rendezvous id.
  - No paired devices: `devices.json` is written empty.
  - A new VAPID key, only if `vapid.json` was the one set aside.
  - A set-aside file is logged by name, never by what it holds.
  - The set-aside names are kept in `remote-key.json` (`reset`) until a phone is next paired.
- **Sends:** the set-aside names to clients in `Remote.was_reset`. Names only, never what the files held. The Mac shows them in Settings › Remote access.
- **Limits:**
  - One of these files that can't be read at all still stops the daemon. It is left as it is.
- **See:** [ADR 0010](../adr/0010-json-files-for-sessions.md) (its amendment), [ADR 0034](../adr/0034-noise-between-phone-and-daemon.md) (its 2026-11-22 amendment), [`internal/features/remote/reset.go`](../../internal/features/remote/reset.go).

### The daemon's JSON files

A daemon file that doesn't parse is moved aside, not written over. So nothing writes over bytes Nushi couldn't read.

- **Reads:** these files in the data folder:

  ```
  settings.json
  agents.json
  trusted.json
  remote.json
  github.json
  jira.json
  jira-writes.json
  ```

- **Writes:**
  - A file that doesn't parse is moved aside as it's read, beside it as `<name>.unreadable-<time>` (0600, byte for byte).
  - So is one whose whole value is of another shape, such as an array where an object goes.
  - The moved file is logged by name, never by what it holds.
  - It is then read as empty.
- **Limits:**
  - A value of another shape inside a file reads as not set, its default. An example is a newer build's value, read after going back.
  - The rest of that file is kept.
  - The next write leaves that value out.
  - A file that can't be read at all, from permissions or a disk error, is never written over.
  - A change to such a file is refused, naming it.
- **See:** [ADR 0010](../adr/0010-json-files-for-sessions.md) (its amendment), [`internal/atomicfile/aside.go`](../../internal/atomicfile/aside.go).

### The settings file

`User/settings.json` in the data folder holds the settings the user changed, as VS Code's user settings file does. He may edit it by hand or link it from his dotfiles, so the daemon reads it as anyone's text.

- **Reads:** `User/settings.json`, at start and then every second, through a link too. A regular file of at most 1 MiB.
- **Reads:** the old `settings.json`, to move its changed values in once, at the first start that finds no `settings-moved.json` beside it (only whether it is there, never its text). Until the move is made (a read-only file, a link to nothing, a broken file), it is tried again at each read of a changed text, and the old file is not written meanwhile. After it the old file is never read back into `User/settings.json`; it is read only while that file is broken from the start.
- **Writes:** `User/settings.json`, only the daemon, one key at a time into its text (`jsonsettings.EditCommented`): comments, order and unknown keys stay.
- **Writes:** a value equal to its default as no key. A new file is 0600, its folder 0700.
- **Writes:** through a link, to the file it leads to. Never the link itself.
- **Writes:** the daemon's five settings' copy into the old `settings.json`, when they change, for a release that reads only that file. It holds only those five values.
- **Writes:** `settings-moved.json` (0600), the move's mark, once: the path the values moved to, nothing else.
- **Writes:** remote access's switch and relay (`remote.enable`, `remote.relay`) into the file when Remote access's rows change them, before remote access does, and a switch on or a relay `remote.json` held before the settings file, at start, only where the file has no such key and it has read. Remote access keeps a copy in `remote.json`, written as the file's values change.
- **Writes:** the assistant's switch and agent (`assistant.enable`, `assistant.agent`) into the file when Turn on, Turn off or the agent switch change them, before the assistant does, so a broken file refuses them; and at start, as the relay's move, an assistant on, or its agent, kept in `assistant.json` before the settings file. An agent the list doesn't name is left out. The daemon applies a value of the file on a goroutine of its own (a Turn on takes seconds), and a Turn on from the file that fails isn't tried again until the file changes or the daemon starts again.
- **Writes:** the assistant's Offers switch (`assistant.offers`) into the file when a new value is read from its home's `options.json` (the switch, Restore, or the agent's own write; one a broken file refuses is written at its next change, once it reads), and at start, as the relay's move, a switch kept off before the settings file. The assistant writes the file's value into `options.json` while it is on ([The Offers switch](assistant.md#the-offers-switch)).
- **Writes:** the whole text the JSON view in Settings saves (`SaveSettingsText`), as written, a text that doesn't read included (the last good values stay in force), atomically, through the same lock and writer as an edit. Only while the file is still the text the view opened (its sha256), else refused with nothing written; at most 1 MiB.
- **Runs:** **Open in…** in Settings' settings.json view (the icon beside Save) runs `/usr/bin/open -t` (**Your editor**) or `open -R` (**Show in Finder**) on the file, as the toast's **Open file** runs `open -t`. On a click only. A missing file is first made empty, `{}`, by an `EditSettings` of no edits, as the JSON view makes it when it opens with no file (VS Code's way).
- **Limits:**
  - Nushi reads from it only the settings in `internal/usersettings/list.json`, and writes into it only those, by key. A key outside the list and a comment, which the user can save from the JSON view or another editor, are kept as written and never used. No secret, token, account, grant, trusted folder or allowed site is read from it or written to it.
  - The GitHub inbox's filters (`github.inbox.hidden`, `github.inbox.owners`) hold GitHub hosts and the owners and repositories hidden or picked there, so a file shared from dotfiles shows those names; they're no secret, and none is written unless picked in the inbox's menus.
  - The Jira lists' assignee filter (`jira.lists.assignee`) holds the Jira site's host and, for a person picked in its menu, that person's name and Jira account id; each project's own sort (`sidebar.projectSorts`) holds the project's folder path. A file shared from dotfiles shows them; neither is a secret, and none is written unless picked in its menu.
  - `deshi.prompt` and `deshi.instructions` are text for the system prompt of new Deshi chats, which run commands unasked. A file copied from someone else can bring instructions, so read it first. They hold 32,000 and 8,000 characters at most.
  - Each value is checked against its setting's type and bounds. One that fails is its default meanwhile, and the key is kept.
  - The relay is only where the daemon waits for paired phones: a file copied from someone else can point remote access at another relay, but no phone pairs without Allow on the Mac, and a relay never reads the Noise channel. A relay that isn't a `ws://` or `wss://` URL is refused as a value, and remote access stays on with no link, saying why.
  - `remote.enable: true` in a file copied from another computer turns remote access on here: the daemon waits at the relay and keeps the computer awake. It brings no key and no paired phone: `remote-key.json` and `devices.json` stay out of the file, so only a phone paired on this computer, with Allow, can reach it.
  - A file that doesn't read keeps the last good values. A change to it is refused, naming the line.
  - A read-only file, a link to nothing and a loop of links are refused, as for agents' files.
  - Edits are made one at a time, under one lock, each on the file's current text.
  - The app reads it through `WatchSettings` and `ReadSettingsText`, and changes it through `EditSettings` and `SaveSettingsText`. All four are in `macOnly`: a paired device's channel is refused, so the phone and the relay never see it.
  - No setting goes on the shared event stream, which the phone gets.
  - `EditSettings` takes only keys in the list, each value checked, 200 at most, all or none. A move's value that fails the check (`if_missing`) is left out and logged by key, not written.
  - The app copies each value it takes into `app.json`, as before. Once, on its first link to a daemon with the file, it sends the settings `app.json` holds away from their defaults, each only where the file has no such key. A setting added to the file after that is sent once more the same way, at the first link that finds it not sent.
- **Not covered:** an editor of his that saves stale text replaces Nushi's change, as with VS Code.
- **See:** [ADR 0166](../adr/0166-settings-in-one-json-file.md), [`internal/usersettings`](../../internal/usersettings/).

### Chat records that can't be read

A chat's record that is broken stays where it is. The chat is hidden from the list, but nothing the app keeps for it is lost.

- **Reads:** `sessions/<id>.json`.
- **Limits:**
  - A record that doesn't parse, or can't be read, is left where it is. It is not set aside.
  - That chat isn't listed. ListChats names its id in `unreadable`.
  - The app never forgets what it keeps for that chat: draft, review comments, prefs.
  - A record of another shape as a whole is named in `unreadable` too.
  - So is a record without the id its file is named for.
  - A record with only values of another shape lists, with those values as not set.
- **See:** [ADR 0010](../adr/0010-json-files-for-sessions.md) (its amendment).

### How the app writes its files

Each file the app keeps is written whole, owner-only, in an owner-only folder.

- **Writes:** each of these through `writeWhole`, 0600, in folders made 0700 by `privateDir`:

  | File | Holds |
  | --- | --- |
  | `app.json` | where the window was |
  | `reviews.json` | review comments, with the lines they quote |
  | `context.json` | what last filled each chat's context, never the agent's markdown |
  | `drafts.json` and its images | drafts |
  | `comment_drafts.json` | GitHub's and Jira's unposted text |
  | `pulls/` | pull requests as read |

- **See:** [`file_mode.dart`](../../app/lib/native/file_mode.dart), chmod through FFI in [`file_mode_macos.dart`](../../app/lib/native/file_mode_macos.dart), [`context_cache.dart`](../../app/lib/chats/context_cache.dart).

### App files that can't be read

The app follows the daemon's rule for a broken file: set it aside, never write over it. On the Mac and Linux, the window says so.

- **Reads:** `app.json`, `reviews.json`, `drafts.json` and `comment_drafts.json`, through `readKept`.
- **Writes:**
  - One that doesn't parse is renamed beside it to `<name>.unreadable-<time>`. The app starts without it.
  - One with a record that doesn't read, such as a review comment or a comment draft, is copied aside first.
  - Then the rest is saved over it at once, so the next launch copies nothing.
- **Limits:**
  - One that can't be read at all, from its permissions or a disk error, isn't written over.
  - What changes meanwhile is kept in memory.
  - Each save reads the file again first.
  - Once it reads, what changed is saved beside what it held.
  - The Mac's and Linux's window says once, in a toast, each file set aside, copied aside or not read.
  - No draft image older than a `drafts.json` set aside beside them is removed while that file is there.
  - A draft image made since is removed.
- **See:** [`file_mode.dart`](../../app/lib/native/file_mode.dart), [`kept_trouble.dart`](../../app/lib/settings/kept_trouble.dart).

### Spell check

On the Mac, words you write go to macOS's spell checker as you type. Nothing goes off the Mac from Nushi.

- **Sends:** words of what you're writing in the composer, a comment, a review or a reply, to macOS's spell checker, in the app.
- **Writes:** Add to dictionary writes the word to the macOS user dictionary, which every app shares. On your click only.
- **Limits:**
  - On the Mac, in Settings › General. On by default.
  - Only distinct prose words go, never the prompt as a whole.
  - Never what's in backticks, a path or a URL.
  - Up to the first 20,000 characters.
  - Ignore lasts until the app quits.
- **See:** [ADR 0083](../adr/0083-spell-check-is-the-macs-own.md).

### Theme files

The app reads theme files from the data folder as colors only. Nothing in them is run, opened or sent.

- **Reads:** every `*.json` in the data folder's `themes`, at launch and when the folder changes (a watch).
- **Writes:** New from writes one there, through `writeWhole`, 0600. The folder is 0700.
- **Runs:** Show folder and New from run `/usr/bin/open` on the folder or that file. On a click only.
- **Limits:**
  - Only regular files. No link is followed.
  - 50 files at most.
  - 64 KB each at most.
  - Parsed as JSON into colors and nothing else.
  - An unknown key or a bad value is ignored and noted.
  - The phone keeps no theme. It shows Nushi's.
  - A theme id an earlier version kept in IndexedDB is never read.
- **See:** [ADR 0086](../adr/0086-color-themes.md), [`theme_files.dart`](../../app/lib/settings/theme_files.dart).

### Font names

The App font, the Code font and the terminal's font are family names. `app.json`, which any process of yours can write, can hold one, so a name is checked before use.

- **Reads:** the system's font list (NSFontManager on the Mac, `fc-list` on Linux), or `app.json`.
- **Limits:**
  - A name is used two ways only: shown in Settings, and given to the text engine as a family to look for among installed fonts.
  - It is never a path. No font file is opened by it. It reaches no command.
  - A name is one line of at most 100 printable characters (`isFamilyName`).
  - No control or format characters. So no escape sequence.
  - None of the direction overrides that make a row read as another name.
  - No space at either end.
  - A stored value that isn't a name reads as the bundled font.
  - A listed one that isn't a name is left out of the menu, as the system's private families are.
  - A name no installed font has draws in the bundled font.
- **See:** [ADR 0114](../adr/0114-app-and-code-fonts.md), [`fonts.dart`](../../app/lib/settings/fonts.dart).
