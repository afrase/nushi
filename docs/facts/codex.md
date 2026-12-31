# Codex facts

## The Go agent (codex-acp-go's `codexacp`)

Nushi runs `nushid codex-acp` with `codex-acp-go` v0.8.0. It retired the Node adapter on 2026-12-07 before all the checks in ADR 0142 were complete.

`internal/codex` starts the user's native Codex through `CODEX_PATH`. For npm installations, `codex.Native` bypasses `codex.js` and supplies `CODEX_MANAGED_PACKAGE_ROOT` and `CODEX_MANAGED_BY_NPM`. The binary needs its package files. Homebrew and standalone installations already supply a native executable.

The Go agent uses `codex app-server` over stdio. Each line contains one JSON object without a `"jsonrpc"` field. The agent sends `initialize` with `experimentalApi: true` and `requestAttestation: false`. Codex 0.163.0 accepted requests without an `initialized` notification and exited when stdin closed.

The original implementation followed `codex-acp` 2.2.2 and the experimental schema from Codex 0.163.0. Tests used a fake app-server and a live provider on 2026-11-21. On 2026-12-07, a non-OpenAI provider on Codex 0.172.0 also worked through Nushi. That run covered permissions, steering, cancellation, modes, reopen, forks, list, delete, a Plan question and an MCP approval.

## Sign-in and model selection

- `account/read` can return `{account: null, requiresOpenaiAuth: false}`. A configured provider can still accept prompts. Even `codex login status` can say "Not logged in" in this case.
- Nushi offers `chat-gpt` (ADR 0145). The agent omits it under `NO_BROWSER`. It checks the account, opens the login page if necessary and waits for `account/login/completed`. Cancelling the request cancels the login.
- The library also accepts `api-key` through request metadata, `CODEX_API_KEY` or `OPENAI_API_KEY`. Versions 2.2.2 and 2.12.1 of the retired adapter returned `-32000` "Authentication required" without a provider or login.
- Codex 0.172.0 returned built-in OpenAI models by default in a loopback test on 2026-12-17. An API key alone did not trigger discovery. Command or OAuth authentication triggered a request to `{base_url}/models`. A provider can also supply `model_catalog_json` or `model_catalog_url`. Codex expected `{"models": [{slug, …}]}` and ignored `{"data": […]}`.
- For another provider, `model/list` needs its `modelProvider`. Since v0.4.0 the agent offers the provider list and reasoning efforts only if the list includes the configured model. Otherwise it offers that model alone without an effort option.

## Permissions and questions

The agent trusts the working directory for each thread through `projects.<cwd>.trust_level = "trusted"` (ADR 0029). It sets `features.cwd_relative_turn_diffs = false` and passes client servers under `mcp_servers`.

`turn/start` applies the mode on every turn. On reload, Codex 0.163.0 returned to Auto review. Nushi never selects Full access automatically.

| Mode | Approval | Reviewer | Sandbox |
| --- | --- | --- | --- |
| `read-only` | `on-request` | `user` | `readOnly` |
| `workspace-write` | `on-request` | `user` | `workspaceWrite` |
| `agent` (Auto review) | `on-request` | `auto_review` | `workspaceWrite` |
| `agent-full-access` | `never` | `user` | `dangerFullAccess` |

Codex 0.163.0 sent `item/started` before `item/commandExecution/requestApproval`. The retired adapter on 0.160.1 reversed that order. Use `availableDecisions` for the choices. A read-only escalation offered `accept`, `acceptWithExecpolicyAmendment` and `cancel`. Cancellation declined the call and interrupted the turn. A sandbox failure alone did not trigger approval.

`thread/settings/update` selects the collaboration mode. In Plan mode, `item/tool/requestUserInput` becomes an elicitation form. The call ID need not have a corresponding tool call. The required choice includes "None of the above". The optional `<id>_note` follows the choice in `{"answers": {"<id>": {"answers": ["<pick>", "user_note: <text>"]}}}`. Withdrawal sends `{answers: {}}`. Codex sends `serverRequest/resolved` after an answer or withdrawal.

