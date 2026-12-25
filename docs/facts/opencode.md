# OpenCode facts

Nushi requires OpenCode 2.0.0 or later. Moving a chat requires 2.4.5. Tests covered 2.2.6, 2.4.3 and 2.5.1 on macOS with temporary homes and a loopback model. The version 1 CLI was outside the test scope.

## Startup and permissions

**Opening a folder can run project code without a prompt.** On 2026-11-10, OpenCode 2.2.6 loaded a project plugin and started a local MCP server. Even `opencode --version` created directories and a log.

`opencode acp` uses JSON lines on stdio. It starts a private `opencode serve --stdio --port 0` process. OpenCode reads files and runs commands itself. It does not need ACP filesystem or terminal capabilities.

- A fresh home can offer free hosted models without a login. Successful initialization and `session/new` do not establish account status. No models produced `-32603` "No models are available". A provider's HTTP 401 produced `-32000` "Authentication required". Use `opencode auth login` in a terminal.
- **Plan mode still allows shell writes.** It restricts the write and edit tools outside the plan directory. Nushi treats neither `plan` nor `build` as read-only.
- In the default 2.2.6 tests, only reads of `.env` and `.env.*` required permission. Shell, write, edit and web fetch ran without asking, even outside the working directory.
- A request follows the tool's initial updates. `always` persists across processes. Rejecting a parent request or cancelling its answer ended the turn. Rejecting a child's request stopped that subagent while the parent continued.
- For a single-choice form, nonblank `q0_custom` replaces the selected answer. For multiple choices it adds another answer. Declining the form cancels the turn.

## Project configuration and skills

OpenCode reads both `opencode.json` and `opencode.jsonc` at each level from `/` to the working directory. It then reads the `.opencode/` directories. This includes ancestors above the repository. `OPENCODE_DISABLE_PROJECT_CONFIG=1` disables project configuration.

The default configuration directory is `~/.config/opencode`. Nushi reads `XDG_CONFIG_HOME` and `OPENCODE_CONFIG_DIR` from the daemon environment. `OPENCODE_CONFIG` follows the global directory. `OPENCODE_CONFIG_CONTENT` follows project configuration.

- Configuration can interpolate `{file:…}` and `{env:…}`. Project settings can add permissions, change provider destinations and headers, and select provider packages. Source inspection found that OpenCode can install missing packages, import them and clone repository references.
- Project plugins can run inside the server. Command templates can execute shell commands. Version 2.2.6 loaded tools through plugins and ignored loose tool files.
- The earliest applicable policy wins. A global `plugin.use` denial blocked the test project's plugin. Earlier system, MDM or account policies can override the global policy.
- In the 2.2.6 tests, project `.opencode/skills` and `.opencode/skill` took priority over global configuration skills. Next came project and user `.agents/skills`, then project and user `.claude/skills`. Project searches extend to `/`. OpenCode follows symlinks.
- The directory name supplies the skill ID. Front matter `name` changes the display name only. Nushi sets a global `skill.use` deny policy by ID. An earlier allow can keep a skill active even when the switch shows off. An agent permission affects only that agent.

## Sessions and models

`session/new` requires an absolute `cwd` and `mcpServers`. It returns `configOptions` for model, mode and effort where available. On 2026-12-22 all three tested versions returned an initial model list before a delayed catalog arrived. Accept a later `config_option_update` even after startup.

`session/set_config_option` returns the full list. A new model resets effort to `default`. Load, resume and fork preserve the session's choices. Version 2.4.3 also sent generated titles through `session_info_update` during the first turn. Version 2.2.6 exposed them through listings only.

- `session/list` matched exact directory strings on 2.2.6. Pages held 100 sessions, newest creation first. An empty page marked the end. Version 2.4.3 identified child sessions through `_meta["opencode/child-session"]`.
- `session/load` replays messages, thoughts, calls and compactions without timestamps before answering. `session/resume` skips replay. `session/fork` copies the whole session with new message IDs. ACP ignores `_meta.messageId`, so it cannot rewind to a message.
- Unknown sessions and directory mismatches both return `-32602`. `Harness.Gone` checks for the missing-session message. Two ACP processes could open one session without seeing each other's updates.
- `opencode --session <id>` opens the session in a terminal. Nushi never opens `opencode.db`, which also contains sign-ins.

