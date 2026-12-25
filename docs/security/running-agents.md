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

The daemon runs Nushi's own Go agent, `claudeacp`, for every Claude chat. It runs your `claude` with your environment, so a mistake here runs as you.

- **Reads:** no credentials itself.
- **Runs:**
  - Itself as the agent: `nushid claude-acp`, through `os.Executable`, in the data folder.
  - With the chat's environment, the login shell's ([ADR 0048](../adr/0048-agents-start-with-the-login-shells-environment.md)).
  - With `CLAUDE_CODE_EXECUTABLE` naming the `claude` found on `PATH`.
  - The user's `claude` once per session, in the session's folder.
  - It passes `--allow-dangerously-skip-permissions`, so the client may switch to bypass later. Claude's own settings can still forbid it.
- **Sends:** to `claude`:
  - the agent's environment plus `_meta.claudeCode.options.env`
  - the client's MCP servers, through a file (see below)
  - settings; a JSON `settings` still goes on the command line
- **Sends:** its stderr, claude's included, to the log through the agents' redaction, at INFO.
- **Limits:**
  - The session's folder must be absolute and a folder, else it is refused.
  - No `--allow-dangerously-skip-permissions` as root without `IS_SANDBOX`.
  - The log takes a session's stderr at most 20 lines at once, then 2 a second.
  - Each line is cut at 1 KiB, and the rest counted.
  - It logs no prompt or text.
- `settings.json`'s old `claudeGoAgent` is ignored.
- **See:** [ADR 0066](../adr/0066-claude-through-nushis-go-agent.md).

### Claude's MCP servers

Stdio MCP servers are commands claude runs as you, as with claude-agent-acp. Their env values and headers can hold tokens.

- **Writes:** the client's MCP servers to a 0600 file, in a 0700 temp folder of its own. `--mcp-config` names it.
- The file is removed once claude has answered initialize.
- This keeps env values and headers, tokens included, off claude's command line. There `ps` would show them to any local user.
- **See:** claude-acp-go v0.4.0, which brought the file.

### Stopping claude

The daemon stops claude by killing the agent's process group. What is outside that group outlives the kill.

- **Runs:** every claude in the agent's own process group.
- The daemon kills that group when an agent overstays `stopGrace`. This ends every claude, its stdio MCP servers and its hooks.
- SIGTERM closes the sessions as stdin's end does.
- **Not covered:** claude's Bash commands, background ones included. Each leads a group of its own, out of the kill's reach.
- Claude Code 2.1.334 kills them itself as it stops.
- **See:** [Claude facts](../facts/claude.md).

### Claude's requests to the client

Claude can send requests back to Nushi's agent through `claudeagent`'s control protocol. Only `claudeacp` calls it. Some ask for credentials or permission.

- **Sends:** never a credential.
  - Requests for credentials are always answered "unsupported", never passed to the caller's callback.
  - These are `oauth_token_refresh`, `host_auth_token_refresh` and `remote_control_work_secret`.
  - The environment that would invite them is never set.
- **Limits:**
  - A permission request with no `CanUseTool` gets an error, never an allow.
  - A user dialog gets no answer. None is declared.
  - A request claude withdraws gets no answer either, whatever its callback returns.
  - A hook callback runs only a function the caller registered in `initialize`. An unknown id gets an error.
  - An MCP elicitation with no `OnElicitation` is declined.
  - An answer that isn't accept, decline or cancel is an error, never an accept.

### Claude's permission requests

Every permission claude asks for goes to the client. The agent never allows anything itself.

- **Limits:**
  - No answer is a deny that stops the turn. That covers a withdrawn request, a cancelled turn, and an option it didn't offer.
  - A request from work a cancel stopped is denied at once.
  - AskUserQuestion's answers go back as the tool's input.

### "Don't ask again" in Claude chats

Picking "don't ask again" writes a rule that allows future calls. A rule that says more than it shows would allow more than the user meant.

