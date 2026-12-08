# Freehand facts

What Nushi depends on, from reading `microsoft/FreeHand`'s source at 0.1.3 (`main`, read 2026-12-08: `src/freehand/acp.py`, `session.py`, `cli.py`, `control.py`, `mcp.py`, `runtime/auth.py`, `docs/acp.md`, `docs/config.md`, `docs/security.md`, `tests/test_acp.py`). Not run live against a model or real CLI here: everything below is **read** from source.

## Agent facts (Freehand 0.1.3)

**Start and version (read)**
- `freehand --version` prints `freehand 0.1.3` and exits 0 (`cli.py`).
- `freehand acp` speaks ACP v1 as newline-delimited JSON-RPC on stdio (`acp.py`).
- Nushi asks for `0.1.3` (`freehand.Min`), the version that added `freehand acp`.
- Home folder: `$FREEHAND_HOME`, else `~/.freehand`. `config.json`, `auth.json`, `skills/` and `sessions/` live there.

**initialize (read)**
- `protocolVersion` 1, `agentInfo` `{"name": "freehand", "version": "0.1.3"}`, `agentCapabilities`: `loadSession: true`, `promptCapabilities: {image: true, embeddedContext: true}`, `mcpCapabilities: {http: true, sse: false}`, `authMethods: []`.
- No `sessionCapabilities` (no `session/list`, `fork`, `close`, `delete`, or `resume`) and no `configOptions`, `modes` or `models` from `freehand acp` itself. Nushi runs Freehand through a thin wrapper (`nushid freehand-acp`) that proxies `freehand acp`, lists models with `freehand models` (or the active connection's saved `models` in `config.json`), exposes `model` and `reasoning_effort` config options, and updates `$FREEHAND_HOME/sessions/<id>/config.json` before reloading the session in `freehand acp` (suppressing the duplicate replay updates; if a future Freehand returns native `configOptions`, the wrapper passes them through unchanged).
- The format of `freehand models`' output was not recorded. The wrapper (`parseModelsOutput`) takes one model per line, `<slug>` or `<slug>  (<display name>)` (two spaces), and skips a line whose slug holds a space, a control character or a parenthesis, so a heading or a warning there isn't offered as a model.
- Sign-in is in a terminal: `freehand login`. Nushi does not read `auth.json`.

**Sessions (read)**
- `session/new` requires an absolute `cwd` and creates a session under `$FREEHAND_HOME/sessions/<id>/`.
- `session/load` replays saved user messages, assistant thoughts, text, images and tool calls before answering, and checks that `cwd` matches the saved session's directory.
- Errors on `session/load`: an unknown session id returns `-32602` (`InvalidParams`) `"Session not found."`, not `-32002` (`freehand.Harness.Gone` checks for `-32602` with `"session not found"`). A mismatched `cwd` returns `-32602` `"cwd does not match the saved session directory."`. A session already open in another Freehand process returns `-32000` `"Session is running in another Freehand process."`.
- In a terminal, `freehand --resume <id>` resumes a session.

**Turns and tool calls (read)**
- Freehand has a single `bash` tool, with **no sandbox and no permission prompts**: every command runs as the user without asking.
- Streams `agent_thought_chunk`, `agent_message_chunk`, and `tool_call` / `tool_call_update` updates; supports prompt images and embedded context.
- `session/cancel` cancels an active turn and stops running commands.

**Stopping (read)**
- Closing stdin (EOF) or sending SIGTERM cancels any active turn, cleans up running commands and exits 0, so Nushi's default stdin-close stop suffices.

**A client's MCP servers (read; Nushi hands Freehand none)**
- `freehand acp` accepts stdio and Streamable HTTP `mcpServers` on `session/new` and `session/load`, but does not expose them as native tools: it makes them reachable only via `freehand mcp tools` / `freehand mcp call` invoked through its `bash` tool, with no permission prompts and no structured MCP tool call names.
- So what ADR 0068 needs (the harness asks, the card names the file) cannot hold, and `ClientMCP` is off: a Freehand chat gets none of Nushi's tools.

**Your MCP servers (read from source at 0.1.3, not run)**

Read at `main` 67dfee3 (2026-12-07, `__version__` 0.1.3), whose MCP parts (`mcp.py`, `cli.py`'s `cmd_mcp`, `parse` and `mcp` subparsers) match the `v0.1.3` tag's apart from the `FREEHAND_SESSION` branch of `list`, `tools` and `call` and ACP's `_literal` values; the tag has no `freehand acp` at all (no `acp.py`, `acp_mcp.py` or `cmd_acp`): `src/freehand/mcp.py`, `cli.py` (`cmd_mcp`, `parse`, the `mcp` subparsers in `main`), `session.py` (`read_settings`, `save_setting`, `_settings_lock`, `_atomic_write_json`, `context_block`), `acp.py` (`open`), `acp_mcp.py` (`validate`, `servers`), `server.py` (`/api/mcp`), `docs/usage.md`'s MCP servers, `docs/config.md`, `docs/security.md`, `tests/test_mcp.py`. The Freehand CLI was not run here.

- **Where:** `mcp_servers` in `$FREEHAND_HOME/config.json` (else `~/.freehand/config.json`), an object by name. Nothing else adds servers: no project config, no session file. The only other servers are an ACP client's `mcpServers`, which live only as long as that ACP session (`acp_mcp.py`) and must not share a name with one of yours (`validate`: "must not shadow global servers").
- **A process server** as `freehand mcp add` writes it: `{"command": "npx", "args": ["-y", "pkg"]}`, plus `"env": {NAME: VALUE}` only when `--env` was given and `"persistent": true` only with `--persistent`. `"args"` is always written, `[]` when there are none.
- **An HTTP server** (Streamable HTTP: a POST a message, answered as JSON or an event stream; no legacy SSE): `{"url": "https://…"}`, plus `"headers": {NAME: VALUE}` only when `--header` was given.
- **Other keys Freehand reads:** `"cwd"` (a process server's working folder; none means the folder `freehand mcp` runs in), and two of its own for ACP servers, `"_literal"` and `"_acp_socket"`. `freehand mcp add` never writes `cwd`. Nothing else is read: no `type`, `transport`, `enabled` or `timeout`.
- **Which entries count** (`mcp.servers`): an object with a non-empty `command` or `url`; anything else is skipped silently by sessions, `list`, `tools` and `call` (but `remove` still takes it). With both, `url` wins. `args` and `env` values are turned into text with `str()`.
- **`${NAME}` expansion** (`mcp.expand`): in `env` and `headers` values only, never in `command`, `args` or `url`; `NAME` matches `[A-Za-z_][A-Za-z0-9_]*`; an unset variable becomes empty. It is read at each call from the environment of the process running `freehand mcp` (in a chat, its `bash` tool's), so a token need not be in the file. `"_literal": true` turns it off.
- **No off switch.** A server is in use or removed. No `enabled` key.
- **No sign-in.** No OAuth or browser flow for HTTP servers; only static headers. A refused request is an `McpError` "the server answered HTTP 401: <first 500 characters of the body>".

**`freehand mcp` commands (read; `cli.py` `cmd_mcp`)**

| Command | Prints | Exit |
| --- | --- | --- |
| `freehand mcp` or `freehand mcp list` | stdout, a line per counted server: `NAME  <url, or command and args joined by spaces>`, plus ` (persistent)`; with none, a sentence saying how to add one | 0 |
| `freehand mcp add NAME -- COMMAND [ARGS...]` with `--env NAME=VALUE` (repeatable) and `--persistent` | stdout: `Added NAME: <command and args>` and a line saying new sessions are told and `freehand mcp tools NAME` checks it | 0 |
| `freehand mcp add NAME --url URL` with `--header NAME=VALUE` (repeatable) | the same, with the URL | 0 |
| `freehand mcp remove NAME` | stdout `Removed NAME.`; stderr `No MCP server is called 'NAME'.` | 0; 1 when missing |
| `freehand mcp tools NAME [TOOL] [--json] [--timeout S]` | below | 0, 1 or 2 |
| `freehand mcp call NAME TOOL ['<JSON>' or -] [--timeout S]` | the tool's text; a bad JSON argument is refused | 0; 1 on the tool's `isError` or a server error; 2 on bad JSON |

- **`add` refuses, exit 2, on stderr:** a pair without `=` (`'X' is not NAME=VALUE.`), a name not matching `[A-Za-z0-9][A-Za-z0-9_.-]*` (no length cap; ACP's own names cap at 128), and neither or both of `--url` and a command. Argparse's own errors also exit 2.
- **`add` with a name that exists replaces it silently**, whole: it writes `{**raw, NAME: spec}`. Nothing checks for duplicates. Keys `add` can't write (`cwd`, by hand) are lost.
- **`add` drops quietly** what doesn't fit the kind: `--header` on a command server, `--env` and `--persistent` on a URL one.
- **Pairs** are split at the first `=`, so a pair's name can't hold `=` and its value can. Names are not checked further (empty is taken). A header's name and value are only checked when a request is sent.
- **`--`:** `parse()` takes everything after the first `--` as the command when `mcp` comes before it, a workaround for argparse before Python 3.12 (Freehand needs 3.10 or newer). So options go before `--`, and the server's own `--` and `-x` arguments pass through. A value that starts with `-` must be given as `--env=NAME=VALUE`, `--header=…` or `--url=…`, or argparse reads it as an option.
- **No machine-readable list:** `list` is human text, ambiguous for arguments with spaces, and can't say `env`, `headers` or `cwd`. It prints the URL and arguments, which may hold a secret, and not env or header values. Inside a Freehand session (`FREEHAND_SESSION` set) `list`, `tools` and `call` also see that ACP session's servers. Reading `config.json` is the stable way.
- **A broken `config.json`** (not JSON, not an object, unreadable, a bad `compaction` key) makes every command but `freehand web` print why on stderr and exit 2 (`main`, `SettingsError`), so `add` and `remove` can't run until it's fixed.
- On Windows (not WSL) every command but `--help` and `--version` prints that Freehand needs WSL2 and exits 2.

**`freehand mcp tools NAME` as a check (read)**
- It starts the server (or POSTs to its URL), sends `initialize` and `notifications/initialized`, then `tools/list` (up to 50 pages), and stops a process server: stdin closed, 3 s, then killed (its own pid only). It needs no model or sign-in.
- `--json` prints every tool's object (with `inputSchema`) as one JSON array, `indent=1`, on stdout, `[]` for none; exit 0. Without `--json`: a line per tool, `NAME  <first line of its description, 160 characters>`, or `NAME offers no tools.`.
- A server that fails: stderr `NAME: <why>`, exit 1. The words include the full command line when it can't start (`could not start \`cmd args\` (…)`), and up to the last 2000 characters of the server's stderr, or 500 of an HTTP error body, so they may hold a secret.
- A name that isn't a counted server: stderr `No MCP server is called 'NAME'; there are: …`, exit 2.
- `--timeout` (default 120 s) bounds each wait for a message (a process server) or each HTTP request, not the whole run; starting a persistent server's background process waits at most `min(15, timeout)` seconds more. Freehand's own browser settings check with 30 s.
- A process server starts in the folder `freehand mcp tools` runs in, unless the entry has `cwd`.

**`--persistent` (read; `mcp.py` `PersistentClient`, `serve_daemon`)**
- Only for process servers on a system with Unix sockets. The first `tools` or `call` starts `python -m freehand mcp _daemon NAME` in a session of its own (`start_new_session`, so a process-group kill of the caller doesn't reach it), with no stdin or output.
- It keeps the server running behind a Unix socket, `$FREEHAND_HOME/mcp/<name, 20 characters>-<12 hex of a hash of command, args, cwd and expanded env>.sock` (folder 0700, socket 0600), or `/tmp/fh-mcp-<uid>-<hash>.sock` when that path is longer than 96 bytes.
- It quits after 300 s without a connection. `remove` doesn't stop it, and no command does (its socket's `stop` has no CLI); changing the server's command, args, cwd or env makes a new socket, and the old one idles out.
- `list` shows ` (persistent)`; the browser's own Add form can't set it.

**How Freehand writes `config.json` (read; `session.py`)**
- `save_setting("mcp_servers", …)`: under an exclusive `flock` on `$FREEHAND_HOME/config.lock` (none where `fcntl` is missing), it reads the file again, sets the key, copies the top-level connection keys into `connections[active_connection].config` (`sync_connection`), and writes.
- The write is atomic: `.config.json.<pid>.<6 hex>.tmp` beside it, then `os.replace`. JSON with `indent=1`, `ensure_ascii=False` and a final newline. The new file's mode is the umask's, not the old file's, and a `config.json` that is a link is replaced by a plain file.
- `cmd_mcp` reads `mcp_servers` before taking the lock, so two `add`s or `remove`s at once can lose one of them; other keys aren't lost. Freehand's browser settings (`server.py` `/api/mcp`) write the same way and also add and remove servers.

**When a session sees a change (read)**
- A new session's first message lists your servers' names and how to reach them from `bash` (`context_block`, `mcp.note`); names only, no tools.
- Over ACP the names are taken at `session/new` and `session/load`; a loaded session that already has turns gets the current list in front of its next prompt ("MCP connections have been refreshed…"). So a Nushi Reload, which loads the session again, hands it the change.
- Each `freehand mcp tools` or `call` reads `config.json` again, so a running session reaches a changed server's new command at its next call, and a removed one fails, though it isn't told of an added one.

**Trust and what a folder brings (read; `internal/freehand/trust.go`)**
- Freehand has no project configuration: a repository cannot set options, register hooks, or add MCP servers, and git commands run with `core.fsmonitor=false`.
- `AGENTS.md`/`CLAUDE.md` and project skills load only when the project is marked `"trusted"` under `projects` in `$FREEHAND_HOME/config.json`. The project key is `git rev-parse --show-toplevel` for the resolved `cwd` (matching `skillfile.Top(resolved)`), or the resolved `cwd` outside git.
- Starting over `freehand acp` never auto-trusts a folder: trust is granted by running `freehand` in a terminal in that folder.
- Because an untrusted folder runs no code on open, `freehand.Trust` shows no trust card.

**Skills (read; `internal/freehandskills`)**
- Where, highest precedence first:
  1. `<cwd>/.freehand/skills` (`project`, trusted only)
  2. `<cwd>/.agents/skills` (`shared`, trusted only)
  3. `<repo-root>/.freehand/skills` (`project`, trusted only, when `cwd` is inside a git repo and differs from root)
  4. `<repo-root>/.agents/skills` (`shared`, trusted only, same)
  5. `$FREEHAND_HOME/skills` (`user`, always)
- Intermediate directories between `repo-root` and `cwd` are not searched, and `~/.agents/skills` is not read.
- Format: `<root>/<dir>/SKILL.md`, with optional YAML front matter (description is not required). `disable-model-invocation: true` keeps the skill out of model auto-invocation (`user-invocable-only`).
- Project and shared skills in an untrusted folder are shown as `"untrusted"`.
- Freehand has no setting to switch an individual skill off (`NoSwitch`), so Nushi refuses `SetSkillOn`.
