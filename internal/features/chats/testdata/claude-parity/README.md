# Claude parity scenarios

Each folder is a scenario of `TestClaudeParity` (`../../claude_parity_test.go`): one run of Nushi's Go agent (`claudeacp`, through `nushid claude-acp`) on the real `claude`, recorded at both ends. The test replays the recorded `claude` to the Go agent at the version `go.mod` pins, sends it what the recording's client sent, and checks that what Nushi makes of the replay is what it makes of the recording: a regression check against claude's real output, for a library bump or a change to how chats reads Claude (ADR 0066). Until 2026-11-25 the scenarios were runs of the Node adapter Claude ran through until 2026-11-04 (claude-agent-acp 0.94.0); its `load` is kept, frozen, in `../claude-adapter-load`, so a chat last run on the adapter is still shown to reopen on the Go agent.

A scenario is two scripts, written by hand:

- `api.json`: what the model answers. `make claude-record` serves it from a fake Messages API (`claudeagent/claudetest/fakeapi` in `github.com/afrase/claude-acp-go`), so no one's login takes part and every run gets the same answers.
- `client.json`: what Nushi does: the requests it sends the agent, its answers to the agent's requests, and when.

and the recordings `make claude-record` writes from them (never edit them by hand):

- `cli.jsonl`: `claude`'s stdin and stdout, a `claudetest` cassette, written by `claude-tee`; `cli-2.jsonl` and on for each further `claude` the agent starts in the run (a load, a fork), in the order it starts them;
- `acp.jsonl` (`acp-node.jsonl` until 2026-11-04): the ACP between the client and the agent, `{"dir":"in"|"out","msg":…}` a line, `"in"` being to the agent;
- `history/`: claude's transcripts (its project folder, the folder's own name and `memory/` left out): `history/1/` and on just before each request that reads them (`session/load`, `resume`, `fork`), `history/end/` once the run is over. The Go agent reads transcripts itself, so the test gives it these at the same points.

A scenario without `cli.jsonl` is skipped by the test, by name, until it is recorded. The test also merges each load's replay with Nushi's copy of the chat (`TestClaudeMerge`, ADR 0047: no divider); a scenario that doesn't load has the Go agent load its first session after the recording, from `history/end/`.

## How the replay keeps the client's timing

The test sends the Go agent the recorded client's messages in order, waiting where the recording's agent answered or asked. The replayed claude plays at its own pace, not the recording's, so a client's line also waits for one or two points of the run, `runGoAgent` in `../../claude_goagent_test.go`:

- **The Go agent caught up** (every line): the line goes once the Go agent has sent its copy of the last update the recording had before it that marks a point (a call's report or status, a subagent's state, a message; `mark`), and once it has sent each session that had its first update by then an update of its own, 10 s at most (`readUntil`; the test then fails saying what it waited for, and goes on so the chats compared say how they differ), so the Go agent has shown what the client saw. Without it a cancel sent after the recording showed a subagent running reached the Go agent before claude's echo of the prompt had, and the Go agent took the prompt for a queued one (`subagent-stop-turn`).
- **claude's replay waits for the line** (a steer, a cancel, a prompt queued behind a running one: `midTurn`): the line goes only once claude's script waits for the line it makes (`claudetest.Fake.Awaiting`), so it reaches claude where the recorded one did. Without it a cancel's interrupt reached claude ahead of the queued prompt just before it, and a steer ahead of a tool's hook answer.

They stay two: the first is about the Go agent's state (what it has read of claude), which claude's script can't see, the second about where claude's script is, which the Go agent's updates don't say; neither implies the other, and only the lines that write claude one mid-turn need the second.

## What the replay leaves out

The replay to the Go agent is strict and in order, so what the recording wrote claude that the Go agent doesn't write at a fixed point goes from the cassette, with claude's answers (`forGoAgent` in `../../claude_replay_test.go`):

