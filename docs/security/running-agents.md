# Agents and how they run

[Security notes](../security.md)

## Starting agents

### Agents run as you

Agent CLIs run with your rights and login environment, including secrets. Deshi runs inside the daemon and uses that environment for commands.

- **Reads:** At startup before serving requests, the daemon reads the login environment and finds CLIs on `PATH`.
- **Runs:** Your shell runs its configuration with `-l -i -c`. Until the first successful read, a parallel `-l -c` supplies a fallback.
  - Discovery runs `--version`, `claude auth status` and `freehand acp --help` as you. MCP servers and Skills reuse results while the resolved path, modification time and size match. The cache controls page listings only. Chat startup checks independently.
- **Writes:** The daemon applies profile and rc variable additions and removals to its own environment and child processes. It leaves your shell config and variables alone. On Mac and Linux it also adopts the shell's `umask` and soft open-files limit.
- **Sends:** Values stay in daemon and agent memory. DEBUG logs include variable names only. The API reports the shell, completion time and any failure reason.
  - The inherited agent environment excludes `NUSHI_*` and `NUSHID_*`, including tools keys. The chat folder passes as `cwd`.
- **Limits:** After 5 s Nushi kills the shell and its children. Agent discovery gets 10 s.
- **See:** [ADR 0037](../adr/0037-agents-you-set-up.md), [ADR 0048](../adr/0048-agents-start-with-the-login-shells-environment.md).

### Agents messaging other chats