## Moving a session (opencode 2.5.1 and 2.4.3, seen 2026-12-11)

ACP rejects a directory outside the session's project. It can accept another worktree in the same repository and still run commands in the original directory. An ACP fork also stays there.

`opencode.Mover` uses `opencode --standalone api` to run each operation on a private server (ADR 0014).

1. Fork the session with `session.fork`. Leave the source untouched.
2. Apply `session.move` to the fork and restore the original title with `session.update`.
3. Verify the exact destination with `session.get` before opening the fork through `session/resume`. On failure, attempt `session.remove` for the fork.

On 2.4.3, the move returned success but only queued the change. The final check caught the old directory and Nushi removed the fork. Versions 2.4.3 and 2.4.4 fall below `MoveMin`. On 2.5.1, moving an idle session changed its directory immediately without a model call. The destination worked after restart.

## Commands and steering

Nushi offers only `/compact` through `Harness.HidesCommand`. On 2.2.6, other commands returned `end_turn` immediately while the server continued running tools unseen. Hand-typed commands still reach OpenCode. A pending permission once blocked the next ACP prompt. The test did not reproduce that hang through Nushi.

A reload after a daemon restart can reveal the command's expanded template and response. Sleep and wake alone did not. A failed automatic compaction on 2.2.6 also prevented later prompts in that session.

On 2.4.3, `_session/steering` accepted a message between calls. After Stop, an accepted message could still reach the model before the next prompt. Without a tool call, the message stayed in Nushi's held queue and followed the next prompt.

A shell call can send its input twice and output only at completion. A nonzero exit can still produce `completed`. An edit returns a diff. A write can supply its diff only in the permission request.

## Subagents and background work

Tests on 2026-12-02 and 2026-12-03 used 2.4.3. Subagents ran in the background. A command that exceeded its timeout could also continue there.

- A completed launch can still have `rawOutput.metadata.status` of `running`. Nushi links `opencode/session/child_update` events by `rawOutput.metadata.sessionID` or temporarily by description. The row follows child status and displays the last text.
- The root session receives child permissions with `<childSessionId>:<id>`. Cancelling the child or its idle parent did not stop the running child. Nushi offers no child Stop or message field.
- Load replays the launch and parent response without child updates. Nushi's transcript preserves the steps. The parent's hidden background result can start a new model step.
- Version 2.2.6 omitted that step over ACP. Version 2.4.3 forwarded it without final usage or a stop marker. `opencode.OwnTurnQuiet` ends the step after 10 s without updates, active calls, questions or pending permissions.

### Process shutdown

Closing stdin on 2.2.6 ended the ACP process and its server but left shell commands running. SIGTERM ended them within 0.5 s. Nushi uses `agentproc.StopBySignal` before closing stdin. The tests never saw OpenCode ignore SIGTERM for the full 5 s grace period. Separate process groups could survive in that case.

## Client MCP servers

OpenCode accepts stdio and HTTP servers on new, load, resume and fork. Legacy SSE fails. Servers belong to a directory within one process. The newest definition replaces an earlier one of the same name across sessions there. A fresh process needs the definitions again.

Startup can wait about 32 s for a server and still succeed silently if the server fails. A successful session alone does not confirm tool availability.

Code Mode exposes one `execute` call containing JavaScript. Permissions apply to the whole script. Inspect `rawOutput.metadata.toolCalls` and `metadata.error` because an inner error can leave the outer call `completed`. Denying `execute` exposed direct tools such as `nushi_show` instead.

On 2026-12-08, a 2.4.3 test reached Nushi through Code Mode before and after restart. The tools key appeared only in the environment of `nushid tools-mcp`. The test found no copy in the temporary home or data folder.