- The window's asks before each prompt (`get_context_usage`, `"summary"`), added to a recording made before claudeacp 0.8.3 asked them (`claudetest.WithWindowAsks`); one made since (`subagent-background-takeback`) has them already, which its first claude's two asks in a row before its first prompt say (`asksWindow`).
- `generate_session_title`: the Go agent asks on a goroutine of its own after a turn, so where the ask falls in claude's stream differs from run to run; the replay answers it (with no title) whenever it comes.
- In the adapter's frozen recording (`../claude-adapter-load`) only, the `interrupt` the adapter sent as it closed a session with claude idle, and what claude wrote after it: the Go agent interrupts only a running turn, else it just ends claude's stdin, so its own recordings have none. That recording's replay also showed a command that printed nothing with claude's text for the model, which it never showed live; the test drops that text from it (`replayedAsLive`). Its one hook call (PostToolUse, under the adapter's `hook_0`) takes the Go agent's id for that hook (`hook_1`): the Go agent runs a hook call by its id.

The chats compared leave out what differs by run, not by agent: the times of this run, the ids an agent gives a permission prompt's options (the kind picked stands for its id), the recording's folder in a tool call's title, and a background command's output file, which is gone (Nushi reads that output from claude's file, not from the agent). Both sides are played through the same reading of chats, so a change to that reading that treats both alike passes: the comparison catches claude or the Go agent changing, and chats' own tests hold its reading. One check is absolute: each background command's row must end as claude's own `task_notification` in `cli*.jsonl` says its task did, read as `Task` reads it (`commandsEnded`); and each workflow's run must end as claude's `task_notification` says its task did, with no file of the run read, so it holds on any machine (`workflowsEnded`).

The replay's client goes only once the Go agent has sent what the recording's client waited for last (`client.json`'s `waitFor` steps after its last step that sends anything), as the recording's did: a turn claude runs on its own after the last prompt would otherwise be cut off.

## The scenarios

Every scenario is recorded (2026-11-25, Claude Code 2.1.331 through the Go agent, claudeacp 0.8.0, `make claude-record`; until then 2026-10-30, 2.1.312, through claude-agent-acp 0.94.0, whose `load` is kept in `../claude-adapter-load`), and the Go agent matches the recording on each (`go test -race -run 'ClaudeParity|ClaudeMerge' ./internal/features/chats`, green at `-count=20`). What the recordings showed is in `docs/facts/claude.md` (its Go-agent section). Scenarios that don't ask about a tool allow it in claude's session settings (`meta`), so only the scenarios about asking ask. `tools/claude-record`'s tests load every scenario, and play those a fake claude can take.

| Scenario | What it does | Also showed |
|---|---|---|
| `hello` | a new session, one prompt | |
| `load` | thinking, text and a command; `session/close`; `session/load` (the replay); a prompt after | `tool_use_result` equals the hook's `tool_response` |
| `fork` | a fork of the whole session, a prompt on it | |
| `fork-at` | two prompts, a fork at the first answer (`_meta.jetbrains.air.fork`, a rewind), a prompt on it, the old session closed | |
| `list` | `session/list` with a session written and one not | |
| `delete` | `session/delete` of an open session, a list, the delete again 3 s later | |
| `permission` | Yes and No on `mkdir` (no "don't ask again": claude's rules would switch the mode), "don't ask again" on another command, which then runs again unasked | |
| `question` | AskUserQuestion with two questions, the second answered with Other | |
| `steering` | a steer while the model answers a command's result | |
| `cancel` | a cancel during a command, then the next prompt (Nushi's own queue) | |
| `cancel-queued` | a prompt queued at the agent while one runs a command, then a cancel | |
| `eof-mid-tool` | the client goes while a command runs | stdin's end during a tool: no result, no idle |
| `bash-background` | a background command that ends; claude's turn on its own after | |
| `bash-background-killed` | a background command whose process group Nushi stops (`kill`) | |
| `bash-background-taskstop` | a background command stopped by Claude's `TaskStop` | |
| `bash-background-stoptask` | a background command stopped by `_session/stopTask` with claude idle, a prompt after; the stop again, and of an unknown id | the frames, no turn, the model told at the next prompt; `{}` for an ended or unknown id |
| `bash-background-stoptask-turn` | a background command stopped by `_session/stopTask` while a turn waits on a foreground command, a prompt after | the same frames mid-turn; the model told in that turn; the process gone; a foreground command's task |
| `subagent-foreground` | a foreground subagent | |
| `subagent-background` | a background subagent that ends; the held turn | `session_state_changed: idle` only once no subagent runs |
| `subagent-background-takeback` | a background subagent running; a message, stopped before the model answers, then `_session/takeBack` (twice); the subagent's report; `session/close`, `session/load`, a prompt after (2026-12-09, Claude Code 2.1.339) | `rewind_conversation` (`docs/facts/claude.md`'s Taking a message back); the report on the cut conversation; the load without the message |
| `subagent-nested` | a background subagent that starts another, whose end reaches it mid-turn | where a nested subagent's notification is kept |
| `subagent-stop-taskstop` | a background subagent stopped by `TaskStop` | |
| `subagent-stop-cancel` | a background subagent stopped by `session/cancel` on its session (Nushi's Stop) | |
| `subagent-stop-turn` | a foreground subagent stopped with the turn | |
| `subagent-worktree` | subagents with `isolation: "worktree"`: one that commits, one that changes nothing, a foreground one that leaves a file; what is left | what `.meta.json`, the lock and `toolResponse` hold (`docs/facts/claude.md`) |
| `subagent-worktree-bash` | a subagent that runs `git worktree add` itself, and writes there by absolute path | its transcript's `cwd` stays the chat's folder |
| `worktree-enter-path` | `git worktree add` by Bash, then `EnterWorktree` with its `path` (asked: Yes); where commands run; `ExitWorktree` `remove`, then `keep` | the ask for a worktree outside `.claude/worktrees/`; the transcript moved to the worktree's project folder and back |
| `worktree-enter-name` | `EnterWorktree` with a `name`; a file left, `ExitWorktree` `remove`, then with `discard_changes`; another entered and the session closed in it; a new session after | the lock on a worktree Claude made; what a close leaves |
| `worktree-bash-cd` | `git worktree add` and `cd` into it in one Bash call, then `EnterWorktree` there, `ExitWorktree` | `cd` moves the session; EnterWorktree refuses the folder it is in |
| `worktree-reopen` | the session entered a worktree by `path` and closed; loaded from the run's folder, then from the worktree's | where a resumed session runs |
| `worktree-gone` | a worktree made before the session (`git` step), entered by `path`, removed by `git` between turns; a prompt, then `ExitWorktree` `keep` | claude's warning; Bash refused |
| `worktree-second` | `EnterWorktree` by name, by another name, then by `path` to a worktree outside `.claude/worktrees/`, then `ExitWorktree` `keep` | |
| `worktree-fork` | a worktree made before the session (`git` step), entered by `path`; `session/fork` of the whole session and at its answer (a rewind), from the run's folder, each asked where it is; then the parent | where a fork of a session in a worktree starts |
| `worktree-fork-into` | `EnterWorktree` with a `name`; `session/fork` of the whole session with `cwd` the worktree's path (Nushi's Move), asked where it is, a Bash call that joins git with other commands, `ExitWorktree` `keep`; then the parent | what a fork into the worktree is |
| `worktree-reopen-name` | `EnterWorktree` with a `name`, a subagent there; the session closed in it and loaded from the run's folder | where a session resumes in a worktree Claude made; where its subagents' files are |
| `worktree-reopen-gone` | a worktree made before the session, entered by `path`; the session closed, the worktree removed and pruned by `git`, then loaded from the run's folder | the load after the worktree is gone |
| `sendmessage` | a message to a finished background subagent, which runs again | |
| `compaction` | `/compact`, then a prompt | |
| `context` | a throwaway fork, a command (`/context`) run in it, deleted after, as Nushi's commit message forks one (2026-12-14, Claude Code 2.1.346) | |
| `slash-commands` | a prompt, then `/autocompact`, `/cost`, `/context` and `/release-notes` (refused); `session/close`, `session/load` (2026-12-14, Claude Code 2.1.346) | a command's output before claude's echo of it, and again in the result (`docs/facts/claude.md`); each shown once (`TestClaudeSlashCommandShowsOnce`) |
| `slash-repeats` | a prompt, `/cost` twice, `/usage`, `/autocompact`, `/cost` queued while a command runs, `/compact` right after it, `/context`, a prompt, `/compact` again, `/usage`; `session/close`, `session/load` (2026-12-14, Claude Code 2.1.346) | the output before a `/compact` sent again after its boundary, with its uuid (`docs/facts/claude.md`); each output shown as often as claude printed it (`TestClaudeSlashCommandShowsOnce`) |
| `autocompact` | a prompt, `/autocompact 300k`, `/autocompact auto`, `_session/contextUsage` after each (2026-12-14, Claude Code 2.1.346) | the window in `get_context_usage` right after a set, the window's `usage_update` after the command's turn, each reply sent once (`TestAutoCompactFromTheRecording` in `internal/claude`) |
| `context-usage` | `_session/contextUsage` full, summary and without a detail: idle, mid-command, in a second session, before and after a `CLAUDE.md`, an agent and an MCP server | `get_context_usage`'s answer (`docs/facts/claude.md`) |
| `safeguards` | a refusal: the notice, then claude's retry | |
| `refusal` | a refusal of the retry too: the turn ends `refusal` | |
| `findings` | a `ReportFindings` call | |
| `plan` | three `TaskCreate`s, then `TaskUpdate`s through the steps; `session/close`, `session/load`, a prompt after | the `plan` updates (`docs/facts/claude.md`) |
| `workflow` | a Workflow call (two phases, four agents, one with a schema) that ends; claude's turn on its own after | the call's `toolResponse`, the run's files, the prompt answered while the run goes |
| `workflow-stop` | a running workflow stopped by `TaskStop` with its task id | the `killed` snapshot |
| `workflow-stoptask` | a running workflow stopped by `_session/stopTask`, a prompt after, the stop again | a workflow's task frames; the `killed` snapshot |
| `workflow-resume` | a two-step workflow stopped by `_session/stopTask` while its second helper waits, then resumed by the model (`scriptPath`, `resumeFromRunId`, other `args`) and run to its end | the first helper from cache; no journal line for the resume; the resume's snapshot replaces the killed one |
| `workflow-resume-load` | the same, with the session closed and loaded between the stop and the resume | the killed snapshot (`history/1`); the resume from the loaded claude |
| `workflow-worktree` | a workflow of three helpers, one after another, each with `isolation: 'worktree'`: one commits, one changes nothing, one leaves a file; what is left | the worktrees' paths and branches, the lock, what `.meta.json` and the run's files hold (`docs/facts/claude.md`) |
| `workflow-worktree-bash` | a workflow helper that runs `git worktree add` itself, writes there by absolute path, then runs the add again, which fails | its transcript's `cwd`, the failed call's `is_error`, the `.git` file's time against the call's (`docs/facts/claude.md`) |
| `ultracode` | ultracode on, then an effort change | |
| `models` | `availableModels` in the session's settings | `initialize`'s models are already filtered |
| `mcp` | a tool of a stdio MCP server (`mcp-echo`), asked about | |

## Recording

```
env CLAUDE_TEE_REAL=(command -v claude) make claude-record SCENARIOS=all    # or SCENARIOS=hello,permission
```

For each scenario, `tools/claude-record`:

1. serves `api.json` on loopback;
2. runs the agent (`bin/nushid claude-acp`, which the target builds) with a throwaway `HOME`, `CLAUDE_CONFIG_DIR` and `TMPDIR`, `ANTHROPIC_BASE_URL` at the fake API, a dummy `ANTHROPIC_API_KEY`, the CLI's calls home off, nothing else of your environment but `PATH`, and `CLAUDE_CODE_EXECUTABLE` at `claude-tee`, which runs `CLAUDE_TEE_REAL`, and what Nushi adds to an agent's environment (`claude.Environ`: the todo tools on);
3. plays `client.json`;
4. closes the agent's stdin, waits for it to end (then stops its process group), and checks that every turn of `api.json` was asked for, and nothing the scripts don't cover was.

Only a run that went as the scripts say replaces the scenario's recordings. A failed one says why and keeps its folder (the recordings, `agent.log`: the agent's stderr, `fakeapi.log`: each API call and how it was answered) for a look. Then `claude-tee -schema-diff` reports message kinds and fields the recordings have that claude 2.1.312's schemas don't (the library's `claudeagent/claudetest/cmd/claude-tee/testdata`); it never fails the build.

## `api.json`

```json
{
  "turns": [
    {"match": {"lastUserText": "list the files"},
     "content": [
       {"type": "thinking", "thinking": "I'll look."},
       {"type": "text", "text": "Let me look."},
       {"type": "tool_use", "name": "Bash", "input": {"command": "ls"}}
     ]},
    {"match": {"toolResult": "Bash"}, "content": [{"type": "text", "deltas": ["There are ", "two files."]}]}
  ],
  "side": [],
  "models": ["claude-opus-5-5"],
  "sideText": "Fake title"
}
```

- `turns` answer claude's requests for a reply, **in order, each once**. A request takes the next turn when the turn's `match` fits it; otherwise it is a miss, which fails the recording. A turn streams its `content` as the API does (server-sent events: `message_start`, each block's start, deltas and stop, `message_delta` with the stop reason and usage, `message_stop`).
- `match` (every field given must hold): `lastUserText`, text in the last user message; `toolResult`, a tool (its name, `"*"` for any) whose result the last user message carries; `model`, text in the model's name; `system`, text in the system prompt; `tools`, whether the request has tools; `capture`, values to take from the conversation (below). A turn whose `match` doesn't say `tools` only matches requests with tools, which is to say claude's conversation, not its small requests of its own.
- `capture` names ids only claude knows, a background task's or a subagent's: `{"task": "with ID: (\\w+)"}` takes the first group of the pattern's last match in the request's messages (their text and tool results), and `${task}` in the turn's text, deltas and tool inputs becomes it. A turn whose pattern finds nothing doesn't match.
- A block is `text` (`text`), `thinking` (`thinking`, `signature`) or `tool_use` (`name`, `input`, `id`: one is made up when not given). `deltas` streams it in those pieces; otherwise text and thinking come whole and a tool's input in two halves.
- A turn's other fields: `id` (the message's id, for a fork at it; one is made up when not given), `stop_reason` (default `tool_use` when it has a tool use, else `end_turn`), `stop_details` (a refusal's, as is), `usage` (`input_tokens`, `cache_creation_input_tokens`, `cache_read_input_tokens`, `output_tokens`; default: counted), `pauseMs` (a pause before each event, so the client can act mid-stream), `hang` (stop before `message_delta` until claude drops the request: a turn cut short by a cancel), `error` (`{"status": 529, "type": "overloaded_error", "message": "Overloaded"}` instead of a reply).
- `side` turns answer any request they match, as often as it comes, before `turns` are tried: for claude's requests whose number or order the scenario doesn't fix. Their `match` has no implicit `tools`.
- What neither takes and has no tools (or forces a tool): claude's small requests of its own, such as a title, get `sideText` (default "Fake title"), or a forced tool's input made from its schema. `count_tokens` and the models list (`models`) get canned answers. Anything else is a 404, in `fakeapi.log`.

The fake API refuses a key that looks real (`sk-ant-…`) and logs no content.

## `client.json`

```json
{
  "timeout": "60s",
  "steps": [
    {"initialize": {}},
    {"new": "s1"},
    {"prompt": "list the files", "session": "s1", "async": "p1"},
    {"waitFor": {"method": "session/update", "params": {"update": {"sessionUpdate": "tool_call"}}}},
    {"answer": "session/request_permission", "option": "allow_once"},
    {"await": "p1"}
  ]
}
```

Each step has one verb. Requests wait for their answer unless they have `async` (a name `await` waits for later; whatever is never awaited is waited for at the end). An answer that is an error fails the recording unless the step says `"expectError": true`. `timeout` bounds every wait (default a minute).

| Step | Sends |
|---|---|
| `{"initialize": {}}` | `initialize` with Nushi's client capabilities and `_meta` (`internal/claude`); a non-empty object is sent as the params instead |
| `{"new": "s1"}` | `session/new` in the run's folder with Nushi's session `_meta`; names the session `s1` |
| `{"load": "s1"}`, `{"resume": "s1"}` | `session/load`, `session/resume` of the session |
| `{"fork": "s1", "as": "s2"}` | `session/fork`; names the fork |
| `{"list": {}}` | `session/list` in the run's folder |
| `{"close": "s1"}`, `{"delete": "s1"}` | `session/close`, `session/delete` |
| `{"prompt": "text", "session": "s1"}` | `session/prompt` of the text |
| `{"steer": "text", "session": "s1"}` | `_session/steering`, as Nushi steers (`idleBehavior: promptRequired`) |
| `{"cancel": "s1"}` | the `session/cancel` notification |
| `{"request": "method", "params": {…}}` | any request; `"$s1"` in params is that session's id, `"$cwd"` the run's folder |
| `{"notify": "method", "params": {…}}` | any notification, the same way |

`cwd` on `new`, `load`, `resume` and `fork` is the request's folder, relative to the run's (`".worktrees/side"`); the run's folder when not given. `meta` on the same steps joins Nushi's session `_meta`, objects merged key by key (`{"claudeCode": {"options": {"settings": {"ultracode": true}}}}`). `settings` there is claude's own settings for the session, which the scenarios use to allow the tools they don't ask about (`{"permissions": {"allow": ["Bash"]}}`). `mcpServers` on the same steps is the session's MCP servers as ACP gives them (`[]` when not given); `"$mcp-echo"` in it is the library's `claudetest/cmd/mcp-echo`, a stdio server with one tool, `echo`, which `make claude-record` builds.

| Step | Does |
|---|---|
| `{"answer": "session/request_permission", "option": "allow_once"}` | waits for the agent's next unanswered request of that method and answers it: `option` picks a permission option by its kind or id (`"cancelled"` cancels); `result` answers with that JSON as it is (an `elicitation/create` answer: `{"action": "accept", "content": {…}}`) |
| `{"waitFor": {…}}` | waits for a request or notification from the agent (answers are `await`'s) that has every field given, with the same values (objects field by field), after the one the last `waitFor` found; `"capture": {"c1": "params.update.sessionId"}` names the string at that path in it, as a session is named (a subagent's session, for `{"cancel": "c1"}`) |
| `{"await": "p1"}` | waits for an `async` request's answer |
| `{"kill": "sleep 37"}` | stops the process group below the agent whose command line has the text, as Nushi stops a background command (SIGTERM, then SIGKILL; ADR 0065), once one runs |
| `{"pause": "500ms"}` | waits that long; prefer `waitFor` |
| `{"end": {}}` | ends the script there: the client goes at once (stdin's end), waiting for no answer it hasn't had |
| `{"repo": {}}` | makes the run's folder a git repository on `main` with one empty commit, without your git config; before `new`, for a scenario about worktrees |
| `{"git": ["worktree", "add", "-q", ".worktrees/side", "-b", "side"]}` | runs git with those arguments in the run's folder, as `repo` does: a worktree made before the session, or removed between turns |

Every request the agent makes must be answered by a step, or the recording fails.
