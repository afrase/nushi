# Antigravity facts

Nushi requires `agy` 1.5.25 or later. Tests on 2026-12-08 used a signed-in account on 1.5.26 and a loopback Gemini API on 1.5.25 and 1.5.26. Model choices and capacity observations apply to that account and date. Nushi's automated tests use `internal/acptest` and `internal/e2e/antigravity_test.go`.

## Why a second chat can wait

**A new `agy` process can resume another process's unfinished work when it signs in** (agy issue 1872). In the loopback tests, this triggered model calls, history writes and project hooks without a client watching. A call that required approval did not run.

- The API-key tests reproduced this with a turn still active in another process and after process termination. Even an immediate exit after `end_turn` could trigger a resume. Waiting 10 s prevented it in that test. An answered cancellation usually prevented it, with one exception on 1.5.25.
- Initialization alone triggered nothing. `--process-per-session` still let the worker resume work at sign-in. Neither `agy conversations list` nor `conversation_summaries.db` reliably identified affected sessions.
- Four signed-in attempts on 1.5.26 did not reproduce the issue. Login timing might explain the difference. The tests did not establish the cause.

Sharing a process creates a different risk. Two signed-in sessions ran commands in separate directories and cancelled independently. **Both ran one project's hooks**, even after that project's session closed. A shared process also started only the first of two workspace MCP servers with the same name in a loopback test.

Nushi runs one process per chat (ADR 0164). `antigravity.Gate` delays the first session request until the daemon's other Antigravity turns finish and settle. Prompts wait during sign-in. The default settling period is 10 s. In the signed-in daemon test, the second process initialized immediately and finished startup 12 s after Stop. Each project's hooks ran only in its own process.

The gate cannot coordinate external processes or protect a turn interrupted by a daemon crash.

## Startup and sign-in

`agy` records its process directory as a workspace in every session. `antigravity.WorkDir` supplies an empty directory under Nushi's data folder with mode 0500. Nushi adjusts file titles and permission requests to show paths relative to the chat.

Nushi starts `agy acp --disable-telemetry` and sets `AGY_CLI_DISABLE_AUTO_UPDATE=true` unless the environment already defines it. Settings checks `agy --version` and searches `~/.local/bin` too. Ready indicates CLI availability. `agy models` and `agy usage` can write files and check for updates.

- `initialize` gave the same answer with and without a stored login. The first `session/list` or `session/new` used the stored browser login. Changing `HOME` prevented this even with a link to the original `.gemini`.
- Signed-out session requests returned `-32000` "Authentication required". Nushi offers `oauth-personal` and `oauth-business` (ADR 0145). The tests did not exercise the browser flows, business login or Agent Platform.
- An API key supplied through `authenticate` applied only to that process. On 1.5.25, a fresh process used `GEMINI_API_KEY` automatically with `"modelProvider": "gemini"` in `~/.gemini/antigravity-cli/settings.json`.

## Sessions and replay

Models, thinking levels and modes depend on the account. The signed-in test offered one model and included `auto`. The API-key test offered eight models without `auto`. The signed-in session accepted Auto mode, but the test ran no turn in it.

- `session/load` replays text, thoughts and final tool states without timestamps. A prompt image worked live but only the text returned on replay. Even a prompt cancelled before the model call could reappear.
- Load reset mode and level to defaults. Nushi reapplied both after a daemon restart. `session/resume` skipped replay and accepted the next prompt.
- Missing IDs returned `-32002` for load and fork. Resume returned `-32603` in the loopback test. A closed session rejected prompts with `-32002`. The tested protocol offered no `session/delete`.
- `session/list` ignored `cwd` and omitted subagents. Fifteen sessions produced no cursor. Larger lists remain untested. A fork used the default model. Nushi omits Move because the tests did not verify cross-directory forks.
- The first turn can generate a title even when the main request fails. Terminal help lists `agy --resume <id>`. Tests did not verify terminal resume or detect sessions open elsewhere.

## Turns and cancellation

Signed-in replies streamed without `messageId`. Each model call reported usage without cost. Thought tokens do not guarantee a visible summary. A 503 capacity error produced silent retries. One prompt waited 72 s for the first update. Another showed nothing after four attempts in 3 minutes.

- Tool updates repeat the full call. A command that exceeded `WaitMsBeforeAsync` kept the turn open. Its output arrived at completion.
- A permission request followed `in_progress` and then `pending`. The choices applied once. Denying an edit failed the call, left the file unchanged and ended the turn. In loopback tests, Accept edits skipped that prompt.
- `ask_question` supplies `q1`, `q2` and an optional `qN_other` field after each question. The model received the selection followed by the note. Skipping a question let the turn continue in the loopback test.
- Cancelling before the first call returned no usage. During a command it returned usage, stopped the command and ended the call with exit code -1. The next prompt worked.
- `/compact` used one model call. In loopback tests, a second prompt ended the first, so Nushi queues messages. A subagent launch completed immediately but the parent waited for the child. Plan mode wrote a plan under `brain/<id>/`. Live model tests did not cover subagents or plans.

## Workspace hooks and plugins

The signed-in CLI ran `SessionStart` and `PreInvocation` hooks without asking in directories absent from `trustedWorkspaces`. It also started a project MCP server. Loopback tests confirmed `PreToolUse`. The trust card checks `.agents`, `.agent`, `_agents` and `_agent` (ADR 0031).

`internal/antigravitytrust` checks `hooks.json`, `mcp_config.json`, plugin directories and `plugins.json` inheritance. These tests explain when Nushi asks again.

- The CLI accepted comments, trailing commas, a 34-file inheritance chain and a 300 KB file. The card accepts comments and trailing commas. It asks every time beyond its 32-file or 256 KB limits.
- On 1.5.26, keys matched without regard to case. The last repeated key won. Unknown keys had no effect. A wrong type could invalidate the file, while a null path skipped one entry. The card asks again when interpretation depends on ambiguous keys or values.
- An inherited relative plugin path resolved from the workspace directory first, then the repository root. The CLI ignored tested paths outside the repository. Nushi asks every time because it does not inspect those paths.

## MCP servers and skills

Version 1.5.26 advertised HTTP support. A signed-in test supplied a stdio server directly over ACP. It started at `session/new` and stopped with the process. The CLI wrote schemas under `~/.gemini/antigravity-cli/mcp/<server>/<tool>.json`. The model read a schema without asking, then requested permission for `call_mcp_tool` in default mode.

Nushi supplies no client servers to Antigravity. Its MCP settings remain unavailable because the tests did not establish how the CLI stores a disabled entry.

`internal/antigravityskills` searches the four project directory variants through the repository root before user and built-in skills. User locations include `~/.gemini/config/skills`, `~/.gemini/antigravity-cli/skills`, `~/.gemini/skills` and `~/.gemini/antigravity/skills`. Built-ins live under `~/.gemini/antigravity-cli/builtin/skills`. Only `.agents/skills` had direct test coverage. A skill needs `name` and `description`. Nushi offers no individual switch.

## Shutdown and local data

Closing stdin or sending SIGTERM ended the foreground command in signed-in tests. SIGKILL could leave it running. A daemon command in the loopback test survived termination of the entire agent process group. Nushi does not track or stop those commands.

Antigravity stores conversation databases, transcripts and tool output under its own home. Process logs included account email, endpoints and retries. The inspected logs contained no prompt or file text. Nushi does not search those transcripts.
