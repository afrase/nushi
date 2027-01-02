# deshi facts

What Nushi depends on, **read** from the source of `github.com/afrase/deshi` at [v0.5.0](https://github.com/afrase/deshi/tree/v0.5.0) (2027-01-02), or **seen** in Nushi's tests on the library's fake model server (`deshi/fake`). Nothing was run against a real server. Why it runs as it does: [ADR 0173](../adr/0173-an-agent-in-the-daemons-own-process.md).

The [Connections](#connections-read-seen) notes also cover the v0.5.1 refresh changes (read at `249338d`).

## What it is (read)
- A Go library and a CLI, MIT, for macOS and Linux. It doesn't build for Windows. New chats have three tools: `bash`, `view_image` and `mcp`. The last reaches the tools of the program around it (`ToolServer`) and of MCP servers. No edit, search, todo or plan tools, no modes, no permission prompts. It starts MCP servers and knows skills (both below).
- It speaks three APIs: OpenAI's Responses (`responses`), Anthropic's Messages (`messages`) and OpenAI's Chat Completions (`chat`).
- Model capabilities come from the user, the server or the public list at models.dev, in that order. Deshi ranks familiar efforts but doesn't offer a level just because it knows its name.
- `New` touches nothing. A chat can be open once in one harness, so the daemon has one (`deshi.Host`).
- It never changes the program's folder, environment, signals or default logger.

## Its folder (read)
- `DESHI_HOME`, else `~/.deshi`, shared with the CLI. Folders are 0700, files 0600.
- `connections.json` and `models.json` (each server's last list, and what the server has named in refusals since), behind `connections.lock`. No key is in them: a connection names a variable (`KeyEnv`), or its key is in the system's key store under the service `deshi`, on the Mac through `/usr/bin/security`.
- `mcp.json`: the user's MCP servers under `mcpServers`, and under `projectServers` which of a project's are on or off for the user. `mcp-tools.json` has the tools each server last had.
- `skills.json`: the skills that are turned off, by name (`{"skills": {"proof": false}}`), behind `skills.lock`.
- `sessions/<id>/`: `log.jsonl` (the chat, which only grows), `lock` (who works in it now), the commands' output files and `img/`.

## A chat's events (read, seen)
- Events have numbers. `Text`, `Thinking` and `Output` have none and may be missed. `Reply`, `CommandResult` and the rest have one and never are.
- `History` is the chat as it stands. `Events(n)` is all from n on, then live. `History` and a new `Events` also show what another program has added.
- `TurnStarted` has a cause: empty for a message or a `Continue`, a word for a turn it starts itself, when a command in the background ended after a turn that was done. It names the program that runs the turn.
- `TurnEnded` says done, stopped, refused, length, interrupted or failed, with an error's kind.
- `Input` gives back the id a message was sent with. The CLI sends none.
- A turn that Nushi's `Close` cuts off is logged as interrupted, as one that a crash cut off is when the chat is next opened (seen).

## Requests (read)
- A failed try is `RequestVoid`, with the time of the next try, or none for the last. Tries: 8 a request, 3 when the connection breaks in the middle or is silent for 5 minutes, after 1, 2, 4, 8, 16 and then 30 s, less up to a quarter, or as long as the server's `Retry-After` says.
- Every reply and every void try may carry its tokens. Nushi adds them up for the turn, and takes the last reply's for the context meter.
- A model's window and output limit come from the server's list, or from the connection's `Limits`. Unknown is 0, and then Nushi shows no meter.
- When a list leaves out a window or the efforts, `Refresh` also asks `/v1/model/info` and `/model_group/info`, where LiteLLM's proxy has them (seen). The lookup takes at most 5 s. In v0.5.0 `Refresh` ignored lookup failures. See [Connections](#connections-read-seen) for v0.5.1. A chat keeps the limits its model had when it was picked, but takes in a window that was unknown then.
- With `Config.Catalog` a public list of models fills in efforts, sizes and the API that nobody else named (seen). `Refresh` fetches it beside the server's list and `RefreshCatalog` alone, if the copy is over a day old, with its etag, and after a failure not for ten minutes. The copy is `catalog-<hash>.json` in Deshi's folder. No turn waits for it. `Config.UseCatalog` is asked each time. Nushi calls `RefreshCatalog` as an agent opens, after a check and as the setting changes, then lists every open chat's options anew.
- Nushi also calls `RefreshCatalog` in the background when another agent starts a turn. `CatalogEstimator` provides a snapshot for local price lookups. Nushi checks the setting again before using it.
- A record counts only if the maker and the id are clear. For any other model `Efforts` has what most models of the list take, `FromOthers`. Nushi says that they aren't confirmed (seen).
- By default, Deshi sends `X-Title: Deshi` to model providers. `X-Session-Id` identifies the chat, not a model listing. A fork and a side chat have IDs of their own (seen). A connection’s `Headers` can replace either header or remove it with an empty value. `${DESHI_SESSION}` in a value stands for the ID.
- Responses and Chat Completions send `prompt_cache_key` without `cache_control` by default, even with a cache write price (seen). A connection can opt into `cache_control` on these APIs. Messages keeps its own caching rules (read).
- `Model.Efforts` has the levels that somebody named, and `EffortsFrom` who did: the user (`Said.Efforts`), the server's list, a refusal of another level, or the public list. Nil is unknown and empty means that the model takes none. Nushi shows no effort choice for either (seen). `Options` takes any effort all the same.
- Over Messages, a model whose list says nothing of thinking is asked for its own (adaptive) thinking, unless the connection's `Extra` for that API has a field `thinking`. Over the other two a model thinks without being asked.
- If a refusal names the effort (including a "thinking level"), Deshi tries the highest lower level from the error's list, or from the choices at pick time if the error lists none. It repeats this only on another effort refusal. It never chooses `none`, guesses the order of unfamiliar levels or tries different values for an unsupported parameter. With no lower choice it omits the field (read, seen).
- Each failed attempt is a `RequestVoid`, counted under "Retried". Before the `Reply`, one `OptionsChanged` gives the original pick in `Refused` and the accepted level in `Effort` (empty for the server's default). Nushi shows the notice after the reply text. The chat keeps the accepted level across restarts (seen).
- If the refusal names no field, the library can try without thinking, then without the effort. It can also try this after exhausting retries for a 404, a 500 or a broken connection. A field that the model has answered with stays. A newly picked effort has to show itself again, thinking only with another model (seen).
- `Refused` is empty when only thinking was left out. A chat that had some of the model's thinking in it then has a `Shrunk` too, without images and outputs, and Nushi says that the request only went through without it (seen). `Why` may be `broken` there, so Nushi doesn't show it. A chat that had none gets no line.
- A server that refuses the API gets the same chat over the next one: a 404, a 405, or a 400 that says that it has no such model or names the API. Each is tried once in a turn, and only before a reply began. Then an `OptionsChanged` comes before the `Reply` with the new `API`, and `Moved` has the one before and the server's words. Another chat that had picked the model gets one too with its next message (seen). Nushi's line leaves the server's words out.
- An open chat stays with its API when its connection turns automatic, and moves with its next turn when the user chose another (seen).
- What a server took a model over is kept in `models.json`, so later chats begin there (seen).
- When no API is left, or the user chose the one that is refused, the turn fails with the server's words and a sentence in brackets that the API can be chosen, or that it was. An `Error` has no field for that, so Nushi reads the sentence and says it in its own words, with the way to Model providers. A test fails if it changes (seen).
- `History` keeps the last `OptionsChanged` also when its turn was rewound. So Nushi drops the line at the `Rewound` (seen). A fork's own `OptionsChanged` has no `Refused`, but it repeats `Moved`. So Nushi tells of a move only when the API is another one than before (seen).
- What was refused isn't offered in any chat until Deshi successfully refreshes the list. The library tells only the chat that found out, so Nushi lists the options of every open chat anew then (seen). If the server named the levels that it takes, that is kept in `models.json` and holds after a restart (seen). A guess is only in memory.
- Refusals are kept for each API, and `Models` answers for the API that a new chat would use. A chat that stays with another one is still offered an effort that was refused there. Picked again, it is refused again (seen).

## Messages
- `Send` is `ErrRunning` while a turn runs. `Steer` puts a message into that turn with the next request, and returns false when the turn ended first. Nushi then sends it, or, after a Stop, puts it back in the chat's queue (seen). A command that then runs 10 s more goes on in the background (read).
- New chats use log format 5. Earlier versions can read but cannot continue them. Older chats and their forks keep their original system prompt, tools and message layout, including `<note kind="...">` blocks (read).
- In a new chat Deshi joins generated blocks with one newline inside `<context>`, before the user’s images and text. The first message and the first after compaction carry `<environment>` with `cwd`, `system` and `started`. A move can add `<cwd>`. Project files have their own `<instructions file="…">` blocks. `Note.Kind` names a block such as `<nushi>`, separate from what the user typed (seen).
- For a linked chat the adapter adds `<jira>` with the issue key to the first message and the next message after compaction. Nushi replays the same events to decide what to send after a restart (seen).
- An image has to be PNG, JPEG, GIF or WebP, at most 2,000 pixels on its long edge and 5 MB in base64. The library sends what it gets, so Nushi scales it first (`imagefit`).
- `Config.ProjectInstructions` controls automatic reads on the first message, moves and compaction. Nushi enables them by default and always enables them in the assistant’s home (seen). The library reads each `AGENTS.md`, or else `CLAUDE.md`, from the repository's top down to the chat's folder, 32 KB a file and 64 KB in all, through no link that leads out of the repository.

## Local image reads (read, seen)

- `view_image` takes a local `path`. The model receives image content, not a preview link. A regular file of up to 16 MiB goes through `Config.Fit`. Nushi decodes and shrinks it as for attachments. Deshi saves the fitted image for replay. A failed read or fit copies no file into the chat.
- `CommandStarted` names the tool with no server or PID. Its result has the same images live and on reopen, even after deleting the source. Usage counts `view_image` separately from Bash and MCP.

## Tool servers (read, seen)
- `Session.Serve` gives an open chat servers of the program's own: a name, a list of tools and a call. They last until the chat is closed. A fork and a chat opened again have none, so Nushi serves its own at each New, Load and Fork.
- The opening `<mcp_servers>` lists only names, including `nushi`. Deshi checks for changes before each message. Switching pruning on or off announces a change to `nushi`, not the name or description of `prune_context` (seen).
- `mcp` with `server` lists tools with up to 160 characters of each description's first line. Adding `tool` returns its full description and input schema. Both lookups can connect to a server. Only adding `arguments` calls a tool (seen).
- `Config.ServerNames` keeps a name for the program’s own servers. No server in `mcp.json` or a project’s `.mcp.json` can have it, or one that only looks different (read). So in a turn whose `TurnStarted.Program` is `Nushi`, a call to `nushi` is one of Nushi’s own tools, live and in the log. Nushi takes a plan from an `update_plan` call only then, once its `CommandResult` is `ended` and not `Failed` (seen).
- Calls of one reply run one after another, in the order the model wrote them (read), so the last plan is the one that stands.
- A call that lacks a required argument, or names a tool that isn't there, never reaches the server. The model gets the explanation, or the names there are.
- For the model, a result ends with a line of the library's in brackets on how the call ended (`[done in 1.2 s]`). `Written` doesn't have it, so a row whose text is JSON can be read (seen).
- Pictures of a result go after it, in the same message. Each goes through `Config.Fit` first, which is Nushi's `imagefit`. The model gets eight of a call at most. One that is over that or can't be read is named in `Files`, and `Reason` says why. `Reason` also says when one couldn't be saved. A call that did more isn't failed for it, but `view_image` is (seen).
- A tool with `Asks` waits for a person. A steered message ends it at once, and what the model called after it in the same reply isn't run (seen). A Stop ends every call.
- `Config.Prompt` supplies the editable template. Nushi uses a host introduction, `DefaultPrompt()` and advice on progress, plans and user interaction, or the user's `deshi.prompt` instead. `DefaultPrompt()` already covers when a turn ends, `<context>` and verification, so Nushi repeats none of them. Deshi renders the Go template over `prompt.Data` at creation. It still fills in `{folder}`, `{system}` and `{date}` in literal text (seen).
- Nushi passes the requested or remembered model to `Create` when offered. Both templates see its ID, display name and resolved window (including overrides), plus `Config.PruneContext` at creation. With no initial model the strings are empty and the limit is zero. Later picks and changes to the live tool list leave the saved prompt alone (seen).
- `Config.System` is asked for a new chat's text of the program's, after the library's own. It stands in the chat's first line and stays, in a fork too. It is asked for a hidden session as for any other.
- `Config.System` stays literal. `Config.Instructions` receives the same `prompt.Data` as the first part. Nushi uses `prompt.Render` there for `deshi.instructions` and `prompt.Check` on both settings before saving them (seen). The latter checks syntax and field names without executing the template.
- A chat begun with an earlier version has no `mcp` tool, for good.

## MCP servers (read, seen)
Deshi uses its own MCP client. It tries `initialize` first. If the server refuses it, the client can use `server/discover` for protocol version `2026-07-28`.

- They come from `mcp.json` in its folder, and from the nearest `.mcp.json` between the chat's folder and the repository's top. In no repository only the folder's own counts, and none in the home folder or above. Of two with one name the project's counts, unless its entry can't be used.
- stdio and Streamable HTTP only. `${NAME}` and `${NAME:-default}` are filled in from the environment. `timeout` is in seconds in the user's file and in milliseconds in a project's.
- Both files are read again for each message. A server that is gone, off or changed is ended, and a new one is there with the next message (seen). It starts with the first call.
- `Config.ProjectServers` is asked for each message, just before the project's file is read, whether that file counts. `ProjectMCPServers` gives its servers without asking it. `MCPServers` asks it, so Nushi's answer never calls that.
- `Config.ServerNames` has names that no entry can have, whatever the case and separators: `nushi`.
- `CheckMCPServers` starts servers eight at a time, each with a minute to start and one to list. The user's programs run in an empty folder, a project's in that of its `.mcp.json`. It says off, not allowed, ok, failed or needs a sign-in (seen).
- `SignInError.Keyed` says that a server may have refused a key rather than want a sign-in. The page then says to check the key first (seen).
- `SignIn` gives an address to open and waits up to five minutes for the browser at a local port. The tokens go in the key store. With `ErrNotKept` the user is signed in until the program ends (seen).
- An entry is saved whole, with fields the library doesn't know. A project's gets `"type": "http"` when it has a url and no type.
- `DeleteMCPServer` forgets the sign-in, which is for a name and an address in any file. It keeps it if the user's file still has the two, or the counted project of a folder that the call names (seen).
- `TurnProjectMCPServer` never writes the project's file. The choice holds in all worktrees of the repository (read).

## Skills (read, seen)
Read at commit `611895c`.
- A skill is a folder with a `SKILL.md`. The library looks in `.agents/skills` in the chat's folder and in each one above it up to the repository's top, then in `~/.agents/skills`. In no repository only the chat's folder counts, and the home folder and those above it are no project (seen). It has no folder of its own for them.
- If the worktree root lacks that folder, the main checkout's counts (seen). While the main checkout can't be reached, the place has an error.
- It reads no harness-specific skill folders, no single `.md` file and no skill in a subfolder of a place. `CLAUDE_CONFIG_DIR` changes nothing.
- Of two with one name the first counts, also when it is turned off, and the other one has it as `HiddenBy` (seen). A broken one hides none. Two ways to one file count once (seen).
- A place or a skill's folder may be a link that leads anywhere, also in a project (seen). What it leads to has to be a plain file named `SKILL.md`, of 1 MB at most. A place with over 2,000 entries has an error.
- Of the front matter it reads `name`, `description`, `when_to_use`, `argument-hint`, `disable-model-invocation` and `user-invocable`. The last two take only true or false, else the skill is broken. Without a description the first line of the text stands in (seen).
- `<skills>` lists file locations, names and descriptions of up to 160 characters each with the first message. Later lists show changes only. After a compaction all of it comes again, with the last three that the user named. A chat begun with an earlier version gets it too. There is no tool: the model reads the file with a command (seen).
- The list takes 16 KB at most, and less with a small window. Descriptions are cut first, then left out, then names. The nearest place is cut last. `Skill.Told` says how a chat with a large window has it (seen).
- `Prompt.Slash` is the part of a message that may begin with `/name`, of the skill or of its folder. The skill's text goes beside the message as it is then, whole up to 32 KB, or less with a small window. Nushi gives it what follows the cards of replies (seen). So it does for a schedule's message and one from another chat, but not for a hidden turn's.
- A skill that is off or broken is a `SkillError`, and nothing is sent (seen). A name that no skill has is plain text, and so is one with `user-invocable: false`.
- `Input.Skill` has the name and the file, live and in the history. Nushi's row "Load skill" comes from it (seen).
- Nothing in a skill's text is replaced or run. If it has `${CLAUDE_SKILL_DIR}`, `` !`command` `` or `$ARGUMENTS`, the model is told what that stands for.
- `TurnSkill` is by name, for all folders. While `skills.json` can't be read no skill can be used, and `Skills` gives them beside the error (seen).
- `/compact` never reaches the library, so Nushi doesn't offer a skill of that name.

## Compact, rewind, fork, ask (read, seen)
- `Compact` runs as a turn of its own, with the cause `compact` and no message. The model writes a summary, or, asked for a plain one, nobody does: the library lists the user's messages. `Compacted.Text` is what the model goes on from, with the library's own sentences. `Compacted.Summary` is the summary as the model wrote it, and empty for a plain one. Nushi shows `Summary`, and words of its own for a plain one (seen).
- The library also compacts by itself, in the middle of a turn. A 413 on a compaction makes it take the plain way by itself. A 400 doesn't, as it may mean anything: the chat stays as it was and the user decides.
- With pruning enabled, the model can receive a `<context-usage>` note that stays out of the transcript (seen). Deshi checks before regular requests, including between tool calls in a turn. It reports the highest threshold reached at 70%, 85% or 95% of the automatic compaction threshold. It skips warnings for unknown windows (read).
- `PruneContextTool()` adds `prune_context` to a host’s tool list. Deshi runs it in the calling session. The model can list and select up to 100 eligible outputs per call and repeat both steps in one turn. Deshi can replace text that saves at least 4 KiB and tool images with file references. It keeps the calls and their status. `Shrunk.Why == ShrinkByModel` marks the change in live events and history (seen). On Messages with signed thinking, lists skip queued outputs. Deshi applies the queue only if the turn succeeds (read).
- `Rewind` takes the number of a message of the user's, of a step's event or of a rewind. It goes to before the message, to after the whole step (all its calls), or to before that rewind. No file is changed back.
- The log only grows. A rewind is an event, and `History` leaves out what it took away. After an undo the history is the old one again: the undone `Rewound` isn't in it, only the one that undid it, which can be undone in turn.
- A command that runs on when its call was rewound stays in the history, after the `Rewound`, with its end.
- `Fork` copies the log line by line, so events keep their numbers and times, up to a step or to the last finished one. It may be asked while a turn runs. Commands in the background stay with the chat they are of.
- `Ask` asks the model one question over the chat as it stands, beside a running turn too. It has no tools, and neither the question nor the answer is written to the chat.
- `Harness.Complete` asks one model for one text with no chat: the instructions, the text and the connection's own settings go out, with no tools (seen). It asks for the lowest effort the model is known to take and at most 1,024 tokens. ChatGPT plans and servers that reject the token limit run without it. It leaves no session, tries no other model, and its error can repeat words of the text (read).
- `Harness.CompleteWithTitle` lets the caller set the default `X-Title` for one completion. Nushi uses `Nushi Titles` only for chat title generation. The connection’s `Headers` can still replace or remove it (seen).

## Commands (read, seen)
- New chats offer an optional `description` for complex `bash` calls. `Call.Description` is the model’s wording, separate from `Call.Command`, both live and in history. Existing chats retain their original tools.
- Each runs in bash, in the chat's folder, in a process group of its own, for 120 s unless the model says another time (an hour at most). After that it goes on in the background, and its end comes as `CommandEnded`.
- The handoff ends the result with a `<job>` block. A later block gives the outcome with end time and duration to milliseconds when known. The body names `$DESHI_CHAT/out/<call>.txt` under the session folder. Nushi shows the command output and the state from events instead (seen).
- `CommandResult.Text` is the model's, and Nushi neither shows nor reads it. `Written` is what the command or tool wrote, in more than one part when some of a long output was left out. `Reason` says why a call was stopped, didn't run or lacks some of its output or images, so one that is done can have it too. A stopped one without it was stopped by the user. `Files` names what a tool gave that the model wasn't shown. They come from the log, so an older chat has them too (seen). In an older chat a line of the library's can stay in `Written` where it may be the command's own, and a closing tag in a summary reads `< /summary>` (read).
- The model gets an output of up to 32 KB as it is, or less with a small window. Of a longer one it gets the start and the end, with lines over 2,000 bytes cut.
- `Stop` ends the turn and the command it waits for, not those in the background. `StopCommand` ends one of those.
- `Close` ends the turn and every command of the chat: a kill 2 s after the first signal.
- One left behind by a crash is ended when its chat is next opened, if its process id and start time still match. Its result then says it may or may not have finished. No command is run twice. The process waits until its record is on the disk, so a command that the log doesn't have never ran.

## Several programs (read)
- Only one program works in a chat at a time. The others get a `BusyError` with its name. One that left a command running still counts.
- Nothing tells a program that waits when the chat is free. Nushi asks every 2 s while a message waits (`Free`: the same options set again, which changes nothing).
- What another program did reaches Nushi all at once when Nushi next takes the chat or asks. A turn that was under way when Nushi opened the chat is read whole then too (seen).
- `StopCommand` does nothing for a command another program left running, and `Running` hasn't it. Nushi shows such a command as started, not as running, until it hears of the end (seen).
- Two programs with the same name can't be told apart. Every daemon is `Nushi`.

## Connections (read, seen)
- `connections.json` has them, `models.json` each server's last list, by address. `SaveConnection` goes by the name, so there is no way to rename one.
- A key is stored for a scheme, host and port. A save with another one deletes it. Headers stay, so Nushi drops them then.
- `Connection.API` is the user's word for all its models and `Models[id].API` for one, which comes first. Empty is automatic: the server's list, then an earlier refusal, then Responses, Messages, Chat Completions. Nothing is sent to find out.
- An older version saved `api: messages` with every connection. Nobody chose that, so such a one is automatic (seen).
- `Models` adds those that only the user named to the server's, without a name (seen). `Limits` and `Models` have an entry for each model the user says something of.
- `SaveConnection` takes the whole connection. Nushi changes the one it read, so what it doesn't show stays: `Headers`, `Extra`, `Reasoning`, `Silence` and a model's efforts (seen). `Extra` can't have fields that carry the chat (`messages`, `system`, `input`, `instructions`, `tools`), `model` or `stream`: a connection that has one can't be used until it is taken out.
- `SetKey` needs a saved connection, so it comes after the save, and it refuses a key with a space, a line break or a character beyond ASCII. Nushi checks for those before it saves. A key store that is locked shows only after it.
- An address is always needed. One saved without by an older version is Anthropic's, and is written out with the next save.
- Behind an address that ends in a version (`/v2`) an API's path follows at once, behind any other after `/v1`. The other way is tried if that gives a 404, and what worked is kept. Nushi takes a `/v1` or the path of an API off the end as before, so an address stays the same one (seen).
- `Refresh` asks `models` with `Authorization: Bearer`, and with `X-Api-Key` and `?limit=1000` in Anthropic's way if that gives no list or leaves something out.
- `Refresh` accepts lists with only model IDs. Missing details alone do not indicate an incomplete reply. In v0.5.0 `Refresh` treated unreadable capabilities as missing.
- Before saving a reply, `Refresh` checks that the connection still exists at the same address. Nushi ends a connection's checks before changing or deleting it (seen).
- In v0.5.1 `Refresh` also rejects the reply if the credential revision no longer matches the request.
- `Refresh` compares the reply only with a usable list for the same connection, address and credential revision. Without one, it can save an empty or partial list. A complete list with usable models can remove models or details.
- With a matching list, `Refresh` rejects replies with no usable chat models. It also rejects incomplete replies when it detects that missing pages, unreadable fields or failed detail requests would erase models or known details. In these cases it returns `nil` and a `KindBroken` error. Deshi keeps the list and what it learned from refusals.
- The key goes in one of two headers, `Authorization: Bearer` first, or `X-Api-Key` first for a connection of an older version and one with Messages chosen. A server that refuses the key is asked once more with the other, and the one that it took is kept in `models.json` (seen).
- With no key the server is asked without one. Only a variable that isn't set, or a stored key that is gone, fails before anything is sent.
- An error of `Connections` names the broken entries, and the good ones are there beside it. Saving a broken one anew mends it.
- Errors quote the connection's name and a typed model's id, never the address, the variable or the key. Nushi checks those two itself first, since a key may be pasted there.

## A ChatGPT plan (read, seen)
- `Connection.Account` is `chatgpt` for a connection that uses the user's plan in place of a key. Its address and API are fixed, `SetKey` refuses it, and `SaveConnection` never turns one kind into the other.
- `SignInChatGPT` blocks until the browser comes back to a port of `127.0.0.1`, for at most 5 minutes, and makes the connection only once that worked. So the browser has to run where the daemon does. With `ErrChatGPTNoPlan` and `ErrNotKept` there is a connection all the same. A second sign-in for the same name is refused while one waits (seen: a declined and a cancelled one leave nothing).
- `ChatGPT` says who is signed in from `chatgpt.json`, without a request. Only a request tells that OpenAI ended the sign-in: then the error is `KindKeyRefused`, or `KindNoKey` when nobody is signed in, and nothing is sent.
- For ChatGPT usage limits in HTTP errors and streamed replies, Deshi sets `Error.Kind` to `KindNoMoney` and `Error.Code` to `subscription_sharing_usage_limit_exceeded`. Nushi checks both. For records without a code it recognizes the `ChatGPTUsage` link at the end of the message. `RetryAfter`, when present, is a suggested wait, not a reset time.
- OpenAI's guide for apps on a ChatGPT plan describes no endpoint, header or event that tells the limits, how much is left or when they reset (read on 2026-12-31). A reached limit is a 429 with `subscription_sharing_usage_limit_exceeded`. It can be the plan's or the share the user gave Deshi, and the guide says not to infer which, nor a reset time. It has apps link to ChatGPT › Settings › Usage and forbids ChatGPT's `backend-api`. So the plan's limits aren't in Usage, and **Manage usage** stays a link. Codex can be signed in to another account.
- Deshi keeps OpenAI's explanation when available and does not retry a usage limit. An unexpected field type in a streamed error no longer turns the refusal into a broken connection.
- Deshi writes its own sign-in errors. They name the connection in ` of the connection "…"` or ` for the connection "…"`, which Nushi takes out. A test fails if the words for a missing sign-in change (seen).
- A plan may give no price for a request. Deshi can still estimate what the same tokens would cost at API rates. For public prices it looks for the model maker’s rates rather than a plan rate.

## Its CLI (read)
- `deshi connect add NAME --url ADDRESS [--key-env VARIABLE] [--api API]` asks for the key and stores it. Settings › Model providers does the same on the same file.
- `deshi skills` lists the skills for the current folder. `deshi skills off NAME` and `deshi skills on NAME` change the file that Settings › Skills does.
- `deshi -p "…" --model NAME/MODEL`, and `--resume ID` to go on in a chat. A chat in the terminal isn't there yet, so `HarnessInfo.Resume` is empty and Nushi offers no command to resume one.

## Open
- Not seen on a real server: which of its refusals come as which kind, and whether each lists windows and efforts. Nushi holds either way: an unknown window shows no meter, unknown efforts no choice.
- A server that takes an effort and ignores it can't be told from one that uses it. Nushi then shows an effort that does nothing.

## Spending and retained context (seen)

- `Session.Snapshot` gives the context and spending at one record. `Session.Inspect` can show the context immediately before and after a compaction. It uses the records that build the model request, including the versions of files and command results retained there.
- The server's USD cost, including an explicit zero, takes priority. Otherwise Deshi can estimate a request at the configured model rates, the provider’s listed rates or the cached catalog rates, in that order. Input excludes cache reads and writes. Reasoning is a subset of output.
- `AccountingAt` counts through an event number, including rewound attempts and excluding a fork's inherited prefix. `Harness.Spending` groups saved chats by working folder and connection. `Ask` runs outside the session log.