- **Writes:** one of these, worded per tool as claude-agent-acp words it:
  - the rules claude itself suggested, sent back to claude
  - or, as claude-agent-acp does, a rule of its own, kept in the project's local settings
- **Limits:** claude's suggested rules are offered only where their words say no less than they allow.
  - A file rule for any file only for a call in the session's folder.
  - Folder rules only when they reach one folder, named.
- **Limits:** Nushi's own rule is one of these:
  - a fetch's domain
  - a skill, or its prefix
  - any use of a tool with no rules of its own (WebSearch, Agent…)
- **Limits:**
  - None when an ask rule of the user's matched, or claude said not to.
  - Never one that would change the session's mode.
- **See:** `claudeacp/always.go`.

### MCP forms and pages in Claude chats

An MCP server can ask the user to fill a form or open a page. A page link could point anywhere.

- **Sends:** a form or page to the client only if the client declares that kind. Else it is declined.
- **Limits:**
  - A page only when it is https, or http on a loopback host.
  - The loopback hosts are localhost, 127.0.0.0/8 and ::1.
  - It must have a host and no user name in it.
  - Else it is declined and logged with the server's name.
  - Forms and pages both carry the server's name in `_meta.mcpServer`.

### Claude's mode, model and settings

The agent sets claude's mode, model and settings. The mode is the agent's permission control.

- It changes claude's mode, model and settings only as the client sets them. The settings are effort, fast mode and main agent.
- It sends an effort with `ultracode: true` when the session's settings turned ultracode on. Else claude would turn it off.
- Leaving plan mode (ExitPlanMode) switches claude, for the session, to the mode the user picked.
- The user picks from Auto (on a model that has it), Accept edits and Manual.

### Claude's settings files

The agent reads claude's settings as data, to show the options it follows. A repository can hold one of these files.

- **Reads:** only these keys:
  ```
  effortLevel
  a model's own, under modelSettings
  ultracode
  fastMode
  agent
  ```
- **Reads:** from the files claude merges, as claude-agent-acp reads them (since claude-acp-go v0.4.0):

  | File | Where |
  | --- | --- |
  | The user's `settings.json` | `$CLAUDE_CONFIG_DIR`, else `~/.claude` |
  | The session folder's `.claude/settings.json` | the repository's text, which claude reads too |
  | The session folder's `.claude/settings.local.json` | the repository's text, which claude reads too |
  | Managed settings, Mac | `/Library/Application Support/ClaudeCode/managed-settings.json` |
  | Managed settings, Linux | `/etc/claude-code/managed-settings.json` |
  | A settings file the session's `settings` names | from its folder |

- **Limits:**
  - A regular file only.
  - At most 1 MiB.
  - Its link is followed.
  - So a settings file can make an option show another value, but it runs nothing.
- **Not covered:** it opens each file before checking it is a regular file. So a FIFO in a folder's `.claude/` holds the session's start, as it would claude's own read.

### Claude's auto-compact window

The Context widget's "Auto-compact at" row sets when Claude summarizes on its own. It does it the way a user would in a terminal, through Claude's own `/autocompact`. That command changes a setting of Claude's that outlives the chat.

- **Reads:** the window from claude's `get_context_usage` answer, which the widget already asks: `maxTokens`, `isAutoCompactEnabled`, `autocompactSource`, `autoWindow` and `autoWindowAhead`. Nushi keeps none of it on disk.
- **Writes:** nothing. Claude writes the pick into the user's `settings.json` (`modelSettings.<model>.autoCompactWindow`), as for the same command typed.
- **Sends:** `/autocompact <value>` as an ordinary prompt on a pick, the value one of Claude's own: `auto`, `1m`, `500k`, `400k` or `300k`. The command and Claude's reply stay in the transcript.
- **Limits:**
  - A pick only while the chat is idle.
  - None while `CLAUDE_CODE_AUTO_COMPACT_WINDOW` holds the window, or while auto-compact is off: the button is disabled and says why.
  - A size above the model's whole window is not offered when Claude's answer shows that window.
