# Ante facts

Nushi supports Ante 0.2.14 and later. The bridge in `internal/ante` runs `ante serve --stdio`. Tests covered 0.2.14, 0.3.2 and 0.4.1 with temporary homes. Model tests used local stand-ins.

## Sessions and replay

Ante sends no greeting. Each operation needs an `op_<ULID>` ID. An event's `parent` identifies the operation. An input's ID also identifies its turn.

- `StartSession` reads defaults from `$ANTE_HOME/settings.json`. The default home is `~/.ante`. Resume keeps the session model but uses the current permission mode.
- `ResumeSession` ends any active session, announces the new session, refreshes extensions and replays saved events. There is no end marker. The bridge sends `ContextReport` immediately afterward. Ante answers operations in order, so that reply marks the end.
- Live turns can send `MessageDelta` and `ThinkingDelta` before repeating the complete text. The bridge suppresses the repeat and numbers messages `<turn id>.<n>`. Replay has only the complete text.
- Approval precedes `ToolStart`. A denied call can end without a start. The bridge omits `AcceptAlways` because it writes a rule to `settings.json`. Questions use `TurnPause.Question` and `QuestionResponse`.
- From 0.4, `Error` and `Info` carry a headline and details. Earlier versions sent text. Version 0.4.1 also sent an unsolicited `SessionUpdated` after the first turn.

The bridge lists sessions from `sessions/<id>/meta.json` and deletes the session directory. It strips the terminal's `<folder-structure>` from titles and replay. Resume resets recorded usage and updates `last_active_time`.

Ante takes no session lock. In a concurrent test, the terminal and Nushi both appended to `events.jsonl`. Resume used `dialog.json` and saw only the last writer's turn. Atomic replacement of individual files did not prevent that loss.

## Rewind and steering

Tests on 2026-12-24 covered Ante 0.4.1 live, after sleep and after a daemon restart.

`ForkSession` requires an idle session. It saves a fork just before the specified turn. The bridge resumes the fork on a separate host. The first input gives an empty conversation.

A steer during a turn has its own `UserInput` ID but cannot serve as a fork point. Ante keeps the entire turn, including later calls and the steered message, even after interruption. Rewind to the message that started the turn. A steer while idle starts a new turn and permits a cut.

A steer can appear in the log before the completed text that Nushi already began to display. A host crash can also leave a missing `TurnEnd`. The daemon supplies `nushi.forkNext` to distinguish a steer from the next prompt. The bridge relies on log order only for messages known solely from replay.

## Moving a session

On 2026-12-11, Ante 0.4.1 used `meta.json`'s `"dir"` regardless of the host's directory. The 0.4.5 protocol still had no directory argument for `ResumeSession`.

Move changes the fork's `"dir"` before its first resume (ADR 0014). Earlier turns remain available. Ante reads `AGENTS.md` from the destination on each request. The original keeps its directory.

If the source directory disappeared, Ante cannot resume the session to fork it. The bridge copies `dialog.json` and the event log without the source's `SessionEnd` records. It sets a new ID, `"forked_from"` and destination in the metadata. Tests also covered a compacted session and a later load from another directory.

The move tests omitted Linux, older versions and subagent logs. Ante's native fork omits `subagents/`.

## Models, commands and skills

On 0.3.2 and 0.4.1, `UpdateSession` changed the active provider only with an explicit `provider` string. A model ID alone never switched providers. A missing credential could fail the next turn after a successful switch. Session changes survive resume without changing user settings.

`ante catalog` can exit successfully after skipping a malformed `$ANTE_HOME/catalog.json`. Check stderr for warnings that can quote configuration values. `ante auth list --json` returns credential references and state. `ante auth add <name>` stores a file under `$ANTE_HOME/auth/credentials/secret/`.

- The bridge handles `/model [id]`, `/effort [level]` and `/compact [what to keep]` before skills. Invalid effort values can produce an error without a parent ID, so the bridge checks them first.
- On 0.2.14, `SlashCommand` expanded a skill without saving a `UserInput` event. A plain slash prompt went to the model literally. Replay can therefore show a skill response without its prompt.
- Version 0.3.2 ended compaction with `InfoBlockAppend`. Version 0.4.1 removed the block. Success gives `CompactEnd` and a usage update. Failure gives a null summary and an error. An already small context produces only `Info`.

On 2026-10-27, 0.2.14 searched only the working directory for project skills. Project skills outranked user skills. Within each scope, `.ante/skills` won over `.agents/skills` and then `.claude/skills`. User Ante skills follow `ANTE_HOME`. Bundled skills live under `$ANTE_HOME/.system/skills`.

