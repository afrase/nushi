# Antigravity facts

What Nushi depends on of Google's Antigravity CLI (`agy`), as seen when it was built against the versions named below. Read it before changing the code that talks to it (`internal/antigravity*`).

## How this was seen

Each fact says how it was seen:

- **Run, signed in**: agy 1.5.26 (`agy --version` prints a bare `1.5.26`) run on 2026-12-08 under a real Google account signed in through agy's own browser login, over raw ACP and through a dev daemon of this branch. Short harmless prompts in throwaway folders; agy's real home, its settings left as they were; `AGY_CLI_DISABLE_AUTO_UPDATE=true`, `--disable-telemetry`, `/usr/bin/open` denied. What a model said or chose there depends on that account and that day.
- **Run, fake model**: agy 1.5.25, and 1.5.26 where it says so, run on 2026-12-08 against a fake Gemini API on 127.0.0.1 (scripted turns), a made-up API key and a throwaway `HOME`, outbound network denied except loopback. The model's part is the fake's; what agy sent, wrote and ran is the real binary's.
- **Docs**: agy's bundled docs, its changelog or its issue tracker, not run.
- **Not run**: nothing here says how it behaves.

Nushi's tests use a fake agent shaped like it (`internal/acptest`, `Agent.Antigravity`; `internal/e2e/antigravity_test.go`). Shapes below have invented values.

**Not run at all**: `oauth-business` and Agent Platform sign-ins, the sign-in flows' browser part, auto mode's turns, `/browser`, `/swarm`, `/schedule`, `/goal`, `run_workflow`, a subagent or plan on a real model, a disabled MCP entry on disk, plugins' and `skills.json`'s skills, a `PreToolUse` hook's allow, a plan write in `default` mode, `session/list` paging, the terminal's view of a session `agy acp` holds, the "5-hour usage limit".

## Start and sign-in

- `agy acp` speaks ACP on stdio. It has no `--settings`, `--mode`, `--model` or `--effort`; per process it takes only its flags and the environment (run, fake model). Nushi starts `agy acp --disable-telemetry` with `AGY_CLI_DISABLE_AUTO_UPDATE=true` unless the user's environment sets it (`antigravity.Harness.Start`); with both no `updater/` folder was written (run, fake model).
- `initialize` answers the same signed in and signed out: nothing in it says which (run, signed in). 1.5.26 adds `mcpCapabilities: {"http": true}` (and `mcp_capabilities`) to it; 1.5.25 had none.
- **A signed-in agy signs itself in, at the first session request** (run, signed in): `initialize` alone signs nothing in (its log then has no sign-in at all, 25 s later); the first `session/list` or `session/new` signs it in from the stored login in about 0.05 s and is answered as usual, with no `authenticate`. agy finds its login by `HOME`: the same agy with another `HOME`, even one whose `.gemini` is a link to the real one, answered `-32000` "Authentication required".
- Signed out, every session request is `-32000` "Authentication required", `session/list` too. `initialize` offers `oauth-personal`, `oauth-business` (each opens the browser from agy's own process and answers when done), `gemini-api-key` (the key in the request's `_meta.apiKey`, or `GEMINI_API_KEY`) and `agent-platform`; a fifth, `terminal-login` (`--login`), only for a client that declares terminal auth, which Nushi doesn't (run, fake model).
- An `authenticate` with the API key signs in only the process asked; a new process is signed out again. With `GEMINI_API_KEY` set and `"modelProvider": "gemini"` in agy's `settings.json` (`~/.gemini/antigravity-cli`), a new process signs itself in from the variable with no `authenticate` (run, fake model, 1.5.25). Nushi offers only the two browser logins (ADR 0145) and leaves the key's and Agent Platform's out (`antigravity.NoSignIn`): a sign-in process of Nushi's would succeed and the chat's own would still be signed out. Signed out, the start's error says to run `agy` in a terminal.
- Settings › Agents asks `agy --version` with `AGY_CLI_DISABLE_AUTO_UPDATE=true` and only `PATH` and `HOME` besides (`antigravity.Version`): it found 1.5.26 and said ready (run, signed in). agy is looked for in `~/.local/bin` too (`antigravity.Also`), where its installer puts it. No cheap signed-in check: `agy models` and `agy usage` fail signed out, but they write files and check for updates.
- agy records its process's working folder as a workspace of every session it opens (run, fake model), so Nushi runs it in an empty folder of its own, `antigravity` in the data folder (`antigravity.WorkDir`), emptied at each start and left `0500` (run, signed in: empty, `dr-x------`). Its file tools' titles are `File <path>`, the path relative to that folder (`File ../../<folder>/notes.txt`); Nushi retitles a call and its permission prompt by what the call does and the path the chat shows (`Harness.ToolCall`, `Harness.AskTitle`; through Nushi, signed in: `Read notes.txt`, `Edit notes.txt`).