MCP calls use `mcp.<server>.<tool>` and `{server, tool, arguments}`. Despite the `execute` kind, `codex.Harness.ToolCall` classifies them as `other`. Progress can contain only `_meta.mcp_output_delta`. The final update includes the input and `_meta.is_mcp_tool_call: true`. An empty approval form becomes a permission request.

## Resume, archive and rewind

Codex stores history in `$CODEX_HOME/sessions/YYYY/MM/DD/rollout-…-<id>.jsonl`. Only one writer can hold `$CODEX_HOME/thread-writer-locks/<id>.lock`. The terminal's background app-server can retain the lock after the terminal closes. A sleeping Nushi chat releases it.

- The Go agent filters one page by working directory. The old adapter scanned all pages and required an exact path. In that test, `/private/tmp` matched and `/tmp` did not.
- `thread/resume` can fail with "no rollout found" before the first prompt. `thread/read` can still open that thread. Treat `itemsBackwardsCursor` as opaque. `thread/items/list` accepts `desc` from that cursor or `asc` without one. A null `nextCursor` ends the list.
- Replay preserves item IDs and order. The retired adapter replayed messages, thoughts, tool output and titles, but omitted permission cards, questions and the model warning. On 2026-10-27, Codex 0.163.0 stored a branch rename notice and the user's text as two blocks in one message. `session_meta.git.branch` kept the original name.
- `session/delete` calls `thread/archive`. Codex moves the rollout to `$CODEX_HOME/archived_sessions/`. `codex resume <id>` offers "Unarchive and resume". `codex delete <id>` permanently deletes the session.
- `codex.Harness.Gone` reads `data.details` from Internal error. Tests on 2026-10-26 distinguished archived sessions from permanent deletion or unknown IDs ("no rollout found for thread id <id>"). Removing an archived rollout by hand left the database entry intact.
- A fork can change `cwd`. Codex cuts history at `lastTurnId` and keeps the entire turn. Steering adds a `userMessage` inside that turn. Rewinding there once hid messages and images that Codex still had. Since v0.6.0 the agent refuses that cut. Select the message that started the turn.

## Steering, Stop and goals

On 2026-12-17, Codex 0.172.0 rejected stale `turn/steer` requests with `-32600`. The reasons were "no active turn to steer" and "expected active turn id `<id>` but found `<id>`". A failed command did not prevent steering during an active turn. When idle, the Go agent returns `promptRequired` if the client requests it, as Nushi does.

`turn/interrupt` ends the turn and withdraws questions. A running command can continue until it exits. Its `item/completed` and `_meta.terminal_exit` can arrive after the prompt ends. Closing a busy session interrupts the turn before `thread/unsubscribe`.

Codex 0.172.0 continued a goal after the prompt ended in a fake-model test on 2026-12-22. An interrupt alone let it resume on the next prompt or load. Since v0.4.2, Stop also pauses the goal. Use `/goal resume` in the terminal to continue. Closing without Stop lets the goal continue on reopen.

Nushi tracks this work through `_meta.codex.threadStatus`. Codex can send `active` before the load response, then stay silent until `idle`. Version v0.4.3 forwards that early update.

## Images and compaction

A text block needs `text` even when empty. Codex 0.172.0 rejected a missing field on both `turn/start` and `turn/steer`. The 0.178.0 schema also requires it. Through v0.4.0 the agent omitted empty text. An image alone worked, including a 3.7 MB, 2880×1800 PNG.

On 2026-12-24, Codex 0.172.0 sent every previous image again on each request to a fake model. Images up to 6,000 px retained their original bytes. A 1600×1000 PNG of 1.5 MB cost about 1,600 tokens but occupied 2 MB per request. A server can reject the request while the context meter still reads half full.

Codex did not retry a 400 `request_too_large`. It tried a 413 six times. Native compaction sent the same images and failed too. Since v0.6.0, `/compact` can retry compaction in the same thread with one line of text per image. The test request shrank from 16.2 MB to 0.05 MB. Later prompts still accepted images.

