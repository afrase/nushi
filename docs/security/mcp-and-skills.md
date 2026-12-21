# MCP servers, skills and plugins

Masking secrets in agents' MCP config, who may change servers, sign-in, and how skills and plugins are listed and written.

Back to the [security notes](../security.md): the trust model, the other pages and how to add an entry.

## MCP servers

### Masking secrets in MCP config

Claude's, Ante's, PiG's and Freehand's MCP configs hold secrets in clear. The daemon masks them before they leave it; a secret no rule recognizes still shows.

- **Reads:** Claude's config.
- **Reads:** Ante's `$ANTE_HOME/settings.json`.
- **Reads:** PiG's `mcp.json` in its agent folder, and a folder's own `.pig/mcp.json`.
- **Reads:** Freehand's `$FREEHAND_HOME/config.json`.
- **Reads:** Codex's `$CODEX_HOME/config.toml` and a folder's `.codex/config.toml`, through Codex's own `config/read`.
- **Sends:** the server list to the Mac's app or a paired device, masked.
- **Limits:**
  - Env values are masked.
  - Header values are masked.
  - Secret-named flags and URL parts are masked.
  - An Authorization header's whole value is masked, whatever its scheme.
  - The password of a `-u`/`--user` user:password is masked, and one glued to `-p`.
  - `internal/secrets`' token shapes are masked anywhere in the command, its arguments or the URL.
  - PiG: an OAuth client's `clientSecret` is masked.
  - PiG: its `callbackUrl` and `authServerMetadataUrl` are masked as a server's URL.
  - Claude's `headersHelper` and Codex's `http_headers_helper` are masked whole.
  - Codex: an OAuth client's `client_secret` and a `bearer_token` left in the file are masked.
  - A masked value goes back on Edit only into the same server, as every other masked value does.
  - Ante's, PiG's and Freehand's configs are masked the same way as Claude's.
- **Not covered:**
  - What none of those rules recognizes shows.
  - The value of a flag or variable whose whole name is only a count of tokens, a tokenizer or a key's path shows.
  - Examples of such names: `--max-tokens`, `--token-limit`, `TOKENIZER`, as `secrets.NotSecret` has them.
- **See:** [ADR 0021](../adr/0021-claude-config-is-the-mcp-source.md), [ADR 0058](../adr/0058-antes-mcp-servers-in-its-settings.md), [`internal/secrets`](../../internal/secrets/), [`internal/pigmcp`](../../internal/pigmcp/).

### Masking check results and sign-in errors

A server check, its error, or a failed sign-in can print a secret. These words go through the same mask before they leave the daemon, for every agent.

- **Sends:** what the check says of a server. For a failed one that is its detail; for PiG, the server's own stderr.
- **Sends:** the check's own error.
- **Sends:** a failed sign-in's or sign-out's words.
- **Limits:**
  - The values under secret keys of any JSON object in the text are masked.
  - The token shapes are masked anywhere.
  - The log's rule for values named like a secret is applied anywhere, whatever the name: `NAME=value`, `NAME: value`, `"key": "value"`.
  - So `keyPath=` and `max_tokens:` values are masked too.
  - In Python's exact `KeyError: 'NAME'`, only the name shows.
  - Then each word of each line is masked as an argument would be.
  - Each rule reads the text as printed. The log's rule runs as the log runs it.
  - The union of what the rules find is masked before the words are.
  - So the app is never sent what the log hides.
  - A sign-in's or a check's error that carries fixed words for the log keeps them through the mask, so the log shows those words, never the agent's.
- **Not covered:**
  - A token split across lines shows.
  - A bare base64 blob shows.
  - JSON escaped inside a JSON string shows, such as `{\"password\": \"…\"}` in an error's body.
  - The JSON rule reads that as one string, and the name rule doesn't take it.
- **See:** [`internal/secrets`](../../internal/secrets/).

### Who may change MCP servers

A change writes an agent's config for a server it runs as you. So only the Mac's app may make one. This holds for every agent: Claude, Codex, Ante, PiG and Freehand alike.

