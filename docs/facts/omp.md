# oh-my-pi facts

`internal/omp*` uses the installed `omp`. Nushi offers the agent only when it finds the program. The notes below distinguish source readings from observations over ACP.

## Agent facts (oh-my-pi 18.12.6)

The initial checks used `omp --mode acp` and the bundled source.

### Startup and sessions

omp requires Bun ≥ 1.3.14. Release binaries such as `omp-darwin-arm64` include Bun. Homebrew’s `can1357/tap/omp` installs a binary. Before 0.27.1 Nushi also checked for `bun` on PATH ("Needs Bun"). On 2026-11-10, 18.12.6 answered `--version`, `initialize` and `session/new` with `PATH=/usr/bin:/bin` and a temporary `HOME`.

- `initialize` reports `agentInfo` as `omp`, `loadSession`, `promptCapabilities.image` and `_meta.steering.supported`. Extensions include `_omp/usage` and `_omp/extensions`. `sessionCapabilities` supports list, fork, resume and close. `session/delete` fails with "Unknown ACP ext method".
- `session/new` supplies legacy modes and config options. `mode` selects default or plan, independent of permissions. `model` uses `<provider>/<id>` and persists per session. With `FIREWORKS_API_KEY` the test listed 35 Fireworks models and defaulted to Kimi K3. `thinking` (category `thought_level`) offers off, auto and model-specific levels.
- `session/load` replays user messages, tool calls and replies with fresh message IDs. `session/fork` copies the whole session.
- `session/list` returns `{sessionId, cwd, title, updatedAt, _meta: {messageCount, size}}` in pages of 50 with an offset cursor. Both `/tmp` and `/private/tmp` matched. A `-p` run had an empty title.
- `PI_CODING_AGENT_DIR` relocates only `agent/`. Isolate all of `~/.omp` with a temporary `HOME`. Files in `~/.omp/agent/sessions/<folder name>/<time>_<id>.jsonl` start with a title, then `{"type":"session", id, cwd, parentSession?}`.
- A writer holds a flock on `~/.omp/run/session-owners/<id>.lock`. Another writer saves a new session with `parentSession` and reports "Session … is open for writing in another omp process, so this session now saves to …".

### Turns and questions

Only bash, delete and move requested permission. The choices were Allow once, Always allow, Reject and Always reject. The request preceded `tool_call`. Writes and edits did not ask. The harness removes the `$ ` prefix from command titles.

The ask tool requires form elicitation. Each `qN` uses `oneOf` followed by `qN__other`, "Other (type your own)". In the 18.20.0 source (2026-11-25), nonblank `customInput` clears `selectedOptions` for single choice. Multiple choice keeps both. An empty answer cancels the turn.

`usage_update` includes usage, size and cost. The final result includes usage. Another prompt cancels the turn. `_session/steering` inserts text into it ("injected").

### Changes in 19.4.1

The 2026-12-02 comparison used release binaries for 18.20.0 and 19.4.1, `env -i`, temporary `HOME`, a dummy key and a loopback fake model. Sources also included the version 19 changelog.

- The tested ACP fields matched across initialization, options, turns, approvals, questions, usage and session operations. A command’s `tool_call_update` can add `access`, `trace`, `timeoutSeconds` and `wallTimeMs` in `rawOutput.details`. Nushi ignores them.
- In a single-question test, `message` became "Fill in the form". Only the field’s `title` contained the question. Version 18.20.0 repeated the question in both places. Nushi keeps `message` because it supplies the answered card’s only heading.
- This Mac offered `apple/on-device` ("Apple AFM 3 Core Advanced") without a key. The command count rose from 52 to 54 with `commit` and `ultrafast`. Version 19.3.0 made `/fast`, `/ultrafast` and `/computer` toggles.
- Version 19 held the writer lock immediately after `session/load`. Version 18.20.0 acquired it later. A terminal `omp --resume` can therefore create a separate session sooner. Nushi excludes its own sessions from "open elsewhere".

### Project code

The 18.12.6 source loads extensions, hooks, custom tools, command modules and LSP servers without asking. It searches `.omp`, `.claude`, `.codex`, `.gemini` and `.opencode`. Settings can name more extensions or a shell and also come from `.cursor`. ACP ignores MCP configuration. omp keeps no trusted-folder record.

The 19.3.0 changelog says "Project discovery is limited to supported MCP servers, skills, commands, and `.claude/CLAUDE.md`; Gemini CLI, Copilot, Cursor, Windsurf, VS Code, and Cline configuration discovery was removed."

In 19.4.1, tests used invented project modules and marker files. They covered `session/new`, bash, a write and an edit. The trust card still lists older locations because it cannot distinguish 18 from 19 during inspection.

