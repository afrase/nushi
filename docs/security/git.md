# Git and worktrees

[Security notes](../security.md)

### Fetch for a pull request chat

Starting a pull request chat can run repository commands before any trust card appears.

- **Runs:** `git fetch` runs as you in the chat folder.
- **Reads:** Git honors the repository's transport settings.

  ```
  core.sshCommand
  remote.<name>.uploadpack
  credential.helper
  url.*.insteadOf
  ```

- **Not covered:** A downloaded folder's `.git/config` can run commands through these settings. ADR 0023 accepts this risk because clearing them would break per-repository SSH setups.
- **See:** [ADR 0023](../adr/0023-warn-before-a-folder-runs-code.md), `internal/git/`.

### How git runs

- **Runs:** Git runs as you in the client-specified folder. These defaults apply unless an operation below overrides them.

  ```
  core.fsmonitor            off
  --no-ext-diff
  --no-textconv
  core.hooksPath=/dev/null
  signature checks          off
  GIT_NO_LAZY_FETCH=1
  LC_MESSAGES=C
  --ignore-submodules=dirty
  ```

- **Limits:** `LC_MESSAGES=C` keeps messages in English for parsing. Panel status disables repository filter drivers.
- **Not covered:** Changes and new worktrees still run filters such as git-crypt and LFS. Staging, committing and pushing can run filters or hooks as you.
- **See:** `internal/git/run.go`, `internal/git/git.go`.

### A file's changed lines

The Files source preview automatically compares the visible file with HEAD through `GetDiff` with `path` (API 121).

- **Runs:** Opening the file, disk changes, turn completion and app commits trigger the comparison.
  - In the file's own `folder`, Nushi requests the Changes raw diff, numstat and untracked listing with filters enabled. It also runs `ls-files -z -- :(literal)<path>`.
- **Reads:** HEAD and working tree text for that file, up to 1 MB each.
- **Limits:** Paths that fail `filepath.IsLocal` return InvalidArgument.
  - Git stores a symlink's target path as text. Nushi returns `a link` without following it.
  - Untracked files, including ignored ones, return `not tracked`. Nushi never compares them against missing history.
- **See:** `internal/api/git.go`, `internal/git/changed.go`.

### The Files tree's dots

The Files pane automatically requests paths that differ from the selected base through `GetDiff` with `names` (API 123).

- **Runs:** The pane refreshes on opening, listing changes, turn completion and app commits.
  - `git diff --raw` compares the working tree with repository filters disabled (`noFilters`). `ls-files --others --exclude-standard` lists untracked files without reading their contents.
- **Sends:** Only paths and statuses. Nushi requests no file text.
- **See:** `internal/api/git.go`, `internal/git/run.go`.

### Blame

On the Mac, `GetBlame` (API 155) identifies the last commit for each line. The phone has no Files pane. Commit authors control the returned text.

- **Runs:** Blame stays on across restarts until you disable it. It runs automatically for text files when they become visible, disk changes and chat commits. Hidden tabs, images and other nontext files never trigger it.
- **Reads:** One file as in `GetFile`. A path that fails `filepath.IsLocal` returns InvalidArgument. The folder's `os.Root` prevents escape through links or `..`.
- **Limits:** A symlink returns `a link`. Only regular text files within the change mark limits qualify (1 MiB and 10,000 lines).
- **Runs:** Git first checks whether it tracks the file and whether HEAD contains it.

  ```
  ls-files -z -- :(literal)<path>
  check-ignore -q                      (only when ls-files lists nothing)
  rev-parse --verify -q HEAD:./<path>
  ```

  - Untracked, ignored and never-committed files return a reason instead of blame. Otherwise Git receives the checked text on stdin.

  ```
  git blame --incremental --no-textconv --no-ignore-revs-file --contents - -- <path>
  ```

- **Limits:** `noFilters` disables repository filter drivers. Clearing `blame.ignoreRevsFile` prevents Git from opening a repository-selected file that could hide commits.
  - The operation allows 30 seconds and up to 16 MiB of output.
- **Sends:** Each line range includes commit ID, author name, author time and the first subject line. The response excludes email addresses and file text.
  - As in `GetGitHubCommits`, names allow 256 bytes and subjects 1 KiB. `internal/plaintext` removes control and format characters except zero-width joiners and non-joiners.
  - The app renders plain text in labels and tooltips without Markdown. Selecting a name uses ListCommits to open the commit in Changes. If the commit is missing, the app copies its ID to the clipboard.
