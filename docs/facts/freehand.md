# Freehand facts

Nushi requires Freehand 0.1.6 or later. On 2026-12-21, tests compared PyPI versions 0.1.5 and 0.1.6 through `nushid freehand-acp` with temporary homes and `tools/fakemodel`.

**Version 0.1.5 could import project code when a chat used a client MCP server.** Python searched the chat directory first when starting the worker. Version 0.1.6 removes that search entry through `runtime/pylaunch.py`. The same test project then ran no code and the call succeeded.

`freehand.Lacks` checks `freehand acp --help` because different builds once reported the same version without the same ACP support. PyPI added ACP in 0.1.4. Use `freehand login` in a terminal. Nushi leaves `auth.json` to Freehand.

## Sessions and model changes

The default home is `~/.freehand`. `FREEHAND_HOME` overrides it. Each session has its own `$FREEHAND_HOME/sessions/<id>/` directory.

The wrapper adds forks, model selection and reasoning effort to `freehand acp`. It reads `freehand models` or the active connection's saved models. A change updates the session's `config.json` and reloads it without repeating replay updates. The wrapper passes native `configOptions` through if present.

On 0.1.6 the bridge preserves `model_defaults.image_max_bytes` during model changes. A custom `api_base` needed an explicit `--api-key-env` in the comparison test. The test did not establish what a null `api_key_env` sends or verify reasoning effort on the wire.

`session/new` requires an absolute directory. `session/load` checks the resolved path against `workdir` and replays messages, thoughts, images and tool calls before answering.

| Load failure | Meaning |
| --- | --- |
| `-32602` "Session not found." | `freehand.Harness.Gone` checks both code and message. |
| `-32602` "cwd does not match the saved session directory." | The requested directory differs from `workdir`. |
| `-32000` "Session is running in another Freehand process." | Another turn holds `.state/session.lock`. |
| `-32602` "Invalid session or MCP configuration." | Another ACP process can hold `acp.lock` even while idle. A server name conflict can also cause this error. |

### Historical replay failure

