# Freehand facts

What Nushi depends on, from reading `microsoft/FreeHand`'s source at 0.1.3 (`main`, read 2026-12-08: `src/freehand/acp.py`, `session.py`, `cli.py`, `control.py`, `mcp.py`, `runtime/auth.py`, `docs/acp.md`, `docs/config.md`, `docs/security.md`, `tests/test_acp.py`). Not run live against a real model here: everything below is **read** from source, but for a client's MCP servers, **seen** on 2026-12-08 with a fake model (that section says how), for the MCP commands marked **Run**, which were run against the real CLI, and for what else is marked **run**: tried on 2026-12-08 against a build of `main` at 67dfee3 on a loopback fake model, in a throwaway `HOME` and `FREEHAND_HOME`.

## Agent facts (Freehand 0.1.3)

**Start and version (run)**
- `freehand --version` prints `freehand 0.1.3` and exits 0 (`cli.py`).
- `freehand acp` speaks ACP v1 as newline-delimited JSON-RPC on stdio (`acp.py`).
- Only `main` has `freehand acp` so far (seen at commit 67dfee3, 2026-12-07). Freehand's install script (`install.sh`: `uv tool install git+https://github.com/microsoft/FreeHand`) and that `uv tool install` itself install `main`. `pip install freehand-ai` and `uv tool install freehand-ai` install the PyPI release 0.1.3 (the only 0.1.3 there on 2026-12-08), which has no `freehand acp`: it takes `acp` for a session's first message, says "The interactive session needs a terminal; use `freehand -p "<task>"` for scripts." on stderr and exits 2. Both say `freehand 0.1.3`.
- `freehand update` (read) upgrades with the tool that installed it: `uv tool upgrade freehand-ai` or `pipx upgrade freehand-ai`, which stay on PyPI, and only a plain pip install is reinstalled from `main`. So it is no way from the PyPI release to `freehand acp`; the install script is.
- So the version can't tell them apart, and Nushi asks `freehand acp --help` when it finds the agents (`freehand.Lacks`): a build with it prints `usage: freehand acp [-h]`, the PyPI release its own `usage: freehand [-h] …`. Both exit 0 in about 0.05 s and write nothing to `FREEHAND_HOME`. Without it, Settings › Agents says the Freehand needs `freehand acp` and to reinstall it with the install script, and a new chat goes there instead of starting.
- `freehand.Min` was `0.1.3`, the version both say, until 0.1.6 (below): PyPI's releases have `freehand acp` since 0.1.4.
- Home folder: `$FREEHAND_HOME`, else `~/.freehand`. `config.json`, `auth.json`, `skills/` and `sessions/` live there.

**initialize (read)**
- `protocolVersion` 1, `agentInfo` `{"name": "freehand", "version": "0.1.3"}`, `agentCapabilities`: `loadSession: true`, `promptCapabilities: {image: true, embeddedContext: true}`, `mcpCapabilities: {http: true, sse: false}`, `authMethods: []`.
- No `sessionCapabilities` (no `session/list`, `fork`, `close`, `delete`, or `resume`) and no `configOptions`, `modes` or `models` from `freehand acp` itself. Nushi runs Freehand through a thin wrapper (`nushid freehand-acp`) that proxies `freehand acp`, adds `session/fork` (a copy of the session's folder, below in Moving a session), lists models with `freehand models` (or the active connection's saved `models` in `config.json`), exposes `model` and `reasoning_effort` config options, and updates `$FREEHAND_HOME/sessions/<id>/config.json` before reloading the session in `freehand acp` (suppressing the duplicate replay updates; if a future Freehand returns native `configOptions`, the wrapper passes them through unchanged).
- The format of `freehand models`' output was not recorded. The wrapper (`parseModelsOutput`) takes one model per line, `<slug>` or `<slug>  (<display name>)` (two spaces), and skips a line whose slug holds a space, a control character or a parenthesis, so a heading or a warning there isn't offered as a model.
- Sign-in is in a terminal: `freehand login`. Nushi does not read `auth.json`.