- **Limits:**
  - Adding, editing, removing and switching a server are `macOnly`: the Mac's app's alone.
  - Signing in and out are `macOnly` too. They open the Mac's browser.
  - Reason: the phone has no MCP page, and a change writes an agent's config for a server it runs as you.
  - Listing, with its check, stays open to a paired device.
  - A server's name is checked by the daemon, by the agent's own rule, before any agent's command or writer runs (`features/mcp`'s `target`). The app's form refuses only an empty name or one starting with `-`, so a client is never the check.
  - A scope an older daemon lists read-only (its Codex's project servers) is refused there, naming its file; the app's ⋯ only greys it.
- **See:** [`internal/api/api.go`](../../internal/api/api.go) (`macOnly`), [`internal/api/mcp.go`](../../internal/api/mcp.go), [`internal/features/mcp`](../../internal/features/mcp/).

### Claude: the health check

The check runs `claude mcp list` in the folder, which can start what the folder brings. So it runs only where the trust card finds nothing untrusted.

- **Runs:** `claude mcp list` in the folder.
- **Limits:**
  - It runs outside `--bare`, since it lists plugins' and claude.ai's servers.
  - It runs only when the trust card's check finds nothing untrusted there for Claude.
  - Otherwise, or when that check fails, the servers come unchecked with the reason.
  - That holds whichever client asks: the Settings page for a folder another agent's card passed, or a paired phone.
  - The assistant's home (`~/.nushi/assistant`, and the link left at its old place in the data folder, which leads there) is checked without the trust card for the assistant's own agent while it is on: it is Nushi's own folder, and its chat already runs what it holds ([The assistant](assistant.md#mcp-servers)).
- **See:** [ADR 0021](../adr/0021-claude-config-is-the-mcp-source.md), [`internal/claudemcp`](../../internal/claudemcp/), [`internal/api/mcp_home.go`](../../internal/api/mcp_home.go).

### PiG: the health check

The check runs `pig mcp list --json`, which starts servers. In a folder PiG doesn't trust it runs in an empty folder, so it starts nothing that folder brings.

- **Runs:** `pig mcp list --json`, two minutes at most, as the chats' `pig` with their environment.
- **Runs:** opening the page runs it.
- **Writes:** PiG may create its own `<agent dir>/mcp-auth.json` (`{}`, 0600) when an HTTP server is listed. That is PiG's write, in its own folder.
- **Limits:**
  - In a folder PiG trusts, by `trust.json` as Nushi reads it, the check runs in the folder.
  - There it loads no extensions, reads the project's file and starts every enabled server. So it starts only what a PiG chat there would.
  - In a folder PiG doesn't trust, it runs in an empty temporary folder, removed after.
  - So a list asked for any folder starts nothing a folder brings and reads nothing of it, whatever the pig's version.
  - Settings names one folder; a paired device may name any.
  - It isn't gated by the trust card, which shows nothing for PiG.
  - A failed server's `error` is the server's own stderr. PiG keeps about 3 KB of it. It is shown masked, as above.
  - What pig prints is read through a 4 MB limit, stdout and stderr each.
  - Past the limit, the error says "pig printed more than 4 MB", never a fragment.
- **See:** [ADR 0078](../adr/0078-pi-and-pig-share-a-bridge.md), [`internal/pigmcp`](../../internal/pigmcp/).

### Ante's MCP servers

Ante's settings hold secrets in clear too, masked the same way, and so may a project's files. Nushi writes Ante's server lists and runs Ante's check and sign-in, so the Mac's app can add a server Ante runs as you, or one everyone on a repository runs (Ante 0.4.1 loads a project's servers with no trust check and asks nothing).

