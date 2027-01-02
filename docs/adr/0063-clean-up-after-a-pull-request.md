# 0063. Clean up after a pull request: each part asked for, guarded twice, the GitHub branch only at the pull request's head

Status: accepted, 2026-10-29 (the PR redesign's clean-up). Amends [0016](0016-a-worktree-per-chat.md) (a found worktree may go, when asked) and [0059](0059-a-chats-pull-request.md).

## Context
A chat's pull request merges (or closes) and leaves its worktree, its local branch, the branch on GitHub and the chat itself behind. Removing them by hand is four places; doing it for the user risks losing what isn't anywhere else: uncommitted files, commits a squash merge didn't keep, a branch someone pushed to after the merge, another chat's folder.

## Decision
- **Asked, part by part:** the PR widget offers Clean up… once its pull request merged (quietly once it closed; the chat's ⋯ has it for any worktree chat). A dialog names each part with what it costs: the worktree (a dirty one starts unticked; ticking it names the files lost and turns the button red), the local branch (not while its worktree stays or another worktree has it; with commits its base lacks only after a merge GitHub reports, else it's a loss named on the button), the branch on GitHub (ticked after a merge, not after a close), archiving the chat. Nothing goes that the dialog didn't name.
- **Guarded again in the daemon:** `RemoveChatWorktree` refuses mid-turn, while another chat (not archived) works in the worktree, and with uncommitted changes unless forced; the chat's agent stops (sleeps) and its terminals end first. `DeleteChatBranch` refuses while any worktree has the branch and with commits its base lacks unless forced. `DeleteGitHubBranch` deletes only a merged or closed pull request's head branch, on its head repository, only while it points at the pull request's head (a branch that moved on stays), never the repository's default branch; one already gone is no error.
- **Mid-turn** the clean-up waits for the turn to end (or stops it, when picked), then runs: the GitHub branch, archive, worktree, local branch; each part's failure is shown and the rest go on.
- **Undo where it can be:** the branch on GitHub is made again at the pull request's head (`RestoreGitHubBranch`), the chat unarchived. A removed worktree and a deleted local branch can't come back from Nushi (the dialog said so).

## Consequences
- Found worktrees (0016: never removed by Nushi on its own) may now go, but only ticked by hand, "Made outside Nushi" said in the dialog.
- The GitHub writes are the user's token's: a fork's branch goes only where the user can push; a protected branch's refusal is GitHub's message.

## Amendment (2026-11-13): ignored files need force, as in Delete
`RemoveChatWorktree` removed a worktree holding ignored files (`.env`, `build/`, local secrets) without force, while Delete refused the same worktree (`git worktree remove` deletes ignored files without asking, and `git status` does not count them). It now follows Delete: ignored files, as `GetCleanUp`'s `ignored` counts them, are refused unless forced, so nothing goes without the same confirmation Delete asks for. The dialog is to start its worktree row unticked when there are any and send force for them, as it does for uncommitted changes.

## Amendment (2026-11-23): one guard, checked before anything goes
Delete removed a worktree and only then found its branch checked out in another worktree (`git branch -D` refused), leaving the chat with its folder gone; with two worktrees, the second's work could stop it after the first was removed. Delete, `RemoveChatWorktree`, `DeleteChatBranch` and the removal of a worktree a chat leaves now share one guard (`removalGuard`), and Delete checks every worktree it was asked to remove, and every branch's use, before removing any: a branch another worktree has is refused there as `DeleteChatBranch` refuses it.

## Amendment (2026-12-22): what a dialog didn't name stays
- **Commits on no branch:** an agent that commits on a detached HEAD leaves commits only the worktree holds. Neither dialog counted them, and Delete said the base had everything. `WorktreeState.detached` counts those that no branch, remote or tag has, nor the worktree's base (a pull request's head is a ref none of those cover). Both dialogs name them and leave the worktree unticked. The request says how many may go (`detached`), and the daemon refuses more even when forced: an older app forces for files alone and never named them.
- **Only the commits the pull request had:** Clean up forced the local branch away whenever its pull request had merged, saying GitHub merged its commits, though they could be another branch's, made since, or never pushed. The app now sends the merged pull request's head commit (`GitHubItem.head_oid`, `GetCleanUp`'s `merged_head`), and the daemon counts which of the branch's commits it has. Those were merged; the rest are named as a loss, unticked. A branch's name isn't compared: the same commits under another name were merged too. When the head was never fetched here (GitHub's Update branch, not pulled), or the daemon is older than API 184, every commit counts as a loss, to tick by hand.
- **What came after the dialog:** a clean-up that waited for the turn went by what was read before it, so files or commits the turn added went unnamed. One that forces anything asks `GetCleanUp` again as it starts, and with more to lose than its dialog showed (or another file among those named) it stops with nothing done and says so. One that forces nothing needs no second look: the daemon refuses.

## Amendment (2027-01-02): automatic cleanup checks who uses the worktree

Another chat can start in a new worktree while the first agent checks its model. Git can still report a clean checkout.

Nushi now checks the new worktree before removing it after a failed start or move. This includes a [trust refusal](0023-warn-before-a-folder-runs-code.md) or a refused first message from [`chat_new`](0170-agents-start-chats-and-message-other-chats.md). After a successful move, the same checks apply to the worktree an empty chat left.

The daemon checks Git first. It then checks [who uses the folder](../security/git.md#automatic-worktree-cleanup) to catch activity that began during the Git checks.