- **Runs:** [Messaging other chats](chats-and-transcripts.md#messaging-other-chats-chat_send-chat_new) through `chat_send` or `chat_new` starts a turn under the recipient's mode. A sandboxed sender can reach a chat with Full access or Bypass permissions.
  - The caller cannot pick a new chat's mode. It inherits the last mode you chose for that agent in any chat. Tool annotations request approval from the sender's harness, the only gate before sending.
- **Not covered:** Freehand and OpenCode call tools from code without individual prompts. Deshi has no permission prompts.
  - Tests with a fake model on 2026-12-17 found Codex 0.172.0 asks per call in Read-only and Workspace access. Its reviewer decides in Auto review (default). Full access asks nothing.
  - In the same check, Claude Code 2.1.347 asked in Manual and Accept edits. Its classifier decides in Auto. Bypass permissions asks nothing.
- **See:** [ADR 0170](../adr/0170-agents-start-chats-and-message-other-chats.md).

### Claude's task tools

- **Writes:** Claude Code's task tools store session tasks under `tasks/` in Claude's config folder. Nushi supplies `CLAUDE_CODE_ENABLE_TODO_TOOLS=1` unless your environment sets it.
- **Runs:** Enabling the tools starts no program.

### No agent installed by Nushi

Nushi no longer uses `npm ci` to install Node adapters.

- **Writes:** Nothing to `<data>/agents`. Nushi leaves that folder intact.
- **Runs:** Nothing from that folder.
- **Limits:** v0.66.0 still expects codex-acp there ([ADR 0108](../adr/0108-beta-versions.md)). You can remove the old adapters once you stop using releases before v0.67.0. A custom `NUSHI_DATA` may contain an unrelated `agents` folder.
- **See:** [ADR 0066](../adr/0066-claude-through-nushis-go-agent.md) for Claude's adapter, used until 2026-11-04. [ADR 0142](../adr/0142-codex-through-nushis-go-agent.md) for Codex's, used until 2026-12-07.

## What agents send

### Messages from an agent

- **Limits:** A panic during ACP message handling returns a JSON-RPC error. Nushi rejects malformed forms.
  - Above 256 MB (`agentproc.MaxRead`), the reader drains the message and continues. acp-go rejects requests, fails calls for invalid responses and logs and drops notifications. Bridges stop a CLI that sends a line that large.
  - Since acp-go v0.4.0, missing required properties at any depth trigger the same handling. Requests get Invalid params.
  - The API rejects requests over 32 MB after decompression and before decoding (`api.MaxRequest`).

### Images and links in an agent's Markdown

- **Reads:** Chat Markdown can load any regular local image up to 20 MB. Relative paths start in the chat folder and `..` can leave it. Absolute paths can reach any file.
  - Before lookup Nushi rejects double leading slashes and escapes that decode to a leading slash. Windows could otherwise authenticate to a network share.
  - Preview Markdown reads only chat files through `WatchChatFile`.
- **Sends:** In chat, a click loads a remote image. Previews show remote images as text.
- **Limits:** Links open only over HTTP or HTTPS. HTML `<img>` uses the same builder as `![]()` and reads only `src`, `alt`, `width` and `height`. Other HTML stays plain text.

### SVG images

These checks cover local `.svg` files, SVG content at the start of `WatchChatFile` data and `data:image/svg+xml` URLs.

- **Runs:** `flutter_svg` draws images without running scripts after `svgRefusal` in `svg_image.dart` accepts them.
- **Limits:** At most 1 MB and 20,000 elements. Nushi requires well-formed UTF-8 XML with an `svg` root and only SVG namespace elements. It rejects DOCTYPE and processing instructions other than the XML declaration.
  - Nushi rejects these elements, including media and animation.

    ```
    script  foreignObject  iframe  object  embed  canvas
    media elements
    animate…  set  discard
    ```

  - No event attributes (`on…`). Only `#id` references can appear in `href`, `xlink:href`, `src` or `xml:base`. This excludes external links, other files and embedded `data:` images.
  - Style sheets and attributes allow only `url(#id)` for `url(…)` references. They cannot contain `@import` or CSS escapes.
  - Rejections show alt text and the reason. Flutter's decoders cannot draw remote SVGs behind “Load image”.
- **See:** `app/lib/images/svg_image.dart`, issue #69.

### Background shells' output

- **Reads:** The daemon shows only the last 64 KB of a regular `<task id>.output` file in a `tasks` folder. It rejects links.

### Finding a chat's session gone

- **Reads:** Nushi opens only the Claude project directory for the chat folder and calls `lstat` on `<id>.jsonl`.
- **Writes:** Nothing. Nushi flags the missing session and keeps the chat, record, worktrees and scratch folder intact.
- **Limits:** IDs cannot contain `/` or start with `.`.
- **See:** [ADR 0015](../adr/0015-delete-takes-the-agents-history.md) and its amendment of 2026-11-25.

### Listing sessions started elsewhere

- **Reads:** Nushi lists external sessions without changing them.

  | Agent | Session and lock data |
  | --- | --- |
  | Claude | `sessions/*.json` and initial transcript records |
  | Codex | Rollouts and lock files |
  | omp | Headers and locks via F_GETLK |
  | omp on Linux | Also `/proc/locks` and the lock holder's `/proc/<pid>/fd` links to identify files on btrfs |
  | Ante | `meta.json` and `lsof` on `events.jsonl` |
  | Ante on Linux | Your processes' `/proc/<pid>/fd` links replace `lsof` |
- **See:** [ADR 0035](../adr/0035-open-sessions-started-elsewhere.md).

### Moving a Pi or PiG chat

- **Reads:** The bridge finds the session file and last entry in the agent's sessions folder, then checks the copy. It identifies the original by file identity across links and aliases such as macOS `/tmp`.
- **Runs:** After you trust the folder, your own `pi` or `pig` forks the session. `pi --mode rpc --fork <session file>` or `pig --mode rpc --fork <session file>` runs in the destination with the chat environment. It loads that folder's settings and extensions like a new chat.
- **Writes:** `pi --fork` creates the copy under the destination's name in session storage before replying. If validation, startup or the reply fails, the bridge removes only new session files there that identify the original as parent. It never writes the original.
- **Limits:** The copy must match the real destination path and contain the last entry at move time. Otherwise the chat stays put. Moves take the whole session. Cross-folder forks at a message fail.
- **Not covered:** Pi 1.9.1 itself appends a newline when reading a torn final line, even in the original.
- **See:** [ADR 0014](../adr/0014-moving-a-chat-forks-it.md)'s amendment of 2026-12-11, `internal/pi/move.go`, [Pi facts](../facts/pi.md#moving-a-session).

### Moving an oh-my-pi chat

- **Runs:** Nushi checks the session ID, then runs `omp --mode rpc --fork <session id> --no-tools --no-extensions --no-skills --no-rules --no-context-files --no-lsp --no-title` in the destination with the chat environment. It sends one `get_state`, closes input and kills the process group on exit or after a minute. No model call occurs. Nushi opens the copy through `session/load`.
  - With these flags omp 19.4.1 read `.omp/config.yml` but skipped extensions, hooks, tools, MCP servers, skills, rules and context files. Without them it loaded all of those.
- **Reads:** Session filenames before the run, the reported copy's header and, on failure before a reply, headers of new files.
- **Writes:** `omp` forks into its sessions folder under the destination name before replying. Only omp adds its usual end entry when the original agent stops.
  - On failure, including a failed load, Nushi removes the copy, adjacent lock and artifacts folder only within session storage. The header must match the reported ID and name the original as parent. Without a reply it checks new files against their filename IDs and parent. It leaves the original and earlier forks alone.
- **Limits:** The header must match the exact destination spelling. Otherwise Nushi explains which spelling to use and leaves the chat in place.
- **Not covered:** Failure cleanup can also remove a concurrent fork of the same session during the second or two the command runs. Nushi checks only the sessions folder under `PI_CODING_AGENT_DIR` or `~/.omp/agent`.
- **See:** [ADR 0014](../adr/0014-moving-a-chat-forks-it.md)'s amendment of 2026-12-11 (oh-my-pi), `internal/omp/move.go`, [oh-my-pi facts](../facts/omp.md#moving-a-session).

### Moving an OpenCode chat

ACP `session/fork` forks in place and could leave a move between worktrees running in the old checkout.

- **Runs:** Nushi checks the ID (`ses_` plus letters and digits), runs `opencode --version` and uses `opencode --standalone api`. Each call runs in the daemon folder with the chat environment. Nushi kills its group on completion or after a minute. Each `--standalone` call uses a temporary private server on 127.0.0.1 without the background service or a model call.
  - `session.get` reads the original title. `session.fork` creates the copy. `session.move` takes `{"directory": "<new folder>"}` as JSON and loads destination config and plugins. Nushi checks the fork with `session.get`, restores its title with `session.update` and calls `session/resume` from the destination.
- **Reads:** Only CLI results (version, IDs, titles and folders). Nushi never opens `opencode.db`.
- **Writes:** `opencode` moves only the fork in its store. On failure after forking, wrong destination or failed resume, `session.remove` targets only the returned fork ID. Cleanup failures appear in logs and the move error.
- **Limits:** Nushi requires at least 2.4.5 before forking. Versions 2.4.3 and 2.4.4 queue moves until the next run from any folder. An unreadable version proceeds to destination verification, which rejects a pending move.
- **Not covered:** Failed cleanup leaves the fork in the list, possibly with a move pending on those older versions.
- **See:** [ADR 0014](../adr/0014-moving-a-chat-forks-it.md)'s amendment of 2026-12-11 (OpenCode), `internal/opencode/move.go`, [OpenCode facts](../facts/opencode.md#moving-a-session-opencode-251-and-243-seen-2026-12-11).

### Moving an Ante chat

- **Runs:** Ante forks the session. If necessary, `ante serve --stdio` first resumes the original. Another instance resumes the fork in the destination and loads its `AGENTS.md` and project settings.
- **Reads:** The bridge reads `$ANTE_HOME/sessions/<fork id>/meta.json` (up to 1 MiB) through an `os.Root` on session storage. It requires regular files and rejects links at the session folder and file.
- **Writes:** Before resume, the bridge changes only `"dir"` in the fork's `meta.json` via a sibling temporary file and rename with the same mode. IDs require `ses_` and a ULID. The destination must be absolute.
  - If writing fails or Ante opens a different real path, the bridge stops the fork host, removes its folder and reports failure. The original chat stays in place.
  - Ante cannot resume a session whose folder disappeared. The bridge then reads the original `meta.json` (1 MiB maximum), `dialog.json` and `events.jsonl` under the same root and link checks.
  - It copies the dialog unchanged, omits `SessionEnd` lines and sets `"id"`, `"dir"` and `"forked_from"` in metadata. It creates and syncs new files only, preserving file and directory modes. It renames `.nushi-move-<id>` to the new ID once complete.
  - Failure, a wrong destination or missing turns on load trigger cleanup and an error.
- **Not covered:** The bridge leaves the original alone. Ante's own resume resets usage and updates last-active time in the original metadata, as for Fork chat. A killed bridge can leave its temporary folder. The bridge skips it in listings. Ante's `--resume` listing remains unverified.
- **See:** [ADR 0014](../adr/0014-moving-a-chat-forks-it.md)'s amendment of 2026-12-11 for Ante, `internal/ante/move.go`, `internal/ante/movegone.go`, [Ante facts](../facts/ante.md#moving-a-session).

## Claude's Go agent

### Claude's ACP agent and its process

- **Runs:** For each Claude chat the daemon starts `claudeacp` as `nushid claude-acp` through `os.Executable` in the data folder. It uses your login environment ([ADR 0048](../adr/0048-agents-start-with-the-login-shells-environment.md)). `CLAUDE_CODE_EXECUTABLE` points to `claude` from `PATH`. One CLI runs as you per session in its folder.
- **Reads:** The Go agent reads no credentials itself. It ignores the old `claudeGoAgent` in `settings.json`.
- **Sends:** Claude gets the environment plus `_meta.claudeCode.options.env`, client MCP servers via a file and JSON `settings` on the command line. Both processes' stderr pass through agent redaction to INFO logs.
- **Limits:** Sessions require an absolute directory path. `--allow-dangerously-skip-permissions` permits later switching to bypass unless Claude settings forbid it. Nushi omits the flag for root without `IS_SANDBOX`.
  - Logs accept 20 session stderr lines at once, then 2 per second. Nushi cuts lines at 1 KiB, counts excess output and logs no prompt or chat text.
- **See:** [ADR 0066](../adr/0066-claude-through-nushis-go-agent.md).

### Claude's MCP servers

Claude runs stdio MCP commands as you, as with claude-agent-acp.

- **Writes:** `--mcp-config` names a 0600 file in a dedicated 0700 temporary folder. The agent removes it after Claude answers initialize. This keeps client environment values and headers, including tokens, out of command lines visible to other users through `ps`.
- **See:** claude-acp-go v0.4.0, which brought the file.

### Stopping claude

- **Runs:** Claude instances share the agent's process group. SIGTERM closes sessions like end of input. After `stopGrace` the daemon kills the group, including Claude, stdio MCP servers and hooks.
- **Not covered:** Claude's Bash commands, including background commands, lead separate groups. The daemon's group kill misses them. Claude Code 2.1.334 stops them itself.
- **See:** [Claude facts](../facts/claude.md).

### Claude's requests to the client

Only `claudeacp` calls the `claudeagent` control protocol.

- **Sends:** No credentials. The agent answers `oauth_token_refresh`, `host_auth_token_refresh` and `remote_control_work_secret` with “unsupported” without calling client callbacks. It omits the environment settings that invite those requests.
- **Limits:** Without `CanUseTool` a permission request gets an error. The agent declares no user dialog and answers none. It ignores withdrawn requests regardless of callback results.
  - Hook callbacks run only functions the caller registered at `initialize`. Unknown IDs return errors. Without `OnElicitation` the agent declines MCP elicitation. Only accept, decline and cancel qualify as valid answers.

### Claude's permission requests

- **Sends:** The agent forwards each permission request to the client and returns AskUserQuestion answers as tool input.
- **Limits:** It never grants permission itself. Missing answers, withdrawals, cancelled turns and options outside the offered set mean denial and stop the turn. It immediately denies requests from cancelled work.

### "Don't ask again" in Claude chats

- **Writes:** “Don't ask again” authorizes future calls. The agent returns Claude's suggested rules or saves its own rule in local project settings. It uses claude-agent-acp wording for each tool.
- **Limits:** Suggested rules must describe their full scope. An any-file rule requires a call inside the session folder. Folder rules must cover exactly one named folder.
  - The agent's own rule can cover a web request's domain, a skill or skill prefix, or all uses of a tool without rules (WebSearch, Agent).
  - The agent offers no rule if your ask rule matched, Claude forbade it or the rule would change session mode.
- **See:** `claudeacp/always.go`.

### MCP forms and pages in Claude chats

- **Sends:** Only forms and pages the client declares it supports. Both identify the server in `_meta.mcpServer`. The agent declines unsupported requests.
- **Limits:** Pages need a host, no username and HTTPS except for HTTP on loopback (localhost, 127.0.0.0/8 or ::1). The agent declines invalid links and logs the server name.

### Claude's mode, model and settings

- **Sends:** Only client choices for permission mode, model, effort, fast mode and main agent. If the session enables ultracode, effort updates include `ultracode: true` so Claude keeps it on.
- **Limits:** ExitPlanMode changes the session to your choice of Auto (supported models only), Accept edits or Manual.

### Claude's settings files

- **Reads:** Since claude-acp-go v0.4.0 the agent reads these keys from the files Claude merges, as claude-agent-acp does.

  ```
  effortLevel
  a model's own, under modelSettings
  ultracode
  fastMode
  agent
  ```

  | File | Location |
  | --- | --- |
  | Personal `settings.json` | `$CLAUDE_CONFIG_DIR` or `~/.claude` |
  | `.claude/settings.json` | Session folder, potentially from the repository |
  | `.claude/settings.local.json` | Session folder, potentially from the repository |
  | Managed settings on Mac | `/Library/Application Support/ClaudeCode/managed-settings.json` |
  | Managed settings on Linux | `/etc/claude-code/managed-settings.json` |
  | File in session `settings` | Relative to the session folder |

- **Limits:** The agent follows links to regular files up to 1 MiB. Values can change the options you see. Reading them runs no code.
- **Not covered:** The agent opens files before checking their type. A FIFO in `.claude/` can stall startup just as it can stall Claude's own read.

### Claude's auto-compact window

- **Reads:** The Context widget's “Auto-compact at” row uses `maxTokens`, `isAutoCompactEnabled`, `autocompactSource`, `autoWindow` and `autoWindowAhead` from `get_context_usage`. Nushi saves none of this to disk.
- **Sends:** A selection sends `/autocompact <value>` as a regular prompt (`auto`, `1m`, `500k`, `400k` or `300k`). The transcript keeps the command and reply.
- **Writes:** Claude's `/autocompact` writes `modelSettings.<model>.autoCompactWindow` in your `settings.json`, just like the terminal command. The setting outlasts the chat.
- **Limits:** Changes require an idle chat. The button explains when auto-compact is off or `CLAUDE_CODE_AUTO_COMPACT_WINDOW` controls the size. Choices exclude sizes above the model window when Claude reports it.
- **Not covered:** Local or project settings can override your choice. Claude omits the source file from the usage answer, so the command still saves the choice for other projects. A toast shows Claude's override message.
- **See:** [ADR 0092](../adr/0092-the-details-panel-is-claude-codes-rail.md), `internal/claude/contextusage.go`, `app/lib/chats/auto_compact.dart`.

### Claude's transcripts

- **Reads:** Under `$CLAUDE_CONFIG_DIR` or `~/.claude` the agent reads session and subagent transcripts for replay and the main transcript for its title. Listings use the start and end of each session in the requested folder or all folders if unspecified.
- **Writes:** A fork copies the session into the requested folder's history. Only `session/delete` removes the session transcript and folder wherever Claude stores them, after Claude exits.
- **Limits:** File access requires a UUID session ID to prevent path input.

### Claude session titles

- **Reads:** Claude's saved title.
- **Runs:** If missing, the agent requests `generate_session_title` once per session. The transcript records Claude's model call.
- **Sends:** The last 1,000 characters of prompts and answers to that call.

## Codex's Go agent

### Codex's ACP agent and its process

- **Runs:** Each Codex chat uses `codexacp` from `github.com/afrase/codex-acp-go` (`go.mod` specifies the version and `go.sum` records checksums). The daemon starts `nushid codex-acp` via `os.Executable` in the data folder with the login environment ([ADR 0048](../adr/0048-agents-start-with-the-login-shells-environment.md)).
  - `CODEX_PATH` names your `codex`. For npm installs, `codex.Native` finds the adjacent native binary. Nushi also passes `CODEX_MANAGED_PACKAGE_ROOT` and `CODEX_MANAGED_BY_NPM` from the launcher. On Windows Spawn handles an npm shim through Node and its script (`batchfile`).
  - `appserver.Exec` starts one `codex app-server` per agent as a direct child. On Unix, killing the agent's group also stops the server and children in that group. On Windows it sits below the agent in the process tree.
  - Since codex-acp-go v0.6.0 a size refusal during compaction triggers `codex debug models`.
- **Writes:** A temporary user-only file lists those models with text-only inputs for one compaction. It contains no secrets. The agent removes it and resumes normal thread settings.
- **Reads:** No Codex files directly. Nushi ignores `goAgents` and `codexGoAgent` in `settings.json` and drops them on the next write. Before v0.67.0 writes enabled `goAgents` for downgrades to v0.66.0.
- **Sends:** The agent discards app-server stderr except the last line and logs no prompt or chat text.
- **Limits:** Closing stdin prompts exit. After 2 s the agent kills only the app-server.
- **See:** [ADR 0142](../adr/0142-codex-through-nushis-go-agent.md).

### Codex sign-in through its Go agent

- **Runs:** Since codex-acp-go v0.3.0, `authenticate` checks login through `account/read` as codex-acp does. For `chat-gpt`, Codex starts login and the agent opens the supplied page via Mac `open`, Linux `xdg-open` in a separate session or the Windows URL handler.
- **Sends:** For `api-key` the agent can pass a key from request `_meta`, `CODEX_API_KEY` or `OPENAI_API_KEY` over app-server stdin (`account/login/start`). Nushi filters out this method ([ADR 0145](../adr/0145-agents-sign-in-through-their-own-login.md)).
- **Limits:** URLs require HTTP or HTTPS and a host. The agent waits for Codex to finish login and cancels when the request ends. Codex manages storage.

### Codex threads and MCP servers

- **Runs:** Each thread uses codex-acp config and trusts the session folder, loading `.codex/config.toml` ([ADR 0029](../adr/0029-warn-before-a-folder-runs-code-for-codex.md)). Codex runs client stdio MCP commands as you.
- **Sends:** Thread config carries server environment values and headers over app-server stdin, keeping them off the command line.
- **Limits:** Codex merges same-name servers into `mcp_servers.nushi`. Settings blocks additions under that name to protect Nushi tools ([Codex's MCP servers](mcp-and-skills.md#codexs-mcp-servers)).

### Codex's approvals, questions and forms

- **Sends:** The agent forwards approvals with Codex's choices to the client. Plan questions and MCP forms with fields use forms. Tool approvals and page requests use permission prompts with only server-allowed choices.
- **Limits:** The agent grants no approval and opens no pages. Withdrawn requests, unsupported answers and threads without a session return `cancel`. Clients without forms receive no plan question and Codex gets no answer.

## Other agents

### opencode's process

- **Runs:** Nushi finds and starts your `opencode acp` (2.0.0 or newer) like other CLIs. Its child server uses 127.0.0.1 with a random port and password.
  - Stop sends SIGTERM (`agentproc.StopBySignal`). After exit or the grace period, Nushi closes input and kills the group. Closing input first would leave shell commands running unsupervised. Stopping or sleeping a chat also stops background commands. Nushi cannot list or stop them individually.
- **Reads:** Only a running opencode lists, loads, forks or permanently removes sessions. Moves use its CLI as above. Nushi never reads `opencode.db`, which holds sessions and sign-ins.
- **Writes:** The tools key travels over stdin in `session/new`, `session/load` or `session/resume`. In 2.4.3 only the environment of `nushid tools-mcp`, a child of `opencode serve`, held the key. No opencode file contained it.
- **Sends:** Every session gets Nushi's MCP server ([ADR 0068](../adr/0068-an-agent-opens-a-preview.md), 2026-12-08). Scripts in `execute` call tools without individual prompts. Rules may prompt for the whole script without naming the tool. Calls appear only after it finishes.
  - `show` can open a page and `chat_read` can send another chat's text to the model provider. `chat_send`, `chat_new` and `chat_rename` can message, start or rename chats.
- **Limits:** Nushi offers only `compact`. Other advertised commands answer ACP immediately and start an unseen turn whose permission requests never arrive. Manually typed commands go as ordinary prompts.
- **See:** `internal/opencode`, [opencode facts](../facts/opencode.md).

### Freehand bridge

New chats require `freehand acp` 0.1.6 or newer. Discovery checks the version. Existing chats can still open on older versions whose MCP worker could import a project's `freehand/` or `json.py`. The `nushid freehand-acp` wrapper supplies model and effort choices because Freehand 0.1.3 lacked ACP config options.

- **Runs:** Discovery runs `freehand acp --help` with the `--version` time limit. It prints usage without writes and distinguishes ACP builds from PyPI 0.1.3, which lacks ACP.
  - Each chat starts its own bridge. Startup and reopen run `freehand models`, at most once every 30 s per bridge. Output stops at 4 MiB. Nushi kills the group after 10 s.
  - If `models.json` lacks a context window, `freehand --model=<model> … acp` checks Freehand's tables once per model per bridge within 10 s. An empty temporary folder serves as `FREEHAND_HOME` and session folder. The probe uses an unused loopback address, no personal data, login or prompt. Nushi removes the folder afterward.
  - `/compact` runs `internal/freehand/compact.py` with the Python interpreter from the first lines of your `freehand`. Starting in `/` avoids project imports. Stop kills it with the bridge group. Freehand uses its normal model, sign-in and data access to summarize, replaces the transcript and keeps the old one in the session folder.
  - On stop the bridge closes CLI input and waits 3 s (`agentproc.StopGrace`) before killing it, like Ante and Pi. The daemon kills the bridge group and children after 5 s. Before 2026-12-08 Freehand had all 5 s.
- **Reads:** The bridge reads regular files up to 64 MiB each, including `$FREEHAND_HOME/config.json`, `$FREEHAND_HOME/models.json`, `sessions/<id>/config.json` and, on model changes, `transcript.json`. It never reads `auth.json`.
  - Before prompts and after turns, tool calls, loads and model choices, it reads session `config.json` and `sessions/<id>/.state/meta.json`. It rejects links at the session, `.state` and file levels.
- **Sends:** ACP `usage_update` carries model window, last-call and session input tokens, cost and whether Freehand knows the cost. Failed turns also report status and reason from `meta.json`. Nushi masks likely keys and limits reasons to 2,000 characters. Compaction returns the summary, token count or similarly filtered error.
  - If `freehand acp` quits during load, the load error and bridge's last stderr line report the exit and relevant stderr line. The chat shows the masked, shortened `agentproc` notice.
- **Writes:** Model and effort changes atomically replace only `$FREEHAND_HOME/sessions/<id>/config.json` with the same mode. Failed reloads, including CLI exit, restore the file before the bridge exits. Only [Freehand's MCP servers](mcp-and-skills.md#freehands-mcp-servers) settings write global `mcp_servers`.
- **Limits:** The bridge checks IDs and uses one `os.Root` under `sessions/` for both files, writes and rollback without following links. A linked config means no session. A linked transcript counts as existing turns, blocking provider changes.

**Moves, forks and side chats**

- **Reads:** Under `$FREEHAND_HOME/sessions/<id>/` the bridge copies only `config.json`, `session.json`, `prompt.md`, `messages.json`, `transcript.json`, `.state/meta.json`, `.state/transcript.last_good.json` and `log/journal.jsonl`.
  - It includes regular files in `images/`, `image-blobs/` (0.1.6 attachments as sent) and `log/outputs/`. It skips snapshots, locks, harness logs and unknown files. After ID checks, any link along a copy path under the sessions root fails the fork.
- **Writes:** The bridge creates `$FREEHAND_HOME/.nushi-fork-<random>` (0700), writes `session.json` last and renames the folder to `sessions/<new id>`. It leaves the source alone. It updates `workdir` to the real path, recalculates `project_instructions` from Freehand trust for a different folder and redirects journal output paths to the copy.
- **Limits:** The bridge refuses active turns. It checks its own turns and probes `.state/session.lock` without taking it before copying and after loading. This catches terminal and other bridge activity, including separate move and fork processes. Windows lacks Freehand locking, so only local bridge turns count.
  - Before success, the CLI must load the copy and both config and session files must name the destination. Activity, failed checks or exit during load cause an error and cleanup of only the temporary or copied folder without following links. A side chat load shares the main bridge, so CLI exit there ends that bridge too.
- **Not covered:** Like oh-my-pi, Freehand retains forks. It lacks session deletion. Delete, Undo after Fork chat and closing side chats leave copies in `freehand sessions list`.

**Nushi tools**

- **Sends:** `session/new`, `session/load` and reloads after model or effort changes supply the MCP server ([ADR 0068](../adr/0068-an-agent-opens-a-preview.md), 2026-12-08). The bridge keeps the key in memory for reloads. Freehand keeps it in memory and passes it to a worker on stdin. Only `nushid tools-mcp` receives it in the environment. It stays off command lines.
- **Writes:** `session.json` and `.state/acp-mcp.json` store only the server name and socket path. The socket lives in `/tmp/freehand-acp-<random>` (0700) until session close.
- **Limits:** `bash` runs `freehand mcp call` without asking, like any command. Each command appears after execution. `show` opens pages, `chat_read` sends another chat's text to the provider and `chat_send`, `chat_new` and `chat_rename` message, start and rename chats.
- **Not covered:** Any process running as you can use the open socket or the key in the tools environment. The MCP page blocks a personal `nushi` server. Adding one from a terminal still prevents Freehand sessions from starting in Nushi.
- **See:** `internal/freehand` (`copy.go`, `fork.go` for the fork), [ADR 0014](../adr/0014-moving-a-chat-forks-it.md)'s amendment of 2026-12-11 on Freehand, [Freehand facts](../facts/freehand.md#moving-a-session).

### Antigravity's process

Nushi finds `agy acp` 1.5.25 or newer through normal discovery or the installer's `~/.local/bin`. Processes sharing a home can pick up each other's conversations (agy issue 1872).

- **Runs:** `agy --version` gets only `PATH`, `HOME` and `AGY_CLI_DISABLE_AUTO_UPDATE=true` to prevent updates. `agy acp --disable-telemetry` uses normal startup with the same process-local update setting unless your environment specifies it. It listens on two random localhost ports.
- **Writes:** Nushi leaves `~/.gemini` alone. agy writes one SQLite file per conversation and a `bin/agentapi` script in `~/.gemini/antigravity-cli`.
  - agy adds its working folder as a second workspace for every session. In 1.5.25 it loaded hooks and MCP servers there and wrote without asking in Accept edits.
  - Nushi starts it in `antigravity` under the data folder. Each start makes subfolders writable, empties the folder without following links and fails if cleanup fails. Mode 0500 blocked unprompted writes in testing. An allowed command can still write there until the next cleanup. Windows supports only cleanup.
- **Reads:** With `"modelProvider": "gemini"`, agy can sign itself in using `GEMINI_API_KEY` from your login shell. Nushi offers only agy's own browser logins. agy opens the browser and waits. Nushi omits Gemini API key and Agent Platform methods and handles no key itself.

**Concurrent sessions**

- **Runs:** After sign-in a fresh process can resume apparently unfinished conversations without a watching client and call the model. This includes active turns elsewhere and processes that ended mid-turn or just after an answer. Their folder hooks then run in the new process's own turns without a trust card.
  - Tests saw this with API keys on 1.5.25 and 1.5.26. Four browser-login attempts on 1.5.26 and Nushi's own run did not reproduce it.
- **Limits:** All daemon starts, reopens, session listings and sign-ins share `antigravity.Gate` ([ADR 0164](../adr/0164-antigravity-chats-wait-before-agy-signs-in.md)). The first session request or `authenticate` waits until other turns ended at least 10 s ago. After 2 minutes startup reports failure.
  - Other prompts wait through sign-in and 2 s beyond it. Graceful shutdown cancels turns and delays input closure until 10 s after the last turn, waiting at most 20 s.
  - In a signed-in 1.5.26 dev test, the second start waited through the first command and proceeded 12 s after Stop. Each chat ran only its own hooks.
  - A process death during a turn blocks other sign-ins and names the session until that chat or a fork reopens. The new process resumes it in the chat folder, including side chat turns.
  - Each chat gets a separate process because 1.5.26 shared every folder's hooks across all sessions in one process. Sessions queries an existing chat process (`model.HarnessInfo.ListsFromAny`) and starts one only if necessary.
- **Not covered:** The gate keeps no disk state. Chat deletion or daemon exit forgets unfinished turns. The next sign-in can resume them with their hooks. Terminal and other daemon processes can pick up Nushi turns and vice versa. Commands agy starts as daemons lead independent process groups and survive agent shutdown or sleep. Nushi neither records nor stops them.
- **See:** [ADR 0145](../adr/0145-agents-sign-in-through-their-own-login.md), `internal/antigravity`, [Antigravity facts](../facts/antigravity.md).

### Deshi in the daemon

Deshi is a Go library that runs in the daemon's own process, on macOS and Linux ([ADR 0173](../adr/0173-an-agent-in-the-daemons-own-process.md)). It asks nothing before a command, so what its model says runs with your rights. What goes wrong in it goes wrong in the daemon.

- **Runs:** every shell command the model asks for, with no prompt, no mode and no sandbox, in the chat's folder and the agents' environment (your login shell's, secrets included). Each leads a process group of its own. Nushi's trust card has nothing to show for it ([Deshi](trust.md#deshi)).
- **Runs:** `/usr/bin/security` on the Mac, to read a connection's key. Never when the connection names a variable for its key.
- **Runs:** Nushi's own tools, with no prompt: a page opens beside the chat, a dev server of the folder starts, another chat gets a message, a Jira issue a comment. They are Go calls in the daemon, with the key the chat has for them ([ADR 0043](../adr/0043-an-mcp-server-of-nushis-own-for-a-chats-tools.md)). No program is started, and the key is in no environment.
- **Reads:** `$DESHI_HOME`, else `~/.deshi`: connections, model lists and chats. The images of its history through an `os.Root` of that chat's folder, regular files only, 8 MiB each and 32 a message at most.
- **Writes:** the same folder (0700, files 0600). A chat's log holds all that was said and printed, secrets included.
- **Sends:** the chat to the server of the connection you picked: your messages, attached images, the commands and their output, the repository's `AGENTS.md`. Attached files go as their paths.
- **Sends:** to the address a connection names, plain `http` too, for a server on your own machine or network. The key and the chat then go unencrypted.
- **Sends:** what Nushi's tools give: another chat's transcript when the model reads one, a dev server's output, an issue's text. The list of these tools and the text of `deshi.prompt` and `deshi.instructions` go with every chat.
- **Sends:** a compaction and a drafted commit message send the whole chat there once more, the second with the diff that Draft with the agent shows it.
- **Limits:**
  - The library reads the key for a request itself. Nushi's own code never gets it, and it is in no log, event, error or file of Nushi's: the library takes it out of a server's words, which Nushi then cleans of hidden characters and cuts to 500 bytes.
  - A session that nobody sees has a key without `chat_send`, `chat_new` and `chat_rename`, and no `ask`. A question reaches only a chat or side chat that is open in Nushi.
  - Text in a question, its previews too, is the model's. The answer goes only to that chat.
  - A tool's picture is decoded and made small as an attached one is, or left out.
  - A running command's output shows its last 64 KiB. The library keeps 1 GiB of it at most.
  - Rewind, compact, fork and move take only a point or a chat that the library knows. Rewind changes no file. What was rewound or summed up stays in the chat's log until Delete. Nushi's record of the chat keeps the file paths and the sender of the last 100 messages that were rewound, for Undo, also until Delete.
  - A development daemon (`NUSHI_DATA`, `make run`) keeps to `deshi` in its data folder unless `DESHI_HOME` is set.
  - Delete removes the chat's folder, after its commands were stopped.
  - Stop ends the turn and its command. A command in the background has a Stop of its own.
- **Not covered:**
  - Any program that runs as you can read the stored keys without a prompt, a command of the agent's too. A key taken from a variable is in the environment of every command.
  - A command left behind by a crash of the daemon runs on until its chat is next opened.
  - A command can reach the daemon's own socket and token file, as any agent's can ([ADR 0024](../adr/0024-the-agent-can-read-the-token.md)).
- **See:** [ADR 0173](../adr/0173-an-agent-in-the-daemons-own-process.md), `internal/deshi`, [Deshi facts](../facts/deshi.md).

### Deshi's connections

Settings › Model providers sets up the model servers Deshi works with: an address and a key each. A wrong address would send the key and the chats to somebody else. `ListConnections`, `SaveConnection`, `DeleteConnection` and `TestConnection` are macOnly.

- **Reads:** `connections.json` and `models.json` in Deshi's folder, through the library. The login shell's environment again, when the page opens and its last reading is older than a minute, and at each check of a provider that names a variable or has headers (the page's own checks take a reading less than a minute old).
- **Writes:** the same two files, and `catalog-<hash>.json`, the copy of the public list. The pasted key to the login keychain on the Mac, the Secret Service on Linux, under `deshi`, never to a file.
- **Runs:** `/usr/bin/security` on the Mac, to keep and to delete a key.
- **Sends:** opening the page asks every provider's list of models once (`<address>/v1/models`, or `<address>/models`), with its key and its headers, and each Add, Save and Check again asks that one's. The key goes only where the chats on that provider go. Nothing asks while the page is closed, but for a check already on its way.
- **Sends:** the key as `Authorization: Bearer` or as `X-Api-Key`. A server that refuses it gets the same request once more with the key in the other header. It is the same scheme, host and port. A header of the connection's own goes in place of one of that name.
- **Sends:** each chat's id as `X-Session-Id` with its requests, by which a gateway can group what it records, and the key once more to `/v1/model/info` and `/model_group/info` of a server whose list leaves out a window or the efforts. The same scheme, host and port.
- **Sends:** a request to `https://models.dev/api.json` for the public list of models, unless `deshi.modelsDev` is off. At most once a day, as a Deshi chat opens, a provider is checked or the setting is turned on. It says `deshi` as its User-Agent and the etag of the copy, with no key, cookie, provider, model or name. models.dev sees the computer's address.
- **Limits:**
  - The public list only fills in effort levels, sizes and which API to try first. It never names an address or a key's place. It is https with its redirects, 32 MiB and 50,000 models at most, and an effort is a short plain word. A wrong entry costs a refused request.
  - No answer has a key. The page only learns that one is stored.
  - A stored key belongs to its scheme, host and port. With another one the library deletes it, and Nushi removes the connection's headers, which may hold a secret too.
  - What is refused is refused without its words, as a key may be pasted into any field. The library takes the key out of a server's words.
  - An address is `http` or `https`, with no user, password, `?` or `#`. Redirects to another host are refused.
  - A name has 64 characters at most, an address and a variable 2 KiB, a key 16 KiB. A connection has 200 typed models at most, an id of 256 bytes each. A check ends after 30 s.
- **Not covered:**
  - Plain `http` sends the key unencrypted. The page says so.
  - Any program that runs as you can change `connections.json`, and read a stored key ([Deshi in the daemon](#deshi-in-the-daemon)). The page says that of the key.
  - Deleting a connection doesn't revoke its key at the vendor.
- **See:** `internal/api/connections.go`, `internal/deshi/connections_unix.go`, `app/lib/connections/`.

## Sign-in and stopping

### Agents' sign-in

On the Mac only, Nushi can start an agent's own sign-in. `SignInAgent` is macOnly.

- **Runs:** only on a click. The daemon starts a process of the agent as a chat's starts, and asks it to `authenticate` with a method it listed.
  - Only a method the agent runs itself: ACP's agent kind.
  - None with `_meta` asking for a key or a gateway.
  - None its row leaves out.
  - The agent's own login does the rest. Codex opens the browser.
- **Sends:** no credential. Nushi sees none.
- **Writes:** none of the agent's config. What the agent stores is its own.
- **Writes:** to the log, the agent and the method's id. For a sign-in that failed, also the error the agent gave.
- **Limits:**
  - The process and its group are stopped once it answers, the call ends, or 10 minutes pass.
  - One at a time per agent.
- **Not covered:** on Linux, Codex's Go agent opens its sign-in page through Nushi's opener, `xdg-open` in a session of its own.
  - So a browser it starts isn't in that group, and outlives the stop.
  - On the Mac, `open` hands the page to LaunchServices.
- **See:** [ADR 0145](../adr/0145-agents-sign-in-through-their-own-login.md).

### Stopping a background command or a workflow

Stop asks the agent to end the task. Nushi signals no process of the agent's for it.

- **Sends:**
  - To Claude's Go agent, a stop for the task by its id (`_session/stopTask`, claude's `stop_task`).
  - An agent without that call is asked in a prompt to call its `TaskStop`.
- **Reads:** whether a command runs, and how it ended, from Claude's task status, where Claude sent it.
  - That is `_meta.claudeCode.task` on the command's call, from claude-acp-go v0.5.0 on.
  - It is read from the agent's own updates, nothing more on disk.
- **Reads:** only where no status was heard, the command lines of the processes below a chat's agent.
  - Through `kern.procargs2`, or `/proc` on Linux.
  - The user's own processes only. Never logged.
  - This tells whether a command whose output file shows Claude's end line still runs.
  - It is checked once the file has stopped growing after the line.
  - The command's shell, the leader of a process group below the agent, runs exactly the call's command.
- **Not covered:**
  - An agent could start a process whose command line mimics its command. It can only keep its own command's row running that way.
  - An agent's status could as well call its own command ended, or keep it running. The row is the agent's to tell either way.
- **See:** [ADR 0065](../adr/0065-nushi-stops-background-commands-itself.md)'s amendment of 2026-11-25, [ADR 0130](../adr/0130-claudes-task-status-ends-a-background-command.md).

## Prompts and titles

### Words Nushi puts in a prompt

Nushi adds none of its own words to a prompt. The daemon's notes go in as bare tags, with checked values.

- **Sends:** the daemon's notes as bare tags, `<nushi-NAME k="v"/>`.
  - Each is its own text block before the user's, never merged into it.
  - A note says a branch was renamed or switched, the chat moved, the user stopped a background command, or the user edited a file in the preview.
- **Limits:** each value is one of these:

  | Value | Allowed |
  | --- | --- |
  | Branch name | what git accepts (`check-ref-format --branch`), after Nushi's own rules: no spaces, control characters or `..` |
  | Task id | letters, digits, `_` and `-` |
  | Path | no control or format character |
  | Folder | no line break; a folder's name may hold an emoji's joiner or a tab |

- **Limits:** `&` `"` `<` `>` in each value are written as entities, so none ends the tag early.
- **Limits:** a user's message the agent replays loses a leading run of such tags.
  - It also loses a leading run of the sentences Nushi sent as notes until 2026-11-23.
  - So sessions stay resumable.
- **See:** [ADR 0016](../adr/0016-a-worktree-per-chat.md)'s second amendment, [ADR 0084](../adr/0084-a-code-block-runs-in-your-terminal.md)'s amendment of 2026-11-23.

### Pinned messages' titles

Pinning one of the agent's messages in a Claude chat asks the chat's own claude for a short title. The title is model text.

- **Sends:** the message's first 2,000 characters to the chat's own claude.
  - Through the Go agent's `_session/generateTitle`.
  - That is claude's `generate_session_title` with `persist: false`.
  - It calls claude's fast model, on the user's own login.
  - It keeps nothing in the transcript and renames nothing.
- **Limits:**
  - It runs in the background while the chat's agent runs. Never when it doesn't.
  - Never another chat's text.
  - Never with another agent. Those get the title made from the message alone.
  - The title is kept one line, printable, about 40 characters (`agentTitle`).
- **Writes:** the title, to the chat's record. It is shown as plain text only.
- **Writes:** nothing of the title or the message to the log. A failure logs its error.
- **See:** [ADR 0085](../adr/0085-pinned-messages-kept-by-the-daemon.md).

## Side chats

### A side chat's mode

The mode is the agent's permission control, and a side chat runs tools in its chat's folder as the chat does.

- It starts in its chat's mode, and on its picks.
  - The mode is set on its session as on any open of a chat's, as Fork chat does.
  - It is read once its session has forked.
- **Limits:**
  - None opens while the chat reopens, moves or rewinds. Meanwhile the agent reports the new session's defaults until the chat's mode is back on it.
  - If the agent refuses the mode, the side chat shows the mode the agent reports, never the chat's.
  - A mode picked in it changes only its session.
  - It changes neither its chat's mode nor the mode new chats start in (`agents.json`).
  - Keep as chat keeps it.
- **See:** [ADR 0060](../adr/0060-a-chat-keeps-its-picks.md)'s amendment, 2026-11-05.

## Developer tools

### Recording claude for the parity tests

`make claude-record` is a developer's tool. Nothing of it is in the daemon.

- **Runs:**
  - The `claude` named by `CLAUDE_TEE_REAL`, never one found by itself.
  - Under Nushi's Go agent, `bin/nushid claude-acp`, built by the target.
  - The scenarios recorded until 2026-11-03 ran the Node adapter.
- **Runs:** with none of the caller's environment but `PATH`, so no login, settings or account of the caller's takes part:
  - a throwaway `HOME`, `CLAUDE_CONFIG_DIR` and `TMPDIR`
  - a dummy `ANTHROPIC_API_KEY`
  - `ANTHROPIC_BASE_URL` at `fakeapi`
  - the CLI's nonessential traffic, telemetry, error reports and updates off
- **Limits:** `fakeapi`:
  - listens on loopback only
  - refuses a key shaped like a real one (`sk-ant-…`), never logged
  - logs each call's path, model and answer, not its content
- **Writes:** `claude-tee` writes a cassette, 0600.
  - It holds the environment's names, never values.
  - It holds no values of any `env` or `headers` object in claude's arguments or frames, only their names. That covers MCP servers' tokens and the settings' env.
  - The recorder copies the good ones into testdata.
- **Writes:** the recordings keep claude's transcripts of the run (`history/`, from the throwaway config folder).
  - Never its `memory/`.
  - They hold only what the scripts and the fake API said, and the run's throwaway paths.
- **Limits:**
  - The agent's process group is stopped at the end of each run, so no `claude` outlives it.
  - A failed run's throwaway folder is kept in the temp folder for a look.
  - A scenario's `kill` step stops a process group only below the agent the run started (`proctree`). Never one found elsewhere.
- **Not covered:** what claude and the agent say is recorded as is. So a scenario's scripts must hold nothing secret.