Ante followed linked roots, directories and `SKILL.md` files outside the project without asking. It skipped hidden and nested directories. The nearest `.ante/settings.json` could enable skills despite a user setting. Exclusions accumulate and override inclusions. Session listings omit excluded skills and file paths.

## MCP servers

**Ante 0.4.1 started project servers without a trust prompt.** Version 0.2.14 ignored project server definitions. The 2026-12-18 tests found these precedence rules.

| Scope | Files in descending priority |
| --- | --- |
| Project | Nearest `.ante/settings.json` (`mcp_servers`), then nearest `.mcp.json` (`mcpServers`) |
| User | `$ANTE_HOME/settings.json`, then `~/.ante/mcp.json` |

Ante searches independently for each project file. It ignores project `.ante/mcp.json`. A project entry replaces the user entry of the same name. A project can add names to `disabled_mcp_servers`.

Nushi lists only `settings.json` for the user scope. It edits project entries in their own files and adds them to the nearest `.ante/settings.json` from 0.4.1. It checks user servers only and withholds project sign-in. See [ADR 0058](../adr/0058-antes-mcp-servers-in-its-settings.md).

### Writes and status

- Use one `command` or `url`. Ante supports stdio and Streamable HTTP. Legacy SSE failed. An empty `enabled_tools` allows every tool.
- On 0.2.14, `enabled: false` and `disabled: true` had no effect. Ante rewrote settings with mode 0644 and discarded unknown keys. `ante.EditSettings` shares Ante's exclusive `settings.json.lock` for server and skill edits. Reload the session to read changes.
- An empty tool list can mean failure or a working server without tools. Version 0.3.2 sent a warm-up notice. Version 0.4.1 sent an initial empty list, then `ExtensionRefreshed` after all servers finished or timed out (15 s).
- Only failures produced `Info` with `kind: "mcp_failed"` after the final list. Nushi sends `ContextReport` after that list so it can detect completion even when every server connects.

### Sign-in compatibility

CLI help and binary inspection on 2026-11-03 identified the commands. The tests did not run OAuth.

| Version | Server sign-in |
| --- | --- |
| 0.2.14 | No server login command |
| 0.2.15 | `ante mcp login [--force] [--no-browser] <NAME>` |
| From 0.3.0 | `ante auth login [--no-browser] <NAME>` |

Check `auth login --help` for MCP support first. Earlier versions offered provider login under the same name. Users must sign in again after upgrading from 0.2.15. An `Authorization` header bypasses OAuth. An obsolete `oauth` block needs a configuration change. Nushi matches `requires sign-in` in errors and leaves token storage to Ante.

## Subagents and background jobs

On 2026-11-03, 0.3.2 ran `explore` and `general` within the Agent call. Parallel calls interleaved by `tool_use_id` with independent sequence numbers. A child command that needed approval ended with `Denied`. `Interrupt` cancelled all running subagents. The protocol offered no individual stop or message.

`ToolUpdate` contains abbreviated steps and text. The parent log omits these events. The bridge restores steps from `sessions/<parent>/subagents/<suba id>/events.jsonl`. It uses the opening record to identify cancelled calls and searches other sessions after a fork. A failed child model can still produce `Completed` with `...[interrupted] (<why>)`. The bridge marks that call as failed.

The 0.2.14 Bash description says a command can become a detached job after `max_wait_ms`. The bridge displays the returned PID as JSON. Nushi offers no separate background row or Stop. The tests did not run this case.

## Image limits and usage

In tests on 2026-11-09, 0.3.2 sent PNG and JPEG files unchanged through 2000 px on the long edge. It resized larger images to 2000 px and converted them to JPEG.

Ante estimated image tokens as base64 length divided by four. With automatic compaction, the prompt had to fit within 90% of `context_limit` minus current usage. If the combined input exceeded that budget, Ante silently replaced **every image in the prompt** with omission text in `dialog.json`. A separate `max_request_images` cap keeps the newest images.

The bridge limits pasted images to 400 KB each and shares half the estimated remaining space among them. `internal/imagefit` tries smaller dimensions and JPEG quality levels. Transparency requires PNG. The bridge warns if the smallest result still exceeds the estimate. It passes undecodable images and images over 36 megapixels unchanged.

On 2026-11-26, both `OpenAiCompatible` and `AnthropicMessage` included cached tokens in `input_tokens` on 0.3.2. `HarnessInfo.CacheInInput` tells Nushi to subtract `cache_read_tokens` and `cache_creation_tokens` when the input can cover both. Other versions remain unmeasured. A version that already excludes cache could undercount input.
