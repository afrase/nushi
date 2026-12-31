# 0173. An agent runs in the daemon's own process

Status: accepted, 2026-12-24. Amends [0037](0037-agents-you-set-up.md) (every agent is the user's own CLI), [0032](0032-idle-chats-sleep.md) (every idle chat sleeps) and [0047](0047-nushis-copy-of-transcripts.md) (a reopened chat's replay is merged with Nushi's copy). Amended 2026-12-25 (Nushi's tools, questions, the system prompt; three APIs; MCP servers), 2026-12-26 (skills), 2026-12-28 (inspection, a ChatGPT plan), 2026-12-29 (sleep and memory) and 2026-12-30 (local image reads).

## Context
Every agent so far is a program of its own that speaks the Agent Client Protocol to the daemon, some through a bridge. deshi (`github.com/afrase/deshi`) is a Go library: one shell tool, a chat that is one file which only grows, and an API of numbered events. A bridge for it would be a second process that turns those events into ACP updates, which the daemon then turns back, and on the way loses what the library knows and ACP has no words for: that a turn is its own, how it ended, that a try of a request is void and when the next one starts, the end of a command in the background.

## Decision
- **`chats.Kind` has `Open` beside `Launch`.** `Launch` starts a program and gets an `acp.Client`. `Open` makes an `Agent` in the daemon's process and gets a function that takes neutral events (`model.AgentEvent`), the same ones that every other agent's ACP updates are translated to. Everything after that is one path for both: queue, notices, usage, copies, notifications.
- **The adapter (`internal/deshi`) meets `chats.Agent` with ACP's plain structs** as argument types only. Nothing is encoded, and no pipe exists. What ACP has no method for is an optional interface in the chats feature (`Continuer`, `Freer`).
- **One library harness serves the whole daemon**, since the library allows a chat to be open once in one harness. An `Agent` holds one chat's sessions, as for other agents.
- **The history decides.** What a reopened chat shows is the library's history. Nushi's copy adds only what the history never had (Nushi's own notices, a message that was never taken), each at its place, found by id. Texts are never compared.
- **A message carries its id** to the agent in its text block's `_meta` (`nushi.messageId`), and the library gives it back in its history.
- **Turns the agent starts itself are told, not guessed**, with how they ended and their tokens.
- **A message sent while a turn runs is steered at once** (`HarnessInfo.SteerAtOnce`), as the library decides when the model gets it. Other agents keep the hand-over at a tool call's end.
- **Try again and Continue go on without a new message** (`ContinueTurn`), so the prompt isn't in the chat twice.
- **It goes back in place** (`Rewinder`): to before a message of the user's, or to after a step of its own. No fork, no new session, no process ended. The way back is a rewind to the line that says it went back, which is why nothing asks before. A Stop's take-back is the same call.
- **The transcript follows the history after each of these too.** After a compaction, a rewind, a fork or a move the agent tells its history again, with the ids that are gone, and the chat is what it says. Nothing is cut or copied by Nushi's own reckoning.
- **`/compact` is a turn without a message** (`Compacter`). The chat puts it first in every list of commands the agent tells, in place of one of the agent's by that name. The line of the summary comes from the history. When a request fails in a way that may mean the chat is too long, the notice offers the way that asks no model.
- **A commit message is one question** (`Asker`), with no fork, mode or session to delete.
- **Sleep closes the chat's sessions** (amended 2026-12-29). The shared harness stays open.
- **When the daemon stops, a running turn isn't cancelled**, it is closed. The history then says it was interrupted, not that the user stopped it, and Continue is offered.
- **It is built in**: always installed, ready once a connection to a model server exists. There is no path, version or update.

## Consequences
- A fault of the library is a fault of the daemon. The library recovers panics of its own goroutines at its edges, but a runaway one would take every chat along.
- Its commands are children of the daemon, not of an agent's process. Each leads a process group of its own and is ended by the library. After a crash the library ends what was left when that chat is next opened, not when the daemon starts, so a command can run on until then.
- Nushi's updates bring the library's. Nothing of it can be updated alone.
- The library doesn't build for Windows. There the package builds without it and the agent says so.
- Two daemons on one home (a dev daemon beside the installed one, without `DESHI_HOME`) both call themselves Nushi to the library. A development daemon (`NUSHI_DATA`, or `make run`) therefore sets `DESHI_HOME` to `deshi` in its data folder, unless it is set.

## Alternatives considered
- `nushid deshi-acp`, a bridge like Ante's: isolation of faults, for two translations and private `_meta` for most of what matters.
- A neutral protocol of its own over a pipe: the isolation without ACP's limits, and a protocol to keep for one agent.
- A second chats feature for such agents: every later change to chats would be made twice.

## Amended 2026-12-25: Nushi's tools, questions and the system prompt
Deshi's chats had none of Nushi's tools and no way to ask the user. The library now takes servers of tools that are Go values of the program around it.

- **Nushi's tools are called in the daemon.** The chat names its tools server as for every agent (0043). The adapter takes the key out of that entry, starts nothing, and calls `tools.Service` with it. So an own, a side and a hidden session keep the rights their keys have.
- **`Open` gets a second function, `ask`**, beside the one that takes events: the chat's own `CreateElicitation`. A question goes to the same card as Claude's, through the same form.
- **`ask` is a tool that only Deshi has**, since the other agents bring their own. One to four questions, each with options that have a description and a preview, one pick or several, and always the user's own words. It isn't there in a session that nobody sees. A message to the chat takes the question back, and so does a Stop. A question that can't be shown as it was written is refused with what to mend, and never reaches the user.
- **An answered question outlives a reload.** The library's history has only the call. The card is Nushi's, and is kept beside the history as a notice is, after the call that asked. It names that call (`Item.QuestionCall`), and the transcript shows the card and not the call, as for Claude's. It goes when a rewind takes that call away, and an Undo doesn't bring it back.
- **A call's row has its server, its tool and its pictures**, live and from the history. A list or an explanation has no tool name: with one, asking what `show` does would look like showing a file.
- **A new chat's system prompt has three parts**: the library's, Nushi's (what Nushi is, how to show an image, what a message from another chat is), and the user's own, the setting `deshi.instructions`. Settings › Model providers › Instructions shows both, Nushi's read only. A chat keeps what it began with. Nushi's part names no tool that a setting can take away.

Turned down: the tools as real tools of the model, since a list that changes in mid-chat makes the server read the whole chat anew; `nushid tools-mcp` as for the other agents, a process and a socket to reach the same process.

## Amended 2026-12-25: three APIs and a prompt to replace (API 190)
The library now speaks Responses and Chat Completions beside Messages, and finds out by itself which one a server takes a model over.

- **A provider's API is automatic unless the user chose one**, for all its models or for one. The first message goes out over the likeliest, and over the next when that is refused. Nothing is sent just to find out.
- **An app from before API 190 chooses nothing.** It sends `messages` with every save, so a save says whether its app lets the user choose (`chooses_apis`). Without that, what was chosen stays.
- **A provider is changed, never rewritten.** Nushi reads the library's connection, changes what its page shows, and saves the whole. Headers and other fields that the user wrote into the file stay.
- **A move is told**, in a line below the reply that names both APIs. The server's words are left out: the chat went on, and there is nothing to do.
- **When no API is left, the failed turn says which were tried** and leads to Model providers. The library has that only as a sentence at the end of its error, which Nushi reads and replaces. A test fails if the sentence changes.
- **Efforts are only offered when somebody named them.** An option can carry a note (`ConfigOption.note`), for names that nobody has confirmed for this model. It isn't Deshi's own: any agent in the daemon can send one.
- **The user can replace the first part of the system prompt**, Deshi's own text (the setting `deshi.prompt`). Nushi's part and the user's instructions follow it all the same. `ListConnections` tells Deshi's text and Nushi's, so the whole prompt can be shown.

Turned down: asking each API once when a provider is added. That costs a request to a model for something the first message finds out anyway.

## Amended 2026-12-25: MCP servers
The library now starts the user's MCP servers and a project's. Settings › MCP servers shows and changes them.

- **`internal/deshimcp` works on the one harness of the `Host`.** Sign-ins, tool lists and open chats live there, so a second harness would show and change something else.
- **A project's servers wait for the trust card.** `.mcp.json` names programs that somebody else chose, and Deshi has no prompt of its own. The card shows them, and `Config.ProjectServers` says yes only while they are as they were accepted. For the other agents the card is a warning before they do what they do. Here the daemon holds the servers back.
- **So a chat can start with nobody at the card**: from `chat_new`, a schedule, a fork, or reopened after the file changed. The project's servers are left out and the page says why. `chat_new` therefore isn't refused, as it is for agents that would run the folder's code (`trust.Service.HoldsBack`).
- **Trust covers the entries, for the repository.** A new worktree with the same entries is trusted, or each chat in one would silently lack its servers. The user's switch isn't part of it.
- **A change the user makes in Settings keeps the trust there was**, if no other entry changed meanwhile. An untrusted folder stays untrusted.
- **A project server's switch is the user's own**, kept in Deshi's file. The shared `.mcp.json` is only written by an add, an edit or a removal.
- **No chat is marked for a Reload.** Open chats read both files again with each message, and `features/mcp` asks a `Config` whether that is so.
- **A broken file is told beside the servers of the other one.** `mcp.Config.Servers` may give both, for every agent.
- **Sign-in pages open from the daemon** through `internal/browser`, which Codex's sign-in on Linux uses too.

Turned down: refusing to start a chat in an untrusted folder, since the servers are all that needs the trust; `"enabled": false` in `.mcp.json`, which would turn a server off for everybody.

## Amended 2026-12-26: skills
The library finds the skills in shared `.agents/skills` folders, tells the model of them, and loads the one that a message names with `/name`. They get the same page, menu and rows as the other agents' skills.

- **`internal/deshiskills` works on the one harness of the `Host`**, as `deshimcp` does. Nushi reads no `SKILL.md` for Deshi: the page shows what the library says a chat gets, with its reason for a skill that isn't used. Settings has no second reading of the files that could differ.
- **The library is told which words the user typed** (`Prompt.Slash`), since only Nushi knows. They come after the cards of a reply or a review comment. Nushi's own hidden messages have none, so a `/` there stays text.
- **A message that names a skill which can't be used isn't sent.** The user asked for the skill, and a model without it would do something else.
- **The menu is told again when a turn begins or ends and after a switch.** Watching folders would be one more thing that runs, for a file that is usually written in a turn. A skill made outside a turn works when it is typed. The files are read beside the chat's events, so a slow disk holds up none, and no chat waits for them to open.
- **The row "Load skill" comes from the log**, so it is there after a reopen. It belongs to the user's message (`Item.OfMessage`): it is no answer, and a Stop still takes the message back.
- **A skill that the model picks has no row of its own.** The command that reads the file is there. Guessing skills from commands was turned down.
- **A project's skills need no trust card.** They are text, as its `AGENTS.md` is, and nothing in one runs by itself.
- **The switch is by name, for all folders**, in the library's own `skills.json`. A skill is known by its name, so one line holds in every worktree and no skill's file changes.

## Amended 2026-12-28 for session inspection (APIs 192 to 194)

Deshi owns the request log. A transcript can omit a failed request or a rewound turn, and a fork copies context without taking on the parent's costs. The desktop therefore asks Deshi for a snapshot through an optional `chats.Inspector`. On resume the meter starts at the last record in the history, so it counts a reply arriving during the read only once.

The Context card gets aggregate counts for an idle chat. The local desktop can request a report, then read text by snapshot, section and offset. Reading all saved sessions is a separate, explicit action. No inspector action changes a prompt, starts a turn or installs a tool.

API 193 adds skill and tool activity from the same log. A separate request compares today's inventory with the catalogue retained at the chosen record. This keeps skill scans, cached tool definitions and saved sign-in state out of routine context updates. An unconnected server stays unconnected. Only explicit `/name` requests contribute to skill loads and their token estimates. Shell commands count as Bash activity.

[Usage](0136-usage-in-the-daemons-sqlite-database.md) keeps the cost that the agent reported. Estimates have a separate field on the live meter and, from API 197, in Usage. Deshi keeps the estimate and its source with the request, so changing a price never changes old totals.

API 194 names each turn and each retained item by the first 100 characters of its message or command, so the report can say what a cost was for instead of giving record numbers. The desktop shows it as "Usage of this chat" with three tabs, **Cost**, **Context** and **Tools**. Each starts with one answer and keeps the figures behind it in rows that open. Per-request rows and the cache hit rate are gone from the dialog. The API still has both.

## Amended 2026-12-28 for a ChatGPT plan (API 196)

A connection can use the user's ChatGPT plan in place of a key. The library signs in, keeps the tokens and renews them, under Deshi's own name.

- **What is OpenAI's is in one file on each side**, `internal/deshi/chatgpt_unix.go` and `app/lib/connections/chatgpt.dart`. The rest knows two general things: a failed turn and an option's note can lead to a web page (`model.ToPage`).
- **It is a model provider like the others**, so chats, the model menu and the checks need no second path. Only its row differs: a sign-in has nothing to fill in, so there is no form.
- **The sign-in is one call that waits for the browser**, as an MCP server's is. Closing the page doesn't end it, Cancel does.
- **It works only on the computer that runs the daemon**, as OpenAI sends the browser back to `127.0.0.1`. The phone doesn't offer it.

Turned down: the sign-in of Codex, which is another program's; a general way for accounts of other vendors, as there is no second one.

## Amended 2026-12-29: Go templates in both editable instructions (API 198)

Deshi owns template rendering because it knows the folder and start time before writing the chat log. Both `deshi.prompt` and `deshi.instructions` see the same snapshot. Nushi's part stays literal. The model and effort are not fields: Nushi picks them after creating the chat. The log and forks keep the result, not the template.

The settings file uses Deshi's `prompt.Check` without running the template. The app shows **Template fields** only for a daemon that renders them. Older single-brace fields keep their meaning in the first part only.

In API 199 the local daemon supplies the editor with field descriptions and examples. `PreviewDeshiPrompt` checks a draft without executing it while the user types. Only **Preview** and **Context › Show example** run templates on sample data. From API 207 the example can override individual values, keeping the types Deshi uses for conditions. From API 208, `PreviewDeshiGlobals` can supply global skill summaries and MCP server names for the first message on request. It takes no folder, so sample values never select a project to read. The app colours incomplete actions and suggests edits, but leaves parsing and evaluation to Deshi so the preview and chat agree.

## Amended 2026-12-29: sleep and memory in a shared process

An idle Deshi session releases its log records, but Nushi still holds the transcript and the adapter still holds session state. Exempting Deshi from [sleep](0032-idle-chats-sleep.md) kept both until the chat was archived or the daemon stopped.

Sleep closes the agent for that chat only. Once it ends, the daemon drops the reference it kept to wait for the close. The chat can [release its transcript](0103-an-asleep-chat-lets-go-of-its-transcript.md) when the copy is complete. On wake, Deshi opens the same session and its history decides what to show, as after a restart.

The system gives one memory footprint for the whole daemon. `GetMemory` (API 200) reports the size of each awake Deshi chat’s transcript separately, under `transcripts`. It counts the item array, string bytes per field, slice capacities and pointed-to values. A side chat counts with its parent, adding only the item slots for the inherited part. Images held by reference don’t count their bytes on disk. No copy is loaded for this reading.

This measures transcript storage, not a share of physical memory. Strings can share storage, the library has its own state and Go can keep pages after Sleep. The app neither adds these sizes to the total nor subtracts them from the daemon.

Deshi’s commands do run in their own processes. The agent reports live process IDs and start times, never ones from replay. A matching direct child of the daemon and its descendants count in `chats` instead of `other`. Unmatched children, including separate tool servers, stay in **Terminals and other**. Each process tree still counts once.

## Amended 2026-12-29: model-directed context pruning

The model may know that it no longer needs a large tool result. Omitting it can save input tokens but can also invalidate a cached prompt. The user opts in with **Let Deshi trim old tool results**. The adapter offers Deshi’s `PruneContextTool()` through the existing `nushi` server. Changing the switch leaves the chat’s fixed tool definitions alone.

Deshi, not Nushi, validates each selection and records the change in its log. It handles provider requirements such as signed thinking. Nushi shows a notice for `ShrinkByModel` instead of reporting a refused request. Neither the transcript nor the original files are edited.

## Amended 2026-12-30: local image reads

Deshi's native `view_image` lets the model inspect a screenshot or render that a command saved. Bash returns text, and `show` opens a preview for the user. Neither changes. Deshi owns the file read so it works without Nushi or a tool server. The adapter reports a file read, fits the image as for other tools and shows the saved copy on replay. Usage counts image reads separately from commands and MCP calls.

[Deshi fixes the tool list at creation](https://github.com/afrase/deshi/blob/v0.2.0/docs/adr/0003-fixed-tools.md). Start a new chat for this tool. An older chat and its forks keep their original tools.

## Amended 2026-12-30: prompt, context and tool discovery

Deshi explains how it works. The host defines the experience. The user controls their instructions.

Deshi owns what the model reads. Each host owns what its user reads. Rows and compaction lines use the fields that Deshi has for hosts (`Written`, `Reason`, `Files`, `Summary`) with words of Nushi’s around them. Nushi takes nothing out of text formatted for the model, so Deshi can change that text in any release.

Nushi extends Deshi’s default prompt with advice on progress updates and user interaction through its MCP server. Verification is Deshi’s to ask for, in any host. `ListConnections` returns this whole editable template. A custom `deshi.prompt` replaces it. Only the image format and the warning about messages from other agents stay in Nushi’s literal part. The user’s `deshi.instructions` follow.

The environment, skills and project files belong with the messages. They can change without rewriting the system prompt. The host supplies a linked issue’s key in a separate `<jira>` block. Deshi needs no knowledge of Jira.

A greeting used to cost several kilobytes of tool descriptions. Now `<mcp_servers>` lists names only, including `nushi`. The fixed `mcp` tool explains how to list tools, inspect one schema and make a call. The pruning switch changes the tools available on lookup and calls, not the prompt. Grants still apply on every call.

## Amended 2026-12-30: optional project instructions (API 203)

Deshi’s trust card covers project servers. It isn’t a choice about project text. The separate **Include project instructions** switch preserves the default and lets the user skip automatic file reads on the first message, moves and compaction. It leaves skills and saved history alone. The assistant always needs its own `AGENTS.md` to carry instructions and memory across sessions ([0168](0168-the-assistant-one-endless-chat.md)).

## Amended 2026-12-31: Deshi's plan

Deshi has no plan of its own, and what a user sees is the host's to decide. Nushi offers `update_plan` through the `nushi` server, beside `ask`, where a person sees the chat. Each call gives the whole plan, and an empty one clears it.

- **The log is the only record.** The tool checks the arguments and answers in a few words. The view reads the plan from the logged call once its result says that it succeeded, live and on replay, and tells it as a `PlanSet`, the event every agent's plan is. So a reopened chat, a fork and a rewind have the plan of their own history, and nothing is called again.
- **One rule places it.** `model.PlacePlan` says which item a plan changes, for the chat live and for the history read from the log. The item's ID comes from the call that began it, so it is the same after a restart.
- **A call that set the plan has no row**, as Claude's task tools have none. One that failed, was stopped or didn't run gets its row and leaves the plan alone.
- **Only Nushi's own tool counts.** The name `nushi` is reserved in Nushi's turns (`Config.ServerNames`). A turn that another program ran could have had any server by that name, so its calls stay rows.

Turned down: a plan in Nushi's own files, which a rewind or the CLI would leave behind; and reading checklists out of the model's text.
