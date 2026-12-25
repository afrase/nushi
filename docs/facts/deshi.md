# deshi facts

What Nushi depends on, **read** from the source of `github.com/afrase/deshi` at commit `2641dff6ff6b` (2026-12-25, no release yet), or **seen** in Nushi's tests on the library's fake model server (`deshi/fake`). Nothing was run against a real server. Why it runs as it does: [ADR 0173](../adr/0173-an-agent-in-the-daemons-own-process.md).

## What it is (read)
- A Go library and a CLI, MIT, for macOS and Linux. It doesn't build for Windows. One tool, a shell command. No edit, search, todo or plan tools, no modes, no permission prompts, no skills, no MCP.
- Only the Messages API can be used so far. Responses and Chat Completions can be named in a connection but not asked.
- `New` touches nothing. A chat can be open once in one harness, so the daemon has one (`deshi.Host`).
- It never changes the program's folder, environment, signals or default logger.

## Its folder (read)
- `DESHI_HOME`, else `~/.deshi`, shared with the CLI. Folders are 0700, files 0600.
- `connections.json` and `models.json` (each server's last list), behind `connections.lock`. No key is in them: a connection names a variable (`KeyEnv`), or its key is in the system's key store under the service `deshi`, on the Mac through `/usr/bin/security`.
- `sessions/<id>/`: `log.jsonl` (the chat, which only grows), `lock` (who works in it now), the commands' output files and `img/`.

## A chat's events (read, seen)
- Events have numbers. `Text`, `Thinking` and `Output` have none and may be missed. `Reply`, `CommandResult` and the rest have one and never are.
- `History` is the chat as it stands. `Events(n)` is all from n on, then live.
- `TurnStarted` has a cause: empty for a message or a `Continue`, a word for a turn it starts itself, when a command in the background ended after a turn that was done. It names the program that runs the turn.
- `TurnEnded` says done, stopped, refused, length, interrupted or failed, with an error's kind.
- `Input` gives back the id a message was sent with. The CLI sends none.
- A turn that Nushi's `Close` cuts off is logged as interrupted, as one that a crash cut off is when the chat is next opened (seen).

## Requests (read)
- A failed try is `RequestVoid`, with the time of the next try, or none for the last. Tries: 8 a request, 3 when the connection breaks in the middle or is silent for 5 minutes, after 1, 2, 4, 8, 16 and then 30 s, less up to a quarter, or as long as the server's `Retry-After` says.
- Every reply and every void try may carry its tokens. Nushi adds them up for the turn, and takes the last reply's for the context meter.
- A model's window and output limit come from the server's list, or from the connection's `Limits`. Unknown is 0, and then Nushi shows no meter.
- When a list leaves out a window, `Refresh` also asks `/v1/model/info` and `/model_group/info`, where LiteLLM's proxy has it (seen). Never the vendor's own address, for 5 s at most, and no failure there is an error. A chat keeps the limits its model had when it was picked, so an older chat gets a meter only once its model is picked again.
- Each request for a chat carries the chat's id as `X-Session-Id`, but not to the vendor's own address, and not when the server is asked for its models. A fork and a side chat have ids of their own (seen). The connection's `Headers` replace it, or remove it with an empty value, and `${DESHI_SESSION}` in one stands for the id.
- Its efforts come from the list too. Of a model that the list says nothing about, `Models` gives all that the API has (low, medium, high, xhigh, max), so Nushi offers them. `Listed` says which of the two it is. A list that says there are none gives none, and then Nushi shows no effort choice (seen).
- Such a model is also asked for its own (adaptive) thinking, but not at the vendor's own address, nor when the connection's `Extra` has a field `thinking`. A list saved by an older version that has efforts and no word on thinking counts as a no.
- When the server refuses such a request, the library sends it again without thinking, then without the effort, or without the field that the refusal names. A "thinking level" counts as the effort's name. A server that answers 404 or 500, or breaks off, is asked so once the tries have run out. A field that the model has answered with stays. A newly picked effort has to show itself again, thinking only with another model. Each of these is a void request, so the chat shows "Retried" (seen).
- An effort that was refused goes from the chat's options with an `OptionsChanged` that has it as `Refused`, in the middle of the turn, before the `Reply`. Nushi's line about it waits for the reply's text (seen). `Refused` is empty when only thinking was left out. A chat that had some of the model's thinking in it then has a `Shrunk` too, without images and outputs, and Nushi says that the request only went through without it (seen). `Why` may be `broken` there, so Nushi doesn't show it. A chat that had none gets no line.
- `History` keeps the last `OptionsChanged` also when its turn was rewound. So Nushi drops the line at the `Rewound` (seen). A fork's own `OptionsChanged` has no `Refused`.
- What was refused isn't offered in any chat until the program ends or the connection is tested. The library tells only the chat that found out, so Nushi lists the options of every open chat anew then (seen). It is in no file, so after a restart it is offered, and refused, once more (seen).

## Messages
- `Send` is `ErrRunning` while a turn runs. `Steer` puts a message into that turn with the next request, and returns false when the turn ended first. Nushi then sends it, or, after a Stop, puts it back in the chat's queue (seen). A command that then runs 10 s more goes on in the background (read).
- Notes beside a message reach the model as `<note kind="...">`. Nushi's own notes and attached files' paths go that way, apart from the user's words (seen).
- An image has to be PNG, JPEG, GIF or WebP, at most 2,000 pixels on its long edge and 5 MB in base64. The library sends what it gets, so Nushi scales it first (`imagefit`).
- The library reads each `AGENTS.md`, or else `CLAUDE.md`, from the repository's top down to the chat's folder, 32 KB a file and 64 KB in all, through no link that leads out of the repository.

## Compact, rewind, fork, ask (read, seen)
- `Compact` runs as a turn of its own, with the cause `compact` and no message. The model writes a summary, or, asked for a plain one, nobody does: the library lists the user's messages. The note that stands for the chat ends with a sentence of the library's own, that says where the whole log is, and a plain one begins with one too. Nushi shows neither (seen).
- The library also compacts by itself, in the middle of a turn. A 413 on a compaction makes it take the plain way by itself. A 400 doesn't, as it may mean anything: the chat stays as it was and the user decides.
- `Rewind` takes the number of a message of the user's, of a step's event or of a rewind. It goes to before the message, to after the whole step (all its calls), or to before that rewind. No file is changed back.
- The log only grows. A rewind is an event, and `History` leaves out what it took away. After an undo the history is the old one again: the undone `Rewound` isn't in it, only the one that undid it, which can be undone in turn.
- A command that runs on when its call was rewound stays in the history, after the `Rewound`, with its end.
- `Fork` copies the log line by line, so events keep their numbers and times, up to a step or to the last finished one. It may be asked while a turn runs. Commands in the background stay with the chat they are of.
- `Ask` asks the model one question over the chat as it stands, beside a running turn too. It has no tools, and neither the question nor the answer is written to the chat.

## Commands (read, seen)
- Each runs in bash, in the chat's folder, in a process group of its own, for 120 s unless the model says another time (an hour at most). After that it goes on in the background, and its end comes as `CommandEnded`.
- `Stop` ends the turn and the command it waits for, not those in the background. `StopCommand` ends one of those.
- `Close` ends the turn and every command of the chat: a kill 2 s after the first signal.
- One left behind by a crash is ended when its chat is next opened, if its process id and start time still match. Its result then says it may or may not have finished. No command is run twice.

## Several programs (read)
- Only one program works in a chat at a time. The others get a `BusyError` with its name. One that left a command running still counts.
- Nothing tells a program that waits when the chat is free. Nushi asks every 2 s while a message waits (`Free`: the same options set again, which changes nothing).
- What another program did reaches Nushi all at once when Nushi next takes the chat or asks. A turn that was under way when Nushi opened the chat is read whole then too (seen).
- `StopCommand` does nothing for a command another program left running, and `Running` hasn't it. Nushi shows such a command as started, not as running, until it hears of the end (seen).
- Two programs with the same name can't be told apart. Every daemon is `Nushi`.

## Connections (read, seen)
- `connections.json` has them, `models.json` each server's last list, by address. `SaveConnection` goes by the name, so there is no way to rename one.
- A key is stored for a scheme, host and port. A save with another one deletes it. Headers stay, so Nushi drops them then.
- `SetKey` needs a saved connection, so it comes after the save, and it refuses a key with a space, a line break or a character beyond ASCII. Nushi checks for those before it saves. A key store that is locked shows only after it.
- `Refresh` asks `{base}/v1/models?limit=1000`. A base that ends in `/v1` would ask `/v1/v1/models`, so Nushi takes that end off (seen).
- `Refresh` takes a list that gives only ids and names, and one whose capabilities have a form it doesn't know: what it can't read counts as not said.
- `Refresh` saves the list for the address it asked, over one another address gave meanwhile, and a list from another address isn't used. So Nushi ends a connection's tests before it changes or deletes it (seen).
- The key goes as `X-Api-Key` alone. `Headers` can add an `Authorization`, but only written out or from a variable, never from the key store. So Nushi's own HTTP client asks a server that answers 401 or 403 once more with `Authorization: Bearer` too, and remembers one that then takes it until the daemon ends. Not the vendor's own address, and not a connection with an `Authorization` of its own (seen). The library's CLI doesn't: there such a gateway needs the header in `connections.json`.
- The vendor's own address with no key and no header fails before anything is sent. Any other address is asked without a key.
- An error of `Connections` names the broken entries, and the good ones are there beside it. Saving a broken one anew mends it.
- Errors quote the connection's name and a typed model's id, never the address, the variable or the key. Nushi checks those two itself first, since a key may be pasted there.

## Its CLI (read)
- `deshi connect add NAME --api messages [--url ADDRESS] [--key-env VARIABLE]` asks for the key and stores it. Settings › Model providers does the same on the same file.
- `deshi -p "…" --model NAME/MODEL`, and `--resume ID` to go on in a chat. A chat in the terminal isn't there yet, so `HarnessInfo.Resume` is empty and Nushi offers no command to resume one.

## Open
- Not seen on a real server: which of its refusals come as which kind, and whether each lists windows and efforts. Nushi holds either way: an unknown window shows no meter, unknown efforts are all offered.
- A server that takes an effort and ignores it can't be told from one that uses it. Nushi then shows an effort that does nothing.