- **Reads:** your `$ANTE_HOME/settings.json`, and for the folder the nearest `.ante/settings.json` (never Ante's own folders) and the nearest `.mcp.json`, each a regular file of at most 64 MiB.
- **Writes:** only `mcp_servers` of `$ANTE_HOME/settings.json`, under Ante's flock, atomically, keeping its mode.
- **Writes:** a project's server: only `mcp_servers` of the nearest `.ante/settings.json`, or `mcpServers` of the `.mcp.json` that has it (Claude's format, Claude's file too), through `jsonsettings.EditIn` held in the folder that holds it (no link out followed), every other byte kept, keeping its mode; a new one is made 0644 in a new 0755 `.ante` in the page's folder. Adding is refused for an Ante older than 0.4.1, which reads no project's servers, and where the page's folder's `.ante` is one of Ante's own folders (your settings, written only under Ante's lock).
- **Runs:** Check runs `ante serve` in an empty temp folder. That starts every server in your settings; a project's aren't checked.
- **Runs:** Log in runs `ante auth login`, or `ante mcp login --force` on Ante 0.2.15, as you, in `$ANTE_HOME`.
- **Runs:** Nushi first asks `ante <group> login --help` which of the two it is.
- **Runs:** the API's Logout runs `ante auth logout`, with the same check as Log in.
- **Limits:**
  - A settings file that isn't JSON is refused.
  - The check isn't gated by the trust card, since it runs in an empty temp folder.
  - Log in runs under `/usr/bin/script`, as Claude's does.
  - The server name is checked and passed after `--`.
  - Only a name in your `mcp_servers` is accepted, because the command also signs in to providers. A project's server is refused, saying so: Ante signs in to one only when run in its folder, which Nushi doesn't do.
  - A project's file is usually committed: the form says so where env and header values are typed.
  - Ante opens the browser, listens on a local port and keeps the token in its own files. Nushi never reads them.
  - Only the Mac's app can start a sign-in, as for Claude's.
- **See:** [ADR 0058](../adr/0058-antes-mcp-servers-in-its-settings.md), [`internal/antemcp`](../../internal/antemcp/).

### Freehand's MCP servers

Freehand's `config.json` holds secrets in clear too, masked the same way. Nushi writes Freehand's server list itself, as Freehand's own `freehand mcp add` does, and runs Freehand's check, so the Mac's app can add a server Freehand runs as you.

- **Reads:** `$FREEHAND_HOME/config.json`, a regular file of at most 64 MiB, a link followed.
- **Writes:** only `mcp_servers` of `$FREEHAND_HOME/config.json`, under Freehand's exclusive flock on `$FREEHAND_HOME/config.lock`, atomically, keeping its mode.
- **Writes:** when missing, `$FREEHAND_HOME` (0700), `config.lock` (0644, as Freehand makes it) and `config.json` (0600).
- **Runs:** Check runs `freehand mcp tools NAME --json --timeout 15` for each server, four at a time. That starts a command's server or posts to its URL.
- **Runs:** opening the page runs the check.
- **Limits:**
  - No server's value goes on a command line: env and header values are written to the file only.
  - The file is read again once the lock is held. The lock is waited on for 5 s at most.
  - Every other key and server keeps its bytes, through [Settings writes](#settings-writes).
  - A file that isn't JSON, or whose `mcp_servers` isn't an object, is refused, naming the file, and isn't written.
  - A name must be one Freehand's add takes: letters, digits, `.`, `-` and `_`, starting with a letter or digit.
  - Refused before writing: SSE, a key of the other kind, an env or header name that is empty or holds `=`, a line end in a header, NUL anywhere.
  - Adding a name already there is refused. So is editing or removing one that isn't.
  - The check runs as the chats' `freehand`, with their environment, without `FREEHAND_SESSION`, and with `FREEHAND_HOME` set to the folder Nushi reads.
  - It runs in an empty temporary folder, removed after. So it reads nothing of a chat's folder.
  - It isn't gated by the trust card, since it runs in that empty folder.
  - Each check is bound to its process group, at most 45 s a server. What is left in that group when `freehand` exits is killed.
  - Freehand's stdout is dropped. Its stderr is read through a 64 KiB limit.
  - A check's words lose that server's env and header values first, then go through `internal/secrets`' text mask.
  - Values of fewer than 4 characters aren't taken out of those words.
  - A persistent server isn't checked. Freehand would start a background process outside the check's process group.
  - Nushi never logs a server's config, its values or Freehand's words.
- **Not covered:**
  - Freehand 0.1.3's `freehand mcp add` and `remove` read the list before they take the lock. One run in a terminal while Nushi writes can drop Nushi's change.
  - Freehand's own next write sets `config.json`'s mode to the umask's, and replaces a linked `config.json` with a plain file.
  - A check's server runs as you, as a chat's would, with what its command does.
- **See:** [ADR 0163](../adr/0163-freehands-mcp-servers-in-its-config.md), [`internal/freehandmcp`](../../internal/freehandmcp/), [facts](../facts/freehand.md).

### Codex's MCP servers

Codex's `config.toml` holds secrets in clear too, masked the same way, and so may a project's `.codex/config.toml`. Nushi changes your servers and a project's through Codex's own config writer, run on a copy standing for your `config.toml`, and swaps the result in only when Codex reads it back as meant, so the Mac's app can add a server Codex runs as you, or one everyone on a repository runs.

- **Reads:** `$CODEX_HOME/config.toml` and a folder's `.codex/config.toml` files, through `codex app-server`'s `config/read`, which parses them and runs nothing.
- **Reads:** the real `config.toml` as bytes, a regular file of at most 64 MiB, a link followed; a project's through `jsonsettings.ReadIn`, a link followed only while it stays inside the project's root.
- **Writes:** `$CODEX_HOME/config.toml`, through `jsonsettings.EditText`, keeping its mode; a missing one is made 0600.
- **Writes:** a project's `.codex/config.toml`, through `jsonsettings.EditTextIn` held in the project's root (an `os.Root`: no link out of it followed, even one swapped in meanwhile), a new file beside it renamed over it, keeping its mode; a missing one is made 0644 in a new 0755 `.codex` folder. An add goes in the root's file (the nearest folder with a `.git` holding a `HEAD`, a `.git` file, or a marker your `project_root_markers` names; else the folder itself); any other change in the file that has the server, one of those from the root down to the folder.
- **Writes:** per change, a throwaway temporary folder (0700) holding a copy of the file as Codex's home's `config.toml`, and an empty folder, removed after.
- **Writes:** in a copy of your `config.toml`'s home, a link to each regular file inside `$CODEX_HOME` that it names, as Codex's own `config/read` resolves it (an instructions file), so the copy loads as the file does. Never a link to a folder, `config.toml` or a file outside `$CODEX_HOME`.
- **Writes:** in a project's copy's home, `config.toml` alone: nothing else of the project's, since a file it named would land where Codex keeps its own (`hooks.json`, a `.toml`, `rules/`). Beside that home, a one-line instructions file of Nushi's own, which `-c model_instructions_file` names, so Codex never reads the one the project's file names.
- **Runs:** the chats' native `codex app-server`, with their environment and `CODEX_HOME` set, in an empty temporary folder, for each list and check, and on Codex's own home for a change.
- **Runs:** on a change's copy, the same app-server with a minimal environment, an allowlist: `PATH`, `LANG`, `LC_*`, the launcher's `CODEX_PATH` and `CODEX_MANAGED_*`, `TMPDIR` its temp folder, `CODEX_HOME` the copy's home, `HOME` that temp folder for a project's file (yours for your own, as Codex expands `~` in your path keys against it), and on Windows `SystemRoot`, `SystemDrive`, `windir`, `ComSpec`, `PATHEXT`, `TEMP` and `TMP`. No key, token, proxy setting or SSH agent. A `codex` that is mise's shim isn't run on a copy: `mise which codex`, with the chats' environment in an empty folder, says the program it stands for, and that runs, so the variables mise's own config sets (`[env]`, which may hold keys) don't reach the copy. It runs with `-c features.plugins=false`, the three `otel` exporters `"none"`, `-c analytics.enabled=false`, `-c model_provider="openai"`, `-c mcp_oauth_credentials_store="file"`, and `sqlite_home` and `log_dir` inside the copy's home: the copied file is read as the app-server's own config, and run on Codex 0.172.0 a project's file there could run a provider's auth command and `[otel]`'s headers helper, post telemetry, run git against a marketplace URL and put Codex's databases anywhere. A `-c` layer is never written.
- **Runs:** Check is Codex's thread-less `mcpServerStatus/list`, which starts every enabled server of yours and the managed ones. Opening the page runs it.
- **Runs:** `codex mcp login -- NAME` and `codex mcp logout -- NAME` for Log in and Log out, in an empty temporary folder; for a project's server, in the folder, and only when Codex's `config/read` lists the project's file as loaded (your `config.toml` trusts the folder). In a folder it doesn't trust, refused before anything runs.
- **Sends:** the server list to the Mac's app or a paired device, masked.
- **Limits:**
  - No server's value goes on a command line: values reach Codex over its stdin.
  - Codex's writer runs on the copy. Codex reads the result back, and it must be the file as before with exactly this change, else nothing is written.
  - A file whose every line ends in CRLF is written with CRLF line ends when Codex reads that text back as the same change, else as Codex's writer wrote it.
  - An edit Codex's writer would break is made again on a fresh copy as a remove and an add, then checked the same way.
  - The real file is replaced only if it still holds the bytes the copy was made from, under the lock every agent-file write of Nushi's takes.
  - Nushi's own Codex changes run one at a time, at most 20 s each, to the end once begun.
  - A project's file is run as a copy only when every top-level key it holds (a dotted key or an inline table by its first part) is one of the servers or the settings Codex reads only when a chat runs (`codexmcp`'s `copyKeys`); any other key (`notify`, `otel`, `model_providers`, `marketplaces`, `hooks`, `features`, one a later Codex adds) refuses the change before Codex runs on the copy, naming the file and the key, and so does a file Nushi can't read as TOML. An allowlist, so an unknown key fails safe.
  - A project's change is refused, naming the file, when the name is in two of the project's files, when the file isn't one of the folder's own from the project's root down, when the `.codex` folder is Codex's own home, when an add or an edit merged with another layer's server of its name (yours) would mix a command with a URL's keys, which Codex can't read in a trusted folder, and when Codex can't read the copy as your file (a partial server entry).
  - A copy's app-server keeps its state and logs in the copy's home whatever the copied file says.
  - Adding a server named `nushi`, editing one or turning it off is refused: merged into Nushi's own tools server, it would stop or change every Codex chat. Removing it, or turning it on, is allowed.
  - A name must be Codex's: letters, digits and `-_:@/.`, not starting with `-`.
  - Refused before writing: SSE, both or neither of a command and a URL, a key of the other kind, an env or header name that is empty or holds `=`, a line end in a header, NUL anywhere.
  - Each app-server is bound to its process group, killed after it exits or 2 s after its stdin closes.
  - An error quoting Codex's words reaches the log in fixed words only.
  - Codex's words on its config have each double-quoted value masked (a key of the wrong type is quoted whole), and name the file changed, not the copy.
  - Login and logout get the server's name alone, after `--`. Their stdin is a pipe never written.
  - The check reads no folder's config and isn't gated by the trust card. A project's servers aren't checked.
  - A check waits as long as Codex gives its slowest enabled server to start, at least 30 s, plus 15 s, at most 5 min.
  - A sign-in waits 5 min 10 s at most, a sign-out 1 min.
  - A check's words lose that server's env, header, helper, client secret and token values of 4 characters or more, then go through the text mask.
- **Not covered:**
  - A check's server runs as you, as a chat's would.
  - Sign-in tokens are kept by Codex, in the Keychain or `$CODEX_HOME/.credentials.json`. Nushi neither reads nor removes them.
  - Codex or another tool writing `config.toml` between Nushi's last read and its replace can lose that write; the same holds for a project's file.
  - A project's file is usually committed: a token typed into a project's server goes to everyone on the repository. The page says so where env and header values are typed.
  - A later Codex that acts as it starts on a key the allowlist lets through (an `[mcp_servers]` entry's `command` or `http_headers_helper`, which Codex 0.172.0 never started for config alone) would act on a copy, with no secret in its environment.
  - Your own file's keys reach your file's copy: the overrides turn off only what was seen acting at start, and the app-server on Codex's own home runs your config as any Codex start does.
  - An edit saved as a remove and an add moves that server to the end of the servers and drops the comment line above it.
  - A daemon killed during a change leaves its temporary copy of `config.toml` (0700 folder) until a change 15 minutes or more later removes it.
- **See:** [ADR 0171](../adr/0171-codexs-mcp-servers-through-its-own-writer.md), [`internal/codexmcp`](../../internal/codexmcp/), [facts](../facts/codex.md).

### Claude: adding, removing and signing in

Nushi runs Claude's own MCP commands, so the Mac's app can add a server Claude runs as you, as a prompt could.

- **Runs:** `claude mcp add-json/remove/login/logout`.
- **Limits:**
  - A new server's config goes to `add-json` on its stdin, not as an argument. So a token in it never shows in the process list.
  - Names are checked and passed after `--`.
  - `login` runs under `/usr/bin/script`, given the path Go's lookup found.
  - So a relative `PATH` entry such as `node_modules/.bin` never runs a folder's own `claude`.
  - On Linux, util-linux's `script -c` takes the command as a shell's line.
  - There each word is single-quoted and run by `/bin/sh`, with `SHELL` set to it.
  - So a name can't split or expand into another command.
  - `add-json`, `remove` and `logout`: a failure's message is what claude printed, its first 64 KiB, marked with … when cut (`capped.Head`).
  - `login`: a failure's message is the last line claude printed.
- **See:** [ADR 0021](../adr/0021-claude-config-is-the-mcp-source.md), [`internal/claudemcp`](../../internal/claudemcp/).

### PiG: signing in and out

Sign-in opens the browser and stores a token. Only the Mac's app can start it.

- **Runs:** Log in runs `pig mcp login --timeout 300 -- <name>` in the folder.
- **Runs:** Logout runs `pig mcp logout -- <name>`.
- **Limits:**
  - No terminal is used. PiG opens the browser with `open` and listens on a local port.
  - PiG keeps the token in its `mcp-auth.json`. Nushi never reads it.
  - Only the Mac's app can start it, as for Claude's.
- **See:** [`internal/pigmcp`](../../internal/pigmcp/).

### Claude: the on/off switch

The switch changes which servers Claude starts in a folder. It writes as little as it can, and lets Claude write its own `~/.claude.json`.

- **Writes:** only the two MCP lists of the project's `.claude/settings.local.json`, atomically, keeping its mode.
- **Writes:** it may add that file to `.git/info/exclude`.
- **Runs:** a user or local server's switch runs `claude -p --bare` in the folder, with two control requests on stdin. The name goes as JSON.
- **Limits:**
  - For a user or local server, Claude writes `~/.claude.json` itself.
  - `--bare` runs none of the folder's hooks, helpers or servers.
  - `.claude/settings.local.json` refuses any link on the way to it.
  - That sets it apart from other `jsonsettings.EditIn` writes, which follow a link that stays in the folder.
- **See:** [ADR 0021](../adr/0021-claude-config-is-the-mcp-source.md), [`internal/claudemcp`](../../internal/claudemcp/).

### PiG: writing server config

Nushi writes PiG's server files, so the Mac's app can add a server PiG runs as you. A project server reaches everyone who trusts that repository in PiG.

- **Writes:** PiG's `mcp.json` in its agent folder, or a folder's own `.pig/mcp.json`.
- **Writes:** only on the user's action in Settings, one key of `mcpServers` at a time, through `internal/jsonsettings`.
- **Limits:**
  - Your file is written through a link, as PiG follows one.
  - The project's file is written only inside the folder, through an `os.Root`.
  - So a repository's `.pig` that is a link can't lead the write elsewhere.
  - A link on the way to `.pig/mcp.json` is followed as the system follows it. That covers the file, or a folder such as `.pig`.
  - Its folders are resolved for real before its target is joined, so Nushi writes the file PiG would.
  - A link that stays in the folder is followed: its target is replaced with the target's mode, and the link kept.
  - A link that leads out or to nothing is refused in plain words.
  - No folder is made for a link.
  - These link rules hold for every `jsonsettings.EditIn` write.
  - The exception is Claude's `.claude/settings.local.json`: it still refuses any link on the way to it.
  - A change that leaves the servers as they were writes nothing: no file, no folder, no added key.
  - Nushi never writes PiG's `trust.json`. It only reads it, to mark a project's servers PiG won't load.
- **See:** [ADR 0021](../adr/0021-claude-config-is-the-mcp-source.md), [ADR 0078](../adr/0078-pi-and-pig-share-a-bridge.md), [`internal/pigmcp`](../../internal/pigmcp/), [`internal/jsonsettings`](../../internal/jsonsettings/).

### PiG: the on/off switch

The switch writes `enabled` in the file that has the server. A switch on one of your servers needs no trust and touches no repository.

- **Writes:** for a project server, `enabled` in the project's file.
- **Writes:** for one of yours, `enabled` in your own `mcp.json`. That turns it on or off everywhere, as PiG's own flag means.
- **Limits:**
  - Nushi writes no override entries. It reads them.
  - Where a trusted folder's file overrides one of yours, its switch is refused with why: "Set by this folder's .pig/mcp.json".
- **See:** [`internal/pigmcp`](../../internal/pigmcp/).

### Settings writes

`internal/jsonsettings` writes every agent's settings Nushi changes: Claude's, Ante's, Pi's, PiG's and Freehand's JSON, MCP's too, Codex's TOML, omp's YAML and opencode's JSONC; and Nushi's own settings file (`User/settings.json`, JSON with comments, through `EditCommented`). It changes only what it must, and refuses a file it can't write safely.

- **Writes:** only the changed keys' values, or the one changed list's entries, into the file's text. Every other byte is kept.
- **Writes:** atomically, keeping the file's mode.
- **Writes:** nothing when the text would not change.
- **Limits:**
  - The decoded result is checked. Otherwise the write is refused, naming the file, and the file is left as it was.
  - A file that doesn't read in its format is refused.
  - A file without its owner's write bit, through a link or not, is refused as `<file> is read-only: Nushi leaves it as it is`. PiG fails there too.
  - A link to nothing is refused in plain words.
  - A loop of links is refused in plain words.
  - A folder Nushi can't write in is refused in plain words.
  - That folder refusal is because Nushi writes the new file beside the old one, where PiG writes in place.
  - These refusals hold for every format, through one path: `jsonsettings.EditText`, which `Edit` and `EditCommented` use too.
  - Codex's MCP changes are Codex's own text, made by its writer on a copy, swapped in through `EditText` (yours) or `EditTextIn` (a project's, held in its root as `EditIn` is) only over the bytes the copy was made from ([Codex's MCP servers](#codexs-mcp-servers)).
  - An agent's JSON file with a comment or a trailing comma is refused (`Edit`): an agent that writes strict JSON might not read one back. Only Nushi's own settings file is read with them (`EditCommented`).
- **See:** [`internal/jsonsettings`](../../internal/jsonsettings/).

## Skills and plugins

### Skill and plugin text

Skills' and plugins' text is its authors'. A plugin's text is a third party's. It could carry hidden characters, links or instructions.

- **Limits:**
  - Shown as plain text, with control and bidi characters dropped.
  - Never shown as Markdown or links.
  - Never sent to an agent.
  - Skill folders whose names have control or invisible characters are skipped.
  - No agent runs to list skills.
- **See:** [ADR 0051](../adr/0051-the-skills-manager.md), [`internal/skillfile`](../../internal/skillfile/).

### Paths the app sends for Delete and Link

The app sends a path for Delete and Link. Each call checks the path itself, whatever the app sends.

- **Limits:**
  - A path must be a skill Nushi listed, right in a listed root.
  - The list says of each skill whether its path is one file: `one_file`.
  - It says whether Delete would refuse it: `no_trash`.
  - It says whether Link for the listing's agent would refuse it: `no_link`.
  - Those flags come from the checks the calls themselves refuse by: `skillfile.CanTrash` in each reader's own places, opencode's `Refuse`, Claude's `CanLink`.
  - So the app offers neither action there, and reads nothing from a path's shape.
  - The calls still check on their own.
  - A project's linked roots are never listed.
- **See:** [ADR 0051](../adr/0051-the-skills-manager.md), [`internal/skillfile`](../../internal/skillfile/), [`internal/opencodeskills`](../../internal/opencodeskills/), [`internal/claudeskills`](../../internal/claudeskills/).

### Deleting and opening a skill

Delete moves a skill folder to the Trash. It only acts on a real skill folder in a skills root, so it can't trash something else.

- **Runs:** `/usr/bin/trash`. On Linux, `gio trash` from `PATH`; without it, Delete is refused naming gio.
- **Runs:** Open uses `open -t`: as text, whatever the file is.
- **Limits:**
  - The folder must sit right in your skills folder, or in a project's `.claude/skills`.
  - A project's `.claude/skills` must not be a link, nor its `.claude`.
  - The folder must hold a `SKILL.md`.
  - A shared skill goes to the Trash only when it and every link to it can. Nothing is moved before that is known.
  - A skill folder that is a link is listed as one, and Delete moves the link.
- **See:** [ADR 0051](../adr/0051-the-skills-manager.md), [`internal/skillfile`](../../internal/skillfile/).

### Link for Claude

Link makes a shared skill some agent lists visible to Claude. It writes a link into `.claude/skills`, so it must not replace anything or write through a linked `.claude`.

- **Writes:** a relative symlink in `.claude/skills`.
- **Limits:**
  - Never through a linked `.claude`.
  - Nothing is replaced.
  - Only to a shared skill some agent lists.
- **See:** [ADR 0052](../adr/0052-skills-for-every-agent-and-the-shared-folder.md), [`internal/claudeskills`](../../internal/claudeskills/).

### Project folders

An agent could swap a folder for a link between Nushi's check and its act. Project writes go through an `os.Root`, so that can't lead outside.

- **Limits:**
  - A project's skill is trashed, linked and its settings written through an `os.Root` of its repository.
  - Claude's skills and MCP servers run no git in the folder.
  - The repository's top and the project are read from its files, as the trust card does: `skillfile.Top`, `git.TrustRoot`.
  - `git.TrustRoot`'s one `git config --file` only reads the main checkout's config file.
- **See:** [`internal/skillfile`](../../internal/skillfile/), [`internal/git/checkout.go`](../../internal/git/checkout.go).

### Claude's skill and plugin settings

Nushi changes Claude's skill and plugin switches and runs `claude plugin`. Each write is one key.

- **Runs:** `claude plugin`, only in Claude's config folder. Ids are checked and passed after `--`.
- **Limits:** a failure's message is claude's own: its JSON message, else its stderr's first 64 KiB, marked with … when cut.
- **Writes:** one key each: `skillOverrides`, `disableBundledSkills`, `enabledPlugins`.
- **Writes:** in your `settings.json`, or the project's local settings.
- **Limits:**
  - In your `settings.json`, a link is followed.
  - In the project's local settings, links are refused.
  - The file is replaced at once, with every other byte kept, by `jsonsettings`.
- **See:** [ADR 0051](../adr/0051-the-skills-manager.md), [`internal/claudeskills`](../../internal/claudeskills/), [`internal/jsonsettings`](../../internal/jsonsettings/).

### Other agents' skill switches

Other agents' settings are written only on a switch, one list each. A write that can't keep the rest of the file is refused.

- **Writes:** one list per agent:

  | Agent | List | File |
  |---|---|---|
  | Codex | `[[skills.config]]` path entries | `config.toml` |
  | Pi | `skills` | yours, or the folder's `.pi/settings.json` |
  | PiG | `skills` | yours, or the folder's `.pig/settings.json` |
  | Ante | `exclude_skills` | its settings |
  | omp | `disabledExtensions` | its config |
  | opencode | `policies`: one `skill.use` deny entry | your global `opencode.json`, or an `opencode.jsonc` there without one |

- **Limits:**
  - Links to yours are followed.
  - Pi and PiG: in a project's file, a link on the way (a linked `.pi` or `.pig`) is followed while it stays in the folder, as for PiG's `mcp.json` ([PiG: writing server config](#pig-writing-server-config)). One that leads out or to nothing is refused.
  - Every file is written through [Settings writes](#settings-writes): a file you locked or a link to nothing is refused, and nothing is written when the switch is as asked already.
  - A switch is refused, with the list's reason, when the agent's list says it has none (`no_switch`), such as while a file it reads doesn't read.
  - Codex: written as text. The decoded result is checked to be the original with only that change.
  - Pi and PiG: in the folder's file, entries are relative: `-skills/<folder>`.
  - Pi and PiG: every other byte is kept, else refused.
  - omp: written only in a file yaml.v3 writes back unchanged.
  - opencode: the entry names the skill's id. It is put into or cut out of the file's text.
  - opencode: every other byte and every comment is kept.
  - opencode: the decoded result is checked to be the original with only that change.
  - opencode: otherwise refused, naming the file and the entry to add by hand.
  - opencode: a file that doesn't read is never written.
- **See:** [ADR 0052](../adr/0052-skills-for-every-agent-and-the-shared-folder.md), [`internal/codexskills`](../../internal/codexskills/), [`internal/piskills`](../../internal/piskills/), [`internal/anteskills`](../../internal/anteskills/), [`internal/ompskills`](../../internal/ompskills/), [`internal/opencodeskills`](../../internal/opencodeskills/).

### New settings files

A settings file of yours that Nushi makes is private to you. One that exists keeps its mode.

- **Writes:** these files, when Nushi makes them:

  ```
  Claude's, Ante's, Pi's or PiG's settings.json
  Codex's config.toml
  omp's config.yml
  opencode's opencode.json
  ```

- **Limits:**
  - A new file is 0600, in a 0700 folder if that's new too (`atomicfile.Rewrite`).
  - A file that exists keeps its mode.
  - A project's local settings stay 0644, as git would make them.
- **See:** [`internal/atomicfile`](../../internal/atomicfile/).

### opencode's skill places

Nushi reads opencode's skill places as opencode reads them, so the list matches what opencode loads.

- **Reads:** these places, from the folder up to `/`, and yours:

  ```
  .opencode/skills
  .agents/skills
  .claude/skills
  ```

- **Reads:** its switch only from the policies of your global `opencode.json` and `opencode.jsonc`.
- **Limits:**
  - Groups of skills are read six folders deep.
  - Links inside a place are followed, but not a linked group in a project's place.
  - At most 2000 folders a place.
  - A place that itself holds a `SKILL.md` is one skill to opencode. It is listed as that file, never as a folder.
  - That holds also when it is found a second way: through a linked group of yours that leads to the folder it is in.
  - So Delete and Link refuse it.
  - And the place, with every skill in it, can't go to the Trash.
- **See:** [ADR 0052](../adr/0052-skills-for-every-agent-and-the-shared-folder.md), [`internal/opencodeskills`](../../internal/opencodeskills/).

### Antigravity's skill places

Nushi reads agy's skill places for the list and writes no setting of agy's: it has no switch for one skill.

- **Reads:** a project's places, from the folder up to the repository's root, and yours:

  ```
  .agents/skills
  .agent/skills
  _agents/skills
  _agent/skills
  ~/.gemini/config/skills
  ~/.gemini/antigravity-cli/skills
  ~/.gemini/skills
  ~/.gemini/antigravity/skills
  ~/.gemini/antigravity-cli/builtin/skills
  ```

- **Writes:** Delete moves one of its skill folders to the Trash, on the same checks as for the other agents: one of yours or a project's, `.agents/skills` as a shared skill.
- **Limits:** never a built-in, which agy puts back.
- **See:** [`internal/antigravityskills`](../../internal/antigravityskills/).