- **Not covered:** a project's or a local settings file can hold a size that outranks the pick. Claude's answer doesn't say which file holds it, so the pick still goes, Claude still saves it for every other project, and a toast shows Claude's reply naming the override.
- **See:** [ADR 0092](../adr/0092-the-details-panel-is-claude-codes-rail.md), `internal/claude/contextusage.go`, `app/lib/chats/auto_compact.dart`.

### Claude's transcripts

The agent reads, forks and deletes claude's transcripts. A request names a session by its id.

- **Reads:** in `$CLAUDE_CONFIG_DIR`, else `~/.claude`:
  - a session's own transcript, and its subagents', to replay a load to the client
  - the start and end of the folder's sessions, to list them; every folder's when the client names none
  - the session's own, for its title
- **Writes:** only a fork: the session's copy, into the request's folder's history.
- **Writes:** deletes only on `session/delete`. It deletes that session's transcript and folder, after its claude has exited, wherever claude keeps them.
- **Limits:** a session id must be a UUID to name a file. So a request can't name a path.

### Claude session titles

The agent shows the title claude keeps, or has claude make one. Making one sends part of the chat to a model call.

- **Reads:** the title claude keeps.
- **Runs:** when there is none, it asks claude once a session to make one (`generate_session_title`). That is a model call of claude's, kept in the transcript.
- **Sends:** the last 1,000 characters of the prompts and answers, to that call.

## Codex's Go agent

### Codex's ACP agent and its process

The daemon runs `codexacp`, of the module `github.com/afrase/codex-acp-go`, for every Codex chat. Its version is pinned by `go.sum`.

