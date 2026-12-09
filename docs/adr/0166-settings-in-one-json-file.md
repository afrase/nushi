# 0166. Settings in one JSON file, the VS Code way

Status: accepted, 2026-12-09. Amends 0004, 0087 and 0108.

## Context
Nushi's settings were split: the app kept its rows' values in `app.json`, beside pane widths, chat ids and every other kept thing, and the daemon kept five in its own `settings.json`. Neither file could be edited by hand while Nushi ran (the app wrote its launch snapshot over a hand edit; the daemon saw one at its next start and dropped keys it didn't know), neither kept comments, and both replaced a linked file with a plain one, which breaks a file kept in dotfiles. The owner asked for VS Code's way: "We should just follow how vscode works." VS Code keeps the user's settings in `User/settings.json`, JSON with comments, holding only what was changed; its Settings editor and the file are two views of one thing, the file is watched, and a row's change edits one value in the text.

## Decision
- **One file**: `<data folder>/User/settings.json`, as VS Code lays its `User` folder out. VS Code's behaviour is the specification; what differs is listed below.
- **What it holds**: only the settings with a row in Settings, each in the one list of settings, `internal/usersettings/list.json` (its id in lower camel case, dotted by the page or group: `appearance.theme`, `terminal.fontSize`, `chats.sleepAfterMinutes`; its type, default, bounds, a line of what it does, and which program applies it). The daemon embeds the list; the app's tests read it and check it against the prefs both ways. Kept state, the menus' and panes' options, the keys, accounts, tokens, trusted folders and Allowed sites stay out, so copying someone's file never hands over a grant.
- **Only what was changed**: a value set back to its default, from a row or a reset, takes its key out, so a later release's default reaches everyone.
- **The daemon owns the file**: it reads it at start, looks at it every second (the path each time, so an editor's save by a rename and a replaced folder are seen; Go has no file watcher in `go.mod`), and is the only writer inside Nushi, one edit at a time under one lock, each on the file's current text, one key at a time (`jsonsettings.EditCommented`): comments, order and unknown keys stay. A link is followed and written through. The daemon needs five of the settings while the app is quit, and one writer in Go reuses the in-place JSON editor it already has.
- **The app through Mac-only calls**: `WatchSettings` streams the values in force, the file's problems and its text's identity, and again on each change; `EditSettings` sets or resets keys and answers the result. Both are in `macOnly`: the phone and the relay never read or write the file, and settings never go on the shared event stream.
- **A broken file keeps the last good read** (as theme files do, ADR 0086): a syntax error keeps every last good value and refuses a change from Nushi, naming the line; a value of the wrong type or out of bounds is its default for that key alone; a key Nushi doesn't know is kept as written; a trailing comma is read and warned of, as VS Code warns of one, among the file's problems (the list that shows them is a later step). A file broken from the daemon's start leaves each program on its copy in its old file.
- **The old files are kept in step**: each change is also written to the daemon's old `settings.json` (its five) and, by the app, to `app.json` (its own), so the last stable release reads its settings after a downgrade, the app's first frame has its values before the daemon answers, and a file broken at start has a last good read.
- **The move, once, in two halves**: at start, the daemon adds its changed settings to the file, each only where the file has no such key and never a default, then marks the move in its old file. A file that refuses it (read-only, a link to nothing, broken) leaves the old file unwritten, the old values laid under the file's, and the move is tried again at the next good read of a changed text. A downgraded release's write drops the mark; the daemon records its five values as last copied in `settings-copied.json`, which such a release never touches, so on the next upgrade each value that release changed is written into the file over the old one, a default as a reset. On its first link to a daemon with the calls, the app sends its changed preferences through `EditSettings` the same way, then marks the move in `app.json`. It also keeps there, under `settingsSynced`, each preference's value as last in step with the file; the last stable release keeps that key unread, so at each link a preference that differs from it (changed in that release after a downgrade, or while the daemon was away before the app quit) is written over the file's value.
- **Mixed versions**: an older app's `SetSettings` lands in the file too, through the same edit; a new app on an older daemon keeps today's way (`app.json`, `GetSettings` and `SetSettings`).

## Where it differs from VS Code
- The daemon reads and writes the file, not the window: two programs need it, and the phone is kept out.
- A broken file keeps the last good read and says so in one toast, with Open in… VS Code's parser reads around an error and says nothing on load; Nushi's (hujson) reads all or nothing, and a hand edit made in another editor would otherwise fail without a word.
- No workspace scope, profiles or Settings Sync: copying the file, or linking it from dotfiles, is the sync.
- A setting that applies later says so under its row (New code editor, Delete copies older than) instead of a Restart dialog; none needs a restart.

## Consequences
- A new setting is one entry in the list plus its row; a test fails on either alone.
- The file can be edited in the user's own editor (Settings › Open in…), and applies on save.
- The JSON view inside Settings, its completion of names and values from the list, the Changed mark, the reset menu, menu and pane options in the file, and `keybindings.json` are later steps, each a beta.

## Alternatives considered
- The app as the writer: it works before the daemon answers, but needs a new in-place JSON editor in Dart, and the daemon would read the file with a second parser.
- A reader that reads around errors: a new parser for little gain; the last good read is enough.
- Stopping the old-file copies at the stable release: they are also the first frame and the last good read at start.
