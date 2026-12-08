# Antigravity facts

What Nushi depends on of Google's Antigravity CLI (`agy`), as seen when it was built against the version named below. Read it before changing the code that talks to it (`internal/antigravity*`).

## How this was seen

agy 1.5.25 (`agy --version` prints a bare `1.5.25`) was run on 2026-12-08, over raw ACP, **against a fake model only**: a fake Gemini API on 127.0.0.1 (scripted turns, written for the run), a made-up API key, a throwaway `HOME`, outbound network denied except loopback and `/usr/bin/open` denied (`sandbox-exec`), `AGY_CLI_DISABLE_AUTO_UPDATE=true`, `--disable-telemetry`. Nothing reached Google, and no Google account was used: nothing here was checked against Google's real models or sign-in. "Seen" below is what the real binary sent or wrote on the fake model; "docs" is agy's bundled docs, its changelog or its issue tracker, not run. The same day it was run through Nushi too, the same way (a dev daemon with its own data folder, driven through its API; below, Through Nushi); Nushi's tests use a fake agent shaped like it (`internal/acptest`, `Agent.Antigravity`; `internal/e2e/antigravity_test.go`).

**Not seen at all**: Google's real models (their ids and levels on an account, text, thinking, tool choices, errors, quota and rate-limit replies, the "5-hour usage limit"), the browser sign-ins (`oauth-personal`, `oauth-business`) past their first answer and whether a signed-in `agy acp` signs in by itself on start, Agent Platform, auto mode, `/browser`, `/swarm`, `/schedule`, `/goal`, `run_workflow`, MCP servers a client sends, an MCP tool call's shape, a disabled MCP entry on disk, images in a prompt, plugins' and `skills.json`'s skills, a `PreToolUse` hook's allow, a plan write in `default` mode, `session/list` paging, the terminal's view of a session `agy acp` holds.

## Start and sign-in (seen)

- `agy acp` speaks ACP on stdio. It has no `--settings`, `--mode`, `--model` or `--effort`; per process it takes only its flags and the environment. Nushi starts `agy acp --disable-telemetry` with `AGY_CLI_DISABLE_AUTO_UPDATE=true` unless the user's environment sets it (`antigravity.Harness.Start`); both held (no `updater/` folder was written).
- agy records its process's working folder as a second workspace of every session it opens there (`cache/conversation_metadata.json`'s `WorkspaceURIs`), and titles its file tools' calls with paths relative to that folder, not the session's. `Start` isn't told the chat's folder, so agy runs in an empty folder of Nushi's own, `antigravity` in the data folder (`antigravity.WorkDir`), and a file call and its permission prompt (whose request has agy's title too, seen through Nushi) are retitled with the path the chat shows (`Harness.ToolCall`, `Harness.AskTitle`).
- Signed out, every session request is `-32000` "Authentication required", `session/list` too. `initialize` offers `oauth-personal`, `oauth-business` (each opens the browser from agy's own process and answers when done), `gemini-api-key` (the key in the request's `_meta.apiKey`, or `GEMINI_API_KEY`) and `agent-platform` (Application Default Credentials and a project and location); a fifth, `terminal-login` (`--login`), only for a client that declares terminal auth, which Nushi doesn't.
- An `authenticate` with the API key signs in only the process asked; the key was in no file afterwards, and a new process is signed out again. With `GEMINI_API_KEY` set and no `authenticate`, `session/new` is still `-32000`, unless agy's `settings.json` (`~/.gemini/antigravity-cli`) has `"modelProvider": "gemini"`: then a new process signs itself in from the variable (`mode=gemini-api` in its log) and `session/new` works, with no `authenticate` (seen on 1.5.25, a made-up key; agy left the file as it was). So an API-key user whose agy is set up that way starts chats in Nushi as they are, the variable coming from the login shell's environment like any other. Nushi offers only the two browser logins (ADR 0145) and leaves the key's and Agent Platform's out (`antigravity.NoSignIn`): a sign-in process of Nushi's would succeed and the chat's own would still be signed out. Whether agy's own setup in its terminal writes `modelProvider` wasn't seen (its sign-in screen wasn't run). Signed out, the start's error says to run `agy` in a terminal.
- Settings › Agents asks `agy --version` with `AGY_CLI_DISABLE_AUTO_UPDATE=true` and only `PATH` and `HOME` besides (`antigravity.Version`): with the variable it wrote nothing in a fresh home and answered in under 0.1 s; whether it checks for updates without it wasn't tried. agy is looked for in `~/.local/bin` too (`antigravity.Also`), where its installer puts it (the binary's own text checks that folder is on `PATH`).
- No cheap signed-in check: `agy models` and `agy usage` fail signed out, but they write files and check for updates.

## Sessions (seen)