- **Runs:**
  - Itself as the agent: `nushid codex-acp`, through `os.Executable`, in the data folder.
  - With the chat's environment, the login shell's ([ADR 0048](../adr/0048-agents-start-with-the-login-shells-environment.md)).
  - With `CODEX_PATH` naming the user's `codex`.
  - When npm installed `codex`, that is its native binary, found beside it in the same install (`codex.Native`).
  - Then it also passes the launcher's `CODEX_MANAGED_PACKAGE_ROOT` and `CODEX_MANAGED_BY_NPM`.
  - One `codex app-server` per agent, as the agent's plain child (the library's `appserver.Exec`).
  - On Unix, in the agent's own process group. So the daemon's kill of the agent's group takes the app-server and what Codex started in it.
  - On Windows, below the agent in its process tree.
  - On Windows an npm shim runs as node and its script (`batchfile`, Nushi's Spawn).
  - `codex debug models`, when a compaction was refused as too large (codex-acp-go v0.6.0).
- **Writes:** then a temp file only the user can read, with that list of models set to take text alone. It holds no secret and is removed; Codex opens the chat's thread with it for one compaction, then as before.
- **Reads:** no file of Codex's.
- **Sends:** the app-server's stderr is dropped but for its last line. It logs no prompt or text.
- **Limits:** the app-server exits once its stdin closes. It alone is killed 2 s after.
- `settings.json`'s old `goAgents` and `codexGoAgent` are ignored, and gone at its next write. Until v0.67.0 each write set `goAgents` on, so v0.66.0 ran Codex the same way if a beta's user went back to it.
- **See:** [ADR 0142](../adr/0142-codex-through-nushis-go-agent.md).

### Codex sign-in through its Go agent

Since codex-acp-go v0.3.0 the agent signs Codex in on `authenticate`, as codex-acp does. A key or a login page passes through it.

- **Runs:** it asks the app-server whether Codex has a login (`account/read`).
- **Sends:** for `api-key`, a key from the request's `_meta`, or the agent's `CODEX_API_KEY` or `OPENAI_API_KEY`.
  - The key goes to the app-server over its stdin (`account/login/start`).
  - Nushi never asks for this method ([ADR 0145](../adr/0145-agents-sign-in-through-their-own-login.md)'s filter).
- **Runs:** for `chat-gpt`, Codex starts its login. The agent opens the page Codex gives in the browser.
  - `open` on the Mac.
  - Nushi's own `xdg-open`, in a session of its own, on Linux.
  - The URL handler on Windows.
- **Limits:**
  - Only an http(s) URL with a host is opened.
  - It waits for Codex to say the login ended, and cancels it when the request ends.
- What Codex stores is its own.

### Codex threads and MCP servers

Each Codex thread opens with the agent's config. It can load the folder's own Codex config and run MCP servers as you.

- **Runs:** each thread opens with codex-acp's config.
  - The session's folder is trusted, so its `.codex/config.toml` loads ([ADR 0029](../adr/0029-warn-before-a-folder-runs-code-for-codex.md)).
  - The client's MCP servers are passed. Stdio ones are commands Codex runs as you.
- **Sends:** MCP servers' env values and headers go to Codex in the thread's config, over the app-server's stdin. Never on a command line.
- **Limits:** Nushi's own tools server is `mcp_servers.nushi` in the thread's config. Codex merges a server of yours of that name into it, so Settings refuses to add one ([Codex's MCP servers](mcp-and-skills.md#codexs-mcp-servers)).

### Codex's approvals, questions and forms

Every approval Codex asks for goes to the client. The agent answers none itself.

- **Sends:** to the client:
  - An approval, as a permission request, with Codex's own decisions as the options.
  - Plan mode's questions, as a form.
  - An MCP server's form with fields, as a form.
  - A tool's approval or a page to open, as a permission request with only the options the server lets it keep.
- **Limits:**
  - A withdrawn request, as when the turn is cancelled, is Codex's `cancel`.
  - So is a request the client can't answer.
  - A request of a thread with no session is refused the same way.
  - A client without forms gets no plan mode question. Codex hears no answer.
  - The agent opens none of their pages.

## Other agents

### opencode's process

Nushi runs your `opencode acp`, 2.0.0 or newer, found and started as every agent is. While it runs it keeps a server child of its own on 127.0.0.1, with a random port and password.

- **Runs:** stopping sends SIGTERM (`agentproc.StopBySignal`).
  - It closes its input and kills its group only once it has exited, or after the grace.
  - Its input closing alone makes it exit at once. That would leave every shell command it ran, background ones too, running with nothing over them.
  - So stopping the agent ends its background commands, a chat going to sleep included.
  - Nushi neither lists them nor stops one alone.
- **Reads:** never opencode's store: `opencode.db` in its data folder, which holds every session and its sign-ins.
  - Its sessions are listed, loaded, forked and deleted only by asking a running opencode, and moved only through its CLI (Moving an OpenCode chat, above).
  - Delete deletes one for good.
- **Writes:** the chat's tools key goes in the `session/new`, `session/load` or `session/resume` request over opencode's input.
- **Limits:** the key ends only in the env of `nushid tools-mcp`, a child of `opencode serve`. No file of opencode's holds it (seen with 2.4.3).
- **Sends:** Nushi's MCP server, so Nushi's tools, on every session it opens ([ADR 0068](../adr/0068-an-agent-opens-a-preview.md)'s amendment of 2026-12-08).
  - opencode calls them from a script in its `execute` tool, and asks nothing; where your rules ask, the ask is for the whole script, never naming the tool.
  - So a page `show` opens runs unasked, `chat_read` sends another chat's text to opencode's model provider unasked, and `chat_send`, `chat_new` and `chat_rename` message, start and rename chats unasked.
  - Each inner call shows only once the script ended.
- **Limits:** of the commands it advertises, only `compact` is offered.
  - The others answer at once over ACP, then run a turn Nushi doesn't see.
  - That turn's permission requests never arrive.
  - One typed by hand goes out as any prompt does.
- **See:** `internal/opencode`, [opencode facts](../facts/opencode.md).

### Freehand bridge

Nushi runs your `freehand acp`, 0.1.6 or newer (an older one started its MCP worker with the chat's folder on Python's import path, so a project's `freehand/` folder or `json.py` ran in its place; the version is checked where agents are found, so new chats need it and a chat you already have still opens on an older one), through its thin ACP wrapper `nushid freehand-acp`, found and started as every agent is. Freehand 0.1.3 has no ACP config options, so the wrapper offers the model and reasoning-effort pickers itself.

- **Runs:** `freehand acp --help` when Nushi finds the agents, bounded as `--version` is, to tell a Freehand with `freehand acp` from the PyPI release of 0.1.3, which has none; it prints its usage and writes nothing.

- **Runs:** `freehand models`, 10 s at most, in a process group of its own that is killed whole at the time limit, its output capped at 4 MiB.
- **Runs:** `freehand --model=<model> … acp`, 10 s at most, once a model in one bridge, to learn a model's context window from Freehand's own tables when `models.json` has none. It opens a session in an empty temp folder given as `FREEHAND_HOME` and as its folder, removed after, with a loopback address nothing listens on as its service: it reads and writes nothing of yours, uses no sign-in, and sends no prompt.
- **Limits:** `freehand models` at most once every 30 s in one bridge. Each chat runs a bridge of its own, so every chat that starts or reopens runs `freehand models` once.
- **Reads:** `$FREEHAND_HOME/config.json` and `$FREEHAND_HOME/models.json`, regular files only, 64 MiB at most.
- **Reads:** never `auth.json`.
- **Reads:** a session's `sessions/<id>/config.json`, and on a model pick its `transcript.json`, regular files only, 64 MiB at most.
- **Reads:** to say how full a chat's context is and what it has cost, before a prompt and after a turn, a finished tool call, a load or a model pick, that `config.json` and `sessions/<id>/.state/meta.json`, for a few numbers (the model's window, the last call's input tokens, the session's input tokens and cost, and whether the cost is known), which go to Nushi as ACP's `usage_update`; after a failed turn, also that `meta.json`'s status and reason, what looks like a key masked and cut to 2,000 characters, as the turn's error; neither the session's folder nor its `.state` may be a link, and no file that is one is read.
- **Runs:** on `/compact`, a script of Nushi's own (`internal/freehand/compact.py`) with the Python your `freehand` runs on, read from the first lines of that program. It has Freehand's own code summarize the chat with the chat's model and sign-in, and Freehand then replaces the session's transcript and keeps the old one in the session's folder. It starts in `/`, not the chat's folder, so a project's own Python files can't run in place of Freehand's; it stays in the bridge's process group and a Stop kills it. What Freehand reads for a model call, its sign-in included, the script's process reads as Freehand does; Nushi gets back the summary, a token count or why it failed, masked and cut as a failed turn's reason is.
- **Writes:** on a model or effort pick, only `$FREEHAND_HOME/sessions/<id>/config.json`, written whole and atomically, keeping its mode.
- **Limits:** the session id is checked first and the session's folder must not be a link; both files are opened, and the change and its rollback written, inside one `os.Root` of `sessions/`, and no link is followed: a `config.json` that is a link counts as no session, a `transcript.json` that is one as a session with turns (a provider switch is refused).
- **Limits:** the old file is put back if reloading the session in `freehand acp` fails, also when Freehand quits during the reload, before the bridge ends.
- **Reads:** on a fork (a chat moved, Fork chat, a side chat), the session's whole folder under `$FREEHAND_HOME/sessions/<id>/`, by an allow list: `config.json`, `session.json`, `prompt.md`, `messages.json`, `transcript.json`, `.state/meta.json`, `.state/transcript.last_good.json`, `log/journal.jsonl` and the plain files of `images/`, `image-blobs/` (Freehand 0.1.6's copy of each attached image as sent) and `log/outputs/`. Never its snapshots, locks, harness log or a file it doesn't know.
- **Writes:** that fork's copy, a new session under a new id: made in a 0700 folder `$FREEHAND_HOME/.nushi-fork-<random>`, then renamed to `sessions/<new id>`, `session.json` written last. `config.json` keeps every key but `workdir` (the new folder's real path) and, in another folder, `project_instructions` (whether you trusted that folder in Freehand); the journal's command output paths name the copy's own files. The original isn't written.
- **Limits:** the source is read inside an `os.Root` of `sessions/`, each folder on the way checked not to be a link, and no link is followed: a link where a copied file or folder should be fails the fork. The session id is checked first. A session in the middle of a turn isn't copied: one in this bridge, or in another Freehand process (a Fork chat's or a move's bridge runs its own `freehand acp`, and a terminal's may run one), whose lock on `.state/session.lock` is looked at, never taken, before the copy and again once it is loaded; a turn seen then removes the copy. On Windows Freehand takes no lock, so there only this bridge's turns are seen.
- **Limits:** the copy is loaded in `freehand acp` before the fork answers, and its `config.json` and `session.json` must then name the new folder; else, or when the load fails or Freehand quits during it, the copy is removed (only that folder, never through a link) and the fork fails, saying why. Freehand quitting while it loads a side chat's copy, on the chat's own agent, also ends that agent's bridge, why as its last line, so the chat sees its agent quit. A failed copy removes its temp folder.
- **Not covered:** Freehand can't delete sessions, so a forked chat deleted (Undo after Fork chat too) or a side chat closed keeps its copy in Freehand's sessions, listed by `freehand sessions list`, as oh-my-pi keeps its forks.
- **Sends:** when `freehand acp` quits while loading a chat, how it ended and the line of its stderr that says why, masked and cut as an agent's quit notice is (`agentproc`), in the load's error and the bridge's last stderr line, which the chat shows.
- **Writes:** never `$FREEHAND_HOME/config.json`. Only the MCP page writes its `mcp_servers` ([Freehand's MCP servers](mcp-and-skills.md#freehands-mcp-servers)).
- **Writes:** the bridge keeps the chat's tools key in memory as long as it runs, to give it again on its reload.
- **Writes:** `freehand acp` keeps the key in memory too, and passes it to a worker of its own on that worker's stdin.
- **Limits:** the key ends only in `nushid tools-mcp`'s env, never on a command line.
  - Freehand keeps only the server's name and its socket's path in the session's folder (`session.json`, `.state/acp-mcp.json`).
  - Its socket is in a 0700 folder `/tmp/freehand-acp-<random>`, removed when the session closes.
  - Anything running as you can call Nushi's tools through that socket while the chat is open, as through the key in `nushid tools-mcp`'s env.
- **Sends:** Nushi's MCP server, so Nushi's tools, on `session/new` and `session/load` ([ADR 0068](../adr/0068-an-agent-opens-a-preview.md)'s amendment of 2026-12-08).
  - It sends them again on the bridge's own reload for a model or effort pick.
  - Freehand calls them from its `bash` tool (`freehand mcp call`) and asks nothing, as for every command.
  - So a page `show` opens runs unasked, `chat_read` sends another chat's text to Freehand's model provider unasked, and `chat_send`, `chat_new` and `chat_rename` message, start and rename chats unasked.
  - Each call shows as the command it is, after it ran.
- **Runs:** when the chat's agent stops, the bridge closes `freehand acp`'s input and kills it if it is still running 3 s later (`agentproc.StopGrace`), as the Ante and Pi bridges do their programs: inside the 5 s the daemon gives the bridge, whose process group it then kills, Freehand and what it started included. Before 2026-12-08 Freehand had 5 s, the daemon's whole wait.
- **Not covered:** a server of your own named `nushi` in Freehand's config makes Freehand refuse the session, so its chats can't start in Nushi. The MCP page refuses to add one by that name; one added in a terminal still does it.
- **See:** `internal/freehand` (`copy.go`, `fork.go` for the fork), [ADR 0014](../adr/0014-moving-a-chat-forks-it.md)'s amendment of 2026-12-11 on Freehand, [Freehand facts](../facts/freehand.md#moving-a-session).

### Antigravity's process

Nushi runs your `agy acp`, 1.5.25 or newer, found as every agent is or in `~/.local/bin`, where agy's installer puts it. Several agy processes on one home pick up each other's conversations (agy's issue 1872).

- **Runs:** `agy --version`, in an environment of only your `PATH`, `HOME` and `AGY_CLI_DISABLE_AUTO_UPDATE=true`, so asking never starts its self-update.
- **Runs:** `agy acp --disable-telemetry`, started as every agent is, with `AGY_CLI_DISABLE_AUTO_UPDATE=true` unless your environment sets that variable. Both are per process.
- **Writes:** nothing of agy's (`~/.gemini`).
- **Writes:** agy runs in an empty folder of Nushi's own, `antigravity` in the data folder, since agy records its process's folder as a second workspace of every session it opens.
- **Limits:** agy loads that folder's hooks and MCP servers as a workspace's, and in Accept edits writes there without asking (seen on 1.5.25).
  - So each start empties it, its folders made writable first, no link followed; the start fails if it can't.
  - It is then left read-only (0500), so an unasked write there fails (seen).
  - A command a chat allows can still write there; the next start removes it.
  - On Windows a read-only folder mode does nothing, and only the emptying holds.
- **Runs:** agy listens on two random ports on localhost while it runs.
- **Writes:** agy writes a SQLite file per conversation and a `bin/agentapi` script in `~/.gemini/antigravity-cli`.
- **Not covered:** a command agy starts as a daemon leads a process group of its own and outlives the agent, a chat going to sleep included. Nushi doesn't record or stop it.
- **Runs:** a new `agy acp`, once signed in, picks up every conversation of its home it takes as unfinished and calls the model for it with no client watching: another process's running turn, and one whose process ended mid-turn or right after the turn's answer.
  - A pickup also runs that conversation's folder's hooks in the new process, where they then run in its own chat's turns too, with no trust card for that folder.
  - Seen on the API-key route (1.5.25 and 1.5.26); with agy's browser login on 1.5.26 it wasn't seen in four tries, nor in Nushi's own run.
- **Limits:** every agy the daemon starts, for a chat, a reopen, the Sessions list or a sign-in, waits at one gate ([ADR 0164](../adr/0164-antigravity-chats-wait-before-agy-signs-in.md), `antigravity.Gate`):
  - its first session request or `authenticate`, which signs it in, waits until no other agy of the daemon has a turn running or one that ended less than 10 s ago; after 2 minutes the start fails, saying so;
  - another agy's prompt waits while a sign-in is under way and 2 s after it;
  - a chat's agy stopped gently has its turns cancelled and waits until 10 s after the last ended (at most 20 s) before its input closes.
  - Seen through a dev daemon on 1.5.26, signed in: a second chat's start waited while the first ran a command, went 12 s after the first was stopped, and each folder's hooks ran in its own chat's agy alone.
- **Limits:** a turn whose agy died or was killed under it refuses every other sign-in, naming the session, until that chat or a fork of it reopens: its new agy then resumes it, a side chat's turn included, in the chat's folder.
- **Not covered:** deleting that chat forgets its unfinished turn, as a daemon restart does; the next agy to sign in may resume it with that folder's hooks.
- **Not covered:** an agy the daemon didn't start (a terminal's, another daemon's) picks up a Nushi chat's running turn, and a Nushi chat signing in picks up one it left unfinished.
- **Not covered:** a daemon that dies or quits mid-turn leaves the turn for the next agy; the gate keeps nothing on disk.
- **Limits:** Nushi doesn't run several chats in one agy: agy runs every folder's hooks in every session of a process (seen on 1.5.26), so one folder's hooks would run in other folders' chats.
- **Limits:** the Sessions list asks a running Antigravity chat's agy when one is up (`model.HarnessInfo.ListsFromAny`), and starts its own only when none is.
- **Runs:** sign-in offers only agy's own browser logins: agy opens the browser and waits. Its Gemini API key and Agent Platform methods are not offered, and Nushi never handles a key.
- **Reads:** with `GEMINI_API_KEY` in your login shell's environment and `"modelProvider": "gemini"` in agy's settings, agy signs itself in from the variable, which reaches it as every variable of that environment does.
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