## Usage and failed turns

Codex 0.163.0 sent `thread/tokenUsage/updated` before `turn/completed`. Without model metadata the window was 258,400 tokens. The warning could precede the `turn/start` response. ACP reports uncached input as `inputTokens − cachedInputTokens − cacheWriteInputTokens` and counts cache tokens separately.

`thread/tokenUsage/updated` gives token counts but no price. When Nushi knows the model and all the rates it needs, it uses these counts to estimate API cost locally, including on a subscription. It does not read the Codex login.

One provider on 0.172.0 repeated reasoning as `item/reasoning/textDelta` and `summaryTextDelta`. Since v0.3.5 the agent uses the first kind it receives.

A fake provider omitted `total_tokens` from `response.completed` on 2026-12-24. Codex 0.172.0 made six requests in about 6 s, repeating the text each time. The five retries used `willRetry: true` with the reason in `additionalDetails`. Each model request had its own retry count. One successful response let the turn continue. Exhaustion produced `willRetry: false`, `systemError` and a failed `turn/completed`. The thread still accepted the next prompt.

Through v0.4.3, the agent returned `end_turn` and showed the error as text. Since v0.4.4, a failed prompt carries `data.details`, `codexErrorInfo` and `data.usage`. Nushi counts those tokens through `failedUsage` and offers Try again or Continue. A spent limit has no usage. Autonomous goal turns have no prompt to fail, so the agent displays the error as text.

## Account limits

Read in the source of Codex 0.180.0. The CLI ran offline on 2026-12-31 with an empty home, signed out and with a made-up API key. Nobody has run this on a real login yet.

- `account/rateLimits/read` needs no thread and calls no model. Codex asks its service with its own login. `rateLimitsByLimitId` has every limit, and `rateLimits` repeats the main one (`codex`) for older clients.
- A limit has a `primary` and a `secondary` window with `usedPercent`, `windowDurationMins` and `resetsAt`. `individualLimit` is what the user may spend. Any of them can be null. Don't assume how long a window is.
- Before 0.160 the call took no params. An older CLI answers -32601, or -32600 with "unknown variant".
- Signed out, on an API key or with a provider that tells no usage, it answers -32600. When its service fails it answers -32603 and quotes the service's reply, which codex-acp-go cuts off.
- `account/rateLimits/updated` follows a model's response. It names no thread and leaves out what didn't come, often a limit's name and always the spending limit. The protocol says that clears nothing. A thread can repeat its own older figure after another thread told a newer one, so codex-acp-go passes each reading on once.
- Only a 429 sets `rateLimitReachedType`. It covers credits and a workspace's spending limit, which have no window.
- `account/updated` also comes for the login Codex already had. A running app-server keeps its login after `codex login` runs elsewhere.
- `account/usage/read` counts the account's tokens by day in every client, Nushi's turns included. Nushi doesn't use it.

## Skill discovery

Tests used Codex 0.163.0 over stdio with temporary homes on 2026-10-27.

- `skills/list` includes `$CODEX_HOME/skills/<dir>/SKILL.md`, `~/.agents/skills`, bundled `.system` skills and enabled plugins as `<plugin>:<skill>`. It lists duplicate names separately.
- Codex searches `.agents/skills` and `.codex/skills` from the working directory through the repository root. Outside a repository it checks only the working directory. Discovery works even in untrusted projects.
- A linked directory works. Codex silently skips a symlink to `SKILL.md` itself. The result contains the resolved file path. Missing YAML front matter or `description` puts the file in `errors`. The directory name supplies a missing `name`.
- Only the user's `[[skills.config]]` applies. Select one absolute file path or one name. A name matches all copies. The last match wins. `[skills.bundled] enabled = false` removes bundled entries entirely.
- `skills/config/write` accepts any absolute path, even a directory that matches nothing. Disabling adds or changes an entry. Enabling removes it and can remove the preceding comment. Read `effectiveEnabled` for the result.