- `session/new`: `sessionId` (a UUID), legacy `models` (model-and-level pairs) and `modes` (`default`, `accept-edits`, `plan`), and `configOptions` `model`, `thought_level` (its values the model's: `low, high` to `low, medium, high, xhigh`; no `max`) and `mode`; then `available_commands_update` and `usage_update` (`used` 0, `size` 1048576). No `_meta`. Auto mode was refused ("needs the OS terminal sandbox").
- `session/set_config_option` answers all three and sends `config_option_update`; a mode also `current_mode_update`. A new model resends the level option with its own list.
- `session/load` replays before it answers: the user's bare text, thoughts, messages, and **one `tool_call` per call in its end state**, no timestamps. **It resets model, level and mode to the defaults**: Nushi puts the chat's picks back after each reopen, as it does for every agent (`chats` `reapply`). `session/resume` replays nothing; a missing id there is `-32603`.
- A missing id: `session/load` and `session/fork` `-32002` "Session not found: <id>" (`Harness.Gone`). A load with another `cwd` than the session's worked. `session/close` answers `{}`. No `session/delete`.
- `session/list` ignores its `cwd` (every session of the home, newest first, no cursor at 15), leaves subagents out. A fork runs on the default model; a fork into another folder wasn't tried, so a chat doesn't move (`Moves` false).
- Titles: agy titles a session with a model call of its own on the first turn and sends `session_info_update` (`NamesSessions`).
- Terminal: `agy --resume <id>` (`Resume`; only its help was run). `agy conversations list` shows `agy acp`'s sessions, all `idle`, even one mid-turn, so it can't tell a session open elsewhere.

## Turns (seen)

- Text streams as `agent_message_chunk`, thoughts as `agent_thought_chunk`, no `messageId`. A `usage_update` `{used, size}` follows each model call; the prompt's answer has `usage` with `inputTokens`, `outputTokens`, `cachedReadTokens`, `cachedWriteTokens`, `thoughtTokens`, `totalTokens`. No cost.
- Tool calls: every update repeats the whole call plus `name` and `args` (outside ACP). `read_file` kind `read`, `edit_file` and `write_file` `edit` (titled `File <path>`, a whole-file diff on completion), `run_command` `execute` (titled with the command; its output once, at the end, as text with `\r\n` line ends, `rawOutput {"output","exit_code"}`, no terminal content); Nushi puts the output in a fence after agy's own words, its line ends made `\n` (`Harness.Output`; Markdown ran the lines together, seen through Nushi), `search_web` `search`, others `other` titled `Run <tool>`.
- A call that asks goes `in_progress`, then `pending`, then `session/request_permission` (string ids) with only `allow` (allow_once) and `deny` (reject_once). A denial or a cancelled answer fails the call and **ends the turn** (`end_turn`). `read_file` and `search_web` didn't ask in `default`; in `accept-edits` an edit doesn't, its update carrying `_meta.antigravity.autoReview`.
- Questions (`ask_question`): `elicitation/create` with `q1`, `q2`… (one choice: a string with `oneOf`; several: an array) and a `qN_other` string after each; consts `"1"`, `"2"`. The model got each pick's title with the Other text after it ("A1: Red, <note>"), one choice or several (`OtherSuffix` `_other`, `OtherNotes` on all); declined or cancelled, "User Skipped", and the turn went on.
- Plan mode has no ACP `plan`: the prompt goes to the model as `/plan <text>`, the plan is a `write_file` into agy's `brain/<id>/` (an ordinary edit call, unasked in `plan`), and nothing waits for a review. `update_steps` is a plain `other` call. So Nushi shows no plan card for agy.
- Subagents (`invoke_subagent`): the call completes at once and sends nothing of the child; the parent's turn stays open until the child is idle, then the parent's reply joins the same turn. Nushi shows it as a plain call (no subagent row: it would read as done while the child works).
- Background commands: one that runs past its wait keeps its call `in_progress` and the turn open until it ends. A daemon command ends the turn at once and **its call stays `in_progress` for ever**.
- `session/cancel` answers the prompt `cancelled` at once and kills a running command. A second `session/prompt` during a turn answers the first at once with `end_turn`; agy advertises no steering, so Nushi queues instead.
- Commands: `goal`, `compact`, `schedule`, `browser`, `plan`, `grill-me`, `learn` and the skills. Only `/compact` was run (one model call, a `usage_update`, `end_turn`); all are offered, as ACP lists them.

## Through Nushi (seen)

On 2026-12-08 the real agy 1.5.25 ran under a dev daemon of this branch (`NUSHI_DATA` and `HOME` throwaway folders, `NUSHI_SHELL_ENV=off`, the fake model and the made-up key in the daemon's environment, `modelProvider: "gemini"` in the throwaway `settings.json`, agy under the same `sandbox-exec` profile), driven through the daemon's API only:

- Settings › Agents' lookup found it, 1.5.25, ready. A chat started signed in (above), with agy's model, level and mode options and its commands.
- One turn read a file, edited it (asked: Allow) and ran a command (asked: Allow); the items were the read with its output, the edit with the whole file's diff, both prompts answered, the command with its output, the thought and the answer. The edit's prompt was titled with agy's path relative to its folder (fixed: `Harness.AskTitle`); the command's output ran together as Markdown (fixed: `Harness.Output`).
- Gemini 4 Neon, `xhigh` and Accept edits, set through the API, reached agy: its next model call went to `gemini-4-neon` with `thinkingLevel: "XHIGH"`, and an edit asked nothing.
- A cancel 3 s into a slow stream ended the turn at once with "Stopped", the text so far kept. A question came as a card with `q1` and its Other as a note; the model got "A1: (Recommended) Red, <note>".
- After the daemon's restart the chat reopened on the same session with the same 19 items, and Nushi put Gemini 4 Neon, `xhigh` and Accept edits back on it (agy had reset them). No conversation was picked up unasked (every turn had ended). A later edit's prompt, denied, failed the call and ended the turn, the file unchanged.
- A new agy process adds a notice to the first prompt of a session it loaded, even with nothing running: a user part after the prompt, `<SYSTEM_MESSAGE>` "[Notice] All your subagents and background tasks have been stopped due to server restart…". The model reads it; Nushi shows nothing of it.
- agy's text after a tool call starts with "\n\n" (Markdown drops it).
- The made-up key was in no file of the data folder or the home, nor in Nushi's log.

## Several processes on one home (seen; agy issue 1872)

- A new `agy acp` on a home picks up every conversation it takes as interrupted (`Resuming N conversation(s) interrupted by server restart`) and calls the model for it, with no client watching: another process's turn **still running** (it wrote the model's reply into that history and marked the other's running command failed), one left with work in flight by a `SIGTERM` or a closed input, and one **cancelled cleanly** before its process ended. A resumed call that needs approval didn't run; each pickup costs model calls and can chain. Nothing found turns it off.
- **Decision**: the right shape is one `agy acp` for all of a daemon's Antigravity chats, the only one where a chat's start can't run another chat's live turn; it also stops agy less often, so fewer conversations are left to pick up. It is not built yet: chats run one agent process per chat (its close kills it, its pid roots its process record, sleep stops it), so sharing one needs a shared-connection mode in `agentproc` and `chats` (client calls routed by session, a chat's close ending only its sessions), a change to every chat's core rather than to this kind. Until then each Antigravity chat runs its own `agy acp`, and the hazard stands: a second chat opening or waking while one works can run the first's turn twice. `docs/security.md` says so. A shared process still leaves a restart's pickups (an update's restart, a crash, a terminal's agy), which only agy can stop. `--process-per-session` was not tried against it.

## Stopping and leftovers (seen)

- Its input closed or `SIGTERM`, mid-turn too: `agy acp` exits 0 at once and kills a foreground command. Nushi closes its input, as for most agents.
- A daemon command leads a process group of its own and outlives agy, its group's kill included; Nushi doesn't record or stop it, as for Claude's and Ante's background commands. A workspace MCP server that ignores its input's end stays in agy's group, which the stop kills.
- Each process listens on two random localhost ports. agy writes `~/.gemini/antigravity-cli/bin/agentapi`, a 400 KB to 1.6 MB SQLite file per conversation, and `brain/<id>/` with `transcript.jsonl` (one line a step, with times, no session or call ids). Its log held no prompt or file text.

## A folder's files under ACP (seen)

- At the first prompt, with nothing trusted beforehand, agy ran a `SessionStart` and a `PreToolUse` hook from `.agents/hooks.json` and started the server of `.agents/mcp_config.json`, asking nothing. So the trust card shows those and `.agents/plugins` (`internal/antigravitytrust`, ADR 0031's amendment).
- The same from `.agent`, `_agents` and `_agent` (each a repository's root or the chat's folder; a `SessionStart` and a `PreInvocation` hook ran from each), and from a plugin's `hooks.json` in a folder a `.agents/plugins.json` names (`entries`), directly or through a file it `inherits`, and from `.agents/plugins/<p>` with only a `.antigravity-plugin/plugin.json`. A relative `entries` path in a subfolder's `plugins.json` was taken from that subfolder, not the root. An `entries` path outside the repository (absolute, or `~/`) wasn't loaded. The card shows all four places, `plugins.json` and what it names in the repository.
- Two workspaces' MCP servers of one name in one process: only the first started (the one already running keeps the name).
- `AGENTS.md` and `GEMINI.md` were in the system prompt (`.agents/rules/r.md` without front matter wasn't); a `.agents/skills` skill was listed as a command.

## Skills (docs; one place seen)

`internal/antigravityskills` lists, the project's first: `.agents/skills` (seen), `.agent/skills`, `_agents/skills`, `_agent/skills` from the folder up to the repository's root; `~/.gemini/config/skills`, `~/.gemini/antigravity-cli/skills`, `~/.gemini/skills`, `~/.gemini/antigravity/skills`; the built-ins in `~/.gemini/antigravity-cli/builtin/skills`. A skill needs `name` and `description`. No per-skill switch exists, so none is offered.

## Not built, and why

- Settings › MCP for agy: a disabled entry's shape on disk wasn't seen. No MCP servers are sent to agy (a client's servers weren't seen; it then gets none of Nushi's tools).
- Search of agy's sessions (`SessionSearcher` over `transcript.jsonl`) and open-elsewhere (`OpenFinder`): the transcript is usable but no reader was written; nothing marks a session open in another `agy acp`.
- A daemon command's sweep at the agent's stop, and its call left `in_progress`.
- The shared process (above).