On build `67dfee3`, 91 updates loaded but 136 filled the 128-entry output queue. Freehand exited successfully without answering the load. [FreeHand #341](https://github.com/microsoft/FreeHand/issues/341) documents the failure. [Fix #346](https://github.com/microsoft/FreeHand/pull/346) made the sender wait for space. The original report reviewed the fix in source.

The original reproduction used a session with about 50 commands.

  ```sh
  printf '%s\n' \
    '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":1}}' \
    '{"jsonrpc":"2.0","id":2,"method":"session/load","params":{"sessionId":"20261208-101500-c0ffee","cwd":"/path/to/project","mcpServers":[]}}' \
    | freehand acp; echo "exit $?"
  ```

A terminal could still open the session with `freehand --resume <id>`. If a model change causes a failed reload, the bridge restores the old configuration and reports the exit.

## Moving a session

Freehand's native fork keeps the source directory. Nushi copies the session for Move and Fork chat (ADR 0014). Tests on 2026-12-11 used 0.1.5. The 0.1.6 comparison also checked image storage.

- The copy changes `config.json`'s `workdir` and `session.json`'s `cwd` and `project`. Commands run in the destination. The original remains in its own directory.
- **The first prompt keeps the original instructions and environment.** Freehand builds that context only for a fresh session. Moving does not supply the destination's `AGENTS.md` or project skills.
- Replay reads absolute output paths from `log/journal.jsonl`. The bridge rewrites them to the copy's `log/outputs`. Missing files leave the corresponding command output blank.
- Prompt images use `images/` and inline data URLs. Version 0.1.6 stores images that the model adds by path under `image-blobs/`. A missing blob produces omission text in later requests. The bridge copies both directories.
- Reload recreates the ACP lock and server metadata. The copy omits `acp_mcp_names`, `.state/acp-mcp.json` and `acp.lock`.

## Turns and failures

Freehand runs `bash` as the user without a sandbox or permission prompts. `session/cancel` stops the active turn and its commands. Source inspection also found that EOF or SIGTERM cancels active work before exit.

On a retry or transport change, 0.1.5 emitted a message without an ID. `freehand.Harness.Notice` recognizes the complete retry marker. Nushi retains partial replies and groups repeated notices. Freehand's journal replays only the finished answer.

On 2026-12-24, a test service rejected requests over 3 MB. Freehand 0.1.6 returned `-32603` "The Freehand turn failed or reached a usage limit." The specific reason appeared in `.state/meta.json` under `finish_summary`. The bridge checks that the turn changed the file before using it. Otherwise the summary could belong to a previous failure.

## Compaction

Every request includes the conversation's images. Freehand counts each as 1,200 tokens regardless of byte size. A server can reject the request well below the context limit and reject every later prompt too.

- `compaction.enabled` defaults to off. Freehand still compacts at the window limit or on recognized context overflow errors. It missed "Request exceeds the maximum allowed size." in the test.
- `model_overrides` requires `<provider>/<model>`. A bare model ID silently matches nothing. The default `keep_recent_tokens` of 20,000 can retain the oversized images.
- Nushi's `/compact` uses Freehand's Python interpreter and session lock to call `compact_context(force=True)`. After a failed turn or in a short chat, it keeps only the last message verbatim. Otherwise it follows the configured recent history limit.
- A summary costs one model call, or two for a cut within a turn. Freehand saves the previous transcript under `log/outputs/compaction-<turn>-<id>.json`. `Agent.sync` reads the change on the next turn. No reload is necessary.

## Context and cost

On 2026-12-23, 0.1.6 returned only a stop reason over ACP. The bridge reads session files for usage.

- `last_context_tokens` in `.state/meta.json` measures the last model input. It can lag by one call during tool use. After compaction the bridge shows an estimate until the next call.
- `context_window` in `config.json` can be null. Freehand checks model settings, connection settings, `models.json` and built-in tables in order. `freehand models --sync` can supply missing windows. When necessary, the bridge queries a new session in an empty home without signing in or contacting a model.
- `cost_usd` uses API prices even with a ChatGPT login. A false `cost_known` persists for the session. Nushi retains the last known amount. A fork inherits earlier cost, so `nushi.spentBefore` excludes that amount from new usage (ADR 0136).

## MCP servers

The initial CLI and loopback tests used 0.1.3 on 2026-12-08. Tests on 0.1.5 and 0.1.6 confirmed the basic commands and both transports. Neither version followed HTTP redirects for client servers.

Freehand reads `mcp_servers` from `$FREEHAND_HOME/config.json`. On 2026-12-18, 0.1.5 ignored project `.freehand/config.json`, `.freehand/mcp.json` and `.mcp.json`. ACP adds session servers. A user server named `nushi` conflicts with Nushi's own server and can prevent startup.

### Client servers

Freehand tells the model to use `freehand mcp tools` and `freehand mcp call` through Bash. Nushi displays ordinary commands. A client must supply servers again on reload. Freehand marks omitted servers as removed.

The loopback test found the tools key only in the server environment. Freehand passed the specification to its worker through stdin. The session recorded names and a socket path. `FREEHAND_SESSION` lets commands find that socket. The socket directory used mode 0700 under `/tmp` regardless of `TMPDIR`.

### User configuration

- A process server takes `command`, `args` and optional `env`, `cwd` and `persistent`. A Streamable HTTP server takes `url` and optional `headers`. The inspected code prefers `url` when both transports appear. It has no legacy SSE, OAuth or enable switch.
- Freehand expands `${NAME}` at call time only in environment and header values. Missing variables become empty. `"_literal": true` disables expansion.
- `freehand mcp add` silently replaces an existing entry and can discard `cwd`. It ignores options for the other transport. Put client options before `--`. Server names must match `[A-Za-z0-9][A-Za-z0-9_.-]*`.
- `freehand mcp list` can expose arguments and URLs. Its text omits headers, environment and working directory. Read the file for those fields. Each call rereads the file. Reload to tell the model about added servers.

### Checks and concurrent edits

`freehand mcp tools NAME --json` starts the server or contacts its URL without a model call. It returns a JSON array on success, exit 1 for server errors and exit 2 for an unknown name. Errors can include command arguments, 2,000 characters of stderr or 500 characters of an HTTP response. The default 120 s timeout applies to each wait.

Source inspection found that `--persistent` starts a separate process on systems with Unix sockets. Removing an entry does not stop it. The old process exits after 300 s without a connection. The tests did not exercise this mode.

The CLI reads the server map before it locks `config.lock`. In a concurrent test it overwrote a newer server entry. `internal/freehandmcp` reads under the lock. Freehand's atomic replacement can also replace a symlink or change permissions. With umask 022, a 0600 file became 0644.

## Trust and skills

`freehand acp` leaves project trust to the terminal. Freehand checks `projects` in the user configuration against the resolved Git root or the working directory outside Git. Only trusted projects supply `AGENTS.md`, `CLAUDE.md` and project skills. A project cannot register startup hooks. Nushi shows no trust card.

Freehand checks `.freehand/skills` before `.agents/skills` in the working directory, then repeats that order at the repository root. It skips intermediate directories and `~/.agents/skills`. User skills in `$FREEHAND_HOME/skills` come last. `disable-model-invocation: true` restricts invocation to the user. Freehand has no individual skill switch.