- **See:** `internal/git/blame.go`, `internal/api/git.go`.

### Related worktrees: which paths count

Agents can supply paths and edit `.git/worktrees/*/gitdir`. Nushi checks each path before recording it.

- **Runs:** Automatic and client requests use `worktree list`, `rev-parse`, `merge-base` and `rev-list` without hooks or filters.
- **Limits:** `git worktree list` must include the path. At that location, `rev-parse` must match the chat's `--git-common-dir` and the worktree root by real path. Failed rechecks mark records removed.
  - Tool paths can be absolute, relative to the chat or main repository, or start with `~/`. Matching uses Git's existing list and the daemon's home without extra reads.
  - Subagents, workflows and the chat agent's commands each have a 64-record limit. Empty removed records count only on return. Each scan logs refusals once per kind without paths.
  - Nushi checks commit object IDs, including the stored base for present worktrees. Paths never enter chat `Roots`. Branch names never reach a shell.
- **Reads:** A regular `.meta.json` of up to 64 KB identifies the owner of a listed worktree.
  - To detect path reuse (issue #118), lstat checks the modification time of each recorded worktree's `.git` file without reading contents or following links.
- **Writes:** No repository changes, ref updates or removals.
- **See:** [ADR 0081](../adr/0081-related-worktrees.md), `internal/features/chats/related.go`, `internal/features/chats/related_look.go`, `internal/features/chats/related_main.go`.

### Related worktrees: a workflow's subagents

- **Reads:** Nushi attributes listed worktrees to workflow subagents through [written file paths](chats-and-transcripts.md#claudes-workflows-files-an-agent-wrote) and [worktrees in `.meta.json`](chats-and-transcripts.md#claudes-workflows-agents-worktrees).
- **Writes:** The Workflow item stores both sources. The worktree record includes the run ID.
- **Limits:** Normal chat worktree checks apply. Each scan resolves each distinct folder through links once for real-path comparison. It opens no files and runs no extra Git commands.
- **See:** [ADR 0081](../adr/0081-related-worktrees.md), its amendment of 2026-11-26, [ADR 0127](../adr/0127-claudes-workflows-show-in-the-chat.md), `internal/features/chats/related_workflow.go`.

### Related worktrees: whether a written file counts

Nushi checks candidate file paths without running Git.

- **Reads:** It resolves the chat folder and each distinct parent folder of written files through symlinks. For missing folders, resolution uses the nearest existing ancestor.
  - An `lstat` search walks upward to the first `.git`. Only a regular `.git` file opens, without following links, for up to 4 KB of `gitdir:` data.
- **Limits:** The resolved `gitdir:` target must lie under `worktrees/` in the common Git directory. Nushi uses the last scan or, before that, the chat's own `.git` under the same rules.
  - The chat folder must lie outside the candidate worktree, including its root.
  - Memory holds up to 4,096 positive or negative results. Changes to the chat folder, repository or Git worktree list invalidate them.
  - Repeated scans reuse results. A new write triggers another parent check unless the folder already belongs to a linked worktree.
- **See:** [ADR 0081](../adr/0081-related-worktrees.md), `internal/features/chats/related_gate.go`.

### Related worktrees: stats and diffs

- **Runs:** `GetRelatedWorktreeStats` runs automatically for recorded paths only. Like `git.Status`, it disables repository filters for existing worktrees. Removed worktrees use commits alone.
  - `GetDiff` runs filter drivers. The first request requires a click. Events and turn completion never trigger it.
- **Limits:** During a run, reopening the tab reuses the diff. After relaunch, showing that chat's Changes view reads the previously selected diff once. New or removed worktrees never qualify.
- **Not covered:** The worktree normally shares the chat folder's filters. `config.worktree` with `extensions.worktreeConfig` can add drivers.
  - Conditional `includeIf` rules for `onbranch:`, `gitdir:` or `worktree:` can also add drivers. Writers of these settings can already change shared configuration.
- **See:** [ADR 0081](../adr/0081-related-worktrees.md), its amendment of 2026-12-02, `internal/api/git.go`.

### Other worktrees in Changes

- **Reads:** Other worktrees in Changes reuses the Branch menu's `git worktree list` through `ListBranches` without another command.
- **Runs:** Selecting a worktree runs `GetFolderStatus` and `GetDiff` there against the default branch. The diff runs that worktree's filters.
- **Limits:** Only a click triggers the read. Events, turn completion and relaunch never repeat it. The selection expires on exit. This view cannot stage, commit or discard.
- **Sends:** Review comments enter the current chat composer with the path and branch in backticks on the first line. Only sending the message shares them.
- **Not covered:** The selected folder may belong to another chat. The current agent can still edit it on request.
  - A forged `.git/worktrees/*/gitdir` can list an external folder. Anyone able to write that record can also edit shared `config`.
- **See:** [ADR 0081](../adr/0081-related-worktrees.md), its amendments of 2026-12-11 and 2026-12-22, `app/lib/changes/worktree_menu.dart`, `ChangeSpan.ofOther`, `reviewToBox`.

### Related worktrees: how the app shows them

- **Limits:** The app strips control and bidirectional characters from agent-supplied branches and diff file names. It shows plain text and never stages, commits or discards there.
  - Invalid UTF-8 in paths or branches could break the protobuf `Events` stream. Nushi omits those worktrees, including on record load, and logs no invalid bytes.
- **Sends:** Review comments enter the chat composer with the worktree path and branch in backticks on the first line.
- **See:** [ADR 0081](../adr/0081-related-worktrees.md).

### Related worktrees: asking GitHub whether a branch merged

After removal, Git may still show unmerged commits. Nushi checks whether GitHub merged a pull request from that branch.

- **Sends:** The daemon uses your token only for an authorized GitHub host among the chat folder's remotes. REST `pulls?head=` carries the escaped branch as a query value (issue #83).
- **Limits:** One query per worktree normally suffices. Nushi keeps the answer. For open requests, retries start after 5 minutes and double to a maximum of one hour.
  - Each scan allows 8 queries. An error pauses checks for 5 minutes. Only the error enters the log.
- **Not covered:** An agent chooses which repository branch names to query. It could already query them through `gh`.
- **See:** [ADR 0081](../adr/0081-related-worktrees.md), `internal/features/chats/related_pulls.go`.

### A worktree the agent entered

`WorksIn` offers Move chat here after Claude enters a worktree.

- **Reads:** Nushi takes paths from successful main-agent EnterWorktree and ExitWorktree results (`_meta.claudeCode.toolResponse`), independent of model text.
- **Limits:** Claude asks before entering paths outside `.claude/worktrees/` ([Claude facts](../facts/claude.md)). Nushi requires absolute, valid UTF-8 paths because replacement bytes could change the destination.
  - Recording the item triggers no Git check, path traversal, execution or write there.
- **Runs:** Selecting Move chat here applies the usual `Move` checks for an absolute directory path.
- **Writes:** The move records the worktree. Nushi never removes worktrees it did not create.
- **See:** [ADR 0150](../adr/0150-a-chat-keeps-one-folder-and-offers-the-move.md), `internal/features/chats/worksin.go`, `internal/features/chats/move.go`.

### Push

`PushBranch` runs on a click on Push, on the Mac. The repository's pre-push hook runs as you, with no trust card. The checks keep it to the one branch the app showed, never forced.

- **Runs:** this, in the login shell's environment with `GIT_TERMINAL_PROMPT=0`:

  ```
  git push --no-follow-tags --no-recurse-submodules [--set-upstream] -- <remote> refs/heads/<branch>:refs/heads/<branch>
  ```

- **Runs:** the repository's pre-push hook, as you, a folder's own included, with no trust card.
- **Runs:** `CommitStaged` and `PushBranch` are the gits Nushi runs with the repository's hooks on.
- **Reads:** no credential. Your credential helper or ssh agent answers the remote.
- **Limits:** it pushes the folder's checked-out branch alone.
- **Limits:** only the one the app showed (`branch`). Refused when another is checked out by then.
- **Reads:** `branch.<name>.pushRemote` and `remote.pushDefault`, alone, with the push refspecs, in one `git config --get-regexp`.
- **Sends:** to the push remote, when one of those names one apart from its upstream's.
- **Sends:** else to its upstream, when that is a branch of the same name on one of the repository's remotes.
- **Sends:** else to the only remote or `origin`, setting the upstream.
- **Limits:** it refuses a detached HEAD.
- **Limits:** it refuses a local upstream, and an upstream of another name.
- **Limits:** it refuses several remotes without `origin`.
- **Limits:** it refuses a remote with push refspecs of its own (`remote.<name>.push`). Its explicit refspec would pass over them.
- **Limits:** it refuses the remote's default branch, unless the request says the user confirmed it (`to_default`). The app asks first.
- **Limits:** the default branch is the remote's `HEAD` as fetched, else `main` or `master`. That is the branch a team usually protects.
- **Limits:** the refspec has no `+` and the call no force flag, so a remote's config can't make it force.
- **Limits:** `push.followTags` and `push.recurseSubmodules` are overridden.
- **Limits:** it is killed with what it started when the request ends, or after 15 minutes.
- **Sends:** what a failing push printed reaches the app plain: its last 4 KiB, with secrets' shapes masked. Never the log.
- **Limits:** a refused push reaches the log in fixed words, never a branch's or a remote's name.
- **See:** [ADR 0079](../adr/0079-stage-and-commit-from-changes.md), `internal/git/push.go`, `internal/api/git.go`.

### Commit

`CommitStaged` runs only from a click in Changes, on the Mac. Pre-commit hooks and signing run as you, with no trust card.

- **Runs:** `git commit -F -`, in the login shell's environment.
- **Runs:** pre-commit hooks, `commit.gpgsign` and `gpg.program`, as you, a folder's own included, with no trust card.
- **Limits:** only `core.fsmonitor` stays off.
- **Limits:** it refuses when the index or HEAD moved since the app read them.
- **Limits:** it refuses when files outside the folder are staged.
- **Limits:** it is killed with what it started after 5 minutes.
- **Reads:** the message is the user's, 64 KiB at most, never logged.
- **Sends:** what a failing commit printed reaches the app plain: its last 4 KiB. Never the log.
- **Limits:** the reason: a hook can quote the message, as commitlint's `input:` does.
- **See:** [ADR 0079](../adr/0079-stage-and-commit-from-changes.md), `internal/git/staging.go`, `internal/api/git.go`.

### A commit message written by the agent

`WriteCommitMessage` runs on a click, on the Mac, for Claude and Codex. It sends the staged diff to the agent's provider, as anything the agent reads.

- **Sends:** the staged diff, with secrets' shapes masked, cut at 64 KiB, between random marks.
- **Sends:** to a throwaway fork of the chat's session, in its read-only mode. So to the agent's provider.
- **Writes:** the fork is in the chat's record from its making until its delete (2026-11-25).
- **Limits:** so a fork a crash left behind is deleted the next time the chat opens.
- **Limits:** a permission ask there is declined.
- **Limits:** the first tool call ends it. One a user's rule allows outright can start.
- **Limits:** the reply is only text in the field.
- **See:** [ADR 0079](../adr/0079-stage-and-commit-from-changes.md), `internal/features/chats/commit_message.go`.

### Stage files

`StageFiles` runs only from a click in Changes, on the Mac. Filters run, as in the user's own `git add`.

- **Runs:** `git add -A` or `git reset -q` on paths given on stdin, literal.
- **Limits:** each path is checked to be inside the folder.
- **Runs:** with the settings of [How git runs](#how-git-runs).
- **Runs:** filters run, as in the user's own `git add`.
- **See:** [ADR 0079](../adr/0079-stage-and-commit-from-changes.md), `internal/git/staging.go`.

### Stage change blocks

`StageHunks` runs only from a click in Changes, on the Mac. It writes one file's index entry alone, never the work tree.

- **Runs:** `git hash-object -w --path` on the text it makes from HEAD's lines and the work tree's.
- **Runs:** then `git update-index --cacheinfo`, with the entry's mode kept.
- **Writes:** one file's index entry alone. Never the work tree.
- **Reads:** the app names the change blocks by line numbers, never a patch. The daemon reads the texts itself.
- **Limits:** it refuses when the texts, or the index entry, aren't what the app showed.
- **Limits:** it refuses again when HEAD or the entry moved just before `update-index`.
- **Not covered:** that narrows, but does not close, the window an agent's commit could fall in.
- **Limits:** a file a filter driver cleans stages whole.
- **Limits:** so does one whose index the blocks don't rebuild to the very blob, for example a staged line ending.
- **Limits:** so a press never drops a staged change.
- **See:** [ADR 0079](../adr/0079-stage-and-commit-from-changes.md), `internal/git/hunks.go`, `internal/git/blocks.go`.

### What Nushi writes and reads in a repository

Nushi writes into a repository only a few fixed places, and reads only regular files.

- **Writes:** only these, never through a link:

  ```
  .worktrees/
  info/exclude
  what Stage and Commit write (see their entries)
  ```

- **Reads:** only regular files, 1 MB at most.
- **Limits:** 64 MiB at most for Claude's settings and `.mcp.json`.
- **Limits:** bases and commits starting with `-` are refused.
- **See:** `internal/git/read.go`, `internal/git/worktree.go`.

### Switching a folder's branch

Nushi switches a folder's branch only when the user picks one.

- **Runs:** `git switch --no-guess`, to a local branch.
- **Limits:** the name is checked by git's rules first.
- **Runs:** its smudge filters run, as for a new worktree.
- **See:** `internal/git/checkout.go`.

### Renaming a worktree's branch

Nushi renames only a worktree's branch that it made.

- **Runs:** `git branch -m --`, so an old name like `-f` stays a name.
- **Limits:** the new name is checked by git's rules first.
- **Limits:** never a name a local branch or a remote has.
- **See:** `internal/git/branches.go`.

### Removing a chat's worktree and branch

Clean-up after a pull request can delete uncommitted work. It forces only when asked, after the app showed what's lost.

- **Limits:** Nushi forces a worktree removal or `branch -D --` only when asked, after the app showed what's lost. The daemon checks again.
- **Runs:** `RemoveChatWorktree` forces (`git worktree remove --force`) only when the request says so.
- **Limits:** the app sends that only after its dialog named the uncommitted files.
- **Limits:** it removes ignored files too. The dialog says so.
- **Limits:** commits on no branch (made on a detached HEAD) go only up to the number the request names, forced or not. Delete keeps to the same.
- **Limits:** never mid-turn, and never under another chat that isn't archived.
- **Runs:** `DeleteChatBranch` runs `branch -D` only with no worktree holding the branch.
- **Limits:** a branch with commits its base lacks is deleted only when forced. The app forces it unasked only when the head commit of the merged pull request has them all. Else its dialog names them first.
- **Limits:** a clean-up that forces reads what would be lost again as it starts. With more than its dialog named, it removes nothing.
- **Limits:** logged by what, never the names.
- **See:** [ADR 0063](../adr/0063-clean-up-after-a-pull-request.md), `internal/api/cleanup.go`, `internal/features/chats/cleanup.go`.

### A pull request's branch and checks on GitHub

Clean-up can delete, restore or re-run things on GitHub, with the user's token.

- **Sends:** `DeleteGitHubBranch` deletes `refs/heads/<head>` on the pull request's head repository.
- **Limits:** only for a merged or closed pull request.
- **Limits:** only while that ref is at the pull request's head commit.
- **Limits:** never the default branch.
- **Sends:** `RestoreGitHubBranch` makes the branch again at that commit.
- **Sends:** `RerunGitHubChecks` re-runs the failed jobs of the runs a pull request's failed checks belong to.
- **Limits:** all with the user's token.
- **Limits:** logged by what, never the names.
- **See:** [ADR 0063](../adr/0063-clean-up-after-a-pull-request.md), `internal/api/cleanup.go`.

### Moving a chat

Moving a chat writes nothing into Claude's projects folder itself.

- **Writes:** the Go agent's fork writes the new session there. See [Claude's transcripts](running-agents.md#claudes-transcripts).
- **Reads:** after a move, the moved-into folder's branch and its push remote's copy, from git's refs as last fetched. No network.
- **Writes:** that branch on the chat's record as pushed, so its pull request is found.
- **Limits:** only for a chat with messages, only when the remote has a copy of the branch, and never the remote's default branch.
- **Limits:** nothing in the repository changes.
- **See:** [ADR 0014](../adr/0014-moving-a-chat-forks-it.md), [ADR 0150](../adr/0150-a-chat-keeps-one-folder-and-offers-the-move.md), `internal/features/chats/move.go`, `internal/git/push.go`.
