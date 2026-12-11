# 0014. Moving a chat forks its Claude session

Amended 2026-11-05: the copy is gone; the transcript's files are named from the new folder (below).

## Context
A chat can start without a folder (a scratch folder of its own) and move to another folder later. ACP fixes a session's `cwd` when the session is created. claude-agent-acp 0.94.0's `session/fork` with a new `cwd` looks for the source session in the new folder's history (`~/.claude/projects/<folder name>/`), so across folders it fails. A copy of the session's transcript in the new folder's history, reopened there with `session/load` and the same session id, does resume (Claude remembers, and runs in the new folder), but the adapter replays a loaded session from whichever copy of that id it finds first among all folders: after a daemon restart a moved chat could show the old folder's, shorter, transcript.

## Decision
- A chat without messages simply starts a new session in the new folder.
- A chat with messages: Nushi copies the session's transcript (`<session id>.jsonl`) into the new folder's history, has a new agent `session/fork` it with the new `cwd`, then removes its copy. The fork is a new session id that exists in one folder only, with the whole conversation. Nushi's chat id stays; the chat records the new session id. The original is never touched, so the old folder's session still resumes from the terminal.
- The old agent keeps running until the new one is ready; a failed move leaves the chat as it was.
- Everything that knows Claude's file layout is in `internal/claudehistory` (one file): the projects folder, how a folder's history is named, the copy.
- Drop it when the adapter's fork works across folders (or the adapter can move a session).

## Consequences
- Depends on Claude's private layout (Claude Code 2.1.308): a change there breaks moving, not chatting. A path with decomposed Unicode accents gets another history name than Claude's (Claude normalizes to NFC first).
- `claude --resume` takes the new session id after a move (the one Nushi's Remove dialog shows); the old id resumes the conversation as it was before the move, in the old folder.
- Subagent transcripts of earlier turns stay with the original (Claude's own fork does the same). Claude titles a fork "<title> (fork)"; Nushi keeps the chat's title.

## Alternatives considered
- Copy and `session/load` with the same session id: the replay ambiguity above, since the original must stay.
- Rewriting the transcript under a new id in Nushi: more of Claude's private format than a file copy.

## Amendment (2026-11-05): the fork finds the session, no copy
Claude runs through Nushi's Go agent ([0066](0066-claude-through-nushis-go-agent.md)), whose `session/fork` with a new `cwd` finds the session in the open session's folder, else in any folder's history, and writes the fork into the new folder's. So a move is that fork alone: nothing is copied or removed, and the original stays. `model.HarnessInfo.Moves` says an agent's sessions move this way (Claude; Codex, which finds a session by its id); another agent's chat refuses the move. One edge: a copy an older daemon left in some folder's history when it died mid-move is the start of the session, and the fork may find it first and lack the turns after it. How a folder's history is named is now `claudeagent/sessions`' (`Store.ProjectDir`), which `internal/claudehistory` uses; the rest of Claude's layout Nushi reads stays in that package, in more than one file.

## Amendment (2026-11-05): the transcript names its files from the new folder
A chat names the files its items give (a tool call's `Paths` and `Diffs`, a user message's `Files`, a queued message's) relative to its folder when inside it, else absolute. A move carries no file along (a new worktree has only what's committed), so after it each such relative path is the old folder's file: the move names it again as an update would now (absolute, or relative to the new folder when the file is inside it too), leaves a message's absolute files as they are (uploads are known by their path in the uploads folder), sends each changed item, and writes Nushi's copy ([0047](0047-nushis-copy-of-transcripts.md)) the same way, which a reopen's merge prefers to the replay. Kept relative, they would name the new folder's files, and a file the agent wrote and later named absolute would show as two.

## Amendment (2026-12-11): Pi and PiG move with pi's own `--fork`
Pi's and PiG's sessions move too (`Moves`). The bridge's `session/fork` with a `cwd` other than the session's own (compared by real path) starts `pi --mode rpc --fork <session file>` in the new folder: pi copies every entry under a new id with that folder in the header and runs there, and the original file isn't written (docs/facts/pi.md's Moving a session). The usual fork, `--session <file>` then `clone`, would run in the old folder, since pi runs a session in its header's folder. The bridge checks the copy before handing it over: its header names the new folder, and it holds the entry that was last in the original when the move began (pi passes over a torn last line, as the check does). A copy that fails the check is deleted and the move fails, the chat staying where it was. So is a copy pi wrote before it ended or stopped answering (it writes the copy before it answers anything): the bridge notes the sessions folder's files before it starts pi, and a failed move deletes a new one that names the original as its parent. A fork at a message into another folder is refused: a move takes the whole session. `Service.Move` and its `fork` are unchanged; only the Pi bridge knows its sessions' files. The rule that Nushi never touches an agent's setup doesn't forbid this: the copy is a session in the agent's own sessions folder, written by the agent's own program, which `pi --session` resumes from the terminal. oh-my-pi isn't part of it: its ACP `session/fork` refuses another folder, and its own way (a one-shot `omp --mode rpc --fork`, then `session/load`) needs a step the chats feature doesn't have.