## Sessions

- `session/new` (run, signed in): `sessionId` (a UUID), legacy `models` (model-and-level pairs) and `modes`, `configOptions` `model`, `thought_level` and `mode`, and `_meta.antigravity.tier`: `{"name": "Example Quota", "id": "example-tier", "upgradeUri": "https://example.com/upgrade"}` (the account's tier; none on the API-key route). Then `available_commands_update` and `usage_update` (`used` 0, `size` 1048576). On the account used, one model was offered, its levels `low`, `medium`, `high` (the default) and `xhigh` (named Extra), and the modes `default`, `accept-edits`, `auto` and `plan`. On the API-key route there were eight models, levels per model, and no `auto` ("needs the OS terminal sandbox"; run, fake model). So which models, levels and modes there are is the account's.
- `session/set_config_option` answers all three options and sends `config_option_update`; a mode also `current_mode_update` and `available_commands_update` (run, signed in). `auto` was taken by both `set_config_option` and `session/set_mode` on the account (`{}`); its turns were not run. A level the model doesn't offer is `-32602` "Thinking level \"bogus\" is not offered for model \"<name>\"" (run, signed in).
- `session/load` replays before it answers: the user's bare text, thoughts, messages and one `tool_call` per call in its end state, no timestamps (run, signed in). A prompt cancelled before any model call replays as its user message. An image a prompt carried is not replayed: only the prompt's text (run, signed in). **Load resets the level and mode to the defaults** (run, signed in: `low` came back `high`); Nushi puts the chat's picks back after each reopen, as it does for every agent (`chats` `reapply`; through Nushi, signed in: `low` and Accept edits were back after a daemon restart). The answer carries the tier `_meta` too.
- `session/resume` answers, then sends `available_commands_update` and `session_info_update`; nothing replayed; a prompt after it works (run, signed in). A missing id: `session/load` and `session/fork` `-32002` "Session not found: <id>" (`Harness.Gone`; run, signed in for load), `session/resume` `-32603` (run, fake model). `session/close` answers `{}`, and a prompt to the closed session is `-32002` (run, signed in). No `session/delete`.
- `session/list` ignores its `cwd` (every session of the home, newest first, `{sessionId, cwd, title, updatedAt}`), leaves subagents out (run, signed in for the `cwd`; fake model for subagents). No cursor with 15 sessions (run, fake model). A fork runs on the default model; a fork into another folder wasn't tried, so a chat doesn't move (`Moves` false).
- Titles: agy titles a session with a model call of its own on the first turn and sends `session_info_update`, sometimes before the reply's text (run, signed in). The title came even when the turn's model call failed.
- Terminal: `agy --resume <id>` (`Resume`; only its help was run). `agy conversations list` shows `agy acp`'s sessions, all `idle`, even one mid-turn (run, fake model).

## Turns

- Text streams as `agent_message_chunk`, no `messageId`; a short reply was one chunk (run, signed in). A `usage_update` `{used, size}` follows each model call, `used` the call's total tokens; the prompt's answer has `usage` with `inputTokens`, `outputTokens`, `cachedReadTokens`, `cachedWriteTokens`, `thoughtTokens`, `totalTokens`. No cost (run, signed in).
- **Thinking comes as a summary, and not every time** (run, signed in): one or two `agent_thought_chunk`s of a few sentences, before the turn's tool call or text; turns with `thoughtTokens` above 100 sent none.
- **Retries are silent** (run, signed in): a model call answered HTTP 503 "No capacity available for model <id>" was tried again after about 8 s, then about a minute each time, the client hearing nothing meanwhile. One turn's first update came 72 s after the prompt; another had none after 3 minutes and four tries. agy's log has each try. A session's model went as `<model>-<level>` (`-high` by default), so a lower level may meet other capacity (not run).
- Tool calls: every update repeats the whole call plus `name` and `args` (outside ACP). `read_file` kind `read`, `edit_file` and `write_file` `edit`, `run_command` `execute` (titled with the command; its output once, at the end, as text with `\r\n` line ends, `rawOutput {"output","exit_code"}`), others `other` titled `Run <tool>` (run, signed in for read, edit, command and question). `run_command`'s input on the real model: `CommandLine`, `WaitMsBeforeAsync` (5000 or 10000), `toolSummary`, sometimes `NotificationTimeoutSeconds`. A command that runs past its wait keeps the turn open; its output then starts `Duration: 25s` (run, signed in). Nushi puts the output in a fence after agy's own words (`Harness.Output`).
- A call that asks goes `in_progress`, then `pending`, then `session/request_permission` (string ids) with only `allow` (allow_once) and `deny` (reject_once) (run, signed in). A denial **ends the turn** (`end_turn`, no text); a denied edit's text is `permission check failed for write_file "<path>": user denied permission for write_file(<path>)` and a line telling the model not to work around it (run, signed in; through Nushi the call showed failed, the turn ended, the file unchanged). `read_file` didn't ask in `default`; in `accept-edits` an edit doesn't, its update carrying `_meta.antigravity.autoReview` (run, fake model).
- Questions (`ask_question`): `elicitation/create` with `q1`, `q2`… (one choice: a string with `oneOf`; several: an array) and a `qN_other` string after each; consts `"1"`, `"2"`; message "The agent has a question." for one (run, signed in). Through Nushi the pick and an Other note reached the model as the pick then the note (run, signed in). Declined or cancelled, "User Skipped", and the turn went on (run, fake model).
- `session/cancel` right after a prompt (0.15 s) answered `cancelled` at once, with no usage (run, signed in). During a command it answered at once, with usage; the command's call ended `failed` ("Command was terminated by signal or canceled.", `exit_code` -1) and the command was gone; the next prompt worked (run, signed in; through Nushi: "Stopped", no command left).
- Images: an image block in a prompt was taken and answered about (run, signed in); not replayed (Sessions).
- Commands (1.5.26, run signed in): `goal`, `compact`, `schedule`, `browser`, `plan`, `grill-me`, `learn`, then the skills `agy-customizations`, `antigravity-guide`, `find-skills`, `run-workflow`, `swarm`. `/compact` ran one model call, sent `config_option_update` and `usage_update` and answered `end_turn` with usage. Plan mode, steps, subagents, background and daemon commands and steering as seen on the fake model: plan mode sends `/plan <text>` to the model and writes the plan as an ordinary edit into agy's `brain/<id>/`; a subagent's call completes at once and the parent's turn stays open until the child is idle; a daemon command's call stays `in_progress` for ever; a second `session/prompt` during a turn answers the first with `end_turn`, and Nushi queues instead (run, fake model).

## MCP servers a client sends (run, signed in, 1.5.26)

- A stdio server given on `session/new` started at once ("Preloading 1 MCP servers"): agy sent `server/discover`, `initialize` (`clientInfo` `antigravity-client`, protocol `2025-11-25`), `notifications/initialized` and `tools/list`. It stopped with the process.
- Its tools load lazily (changelog 1.5.26): agy writes each tool's schema to `~/.gemini/antigravity-cli/mcp/<server>/<tool>.json`, the model reads that file with `read_file` (unasked, though outside the workspace), then calls `call_mcp_tool` with `{"ServerName", "ToolName", "Arguments"}`: kind `execute`, titled `MCP Tool <tool>`, asked with Allow and Deny in `default`. The result's text is `rawOutput` (a string) and the content. The `tools/call` request's `_meta` has `antigravity.google/conversation_id`, `antigravity.google/root_conversation_id`, `antigravity.google/artifacts_dir` and a progress token.
- An `env` value given for the server was in no conversation file or transcript afterwards.
- Nushi sends agy none of its servers yet, so its chats get none of Nushi's tools; each call would ask as `MCP Tool <tool>`.

## A folder's files under ACP

- At the first prompt, agy ran a `SessionStart` and a `PreInvocation` hook from `.agents/hooks.json`, asking nothing, in folders agy's own `trustedWorkspaces` doesn't list; the hook's parent process is agy's (run, signed in). It started the server of `.agents/mcp_config.json` (run, signed in), and ran a `PreToolUse` hook (run, fake model). So the trust card shows those and `.agents/plugins` (`internal/antigravitytrust`, ADR 0031's amendment).
- The same from `.agent`, `_agents` and `_agent`, from a plugin's `hooks.json` in a folder a `plugins.json` names (`entries`), directly or through a file it `inherits`, and from `.agents/plugins/<p>` (run, signed in: a `PreInvocation` hook of each kind below ran, or didn't).
- **Where the card fails open** (run, signed in, a git repository of invented files):
  - a `plugins.json` with a `//` comment and trailing commas: agy loaded the plugin it names; the card's JSON reader refuses the file and shows none of what it names;
  - a chain of 34 `inherits` files, the last naming a plugin folder: agy loaded the plugin; the card stops after 32 files;
  - a `plugins.json` of 300 KB naming a plugin folder: agy loaded the plugin; the card reads at most 256 KB and shows none of what it names.
  - Entries outside the repository, `../<folder>` and an absolute path, were not loaded, as the card assumes (run, signed in; `~/` on the fake model).
- Two workspaces' MCP servers of one name in one process: only the first started (run, fake model). `AGENTS.md` and `GEMINI.md` were in the system prompt, `.agents/rules/r.md` without front matter wasn't, and a `.agents/skills` skill was listed as a command (run, fake model).

## Several processes on one home (agy issue 1872)

- **What it does**: once per process, when it signs in (`Auth succeeded` in its log), agy resumes every conversation it takes as interrupted (`Resuming N conversation(s) interrupted by server restart`) and calls the model for it with no client watching, writing into that conversation's history. The picked-up conversation's folder's hooks run in the new process (run, fake model, 1.5.25 and 1.5.26). A resumed call that needs approval didn't run, and each pickup costs model calls and can chain (run, fake model).
- **What counts as interrupted** (run, fake model, 1.5.26, one run each, the API-key route): a turn still running in another live process; a turn whose process got `SIGTERM`, a closed input or `SIGKILL`; a turn that ended `end_turn` when its process exited at once after the answer. Not picked up: the same turn after 10 s idle before the exit; a turn stopped with `session/cancel` and answered before the process ended (on 1.5.25 one such turn was picked up once).
- **What avoids it**: a process that never signs in (only `initialize`, or a signed-out `session/list`) picks up nothing. `--process-per-session` does not avoid it: its worker, started at sign-in with no session opened, picked up and ran the hooks (run, fake model, 1.5.26). No flag or variable turns it off; `SkipRestartAutoResume` in the binary is an internal option, not a flag.
- **Signed in through the browser it was not seen** (run, signed in, 1.5.26): four tries, a second process while a first ran a command (with only `initialize`, and with a `session/list`), and a new process after a first was stopped mid-command by `SIGTERM` and by `SIGKILL`: no `Resuming` line, no hook run by the new process, no model call. In those logs the sign-in callback ran while agy still said it wasn't signed in, and the restart resume is guarded by a once-per-process flag (`resumeFromRestartOnce` in the binary); so the guess, not proven, is that its one try comes before the login is ready. Another version, or another timing, may pick up there too.
- A conversation left with a running step (by `SIGKILL`) was marked cancelled by `session/load` then `session/cancel` in another process, with no model call and no hook run (run, signed in).
- `agy conversations list` (a separate process) showed every conversation `idle`, one an `agy acp` held mid-turn included (run, fake model).

## One process for several sessions (run, signed in, 1.5.26)

- One `agy acp` ran two sessions in two folders at once: both turns ran concurrently, each command ran in its own session's folder (`pwd`), and each permission request named its session.
- `session/cancel` of one session stopped only its turn and command; the other's command ran to its end and its turn ended `end_turn`.
- One session's errors left the other working: a bad option (`-32602`), a prompt with an image that isn't one (answered `end_turn`, no usage), a prompt to it once closed (`-32002`).
- The process's death ends every session's turn with no answer; a foreground command it ran survives a `SIGKILL` of agy's process group (its own group), reparented to 1.
- **A folder's hooks run in every session of the process**: with a session in a folder whose `.agents/hooks.json` has a `SessionStart` and a `PreInvocation` hook and a session in a plain folder, the plain folder's turns ran both hooks, and still did after the first session was closed. The first folder's MCP server started once for the process. So in one shared process, a folder's hooks see and can act on every chat's turns, and its card would vouch for one folder only.

## Stopping and leftovers

- Its input closed or `SIGTERM`, mid-turn too: `agy acp` exits 0 at once, cancels the turn and kills a foreground command (run, signed in). Nushi closes its input, as for most agents.
- A daemon command leads a process group of its own and outlives agy, its group's kill included; Nushi doesn't record or stop it (run, fake model). A workspace MCP server that ignores its input's end stays in agy's group, which the stop kills (run, fake model).
- Each process listens on two random localhost ports (run, fake model).
- What agy wrote in its home while running (run, signed in): `conversations/<id>.db` (SQLite, 480 to 700 KB after a few turns), `brain/<id>/` with `.system_generated/logs/transcript.jsonl`, `transcript_full.jsonl`, `chunks/`, `steps/<n>/output.txt`, `scratch/` and `.user_uploaded/`, `annotations/<id>.pbtxt`, `implicit/<id>.pb`, `conversation_summaries.db`, `jetbox_summaries_proto.pb`, `bin/agentapi`, `mcp/<server>/<tool>.json` for each client and workspace MCP server's tools, and a log per process. The log names the signed-in account (its email) at sign-in and each model request's endpoint and retry; it held no prompt or file text. agy left its `settings.json` and `~/.gemini/config` as they were.

## Through Nushi (run, signed in, 1.5.26)

A dev daemon of this branch (`NUSHI_DATA` a throwaway folder, the real `HOME`, `NUSHI_SHELL_ENV=off`), driven through its API only:

- Settings › Agents found agy 1.5.26, ready; it shows no signed-in state. The trust card listed a folder's `hooks.json` whole; a chat started there with no sign-in step, with agy's model, level and mode options (`auto` among them) and its commands.
- A turn read a file (`Read notes.txt`), ran an allowed command and answered; a denied edit (`Edit notes.txt`) failed and ended the turn; a question card's pick and note reached the model; a stop during a command ended the turn "Stopped" with no command left.
- After a daemon restart the chat woke on the same session, with its level and mode put back. With no Antigravity chat running, the Sessions list started an agy and listed the folder's sessions.
- No conversation was picked up by any agy of the run.

## Skills (docs; one place seen)

`internal/antigravityskills` lists, the project's first: `.agents/skills` (seen), `.agent/skills`, `_agents/skills`, `_agent/skills` from the folder up to the repository's root; `~/.gemini/config/skills`, `~/.gemini/antigravity-cli/skills`, `~/.gemini/skills`, `~/.gemini/antigravity/skills`; the built-ins in `~/.gemini/antigravity-cli/builtin/skills`. A skill needs `name` and `description`. No per-skill switch exists, so none is offered.

## Not built, and why

- The shared process: one `agy acp` for all chats would stop one chat's start from running another's live turn on the API-key route, but agy runs every folder's hooks in every session of a process (above), so it would run one folder's hooks in other folders' chats. One process per folder keeps hooks where the card shows them; it is not built either. Until then each chat runs its own `agy acp`, and `docs/security/running-agents.md` says what that leaves open.
- The trust card's three fail-open cases above: not fixed yet.
- Settings › MCP for agy: a disabled entry's shape on disk wasn't seen. No MCP servers are sent to agy, though a client's servers now work (above).
- Search of agy's sessions (`SessionSearcher` over `transcript.jsonl`) and open-elsewhere (`OpenFinder`): the transcript is usable but no reader was written; nothing marks a session open in another `agy acp`.
- A daemon command's sweep at the agent's stop, and its call left `in_progress`.