- Only `.omp` ran the extension, `hooks/pre`, tools and command modules. Modules in `.claude`, `.codex`, `.gemini`, `.opencode`, `.cursor`, `.agents`, `.agent`, `.pi` and `.vscode` did not run.
- A write started language servers from `lsp.json` and `.omp/lsp.json`. It skipped configurations under `.claude`, `.agents`, `.vscode` and `.pi`.
- With `tools.commands` on by default, bash exposed `debug --action launch --adapter <name> --program <file>`. The normal command prompt preceded launch. Adapters ran from `dap.json`, `.dap.json` and `.omp/dap.json`. omp skipped `.agents/dap.json`. The trust card missed these files until 2026-12-02.
- Like `lsp`, `dap` accepts `dap` or `.dap` with `.json`, `.yaml` or `.yml`. Search order starts with the folder and `.omp`, then user settings. The 18.20.0 source also checks `.claude`, `.codex` and `.gemini`.
- Hooks and status lines in `.claude/settings.json` and `settings.local.json` did not run. Neither did `package.json` extensions for `omp` or `pi`. The direnv allow list was empty, so `.envrc` did not run.

No project MCP server started automatically over ACP. The test covered these paths.

- `.mcp.json`, `mcp.json`, `.omp/mcp.json`, `.omp/.mcp.json`
- `.claude/.mcp.json`, `.claude/mcp.json`, `.claude.json`, `.cursor/mcp.json`, `.vscode/mcp.json`
- `.gemini/settings.json`, `.windsurf/mcp_config.json`, `.roo/mcp.json`, `.codex/config.toml`, `opencode.json`, `.opencode/opencode.json`

`/mcp list` included the server in `.omp/mcp.json`. `/mcp test` would start it. In the same folder, `omp -p` started servers from `.mcp.json`, `mcp.json`, `.omp`, `.claude/.mcp.json`, `.codex/config.toml` and both OpenCode files.

### Skills

`internal/ompskills` follows version 19 because it cannot see the installed version here. Project skills load without a trust prompt.

The 18.12.6 checks (2026-10-27) used Bun 1.4.4, temporary `HOME`, `omp skill list --json`, ACP `available_commands_update`, `src/discovery/*.ts` and `src/extensibility/skills.ts`. The 2026-12-02 tests compared `omp skill list <dir> --json` with ACP `skill:` commands after `session/new`. They agreed on both 18.20.0 and 19.4.1 with each `skills.enable*` setting on and off.

In 18.12.6 the first provider kept the name. Directory searches stopped at the repository root or, outside Git, the home folder or `/`. They skipped the home folder itself. There were no built-in skills.

1. `.omp/skills` from the working folder upward, then `~/.omp/agent/skills`. `skills.enablePiProject` and `enablePiUser` default on.
2. Skillshare installs (`omp skill install`, `skills.lock.json`).
3. `.claude/skills` upward by default (`skills.enableClaudeProject`), then `~/.claude/skills` with `skills.enableClaudeUser: true`.
4. Claude and omp plugins.
5. `.agents/skills` and `.agent/skills` upward, then `~/.agents/skills` and `~/.agent/skills`. `skills.enableAgentsProject` and `enableAgentsUser` default on.
6. `.codex/skills`, then `~/.codex/skills` with `skills.enableCodexUser`.
7. `.github/skills` in the working folder.

The 18.12.6 source suggested "the nearest `.codex`". Both later binaries read `.codex/skills` only in the working folder. Both versions retained the `.omp`, `.claude`, `.agents` and `.agent` project searches. The switches included `enablePiProject` and `enablePiUser` for omp.

Version 18.20.0 read Claude and Codex user skills when enabled and local `.github/skills`. Version 19.4.1 skipped all three. It removed `skills.enableClaudeUser` and `enableCodexUser`. The 19.3.0 changelog says "omp no longer imports other agents' user configuration automatically. The first launch offers to migrate previously inherited settings to `~/.omp/agent`".

#### Loading and disabling skills

