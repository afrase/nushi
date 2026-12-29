# PiG facts

Nushi uses `pig --mode rpc` through `internal/pi`. PiG 0.8.0 implements Pi 1.6.0's protocol. PiG 0.5.3 implements Pi 1.4.0's. The [comparison](#pig-080-against-053-2026-11-26) explains which differences affect the bridge.

## Detecting the version

`pig --version` returned `0.5.3+1.4.0.74f46864` on 0.5.3 but only `1.6.0` on 0.8.0. The latter identifies upstream Pi. `pi.Flavor.ReadVersion` reads the older format directly. For upstream Pi 1.6.0 or later it reads the first line of `pig version` in an empty home without credentials.

An older binary could interpret an unknown subcommand as a prompt. Even `pig --help` wrote the docs bundle, `models-store.json` and `auth.json` during testing.

## Turns and Stop

RPC uses one JSON command per line. Responses repeat the command ID and can arrive out of order. Events have no ID. Closing stdin cancels active work.

- A `prompt` response of `started` confirms acceptance. A later model failure can still produce `stopReason: "error"` and `agent_settled {aborted: false}`. An extension returns `handled` after its command and dialogs finish.
- Each model call has its own `turn_start` and `turn_end`. Retries and compaction can produce several `agent_end` events. Wait for `agent_settled` to end the run.
- A second prompt during a run requires `streamingBehavior`. A steer enters after the current tool batch and before the next model call. The bridge returns `injected` when it sees the user message.
- Wait for prompt acceptance before sending `abort`. In testing, an immediate abort overtook the prompt and the entire run continued. A mid-call abort answered after settlement.
- **On 0.8.0, an abort can leave a steer queued for the next run.** The bridge sends `clear_queue` when a turn ends with an outstanding steer. It returns `promptRequired` for each recovered message so Nushi can restore it to the queue. On 0.5.3 the stopped run consumed the steer.

Calls in one message can run concurrently. PiG has no permission prompts or modes. Only extensions can block a call. The 0.5.3 Bash documentation describes no background jobs.

## Commands and usage

`get_commands` lists extension commands, templates and `/skill:<name>` entries. Terminal commands sent as plain prompts can reach the model literally. The bridge implements `/name <name>` and `/compact [what to keep]` through RPC.

- `get_available_models` lists models with credentials. Thinking levels depend on the model. The session retains model and thinking changes. New sessions use the defaults in `<agent dir>/settings.json`.
- `get_session_stats` reports session totals, including summary costs. The Pi and PiG bridge passes on a reported zero but leaves an absent price out of `usage_update` so Nushi can estimate it. Context tokens and percentage can be null after compaction until another model response. The bridge counts `compaction` entries on the active branch.
- Manual `compact` aborts a running prompt first. Automatic compaction defaults to a reserve of 16,384 tokens and keeps 20,000 recent tokens. `set_auto_compaction` changes global settings, as do the steering and follow-up mode commands. Nushi avoids these writes (see [the archive](../history/decisions-2026-10.md)).
- A reply that reaches the model limit can remain visible while `context_edit` removes it from future model input. Overflow compaction can follow before settlement.
- PiG has no native todo tool. Extensions can supply plans in `details.todos` or a custom `entry_appended` event.
- `extension_ui_request` can ask for a selection, confirmation, input or editor text. A timeout can resolve the request without a client response. `/sprite` stopped responding even to `abort` on 0.8.0 after either an answer or cancellation. Closing stdin ended the process.

## Sessions and forks

The default agent directory is `~/.pig/agent`. Overrides include `$PIG_CODING_AGENT_DIR`, `$PIG_HOME/agent` and `$XDG_CONFIG_HOME/pig/agent`. `$PIG_CODING_AGENT_SESSION_DIR` or `sessionDir` can relocate sessions.

PiG writes a session file at the first message. Extension commands alone may leave no file. Entries form a tree through `parentId`. `get_entries` returns every branch and `leafId`. With no writer lock, the terminal and Nushi can append different branches. Resume follows the last writer.

| Operation | Result |
| --- | --- |
| `--session <file>` | Opens the header's directory. A missing directory fails. An ID alone can trigger a prompt to fork elsewhere. |
| `fork {entryId}` | Copies the branch before that user message. Cutting at the first prompt leaves no file. |
| `clone` | Copies the entire current branch. Both RPC operations preserve entry IDs and switch to the copy. |
| `--fork <file>` | Copies every entry into the process's directory and records the source path in `parentSession`. |

On 2026-12-11 a move through Nushi on 0.8.0 kept the earlier conversation and ran Bash in the destination. The source resumed in its original directory. A survey found the same behavior on 0.9.0. Version 0.5.3 listed the flag in help. See [Pi moves](pi.md#moving-a-session).

`session_start` is an extension hook. A fork can show the source's startup notice before the fork's own notice. Version 0.8.0 ran the replacement hook once before answering despite documentation suggesting twice. Earlier reports for 0.5.3 described a second call. The bridge waits for neither.

## Trust and skills

RPC cannot ask for trust. The nearest ancestor decision in `<agent dir>/trust.json` wins. Sessions also honor `defaultProjectTrust: "always"` and `--approve`.

Project extensions, prompts, skills and MCP servers require trust. Even without trust, PiG reads `AGENTS.md` and `CLAUDE.md` up to the filesystem root and in the agent directory. It can also use project `sessionDir` and migrate `.pig/commands` to `.pig/prompts`.

On 2026-10-27, 0.5.3 used the first matching skill name in this order.

1. Project settings, then `.pig/skills` in the working directory.
2. Ancestor `.agents/skills` directories from the working directory through the Git root, or through `/` outside Git.
3. User settings, `<agent dir>/skills` and `~/.agents/skills`.
4. Installed packages.

Discovery follows symlinks and requires a description. A root Markdown file counts as a skill in `.pig/skills` but as documentation in `.agents/skills`. Discovery skips ignored paths, hidden entries and `node_modules`.

User and project exclusion patterns apply only within their own scopes. PiG resolves relative paths against each skill's base directory. `-skills/x` can therefore disable several project skills. Use an absolute path for one directory. `get_commands` omits disabled skills but includes `disable-model-invocation: true` entries. Starting RPC for this query also starts trusted extensions.

## MCP servers

Tests on 2026-11-26 used PiG 0.8.0 with local stdio and Streamable HTTP servers. PiG reads `<agent dir>/mcp.json` and only the working directory's `.pig/mcp.json`. Both require a `mcpServers` object in strict JSON.

- A project definition replaces a user server of the same name. Without `command`, `url` or `type` it overrides only `enabled`, `exposure` and `toolExposure`. A project can enable a disabled user server.
- A malformed project definition can leave the global server active. Nushi matches results by scope and name. Check `errors` even when the server appears.
- A URL takes priority over a command. Legacy SSE fails. `env`, `headers` and `url` accept `${VAR}`. A whole value of `!command` runs that command. Provider authentication applies only in the user file.
- PiG accepts names beginning with `-`. Nushi lists them but refuses changes and sign-in. Edit those entries in PiG or its file.
- `pig mcp list --json` connects to every enabled server concurrently. The default timeout is 60 s per request. Unlike a running session, this check ignored `defaultProjectTrust: "always"`. Without explicit trust, Nushi can show active project servers as unchecked.
- `pig mcp login <name>` uses the effective HTTP server without an Authorization header. The browser callback defaults to a 300 s wait. PiG stores credentials in `<agent dir>/mcp-auth.json` with mode 0600. A running session can use new credentials on its next turn. Server definitions need a restart or reload.
- `add` replaces the entire entry. PiG follows file symlinks and preserves the existing mode. `add -l` can write an untrusted project's file even while PiG ignores it.

## PiG 0.8.0 against 0.5.3 (2026-11-26)

The comparison used the macOS arm64 release, isolated homes, a loopback model and a test extension. The 0.5.3 side came from earlier observations and `internal/pi/pitest`'s `PiG053`.

The command names stayed the same. Version 0.8.0 added a first-turn system message and delayed `responseId` until `message_end`. An initial Bash update could contain no output. The bridge needed a change only for queued steering.

The comparison omitted live providers, prompt images, automatic retries, failed tools and editor dialogs. The separate `pig-acp` distribution appeared in the release documentation. Its feature coverage remains unverified.
