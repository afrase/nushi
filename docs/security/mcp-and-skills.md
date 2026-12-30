# MCP servers, skills and plugins

[Security notes](../security.md)

## MCP servers

### This repository's gopls server

When you work on Nushi, agents that read the repository's `.mcp.json` can start gopls as you. Some agents, including [Ante](#antes-mcp-servers), start project servers without asking first.

- **Reads:** Go source, module files and dependencies for the workspace.
- **Runs:** `mise exec -- gopls mcp` over standard input and output, without a listening port. Mise can download and build missing tools. gopls can run Go commands to load packages.
- **Sends:** Tool results can include source code and local paths. The agent can send them to its model. Go can fetch modules and vulnerability data from the configured services.
- **See:** [Go tools with mise](../development.md#go-tools-with-mise).

### A chat’s tool list

The daemon serves the tools granted to a chat over its local socket. Each tool supplies its own JSON input schema.

- **Limits:** If the list cannot be encoded, `/tools/list` returns HTTP 500 without including the schema or the encoder error.
- **See:** [ADR 0043](../adr/0043-an-mcp-server-of-nushis-own-for-a-chats-tools.md), `internal/api/tools.go`.

### Masking secrets in MCP config

Agent configs can store secrets in plain text.

- **Reads:** Claude's config, Ante's `$ANTE_HOME/settings.json`, PiG's agent `mcp.json` and project `.pig/mcp.json`, and Freehand's `$FREEHAND_HOME/config.json`. Codex supplies `$CODEX_HOME/config.toml` and project `.codex/config.toml` through `config/read`.
- **Sends:** The daemon masks the server list before sending it to the desktop app or a paired device.
- **Limits:** All agents share the same rules. The daemon masks environment and header values (including all Authorization schemes), secret flag values and sensitive URL parts.
  - It hides passwords in `-u` or `--user` user:password pairs and passwords attached to `-p`. It masks `internal/secrets` token patterns anywhere in commands, arguments or URLs.
  - For PiG OAuth, it hides `clientSecret` and applies URL rules to `callbackUrl` and `authServerMetadataUrl`.
  - It hides Claude's entire `headersHelper`, Codex's `http_headers_helper`, OAuth `client_secret` and any `bearer_token` in the file.
  - A value of the wrong kind, such as `env` as a list or `args` as one text, is hidden whole, because a key can be anywhere in it.
  - Edit restores a masked value only to the same server. An added or edited server that still has `••••` in a value is refused, so the dots never replace a key.
- **Not covered:** Unrecognized secrets remain visible. In arguments, `secrets.NotSecret` exempts names that indicate only token counts, tokenizers or key paths, such as `--max-tokens`, `--token-limit` and `TOKENIZER`.
- **See:** [ADR 0021](../adr/0021-claude-config-is-the-mcp-source.md), [ADR 0058](../adr/0058-antes-mcp-servers-in-its-settings.md), [`internal/secrets`](../../internal/secrets/), [`internal/pigmcp`](../../internal/pigmcp/).

### Masking check results and sign-in errors

- **Sends:** For all agents, the daemon masks check results, failure details (including PiG server stderr), check errors and sign-in or sign-out errors.
- **Limits:** The daemon scans the original text for secret JSON fields, token patterns and values the log hides.
  - The log rule covers `NAME=value`, `NAME: value` and `"key": "value"`, even `keyPath=` and `max_tokens:`. Python's exact `KeyError: 'NAME'` shows only the name.
  - It masks all matches together, then checks each word on each line as a command argument. The app gets nothing the log mask hides.
  - Where a check or sign-in error specifies fixed log text, the log keeps that text and omits the agent's output.
- **Not covered:** These rules can miss tokens across lines, bare base64 and JSON inside a JSON string such as `{\"password\": \"…\"}`.
  - The JSON parser sees one string and the name rule misses the escaped key.
- **See:** [`internal/secrets`](../../internal/secrets/).

### Who may change MCP servers

- **Limits:** Only the desktop app can add, edit, remove or switch servers and sign in or out (`macOnly`).
  - This applies to Claude, Codex, Ante, PiG, Freehand and Deshi. These changes can configure programs that run as you. Sign-in can open the desktop browser.
  - The phone has no MCP page. Paired devices can list and check servers.
  - The form rejects only empty names and names starting with `-`. Before any command or write, `target` in `features/mcp` checks the agent's naming rules.
  - The daemon rejects changes to read-only scopes and names the file. Older daemons treat Codex project servers this way. The app disables the corresponding ⋯ actions.
- **See:** [`internal/api/api.go`](../../internal/api/api.go) (`macOnly`), [`internal/api/mcp.go`](../../internal/api/mcp.go), [`internal/features/mcp`](../../internal/features/mcp/).

### Claude: the health check

- **Runs:** `claude mcp list` in the folder without `--bare` to include plugin and claude.ai servers. This can start programs from the folder.
- **Limits:** Claude's trust check must find nothing untrusted. Otherwise, including on check failure, the list explains why servers remain unchecked. This applies even to paired phones and folders that passed another agent's check.
  - While Claude runs as the enabled assistant, its own home bypasses this check.
  - Nushi owns that folder and the chat already runs its contents. This includes `~/.nushi/assistant` and the old link in the data folder. See [The assistant](assistant.md#mcp-servers).
- **See:** [ADR 0021](../adr/0021-claude-config-is-the-mcp-source.md), [`internal/claudemcp`](../../internal/claudemcp/), [`internal/api/mcp_home.go`](../../internal/api/mcp_home.go).

### PiG: the health check

- **Runs:** Opening the page runs `pig mcp list --json` for up to two minutes with the same `pig` and environment as chats.
- **Writes:** When listing an HTTP server, PiG may create `<agent dir>/mcp-auth.json` (`{}`, 0600).
- **Limits:** Nushi reads `trust.json`. The trust card has no PiG entries.
  - In a trusted folder the check loads the project file and starts every enabled server a chat could start there. It loads no extensions.
  - Otherwise Nushi runs the check in an empty temporary folder and removes it afterward.
  - No PiG version reads or starts anything from the requested folder in that case. Settings names one folder. A paired device can name any folder.
  - PiG keeps about 3 KB of server stderr in `error`. Nushi masks it and caps stdout and stderr at 4 MB each.
  - On overflow it shows “pig printed more than 4 MB” without partial output.
- **See:** [ADR 0078](../adr/0078-pi-and-pig-share-a-bridge.md), [`internal/pigmcp`](../../internal/pigmcp/).

### Ante's MCP servers

Ante 0.4.1 loads project servers without a trust check or prompt. A repository change can run programs as anyone who opens it with Ante.

- **Reads:** `$ANTE_HOME/settings.json`, the nearest `.ante/settings.json` outside Ante's own folders and the nearest `.mcp.json`. Each must be a regular JSON file of at most 64 MiB.
- **Writes:** Only `mcp_servers` in your settings, atomically under Ante's flock, with the same mode.
  - For projects, Nushi changes `mcp_servers` in the nearest `.ante/settings.json` or `mcpServers` in the shared Claude `.mcp.json` that contains the server.
  - `jsonsettings.EditIn` confines links to the containing folder and preserves the mode and all other bytes.
  - New project settings use 0644 in a new 0755 `.ante` under the page's folder.
  - Nushi refuses additions before 0.4.1 (no project support) or if that folder belongs to Ante's own settings. The form warns that project environment and header values usually go into version control.
- **Runs:** Check runs `ante serve` in an empty temporary folder without a trust card. It starts every server in your settings and skips project servers.
  - In `$ANTE_HOME`, Nushi probes `ante <group> login --help` to choose `ante auth login` or `ante mcp login --force` on Ante 0.2.15.
  - Login runs as you under `/usr/bin/script`. The Logout API checks support before `ante auth logout`.
- **Limits:** The command also handles providers. Nushi checks the name against your `mcp_servers` and passes it after `--`. It explains why project login fails. Ante requires the project folder for that login.
  - Ante opens the browser, listens on a local port and stores the token in its own files. Nushi never reads those files.
- **See:** [ADR 0058](../adr/0058-antes-mcp-servers-in-its-settings.md), [`internal/antemcp`](../../internal/antemcp/).

### Freehand's MCP servers

- **Reads:** `$FREEHAND_HOME/config.json`, following links to a regular file of at most 64 MiB.
- **Writes:** Like `freehand mcp add`, Nushi updates `mcp_servers`. It waits up to 5 s for Freehand's exclusive flock on `$FREEHAND_HOME/config.lock`, then rereads the file.
  - [Settings writes](#settings-writes) preserve the mode and every other key and server byte for byte in an atomic update.
  - Nushi creates missing `$FREEHAND_HOME` (0700), `config.lock` (0644, like Freehand) and `config.json` (0600). Environment and header values go only into the file. Commands receive no server values.
- **Runs:** Opening the page runs `freehand mcp tools NAME --json --timeout 15` for up to four servers at once.
  - Each check starts the command or posts to the URL. A command runs as you with the same privileges as in a chat.
  - Checks use the chat's `freehand` and environment without `FREEHAND_SESSION`, with `FREEHAND_HOME` pointing to the folder Nushi reads. They need no trust card because they run in an empty temporary folder that Nushi removes afterward.
- **Limits:** Each process group gets 45 s per server. Nushi kills remaining processes when `freehand` exits. It skips persistent servers because Freehand would start them outside the group.
  - Nushi discards stdout and reads up to 64 KiB of stderr.
  - Before the `internal/secrets` text mask, it strips server environment and header values of at least 4 characters. It never logs config, values or Freehand output.
  - Nushi names the file and leaves it alone on invalid JSON or a non-object `mcp_servers`.
  - Names must start with a letter or digit and contain only letters, digits, `.`, `-` or `_`. Adds require a new name. Edits and removals require an existing one.
  - Nushi rejects SSE, keys for the wrong transport, empty environment or header names, `=` in names, line breaks in headers and NUL anywhere.
- **Not covered:** Freehand 0.1.3 `freehand mcp add` and `remove` read before locking. Concurrent terminal commands can overwrite Nushi's changes.
  - Freehand's next write uses the umask for permissions and replaces a linked `config.json` with a regular file.
- **See:** [ADR 0163](../adr/0163-freehands-mcp-servers-in-its-config.md), [`internal/freehandmcp`](../../internal/freehandmcp/), [facts](../facts/freehand.md).

### Codex's MCP servers

Project settings can affect everyone who uses the repository. The form warns that committing environment or header values can expose tokens.

- **Reads:** The native chat `codex app-server` parses `$CODEX_HOME/config.toml` and project `.codex/config.toml` through `config/read` without starting MCP servers.
  - Lists, checks and the initial change lookup use the chat environment with `CODEX_HOME` set and an empty temporary working folder.
  - Nushi also reads the original bytes. It follows links to regular files up to 64 MiB. For projects, `jsonsettings.ReadIn` confines links to the project root.
- **Writes:** Nushi uses `jsonsettings.EditText` for your file (0600 if new). Project writes use `jsonsettings.EditTextIn` under an `os.Root`. Even a link swap cannot redirect the write outside the root.
  - A sibling file replaces the original and keeps its mode. New project files use 0644 in a new 0755 `.codex`.
  - Additions go to the root file. Nushi uses the nearest folder with a `.git` containing `HEAD`, a `.git` file or a marker in `project_root_markers`.
  - Otherwise it uses the current folder. Other changes go to the file that defines the server between root and current folder.
  - Each change gets a temporary 0700 folder with an empty working folder and a temporary Codex home containing a copy of `config.toml`. Nushi removes them afterward.
  - For your copy, Nushi links regular files that `config/read` resolves inside `$CODEX_HOME`, such as instructions. It excludes folders, `config.toml` and outside files.
  - A project copy contains only `config.toml`. Other project files could occupy Codex paths such as `hooks.json`, a `.toml` file or `rules/`.
  - Nushi points `-c model_instructions_file` at its own one-line file beside the temporary home to bypass project instructions.
- **Runs:** On the copy, the same app-server gets only `PATH`, `LANG`, `LC_*`, the launcher's `CODEX_PATH` and `CODEX_MANAGED_*`, temporary `TMPDIR` and `CODEX_HOME`, and `HOME`.
  - Project copies use a temporary home. Your copy keeps your home for `~` expansion. Windows also gets `SystemRoot`, `SystemDrive`, `windir`, `ComSpec`, `PATHEXT`, `TEMP` and `TMP`.
  - The copy inherits no keys, tokens, proxy settings or SSH agent.
  - For a mise shim, Nushi runs `mise which codex` in an empty folder with the chat environment. It starts the resolved `codex` directly to exclude secrets from mise's `[env]`.
  - Codex 0.172.0 can treat a project copy as its own config and run provider auth commands or an `[otel]` headers helper at startup.
  - It can send telemetry, run git against a marketplace URL or relocate databases.
  - Nushi sets `-c features.plugins=false`, all three `otel` exporters to `"none"`, `-c analytics.enabled=false`, `-c model_provider="openai"` and `-c mcp_oauth_credentials_store="file"`. It keeps `sqlite_home` and `log_dir` inside the copy's home. Codex never saves the `-c` layer.
  - Opening the page runs `mcpServerStatus/list` without a thread. It starts your enabled servers and managed servers as you. It skips folder config and project servers, so no trust card applies.
  - Log in and Log out run `codex mcp login -- NAME` and `codex mcp logout -- NAME` in an empty temporary folder.
  - For project servers they run in the project folder only if `config/read` shows that Codex trusts it through your `config.toml` and loads the file. Otherwise Nushi refuses before login or logout.
- **Sends:** The masked list goes to the desktop app or a paired device. Server values reach Codex only on stdin. Login and logout get only the name after `--` and an empty input pipe.
- **Limits:** Nushi serializes changes and finishes each once it starts, within 20 s. Codex writes the copy and reads it back.
  - Only the requested change may differ. If an edit breaks the config, Nushi retries on a fresh copy as removal and addition with the same checks.
  - For all-CRLF files Nushi restores CRLF if Codex reads back the same change. Otherwise it keeps Codex's output.
  - Under Nushi's shared agent-file write lock, replacement requires the original bytes to match the source of the copy.
  - Before running a project copy, `codexmcp` checks all top-level keys against `copyKeys` (servers and chat-only settings). For dotted keys and inline tables it checks the first part.
  - Invalid TOML or any other key blocks the change. Errors identify the file and offending key, including `notify`, `otel`, `model_providers`, `marketplaces`, `hooks`, `features` or future keys.
  - Nushi names the file and refuses duplicate names across project files or paths outside the root-to-folder chain. It rejects a `.codex` that doubles as Codex home and incomplete entries Codex cannot load separately.
  - It also rejects adds or edits that would mix command and URL keys across layers and break trusted folders.
  - To protect the tools server in every Codex chat, Nushi allows only removal or enabling for `nushi`. Names allow letters, digits and `-_:@/.`, with no initial `-`.
  - A server needs exactly one command or URL. Nushi rejects SSE, mismatched transport keys, empty environment or header names, `=` in names, line breaks in headers and NUL anywhere.
  - Nushi kills each app-server process group on exit or 2 s after stdin closes.
  - Checks allow the slowest enabled startup timeout (at least 30 s) plus 15 s, up to 5 min. Login gets 5 min 10 s and logout 1 min.
  - Logs use fixed text for Codex errors. Config errors name the original file and mask double-quoted values, including the whole key for type errors.
  - Before text masking, checks strip environment, header, helper, client secret and token values of at least 4 characters.
- **Not covered:** Codex stores tokens in Keychain or `$CODEX_HOME/.credentials.json`. Nushi neither reads nor removes them. Another writer can lose a change between Nushi's last read and replacement of either file.
  - A future Codex could act on allowed keys at startup even with a clean environment. Codex 0.172.0 never ran `[mcp_servers]` entries' `command` or `http_headers_helper` for config alone.
  - Your own copy keeps all keys. Overrides cover only observed startup behavior. The real home still runs your usual config.
  - Removal and addition move the entry to the end and drop the preceding comment line. If the daemon dies, the copy remains in its 0700 folder until another change at least 15 minutes later.
- **See:** [ADR 0171](../adr/0171-codexs-mcp-servers-through-its-own-writer.md), [`internal/codexmcp`](../../internal/codexmcp/), [facts](../facts/codex.md).

### Deshi's MCP servers

Deshi's library reads, changes, checks and signs in to servers inside the daemon. Chats call every tool without asking.

- **Reads:** `$DESHI_HOME/mcp.json` or `~/.deshi/mcp.json`, up to 1 MiB, and the project's `.mcp.json`, up to 256 KiB.
- **Writes:** Only on a Settings action, the library changes one entry in the file that defines the server. Other entries and keys stay.
  - `.mcp.json` is shared with everyone on the repository. A new one goes in the repository root. Links can't lead a write outside it.
  - Switches change only your own `mcp.json`, even for a project server.
  - `mcp-tools.json` and `mcp.salt` in the same folder keep each reached server's tools, without its keys.
- **Runs:** Opening the page starts or contacts each enabled server, up to eight at once, and ends them afterward. They run as you with the login environment.
  - In a chat, a lookup can start a server and request its list of tools without running any tool. The model initially gets only the server name for a configured server.
  - Your programs run in an empty temporary folder, a project's in the folder of its `.mcp.json`. An untrusted project's aren't started ([Deshi's trust](trust.md#deshi)).
  - A sign-in opens the server's page with Mac `open` or Linux `xdg-open`. The address must be `http` or `https` and goes as one argument, never through a shell.
- **Sends:** Requests to a server's address carry its headers and sign-in token. Entries can take values from your environment with `${NAME}`.
  - A tool can mark arguments with `x-mcp-header`. With MCP `2026-07-28`, Deshi also sends those values to that server in `Mcp-Param-*` HTTP headers.
  - Signing in registers with the server's authorization service and listens on a local port for up to five minutes.
- **Limits:** The end of the app's request ends a check or sign-in. A check ends after three minutes at most, a sign-in after six and a sign-out after one.
  - Deshi refuses redirects for HTTP tool calls. If the reply stream breaks, it can request the rest with `Last-Event-ID` without repeating the call.
  - Sign-ins go in the Mac login keychain or Linux Secret Service under `deshi`. If it refuses, the sign-in lasts until the daemon stops and the page says so.
  - Changing a server's address or removing it deletes its sign-in. A sign-in belongs to a name and an address, so other projects with the same server lose it too. It stays when your own file still has the server, or when you remove yours and the trusted project on the page has it.
  - The daemon masks all config values and check results, as [for every agent](#masking-secrets-in-mcp-config). Edits put back hidden values only if nothing else changed.
  - The log gets fixed text for sign-in errors, without the server's words.
  - Configured values of 16 bytes or more are removed from a server's instructions and tool descriptions, and defaults that contain any configured value are dropped. Shorter values stay there, as do names, enums and the results of calls that worked.
  - While `.mcp.json` or your own `mcp.json` can't be read, open chats call none of the project's servers, since you may have turned one off.
  - The name `nushi`, in any spelling with separators or capitals, belongs to Nushi's own tools.
- **Not covered:** A server you add runs with your rights. Plain `http` addresses get headers without encryption.
- **See:** [ADR 0173](../adr/0173-an-agent-in-the-daemons-own-process.md), [`internal/deshimcp`](../../internal/deshimcp/), [`internal/browser`](../../internal/browser/), [facts](../facts/deshi.md).

### Claude: adding, removing and signing in

- **Runs:** `claude mcp add-json/remove/login/logout`. Servers can run as you.
- **Limits:** `add-json` takes config on stdin to keep tokens out of process listings. Nushi checks names and passes them after `--`.
  - `login` runs under `/usr/bin/script` with the path Go found. A relative `PATH` entry such as `node_modules/.bin` cannot select the folder's `claude`.
  - Linux util-linux `script -c` takes a shell command. Nushi single-quotes each word and sets `SHELL` to `/bin/sh` so names cannot split or expand into commands.
  - For `add-json`, `remove` and `logout` failures, `capped.Head` keeps the first 64 KiB and marks truncation with …. For `login` failures Nushi shows the last line.
- **See:** [ADR 0021](../adr/0021-claude-config-is-the-mcp-source.md), [`internal/claudemcp`](../../internal/claudemcp/).

### PiG: signing in and out

- **Runs:** The desktop app can request `pig mcp login --timeout 300 -- <name>` in the folder or `pig mcp logout -- <name>`.
- **Limits:** PiG needs no terminal. It starts the browser through `open`, listens on a local port and stores tokens in `mcp-auth.json`. Nushi never reads them.
- **See:** [`internal/pigmcp`](../../internal/pigmcp/).

### Claude: the on/off switch

- **Writes:** For project servers Nushi atomically updates only the two MCP lists in `.claude/settings.local.json` and keeps the mode.
  - It may add that file to `.git/info/exclude`. Unlike other `jsonsettings.EditIn` writes, this one rejects every link along the path.
- **Runs:** For user or local servers Nushi runs `claude -p --bare` in the folder with two control requests on stdin and the name as JSON.
  - Claude updates `~/.claude.json` itself. `--bare` skips folder hooks, helpers and servers.
- **See:** [ADR 0021](../adr/0021-claude-config-is-the-mcp-source.md), [`internal/claudemcp`](../../internal/claudemcp/).

### PiG: writing server config

A project server can run as anyone who trusts the repository in PiG.

- **Writes:** Only on a Settings action, `internal/jsonsettings` changes one `mcpServers` key in the agent's `mcp.json` or the project's `.pig/mcp.json`. If servers stay the same, Nushi creates no file, folder or key.
- **Limits:** Nushi follows links in your file as PiG does. For projects, `os.Root` confines writes to the folder.
  - `jsonsettings.EditIn` follows system link resolution for files and folders such as `.pig`. It resolves directories before joining targets, replaces an internal target with the same mode and preserves the link.
  - Nushi explains refusals for broken or escaping links and creates no folders for them. Claude's `.claude/settings.local.json` rejects even internal links.
  - Nushi only reads `trust.json` to flag project servers PiG skips.
- **See:** [ADR 0021](../adr/0021-claude-config-is-the-mcp-source.md), [ADR 0078](../adr/0078-pi-and-pig-share-a-bridge.md), [`internal/pigmcp`](../../internal/pigmcp/), [`internal/jsonsettings`](../../internal/jsonsettings/).

### PiG: the on/off switch

- **Writes:** The switch changes `enabled` in the file that defines the server. Project changes stay in the project. Changes to your `mcp.json` apply everywhere without trust or repository writes.
- **Limits:** Nushi reads overrides but never writes them. When a trusted project overrides your server, the switch explains “Set by this folder's .pig/mcp.json”.
- **See:** [`internal/pigmcp`](../../internal/pigmcp/).

### Settings writes

`internal/jsonsettings` handles agent settings and MCP changes across Claude, Ante, Pi, PiG and Freehand JSON, Codex TOML, omp YAML and opencode JSONC. It also handles Nushi's `User/settings.json`.

- **Writes:** Nushi replaces files atomically, keeps their mode and skips unchanged text. Direct edits preserve every byte outside the affected values or list entries.
- **Limits:** `jsonsettings.EditText`, also behind `Edit` and `EditCommented`, checks the decoded result. Errors name the file and leave it intact.
  - Nushi rejects invalid formats, broken links, link loops and unwritable folders. Unlike PiG's in-place writes, replacement needs space beside the file.
  - Without the owner write bit, even through a link, Nushi reports `<file> is read-only: Nushi leaves it as it is`. PiG also fails there.
  - Strict agent JSON (`Edit`) rejects comments and trailing commas because agents may fail to reread them. `EditCommented` allows them in Nushi's settings.
  - [Codex's MCP servers](#codexs-mcp-servers) use Codex's own output from a copy. `EditText` for your file and `EditTextIn` for a project (under its root like `EditIn`) require the original bytes to match.
- **See:** [`internal/jsonsettings`](../../internal/jsonsettings/).

## Skills and plugins

### Skill and plugin text

Third-party descriptions can contain hidden characters, links or instructions.

- **Limits:** Nushi shows plain text, strips control and bidi characters and renders no Markdown or links.
  - It skips skill folders with control or invisible characters in their names. Deshi's are listed with the characters removed. Listing starts no agent and sends no descriptions to one.
- **See:** [ADR 0051](../adr/0051-the-skills-manager.md), [`internal/skillfile`](../../internal/skillfile/).

### Paths the app sends for Delete and Link

- **Limits:** Each call checks that the path points to a listed skill directly inside a listed root. Nushi excludes linked project roots. It lists [Deshi's](#deshis-skills) without a Delete.
  - `one_file` identifies a single file. `no_trash` and `no_link` tell the app when to hide Delete or Link for that agent. The app never infers permissions from path names.
  - The flags and calls use the same checks for each reader's roots, including `skillfile.CanTrash`, opencode's `Refuse` and Claude's `CanLink`.
- **See:** [ADR 0051](../adr/0051-the-skills-manager.md), [`internal/skillfile`](../../internal/skillfile/), [`internal/opencodeskills`](../../internal/opencodeskills/), [`internal/claudeskills`](../../internal/claudeskills/).

### Deleting and opening a skill

- **Runs:** Delete moves the skill to the Trash with `/usr/bin/trash` on Mac or `gio trash` from `PATH` on Linux.
  - If Linux lacks gio, Nushi names the missing program and refuses. On Mac, Open uses `open -t` for any file type.
- **Limits:** The folder must contain `SKILL.md` and sit directly in your skills folder or a project's `.claude/skills`. Neither the project's `.claude` nor its skills folder can be a link.
  - For a shared skill, Nushi checks the skill and every link before moving anything. For a skill folder that appears as a link, Delete moves the link.
- **See:** [ADR 0051](../adr/0051-the-skills-manager.md), [`internal/skillfile`](../../internal/skillfile/).

### Link for Claude

- **Writes:** Link creates a relative symlink in `.claude/skills` so Claude can see a shared skill.
- **Limits:** An agent must list the shared skill. Nushi never replaces an entry or writes through a linked `.claude`.
- **See:** [ADR 0052](../adr/0052-skills-for-every-agent-and-the-shared-folder.md), [`internal/claudeskills`](../../internal/claudeskills/).

### Project folders

- **Limits:** Project skill deletion, linking and settings writes use the repository's `os.Root`. A folder swap after a check cannot redirect the operation outside the repository.
  - Claude skill and MCP operations run no git in the folder.
  - Like the trust card, `skillfile.Top` and `git.TrustRoot` find repository and project roots from files. The only `git config --file` call reads the main checkout's config.
- **See:** [`internal/skillfile`](../../internal/skillfile/), [`internal/git/checkout.go`](../../internal/git/checkout.go).

### Claude's skill and plugin settings

- **Runs:** Nushi runs `claude plugin` only in Claude's config folder and passes checked IDs after `--`. On failure it shows Claude's JSON message or the first 64 KiB of stderr with … for truncation.
- **Writes:** Each switch changes one key (`skillOverrides`, `disableBundledSkills` or `enabledPlugins`) in your `settings.json` or the project's local settings.
- **Limits:** `jsonsettings` follows links for your file and rejects them for local settings. It replaces the file atomically and keeps all other bytes.
- **See:** [ADR 0051](../adr/0051-the-skills-manager.md), [`internal/claudeskills`](../../internal/claudeskills/), [`internal/jsonsettings`](../../internal/jsonsettings/).

### Other agents' skill switches

- **Writes:** Each switch changes one list.

  | Agent | List | File |
  |---|---|---|
  | Codex | `[[skills.config]]` path entries | `config.toml` |
  | Pi | `skills` | Your settings or the folder's `.pi/settings.json` |
  | PiG | `skills` | Your settings or the folder's `.pig/settings.json` |
  | Ante | `exclude_skills` | Ante settings |
  | omp | `disabledExtensions` | omp config |
  | Deshi | `skills`, by name | `$DESHI_HOME/skills.json` or `~/.deshi/skills.json` |
  | opencode | One `skill.use` deny entry in `policies` | Global `opencode.json` or, if absent, `opencode.jsonc` |

- **Limits:** [Settings writes](#settings-writes) follow links to your files, reject locked files and broken links, and skip unchanged switches. If `no_switch` applies, Nushi gives the reason from the list, such as an unreadable file.
  - Pi and PiG write relative project entries (`-skills/<folder>`) only if every other byte stays intact. Links through `.pi` or `.pig` must resolve inside the folder, as for [PiG's `mcp.json`](#pig-writing-server-config).
  - Codex and opencode edits change text directly. Nushi checks that only the requested change affects the decoded result.
  - opencode adds or removes the entry by skill ID, preserving all other bytes and comments.
  - Nushi never writes unreadable files. If it cannot edit safely, it names the file and entry to add by hand.
  - omp requires yaml.v3 to reproduce the file unchanged before editing.
  - Deshi's library writes its own file with mode 0600 under `skills.lock` and keeps other fields. It leaves an unreadable file alone. Deshi then uses no skills.
- **See:** [ADR 0052](../adr/0052-skills-for-every-agent-and-the-shared-folder.md), [`internal/codexskills`](../../internal/codexskills/), [`internal/piskills`](../../internal/piskills/), [`internal/anteskills`](../../internal/anteskills/), [`internal/ompskills`](../../internal/ompskills/), [`internal/opencodeskills`](../../internal/opencodeskills/), [`internal/deshiskills`](../../internal/deshiskills/).

### New settings files

- **Writes:** Nushi creates these personal settings files as needed.

  ```
  Claude's, Ante's, Pi's or PiG's settings.json
  Codex's config.toml
  omp's config.yml
  opencode's opencode.json
  ```

- **Limits:** `atomicfile.Rewrite` uses 0600 for new files and 0700 for new folders. Existing files keep their mode. Local project settings use 0644 as in git.
- **See:** [`internal/atomicfile`](../../internal/atomicfile/).

### Deshi's skills

Deshi's library finds skills inside the daemon and tells the model about them. A repository's skill can contain misleading instructions.

- **Reads:** Deshi checks `.agents/skills` from the chat's folder up to the repository root, then `~/.agents/skills`. Outside a repository, only the chat's folder and your home count.
  - If a worktree's root lacks that folder, the library reads the main checkout's.
- **Sends:** The model's server gets each skill's name, description and folder without a question. `/name` in a message sends the skill's text.
- **Runs:** Nothing in a skill runs by itself. The model may run what it says, without a prompt.
- **Limits:** The library reads up to 1 MB per `SKILL.md` and 2,000 entries per folder. The list takes at most 16 KB, a skill's text at most 32 KB.
  - A project's folder can be a link that leads outside the repository. The file must be a regular one named `SKILL.md`, so a link can't pass off another file as a skill.
  - The `/` menu leaves out names with control or invisible characters.
  - Delete covers only shared skills. It refuses one that a project reaches through a linked folder, and in a worktree one of the main checkout, unless another agent lists it at its own place. Only the page of an agent that lists such a skill shows it.
- **Not covered:** No [trust card](trust.md#deshi) shows a project's skills.
- **See:** [ADR 0173](../adr/0173-an-agent-in-the-daemons-own-process.md), [`internal/deshiskills`](../../internal/deshiskills/), [`internal/deshi/skills_unix.go`](../../internal/deshi/skills_unix.go), [facts](../facts/deshi.md#skills-read-seen).

### opencode's skill places

- **Reads:** Nushi searches your skill folders and these paths from the current folder up to `/`.

  ```
  .opencode/skills
  .agents/skills
  .claude/skills
  ```

  - Only policies in your global `opencode.json` and `opencode.jsonc` determine the switch.
- **Limits:** Nushi scans groups six folders deep, up to 2000 folders per root. It follows internal links except linked groups in project roots.
  - opencode treats a root with its own `SKILL.md` as one skill.
  - Nushi lists the file even if a linked group of yours also reaches that folder. Delete and Link reject it, protecting the root and all its skills.
- **See:** [ADR 0052](../adr/0052-skills-for-every-agent-and-the-shared-folder.md), [`internal/opencodeskills`](../../internal/opencodeskills/).

### Antigravity's skill places

- **Reads:** Nushi searches project paths from the current folder to the repository root and checks your personal paths.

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

- **Writes:** Delete moves a personal or project skill folder to the Trash after the usual checks. Nushi treats `.agents/skills` as shared.
- **Limits:** Nushi leaves built-ins alone because agy restores them. It writes no agy settings because agy has no individual skill switch.
- **See:** [`internal/antigravityskills`](../../internal/antigravityskills/).
