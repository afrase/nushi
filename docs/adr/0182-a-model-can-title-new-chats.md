# 0182. A model can title new chats

Status: accepted, 2026-12-31. Builds on [0166](0166-settings-in-one-json-file.md) (the settings file) and [0173](0173-an-agent-in-the-daemons-own-process.md) (Deshi in the daemon). For [#293](https://github.com/afrase/nushi/issues/293), whose refresh of titles is left for later.

## Context
A chat's title is its first message's first line until its agent gives one. Claude, Antigravity, OpenCode and Freehand have a model write theirs. Codex reports the first message's words, and the others report nothing. So a chat of theirs keeps a cut-off sentence as its name in the sidebar.

Nushi has no model of its own. Asking the chat's agent would put the request in its history and context, and ACP has no request without a session. Deshi runs in the daemon and its library can now complete one text without a chat.

The first message can hold anything the user would tell the chat's provider, and nothing says they would tell another one.

## Decision
- **Off by default.** Settings › General › Chat titles turns it on and picks the agent, provider and model. Both are settings of the file: `chats.generateTitles`, and `chats.titleModel` as `<agent>/<model as the agent names it>`, such as `deshi/work/model-id`. With no model picked nothing is sent.
- **The user picks who gets the text.** The rows say that the provider can be another than the chat's, and which one it is. If that model fails, no other is asked.
- **One request for the first message.** Later messages aren't sent, and turning it on names no chat that has messages already. After a rewind to an empty chat, the next first message counts again.
- **Only the text the user typed is sent**, cut at 2,000 characters, after fixed instructions. Reply cards, commands and their output, files, images, notes of Nushi's and the link of the chat's issue stay out. A message whose parts can't be told apart is skipped.
- **Only new chats the user starts.** Left out are the assistant's chat, side chats, forks, sessions started elsewhere, chats another chat started, named chats, and those of agents that write their own titles (`HarnessInfo.OwnTitles`). `NamesSessions` stays apart: it says when a branch can be named.
- **The turn never waits.** The request runs beside it, for a minute at most and four at once. A failure or an answer that isn't a title of six words or fewer leaves the title the chat has.
- **A separate field.** `ChatRecord.GeneratedTitle` is shown when the user gave no name, in place of `Title`. The agent never sees it. Git branches, notes in another chat's prompt and the assistant's To do use the name or the agent's title.
- **A name always wins.** Renaming calls off the request, by an agent's `chat_rename` too, and clearing the name doesn't bring its answer back. So do an archive, a delete, a rewind, a change of either setting and a name given in the agent itself.
- `chats.Completer` is what makes titles, one per agent (`knownagents.Agent.Completer`). Deshi's is the only one. Another agent that can answer without a session needs only that and rows in the picker.

## Consequences
- The user pays for one short request per new chat. Its tokens aren't on the Usage page, which counts chats.
- Text that Nushi puts in the message box and the user sends, such as the skill page's opening words, counts as typed.
- An agent's title counts as the first message's words if it is the whole message or ends in "…". A session named in its agent by the exact words of the first message keeps the generated title.
- Agents see generated titles in the chat tools, since the user names chats by them.
- A chat's log says that no title was made and not why, since a server's error can quote the text.

## Alternatives considered
- On by default, or with the chat's own provider: Nushi can't know which model the user would pay for, and most agents have no request without a session.
- Falling back to another provider: it would get text the user meant for one.
- A hidden session of the chat's agent: it leaves history to delete, loads the project's instructions and tools, and can run hooks.
- Writing the answer to `Title`: it would name branches and enter other chats' prompts.
- Refreshing titles as a chat goes on: more text sent, more cost and names that move. It can come later as a setting of its own.