**Sessions (read)**
- `session/new` requires an absolute `cwd` and creates a session under `$FREEHAND_HOME/sessions/<id>/`.
- `session/load` replays saved user messages, assistant thoughts, text, images and tool calls before answering, and checks that `cwd` matches the saved session's directory.
- Errors on `session/load`: an unknown session id returns `-32602` (`InvalidParams`) `"Session not found."`, not `-32002` (`freehand.Harness.Gone` checks for `-32602` with `"session not found"`). A mismatched `cwd` returns `-32602` `"cwd does not match the saved session directory."`. A session another process is running a turn in (a terminal's `freehand --resume … -p`) returns `-32000` `"Session is running in another Freehand process."`; one another `freehand acp` has open, idle or mid-turn, returns `-32602` `"Invalid session or MCP configuration."` (its `acp.lock`; run on 0.1.5 and 0.1.6, 2026-12-21).
- In a terminal, `freehand --resume <id>` resumes a session.

**Loading a long chat fails (run; [microsoft/FreeHand#341](https://github.com/microsoft/FreeHand/issues/341), fixed on Freehand's main by [#346](https://github.com/microsoft/FreeHand/pull/346) on 2026-12-08, in no release yet: 0.1.3 still has it)**
- The fix (read, not run): `Stdio.send` waits for room in the queue of 128, and only the writer decides a client has stopped reading, after 5 seconds a message. A Freehand installed from its main since then loads a long chat; what follows describes 0.1.3 and earlier.
- `session/load` of a chat whose replay is longer than about 128 updates gets no answer: `freehand acp` exits 0 and writes nothing to stderr. A turn of 45 commands (136 updates) failed every time, one of 30 (91 updates) loaded.
- Why (read, `src/freehand/acp.py` at 67dfee3): the replay (`Conversation.replay`, called from `Server.open`, line 349) puts every update on the output queue of 128 (`Stdio`, line 369) faster than its writer thread drains it. On a full queue `send` (lines 375 to 381) stops all output, and `run` leaves its loop (line 420) and returns 0 (line 444). How fast the client reads makes no difference: with the queue unbounded the same load answers.
- It fails the same in a fresh `freehand acp` (reopening the chat) and in the one that has the chat open (the bridge's reload after a model or effort pick).
- The chat itself is fine: `freehand --resume <id>` in a terminal opens it (run, as does `freehand --resume <id> -p <task>`).
- Reproduction, with a session made by any model whose turn ran about 50 commands (the id is made up):

  ```sh
  printf '%s\n' \
    '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":1}}' \
    '{"jsonrpc":"2.0","id":2,"method":"session/load","params":{"sessionId":"20261208-101500-c0ffee","cwd":"/path/to/project","mcpServers":[]}}' \
    | freehand acp; echo "exit $?"
  ```

  It prints the answer to `initialize` and a few `session/update`s, never an answer to id 2, then `exit 0`.
- What the bridge does about it: when `freehand acp` quits during a load, the load's error says that Freehand quit while loading the chat, how it ended and its stderr line; quitting with 0 and saying nothing, it adds that a long chat can fail to load and still resumes with `freehand --resume`. After a pick, the old `config.json` goes back and the bridge ends with that line, which the chat shows as why its agent quit.

**Turns and tool calls (read)**
- Freehand has a single `bash` tool, with **no sandbox and no permission prompts**: every command runs as the user without asking.
- Streams `agent_thought_chunk`, `agent_message_chunk`, and `tool_call` / `tool_call_update` updates; supports prompt images and embedded context.
- `session/cancel` cancels an active turn and stops running commands.

**A model request tried again (read, freehand 0.1.5's installed `acp.py`, `control.py` and `export.py`, 2026-12-15)**
- On its events `retry` and `transport_fallback` (a model call tried again after an error, or moved to another transport), `freehand acp` sends one `agent_message_chunk` whose text is exactly `"\n\n[Retrying the model request; partial output may repeat.]\n\n"`, with no `messageId`: ACP chunks can't be taken back, so the restarted response streams again after what streamed of the cut one.
- The journal keeps no trace of it: no retry entry, and the `assistant` entry is the finished reply only, so `session/load` replays the answer alone, without the cut start or the line.
- Nushi reads that chunk, whole and only from Freehand (`freehand.Harness.Notice`), as a quiet "Retried" mark in the transcript, the retries of one reply one "Retried 3 times" where the first was; what streamed before each stays as a message of its own. After a restart the mark comes back from Nushi's copy of the transcript; without a copy the replay shows the answer alone.

**Stopping (read)**
- Closing stdin (EOF) or sending SIGTERM cancels any active turn, cleans up running commands and exits 0, so Nushi's default stdin-close stop suffices.

**A client's MCP servers (seen: `main` at 67dfee3 in a throwaway venv, `HOME` and `FREEHAND_HOME`, its model a fake on loopback, through a dev daemon of Nushi's; Nushi hands Freehand its tools)**
- `freehand acp` takes stdio and Streamable HTTP `mcpServers` on `session/new` and `session/load`. It makes no model tool of them: the first message names the servers and says to reach them from `bash` with `freehand mcp tools <server>`, `freehand mcp tools <server> <tool>` and `freehand mcp call <server> <tool> '<JSON>'`. Nothing asks, as for any command.
- A call is an ordinary `bash` tool call: `kind` `execute`, titled with the model's `description`, `rawInput` `{command, description}`, no `locations`; its content is the command's output, the tool's text. So Nushi shows it as the command it is (`MCPInCode`).
- Seen through Nushi: a new chat listed Nushi's seven tools (`show`, `preview_list`, `preview_start`, `preview_stop`, `preview_logs`, `chats_list`, `chat_read`) and `show` reached the daemon and answered; the same after a change of effort (the bridge's reload) and after a daemon restart (`session/load`).
- `freehand acp` holds the servers' specs, the env named included, in its memory, and hands one to a worker (`python -m freehand.acp_mcp`) on its stdin; the worker starts the server with that env. A session's folder keeps only the names and a socket's path: `session.json`'s `acp_mcp_names`, `.state/acp-mcp.json` `{socket, names, removed}`. The socket is `/tmp/freehand-acp-<random>/mcp.sock` (the folder 0700, made in `/tmp` whatever `TMPDIR` says), removed when the session closes; `freehand mcp call` finds it through `FREEHAND_SESSION`, which every command gets. Seen: the chat's tools key was in the env of `nushid tools-mcp` only, not on any command line, and no file under the data folder, `HOME`, `FREEHAND_HOME` or the chat's folder held it during or after the chat.
- A load replaces the session's servers with the ones it names; one it leaves out is marked removed, and a call to it fails ("This MCP server is no longer supplied by the ACP client"). So the bridge names the servers again on its own reload (read).
- A client server named as one of the user's own (`mcp_servers` in `$FREEHAND_HOME/config.json`) fails `session/new` and `session/load` with `-32602` "Invalid session or MCP configuration." (read): a user server named `nushi` stops Freehand chats from starting in Nushi.

**Your MCP servers (read from source at 0.1.3; run where marked)**

Read at `main` 67dfee3 (2026-12-07, `__version__` 0.1.3), whose MCP parts (`mcp.py`, `cli.py`'s `cmd_mcp`, `parse` and `mcp` subparsers) match the `v0.1.3` tag's apart from the `FREEHAND_SESSION` branch of `list`, `tools` and `call` and ACP's `_literal` values; the tag has no `freehand acp` at all (no `acp.py`, `acp_mcp.py` or `cmd_acp`): `src/freehand/mcp.py`, `cli.py` (`cmd_mcp`, `parse`, the `mcp` subparsers in `main`), `session.py` (`read_settings`, `save_setting`, `_settings_lock`, `_atomic_write_json`, `context_block`), `acp.py` (`open`), `acp_mcp.py` (`validate`, `servers`), `server.py` (`/api/mcp`), `docs/usage.md`'s MCP servers, `docs/config.md`, `docs/security.md`, `tests/test_mcp.py`.

**Run** marks what was then seen with the real CLI (2026-12-08): `freehand --version` "freehand 0.1.3", installed with uv, its installed `cli.py`, `session.py` and `mcp.py` the same bytes as the 0.1.3 files read; `HOME` and `FREEHAND_HOME` a fresh temporary folder, the umask 022, no sign-in, no model; a small stdio MCP server script answering `initialize` and `tools/list`, and a local HTTP server answering 401. Nushi's own writes (`internal/freehandmcp`) were driven from a throwaway program in the same folder.

- **Where:** `mcp_servers` in `$FREEHAND_HOME/config.json` (else `~/.freehand/config.json`), an object by name. **Run.** Nothing else adds servers: no project config, no session file. The only other servers are an ACP client's `mcpServers`, which live only as long as that ACP session (`acp_mcp.py`) and must not share a name with one of yours (`validate`: "must not shadow global servers"; not run).
- **A process server** as `freehand mcp add` writes it: `{"command": "npx", "args": ["-y", "pkg"]}`, plus `"env": {NAME: VALUE}` only when `--env` was given and `"persistent": true` only with `--persistent`. `"args"` is always written, `[]` when there are none. **Run:** keys in that order, `command`, `args`, `env`, `persistent`.
- **An HTTP server** (Streamable HTTP: a POST a message, answered as JSON or an event stream; no legacy SSE): `{"url": "https://…"}`, plus `"headers": {NAME: VALUE}` only when `--header` was given. **Run.**
- **Other keys Freehand reads:** `"cwd"` (a process server's working folder; none means the folder `freehand mcp` runs in), and two of its own for ACP servers, `"_literal"` and `"_acp_socket"`. Nothing else is read: no `type`, `transport`, `enabled` or `timeout`. **Run:** `freehand mcp add` never writes `cwd`; whether `cwd` is honoured wasn't run.
- **Which entries count** (`mcp.servers`): an object with a non-empty `command` or `url`; anything else is skipped silently by sessions, `list`, `tools` and `call` (but `remove` still takes it). **Run:** an entry of only `args` was left out of `list`, and `remove` took it. With both, `url` wins; `args` and `env` values are turned into text with `str()` (not run).
- **`${NAME}` expansion** (`mcp.expand`): in `env` and `headers` values only, never in `command`, `args` or `url`; `NAME` matches `[A-Za-z_][A-Za-z0-9_]*`; an unset variable becomes empty. It is read at each call from the environment of the process running `freehand mcp` (in a chat, its `bash` tool's), so a token need not be in the file. `"_literal": true` turns it off. **Run:** an env value `x-${SAMPLE_SRC}-y` reached the server as `x-fromenv-y` with the variable set and `x--y` without it, and a header `Sample ${SAMPLE_SRC}` reached the HTTP server as `Sample fromenv`.
- **No off switch.** A server is in use or removed. No `enabled` key.
- **No sign-in.** No OAuth or browser flow for HTTP servers; only static headers. A refused request is an `McpError` "the server answered HTTP 401: <first 500 characters of the body>". **Run:** `web2: the server answered HTTP 401: sample refusal body` on stderr, exit 1.

**`freehand mcp` commands (read; `cli.py` `cmd_mcp`; run where marked)**

| Command | Prints | Exit |
| --- | --- | --- |
| `freehand mcp` or `freehand mcp list` | stdout, a line per counted server: `NAME  <url, or command and args joined by spaces>`, plus ` (persistent)`; with none, `No MCP servers. Add one with …` | 0 (run) |
| `freehand mcp add NAME -- COMMAND [ARGS...]` with `--env NAME=VALUE` (repeatable) and `--persistent` | stdout: `Added NAME: <command and args>` and `New sessions are told about it; \`freehand mcp tools NAME\` checks that it answers.` | 0 (run) |
| `freehand mcp add NAME --url URL` with `--header NAME=VALUE` (repeatable) | the same, with the URL | 0 (run) |
| `freehand mcp remove NAME` | stdout `Removed NAME.`; stderr `No MCP server is called 'NAME'.` | 0; 1 when missing (run) |
| `freehand mcp tools NAME [TOOL] [--json] [--timeout S]` | below | 0, 1 or 2 (run) |
| `freehand mcp call NAME TOOL ['<JSON>' or -] [--timeout S]` | the tool's text; a bad JSON argument is refused | 0; 1 on the tool's `isError` or a server error; 2 on bad JSON (not run) |

- **`add` refuses, exit 2, on stderr:** a pair without `=` (`'X' is not NAME=VALUE.`), a name not matching `[A-Za-z0-9][A-Za-z0-9_.-]*` (`A server's name is letters, digits, \`_\`, \`.\` and \`-\`.`; no length cap; ACP's own names cap at 128), and neither or both of `--url` and a command. Argparse's own errors also exit 2. **Run:** the first two; `a b` and `.ab` refused, `a.b` taken.
- **`add` with a name that exists replaces it silently**, whole: it writes `{**raw, NAME: spec}`. Nothing checks for duplicates. Keys `add` can't write (`cwd`, by hand) are lost. **Run.**
- **`add` drops quietly** what doesn't fit the kind: `--header` on a command server, `--env` and `--persistent` on a URL one. **Run.**
- **Pairs** are split at the first `=`, so a pair's name can't hold `=` and its value can. Names are not checked further: **run**, `--env==v` wrote `"env": {"": "v"}`. A header's name and value are only checked when a request is sent.
- **`--`:** `parse()` takes everything after the first `--` as the command when `mcp` comes before it, a workaround for argparse before Python 3.12 (Freehand needs 3.10 or newer). So options go before `--`, and the server's own `--` and `-x` arguments pass through: **run**, `-- /bin/echo -- --x -y` wrote `"args": ["--", "--x", "-y"]`. A value that starts with `-` must be given as `--env=NAME=VALUE`, `--header=…` or `--url=…`, or argparse reads it as an option.
- **No machine-readable list:** `list` is human text, ambiguous for arguments with spaces, and can't say `env`, `headers` or `cwd`. It prints the URL and arguments, which may hold a secret, and not env or header values (**run**). Inside a Freehand session (`FREEHAND_SESSION` set) `list`, `tools` and `call` also see that ACP session's servers. Reading `config.json` is the stable way.
- **A broken `config.json`** (not JSON, not an object, unreadable, a bad `compaction` key) makes every command but `freehand web` print why on stderr and exit 2 (`main`, `SettingsError`), so `add` and `remove` can't run until it's fixed. **Run:** `list`, `add` and `tools` each printed `<path> is not valid JSON (line 1, column 18: Expecting property name enclosed in double quotes). Fix it, or move the file away to start from the defaults.` and exited 2; for `[1]`, `<path> must hold a JSON object ({...}), not list. …`. A missing file is no servers, and `list` doesn't make the folder.
- On Windows (not WSL) every command but `--help` and `--version` prints that Freehand needs WSL2 and exits 2 (not run).

**`freehand mcp tools NAME` as a check (read; run where marked)**
- It starts the server (or POSTs to its URL), sends `initialize` and `notifications/initialized`, then `tools/list` (up to 50 pages), and stops a process server: stdin closed, 3 s, then killed (its own pid only). It needs no model or sign-in. **Run:** it answered with neither.
- `--json` prints every tool's object (with `inputSchema`) as one JSON array, `indent=1`, on stdout, `[]` for none; exit 0. **Run**, with one tool. Without `--json`: a line per tool, `NAME  <first line of its description, 160 characters>`, or `NAME offers no tools.`.
- A server that fails: stderr `NAME: <why>`, exit 1. The words include the full command line when it can't start (`could not start \`cmd args\` (…)`), and up to the last 2000 characters of the server's stderr, or 500 of an HTTP error body, so they may hold a secret. **Run:** `broken: could not start \`/nonexistent/sample-server --flag\` (No such file or directory)`, and `could not reach http://127.0.0.1:9/mcp ([Errno 61] Connection refused)` for a closed port.
- A name that isn't a counted server: stderr `No MCP server is called 'NAME'; there are: …`, exit 2. **Run:** `No MCP server is called 'nosuch'; there are: web1, plain, broken.`
- `--timeout` (default 120 s) bounds each wait for a message (a process server) or each HTTP request, not the whole run; starting a persistent server's background process waits at most `min(15, timeout)` seconds more. Freehand's own browser settings check with 30 s.
- A process server starts in the folder `freehand mcp tools` runs in, unless the entry has `cwd`.

**`--persistent` (read; `mcp.py` `PersistentClient`, `serve_daemon`; not run)**
- Only for process servers on a system with Unix sockets. The first `tools` or `call` starts `python -m freehand mcp _daemon NAME` in a session of its own (`start_new_session`, so a process-group kill of the caller doesn't reach it), with no stdin or output.
- It keeps the server running behind a Unix socket, `$FREEHAND_HOME/mcp/<name, 20 characters>-<12 hex of a hash of command, args, cwd and expanded env>.sock` (folder 0700, socket 0600), or `/tmp/fh-mcp-<uid>-<hash>.sock` when that path is longer than 96 bytes.
- It quits after 300 s without a connection. `remove` doesn't stop it, and no command does (its socket's `stop` has no CLI); changing the server's command, args, cwd or env makes a new socket, and the old one idles out.
- `list` shows ` (persistent)` (**run**); the browser's own Add form can't set it.

**How Freehand writes `config.json` (read; `session.py`; run where marked)**
- `save_setting("mcp_servers", …)`: under an exclusive `flock` on `$FREEHAND_HOME/config.lock` (opened `a+`; none where `fcntl` is missing), it reads the file again, sets the key, copies the top-level connection keys into `connections[active_connection].config` (`sync_connection`), and writes. **Run:** with another process holding `flock(LOCK_EX)` on `config.lock`, `freehand mcp add` waited, with no time limit, and finished once it was let go. The first write made `$FREEHAND_HOME` 0755, `config.lock` 0644 (empty) and `config.json` 0644, the umask's.
- `sync_connection` copies only `provider`, `gateway`, `reasoning_effort` and the provider settings, and only when `active_connection` names a profile. A change of `mcp_servers` alone touches none of them, so Nushi's write skips it: the profile is as in step after it as before, and Freehand's next write copies them as ever.
- The write is atomic: `.config.json.<pid>.<6 hex>.tmp` beside it, then `os.replace`. JSON with `indent=1`, `ensure_ascii=False` and a final newline. The new file's mode is the umask's, not the old file's, and a `config.json` that is a link is replaced by a plain file. **Run:** a 0600 file was 0644 after `freehand mcp remove`, and a linked `config.json` became a plain file, the link's target left as it was.
- `cmd_mcp` reads `mcp_servers` before taking the lock, so two `add`s or `remove`s at once can lose one of them; other keys aren't lost. Freehand's browser settings (`server.py` `/api/mcp`) write the same way and also add and remove servers. **Run:** with the lock held, `freehand mcp add racer` was started (it read the file and waited), a server `outside` was written to the file meanwhile, then the lock let go: the file had `racer` and not `outside`. So a Freehand add or remove run while Nushi writes can drop Nushi's change; Nushi's write, which reads under the lock, can't drop Freehand's.
- **Nushi's write next to Freehand's (run):** servers Nushi wrote (a URL one with a header, a command one with env and `cwd`, a dotted name) were the same bytes as `json.dumps(…, indent=1, ensure_ascii=False)` of the file plus a newline, so as Freehand would write them; `freehand mcp list` listed them, `freehand mcp tools` ran the command one (its `${NAME}` expanded), and a later `freehand mcp add` and `freehand mcp remove` of another server kept them as they were. One difference: a removal that empties `mcp_servers` leaves `{` and `}` on lines of their own, where Freehand writes `{}`.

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

## Context and cost

Read in 0.1.6 and on `main` e8dfbed (2026-12-21), and run 2026-12-23 with 0.1.6 through `nushid freehand-acp` on `tools/fakemodel`.

- ACP sends nothing of either: no `usage_update`, and a prompt's answer has its stop reason alone. So the bridge reads Freehand's files (`usage.go`).
- `.state/meta.json`'s `last_context_tokens` is the last model call's input tokens, 0 before the first. Freehand writes the file after each model call's tools and at a turn's end, before ACP answers the prompt, so a read at a tool's end is up to one call old.
- The session's `config.json` has the model's `context_window`, null for a model Freehand has no metadata for. Freehand's own status line is the one over the other, and with a null it neither shows a share nor compacts by it (`compaction.threshold`).
- The window is settled when a session starts or its model is picked (`session.model_changes`): the user's for the model, the connection's, `models.json`'s, then tables in Freehand's code. `models.json` has windows only where the service's model list gives them (a ChatGPT plan's and Anthropic's do, OpenAI's API doesn't) or after `freehand models --sync`, which reads models.dev. 0.1.6's tables end at GPT-6.2 Astra: GPT-6.3 Astra has a window only through `models.json` (run 2026-12-23, `--sync` gave 1,000,000).
- No command prints a window. A new session's `config.json` has it, and `session/new` in an empty `FREEHAND_HOME` needs no sign-in and makes no request (0.3 s), so the bridge asks that way (`window.go`) on a pick `models.json` can't answer, and for a session whose `config.json` has null.
- `meta.json`'s `cost_usd` is the session's cost so far, at API prices also on a ChatGPT sign-in, and kept across processes. Freehand shows none before a model call (`input_tokens` 0) or once `cost_known` is false, which stays for the session's life: Nushi then keeps the last figure it was told and counts nothing more.
- A fork's copy (the bridge's) keeps the original's `cost_usd`, so its total includes it. The bridge says at each turn's end, in the report's `_meta`, what had been spent before it (`nushi.spentBefore`), so Usage doesn't count that again (ADR 0136).
- A new session has no `meta.json` before its first turn.

## A failed turn

Read in 0.1.6 and run 2026-12-24 through `nushid freehand-acp`, on a made-up service that refuses a request over 3 MB with HTTP 400.

- ACP answers a failed turn with -32603 "The Freehand turn failed or reached a usage limit." and nothing more. What Freehand's own screens show ("127.0.0.1 answered HTTP 400: Request exceeds the maximum allowed size.") is `.state/meta.json`'s `finish_summary`, with `status` `error`, `stopped_usage_limit` or `stopped_max_cost`, written before the answer. Both stay there until the next turn ends, so the bridge reads it only when the turn changed the file (`failed.go`).
- Every request holds the whole transcript, images included, so once one is refused for its size every later message of the chat is too.

## Compaction

Read in 0.1.6's `runtime/agent.py` and `runtime/compaction.py`, and run 2026-12-24 as above.

- Off by default (`compaction.enabled`). Off, Freehand still compacts at the window's edge, and once more when the service says the context is too long (`compaction.overflow` reads its words). "Request exceeds the maximum allowed size." isn't among those words, so that chat stays stuck.
- `model_overrides` keys are `<provider>/<model>` with Freehand's provider (`openai-responses/…`, `openai-chat/…`, `anthropic/…`); a bare model id matches nothing, and nothing says so.
- An image counts as 1,200 tokens whatever its size, so a chat too big for its service in bytes can be far below any token limit, and the messages kept word for word (`keep_recent_tokens`, 20,000) can hold the images that made it so.
- No command compacts, in the terminal, the browser or over ACP, and ACP says nothing of a compaction Freehand makes itself. So the bridge's `/compact` (`compact.go`) runs `compact.py` with the Python Freehand runs on (named in the first lines of the `freehand` script): it takes Freehand's own lock on the session, loads it as `Agent.run` does and calls `compact_context(force=True)`. It keeps the recent messages Freehand's settings say, but only the last after a failed turn or in a chat shorter than that.
- `freehand acp` needs no reload after it: a turn starts with `Agent.sync`, which takes up what another Freehand process saved. The old transcript is kept in `log/outputs/compaction-<turn>-<id>.json`.
- `last_context_tokens` stays at the last model call's after a compaction, so the bridge shows Freehand's estimate until the next call.
- The summary is one model call, or two when the cut falls inside a turn.

## Moving a session

Seen with Freehand 0.1.5 from PyPI on 2026-12-11, in a throwaway venv, `HOME` and `FREEHAND_HOME`, `env -i`, under `sandbox-exec` with only loopback out, its provider `openai-chat` on `tools/fakemodel` with a dummy key, through a dev daemon of Nushi's; and read in 0.1.5's `acp.py`, `session.py`, `control.py`, `export.py` and `runtime/agent.py`. A chat's move (ADR 0014) and Fork chat run it.

- A session is a folder, `$FREEHAND_HOME/sessions/<YYYYmmdd-HHMMSS-6 hex>/`: `config.json` (the session's settings, with `workdir`, where its commands run, and `project_instructions`, decided once at start), `session.json` (`id`, `cwd`, `project`, `created`, `interactive`, `title`, and `acp_mcp_names` once an ACP client gave servers), `prompt.md`, `messages.json`, `transcript.json` (its hash in `.state/meta.json`), `log/journal.jsonl` (what a load replays), `log/outputs/tNNN_cN.txt` (each command's whole output), `log/harness.log`, `snapshots.json`, `images/`, and `.state/` (`meta.json`, `transcript.last_good.json`, `acp-mcp.json`, `acp.lock`, `session.lock`, `workbench.json`). The undo store is per folder, `$FREEHAND_HOME/snapshots/<name>-<hash of the folder>`.
- The folder is named in `config.json`'s `workdir` (resolved), `session.json`'s `cwd` and `project`, the first message's `<context><environment>cwd: …` (in the transcript and the journal), and each journal `tool_result`'s `output`, an absolute path into the session's own `log/outputs`. A replay reads each command's output from that file and shows nothing when it's gone (`export.bash_output`).
- `session/load` resolves its `cwd` and refuses one that isn't `config.json`'s `workdir` resolved (-32602 "cwd does not match the saved session directory."). Nothing else ties a session to its folder: a copy with `workdir`, `cwd` and `project` rewritten loads in the new folder, replays the whole conversation, and its `bash` runs there (`pwd` printed the new folder). The transcript's hash still matches, so it isn't counted as edited.
- The context block goes only with a session's first prompt (`control.py`, `if self.fresh`), so a copy keeps the old folder's environment and instructions in its first message, and the new folder's `AGENTS.md` and project skills don't reach it.
- A load writes `acp_mcp_names` into `session.json` and `.state/acp-mcp.json` and `acp.lock` again: the bridge's copy leaves them out.
- The copy is a session of Freehand's like any: `freehand sessions list` in the new folder lists it, the original in the old one, and `freehand --resume <copy id> -p …` from another folder ran in the new one. The original loads in its own folder with its whole history, and its `pwd` printed the old folder; a load of it in the new folder is still refused.
- With the original's `log/outputs` moved away, the copy's replay still showed the earlier command's output: its journal names its own copied files.
- A turn holds an exclusive `flock` on the session's `.state/session.lock` from the user's message to the turn's end (`runtime/agent.py`'s `_session_lock`, in `submit` and `run`), and `session/load` refuses a session another process holds so (-32000 "Session is running in another Freehand process.", `control.locked_elsewhere`, a shared lock tried and let go). Nothing is locked between turns, so an idle session open in another Freehand still loads. On Windows (no `fcntl`) Freehand takes no lock.
- Freehand's own fork (`session.fork`: `/fork`, `--resume ID --fork`) copies `config.json` as it is, `prompt.md`, `snapshots.json`, `images/`, `snapshots.git`, the journal, `messages.json` and `.state/meta.json` (status `idle`, `finish_summary` null), writes the transcript anew, and titles the copy "… (branch)", always in the source's folder.

**Project MCP servers (Freehand 0.1.5, run 2026-12-18)**
- Still yours alone: `freehand mcp list` in a git folder holding `.freehand/config.json`, `.freehand/mcp.json` and `.mcp.json` (each with `mcp_servers` and `mcpServers`) listed only the server in `$FREEHAND_HOME/config.json`, in a throwaway `HOME` and `FREEHAND_HOME`. Read in the installed `mcp.py`, `acp_mcp.py` and `session.py`: `mcp.servers()` takes `read_settings()`'s alone, and `acp_mcp.servers()` adds only an ACP client's per-session servers.

## Freehand 0.1.6

Run 2026-12-21: 0.1.5 and 0.1.6 from PyPI, each in a throwaway venv, `HOME` and `FREEHAND_HOME`, `env -i`, through `nushid freehand-acp` over stdio, provider `openai-chat` on `tools/fakemodel` with `--api-key-env` naming a dummy key (0.1.6 no longer takes the provider's own key variable for a custom `api_base`). Read: the two wheels' files side by side.

- `acp.py` is the same bytes as 0.1.5's. Run, the same in both: `initialize` (but `agentInfo.version`), a streamed reply, a `bash` call and its output, cancel, what `session/load` replays, a model pick reaching the next request, `freehand mcp add`, `list`, `remove` and `tools --json`, and a stdio and a loopback http server handed over ACP.
- **Images as sent:** an image the model adds to its transcript by path is copied to `<session>/image-blobs/<sha256 of its bytes>` and the transcript names it `freehand-image:<sha256>` (`runtime/imagefiles.py`); each request reads it back, and one that is missing goes as the text `[harness] image not sent: …`. An image attached to an ACP prompt is still `images/NNNN.png` and a `data:` URL in the transcript, with no `image-blobs`. Run: a copy without the folder sent the "not sent" text, one with it sent the image, so the bridge's copy takes `image-blobs` too. Freehand's own fork copies it.
- **Session settings:** a new session's `config.json` has `api_key_env: null` where settings name none (0.1.5 wrote the provider's), and `model_defaults.image_max_bytes`; Freehand's own model change carries `image_max_bytes` from `model_defaults`, and the bridge's pick does too.
- **A redirect:** an http MCP server that answers with one fails with "the server redirected (HTTP 307) to …; redirects are not followed…" where 0.1.5 said "the server answered HTTP 307". Neither followed one for a server handed over ACP.
- **Its helpers and the project folder:** 0.1.5 started its MCP worker (`python -m freehand.acp_mcp`) and daemon in the chat's folder, which `-m` puts first on Python's import path. Run: a project holding a `freehand/` package had its `__init__.py` and `acp_mcp.py` imported as soon as the chat used a server its client handed it, and the call failed. 0.1.6 starts them through `runtime/pylaunch.py`, which drops that entry first; the same project ran nothing and the call worked. Hence `freehand.Min` is 0.1.6.
- `freehand sessions rm` refuses a session a turn is running in elsewhere, and takes the session's lock while it removes it (read).
- Not seen: whether a request carries any key with `api_key_env` null, and reasoning effort on the wire (the fake model takes none).