## MCP configuration and trust

[ADR 0171](../adr/0171-codexs-mcp-servers-through-its-own-writer.md) covers the editor. On 2026-12-17, tests used Codex 0.160.1, 0.172.0 and 0.178.0 with temporary homes and fake servers. The project and isolation tests used 0.172.0 on 2026-12-18.

Codex merges `[mcp_servers.<name>]` by key across layers, including thread overrides. A project command can inherit user arguments, environment and timeouts. A user server named `nushi` with `enabled = false` can disable Nushi's tools. A `url` under that name conflicts with Nushi's stdio command and can prevent every thread from starting.

- Codex supports stdio and streamable HTTP. It has no SSE transport and rejects `bearer_token`. Nushi checks for incompatible fields after merging. A `command` conflicts with HTTP fields. A URL server cannot have `args`, `env`, `env_vars` or `cwd`. Both accept `scopes`.
- Project layers run from the root to the working directory. The nearest user-defined `project_root_markers` entry sets the root. By default a `.git` file counts, but a `.git` directory needs `HEAD`. Without a marker only the working directory contributes a file.
- Trust in the user's config covers nested layers and linked worktrees. `config/read {includeLayers: true, cwd}` parses untrusted layers with a `disabledReason`. Codex ignores private server tables under `projects`. Project login requires trust in the file. A CLI `-c` trust override did not suffice.
- `config/read` returns secrets and unknown keys. Type errors can quote values. `codex mcp list --json` prints environment and header values and contacts HTTP servers for authentication status.
- Without a thread, `mcpServerStatus/list` starts all enabled user servers and waits for the slowest (default 30 s). `runtimeStatus` stays null. Inspect `toolsError` and `authStatus`. A thread includes project servers but also loads hooks and project config.
- `mcpServer/oauth/login` includes `loginId` from 0.172.0. Logout requires the CLI. The default store can reach the Keychain even with a temporary `HOME`. The `"file"` store uses `$CODEX_HOME/.credentials.json`. Tests reached OAuth discovery only.

### Why Nushi edits a copy

`codex mcp add` rewrites the whole server section and can discard comments and unknown keys. `config/batchWrite` accepts only the user file. For project edits, `internal/codexmcp` gives Codex a copy as its user config.

- A whole-table replacement with a comment above inline `env` returned "ok" but left invalid TOML. Removal and addition in one batch avoided the corruption. This moves the entry and removes preceding comments. On 2026-12-22 removal also took a file header and a commented table.
- The writer follows symlinks, writes mode 0600 and converts CRLF to LF. The returned `version` is the SHA-256 of the resulting bytes. Removing the last server can leave an empty file.
- A valid project file can fail as user config. Codex ignores some provider, profile and notification keys in projects. A partial `enabled = false` entry can inherit a user transport in a project but lacks one in isolation.
- Running a copy can execute provider authentication and telemetry helpers, contact marketplaces, read instruction files and create databases elsewhere. Even the default plugin sync ran Git. A temporary `CODEX_HOME` alone cannot isolate those effects.
- Nushi restricts project keys through `copyKeys` and copies only `config.toml`. It supplies both `HOME` and `CODEX_HOME`. Without them Codex used the account's real home. Overrides redirect database and log paths, select a built-in provider and substitute a nonempty instruction file. They also disable plugins, analytics and telemetry and select file credentials.
- Sandbox tests detected no external writes, child commands or connections with those controls. The observations covered 4 to 12 s per probe. The tests did not establish safety for arbitrary future keys.

A running chat sees changes on the next thread or after `config/mcpServer/reload`.

## Coverage limits

The Go agent lacks most retired adapter commands, including `/review` and `/goal`. It lacks fast mode, question timeouts, separate subagent sessions, background terminal controls, generated titles and recovery after app-server exit. It refuses `item/permissions/requestApproval`.

The recorded runs did not verify ChatGPT login, OpenAI model metadata, quota handling, managed network approvals, long history pagination or MCP forms.