- Use `<root>/<name>/SKILL.md`. Discovery skips hidden folders and nested files such as `skills/group/x/SKILL.md`. The front matter `name` defaults to the folder name. A `/` or `\` in the name excludes the skill.
- `.omp` and `.github` require descriptions. `.agents`, `.claude` and `.codex` accept plain text. `enabled: false` hides a skill. `hide: true` or `disable-model-invocation: true` excludes it from the prompt only.
- Linked roots, folders and `SKILL.md` files load. Identical files load once. Different content under the same name produces a warning and `<namespace>/<name>`. For example, `~/.agents/skills/dup` became `agents/dup` beside a project’s `dup`.
- `disabledExtensions: ["skill:<name>"]` or `skills.ignoredSkills: ["<glob>"]` in `~/.omp/agent/config.yml` disables matching names across sources. `skills.includeSkills` selects names. `skills.enabled: false` disables all skills.
- The nearest `.omp/config.yml` up to the repository root controls project settings. A nearer `.omp` can mask the root configuration. Project settings also merge `.omp/settings.json` and the working folder’s `.claude/settings.json`.

`omp skill list [dir] --json` excludes disabled skills. Running from home with `dir` as an argument produced the same result. The response was `{skills: [{name, description, filePath, baseDir, source: "<provider>:<level>" (native, agents, claude, codex, github, skillshare…; user | project), hide}], warnings: [{skillPath, message}]}`. ACP offers `skill:<name>` with the hint "arguments" without a key. `/skillful` toggles the prompt listing.

### Background commands

In the 18.12.6 source (2026-10-29, no live run), `async: true` or 60 seconds of execution turns bash into a job. The call stays `in_progress` until completion. omp stops jobs through `proc://<id>/kill`. Its built-in shell starts children directly. Their process group may include omp. Nushi provides no background row or Stop for these jobs.

On 2026-12-11, 19.4.1 ran `CALL bash {"command":"sleep 40; …","async":true}` over raw ACP with temporary `HOME` and `tools/fakemodel`.

1. The call reported `completed` with `[backgrounded as bg_1, killed at 300s total; result arrives as follow-up; never poll]` and `details.async.state: "running"`.
2. Output returned the call to `in_progress`. It reported `completed` again at the end.
3. `session/prompt` waited for the job and the model’s reply to its result (40 seconds here). Move, rewind and sleep waited for the turn.

**Cancellation can leave the job running.** `session/cancel` returned `cancelled` immediately. The job wrote its file 12 seconds later without another update or turn. Closing omp’s input ended the job. Moving the chat, sleeping or restarting for an update also stops the agent.

## Moving a session

Nushi uses `--fork` for moves (ADR 0014). Tests on 2026-12-11 used the 19.4.1 Homebrew binary under `env -i` and through a dev daemon. Both used temporary storage and `tools/fakemodel` on loopback with a dummy key. The setup used `mock` in `~/.omp/agent/models.yml` with `modelRoles.default: mock/fake-1` and `tools.approvalMode: yolo` in `config.yml`.

### Folder and identity

ACP compares folder strings after `path.resolve`. `session/fork {cwd: <another folder>}` returned `-32603 "ACP session fork was cancelled: <id>"` and wrote nothing. `session/load` also refused a different folder ("ACP session load was cancelled").

`omp --help` omits `--fork`. The flag table includes it and Tern uses `omp … --fork <file>`. Starting `omp --mode rpc --fork <id or file>` in the destination copies all entries, even with an active ACP writer.

- The copy gets a new ID and uses `<time>_<id>.jsonl` and a neighbouring `.<file name>.lock.os`. A title record precedes `{type: "session", version: 3, id, timestamp, cwd, parentSession: <the original's id>, providerPromptCacheKey}`. `parentSession` stores an ID. [Pi stores a path](pi.md#moving-a-session).
- The binary indicates that omp copies `<file without .jsonl>/` for artifacts. The test had no subagent to confirm this.
- Even a run that exited 2 on an unknown flag had already written the copy. The fork left the original unchanged (checksum and `cmp`). Stopping the original ACP process later appended a `custom` entry named `session_exit`.
- Reopen the copy with the header’s exact `cwd`. omp resolves symlinks and drops macOS’s `/private` when both paths identify the same folder. For example, `/private/tmp/x` becomes `/tmp/x`. ACP `session/new` preserves the supplied spelling.

### One-shot RPC process

RPC emits `{"type":"ready",…}`, `available_commands_update` (tens of KB) and other messages before reading input. `{"type":"get_state","id":…}` returns `{"type":"response","id","command":"get_state","success":true,"data":{sessionId, sessionFile, thinkingLevel ("high"), model, systemPrompt, …}}`. Closing input ends the process with exit 0 without calling a model.

With `--no-tools --no-extensions --no-skills --no-rules --no-context-files --no-lsp --no-title`, no project module or server ran. No marker appeared. `get_state` showed no tools or project instructions in `systemPrompt`. The process still read `.omp/config.yml`.

Without those flags, omp loaded extension, hook and tool modules, the configured extension and the `.omp/mcp.json` server under `__omp_worker_daemon`. It included `AGENTS.md`, rules and skills in the prompt. Neither run read `CLAUDE.md`.

ACP `session/load {copy's id, cwd: the header's spelling}` replayed the full conversation. Tools returned despite `--no-tools` during copying. The next prompt included a separate `<system-reminder>` naming the destination. `bash pwd` confirmed it. The copy reopened after restart. The original resumed in its own folder without later turns.
