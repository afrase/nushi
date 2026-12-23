# Reviewing changes

Every chat has a **Changes** tab that shows what the agent changed in your code. Read the diff, leave comments on lines for the agent to fix, and commit when you're happy.

![The Changes tab: the changed files on the left, a side-by-side diff on the right](https://raw.githubusercontent.com/afrase/nushi/main/docs/images/changes.png)

## See what the agent changed

1. Open a chat.
2. Click **Changes** in the chat's header, beside **Chat** (or press ⌃⌘2). To move between the chat's tabs, press ⌃Tab for the next one and ⌃⇧Tab for the one before, as in a browser. ⇧⌘] and ⇧⌘[ work too while those two keep their own keys, and so do **View › Next Tab** and **Previous Tab**.
3. Pick a file in the list on the left to see its diff.

The keyboard starts in the list when the tab opens. The row you're on (a file or a folder) is tinted in the accent colour while the list has the keys, and grey when it doesn't.

- **↑** and **↓** move to the row above or below, folders included. On a file they show its diff; on a folder the diff stays as it was. Hold one to run down the list: the diff shows once you let go. **Home** and **End** pick the first and last file.
- **←** folds a folder. On a file, it folds the folder that holds it and moves to that folder. On a folded folder, it moves up to the folder above.
- **→** opens a folded folder. On an open folder, it moves to the first row inside.
- **Return** folds or opens the folder you're on, as a click does. Folding a folder with a click while you're on a file inside it moves you to the folder too.
- **Space** ticks the checkbox of the file or folder you're on in **Uncommitted**.
- **Tab** moves the keys to the diff, which shows a ring round it. There **↑** and **↓** scroll a line, **Page Up**, **Page Down** and **Space** a page (**⇧Space** back), and **Home** and **End** go to the top and the bottom. **Esc** or **⇧Tab** goes back to the list. A click in the diff gives it the keys too.

The tabs in the bar at the top pick what you see:

- **Uncommitted**: changes not yet committed.
- **Branch**: everything on the chat's branch since it left its base branch.
- **Commits**: the branch's commits, one at a time.

The view refreshes each time the agent finishes a turn. To refresh it at any time, click the reload button in the bar.

## Side by side or unified

The button in the bar switches between two views:

- **Side by side**: old code on the left, new code on the right.
- **Unified**: one column, removed lines above the added ones.

You can also use **View › Show Diffs Unified**, or **Diffs** in **Settings › Appearance › Changes**. Your choice applies to every diff in Nushi, and Nushi remembers it. In settings.json it's `"changes.unifiedDiffs": true`.

The other button in the bar lists the changed files as a tree of folders or as a flat list. **Changed files** in the same Settings group sets it too (`"changes.flatList"` in settings.json).

## Copy code from a diff

Select code in any diff and copy it, as in an editor: in Changes, a pull request's files, or a tool call in the chat.

1. Drag across the code. Double-click selects a word, triple-click a line, and Shift-click extends the selection.
2. Press ⌘C (Ctrl+C on Linux and Windows), or right-click the code and pick **Copy**.

You get the code as it shows, without the line numbers or the + and - marks. Escape or a click elsewhere in the diff clears the selection. Selecting code never opens a comment: comments start from the line numbers. On the phone a drag scrolls the diff instead.

## Comment on lines

Leave comments for the agent, as in a code review.

1. Hover over a line and click the blue **+** at its start, or click a line number. To comment on several lines, drag across them from the **+** or the line numbers.
2. Type your comment and click **Comment**.
3. Add as many comments as you like, across any files.

The tab shows how many comments you haven't sent yet (**Changes 2**). To edit a comment, hover over it and click the pencil. To remove it, click ✕.

Picked the wrong lines? Click the right ones: the box moves there with what you've typed.

## Send your comments to the agent

1. Click **Send to agent** in the Changes bar. It shows how many comments you have, such as **Send to agent (2)**.
2. Nushi takes you back to the chat. Your comments are now in the message box as cards.
3. Add a note if you like, then send. The agent gets all your comments in one message.

Once the agent changes the lines you commented on, your sent comments leave the diff. A small **2 sent** pill above the file says they were there. Click it to read them, or click ✕ to remove one. They go by themselves when the agent's turn ends.

When a message has two or more cards, each shows a number (1, 2, 3) in the box and in the sent message. The agent sees the same numbers, so its "#2" is your second card.

If you go back to the chat before you send them, a line above the message box reminds you that the comments aren't sent yet. It has **Send to agent** and **Show** links.

### Send them to the side chat instead

When the chat has a side chat (open or hidden), **Send to agent** gets a ▾.

1. Click the ▾ beside **Send to agent**.
2. Pick **Send to side chat**. (**Send to chat** does what the button does.)
3. The side chat shows, if it was hidden, with your comments in its message box, and a toast says so.

Clicking the button itself still sends them to the chat. Over the message box, the reminder line has a **Send to side chat** link too, and the palette has **Send review comments to side chat**.

## Commit

You can commit from the Changes tab, in **Uncommitted**:

1. Tick the checkbox beside each file or folder you want to commit (this stages it).
2. Write a message in the **Commit message** box under the list. With some agents, the ✨ button writes the message for you. You can edit it. The message stays if Nushi quits or updates before you commit.
3. Click the commit button, which counts what you staged (**Commit 2 files**), or press ⌘⏎ in the message box.

Commits use your own git setup: your name, signing and hooks.

To stage only part of a file, hover over a change in its diff and click **Stage** at its top right. A staged change wears a green **Staged** mark; hover over it and click **Unstage** to take it out. Tab reaches the buttons from the keyboard too. The file's checkbox shows a dash while only part of it is staged. A new, deleted or renamed file, and a few others (binary, a link, one whose staged change is only a line ending), stage only whole.

## Push

**Push** in the Changes bar sends the chat's branch to its remote, as your own `git push` would: your credentials and pre-push hook.

- **Push (3)**: the remote is missing 3 of your commits.
- **Publish**: the remote doesn't have the branch yet. Publishing pushes it and tracks it there.
- **Publish**, greyed out: the branch has no commits of its own yet, so there's nothing to publish. Hover over it to see the branch it was counted from.
- **Push**, greyed out: nothing to push, or a branch Nushi won't push (hover over it to see why; push that one in a terminal).

The counts come from what git last fetched. Nushi never force-pushes and pushes nothing but the chat's branch. If the branch is the remote's default branch (usually main), Nushi asks before it pushes. If git refuses the push, the button reads **Push failed**: hover over it to read what git said, or click it to try again.

## Work in a worktree

A worktree is a separate copy of your repository on its own branch. The agent's work in it doesn't mix with yours.

To start a chat in one:

1. Start a new chat in a git repository ([Your first chat](Getting-started)).
2. Before you send the first message, click **No worktree** under the message box and pick **New worktree…**.

Nushi makes a new branch for the chat. After the first turn, it names the branch after the chat's title. For a worktree chat, **Branch** shows all of the chat's work, committed or not.

To move a chat that already has messages into a new worktree, open the **Worktree** row in the details panel's **Environment** widget and pick **New worktree…**. The same menu has the worktrees already there, and **None** to go back to the repository. Uncommitted changes stay where they were. A move waits until the agent is done, including a prompt still waiting for your answer: answer or stop it first.

## Clean up a worktree

When you're done with a worktree chat, pick **Clean up…** from the chat's ⋯ menu (or **Chat › Clean Up…** in the menu bar). A dialog lists what Nushi can remove, each with a checkbox:

- **Delete the worktree**
- **Delete the local branch**
- **Delete the branch on GitHub** (when the chat has a pull request)
- **Archive this chat**

Anything that would lose work, like uncommitted files, commits that are on no branch, or commits the pull request didn't merge, starts unticked. If you tick it, the button tells you what you'll lose before you confirm. If there's more to lose by the time the clean-up starts, Nushi cleans up nothing and tells you.

When a chat's pull request is merged or closed, the details panel's **Pull request** widget offers **Clean up…** too. See [GitHub](GitHub) for pull requests.

## Good to know

- To find text across the changed files and diffs, press ⌘F in the Changes tab. In a large diff the count comes a moment after you type and goes 10,000 at a time ("1 of 10,000+"); ⏎ and ⇧⏎ still reach every match.
- If the agent is still working when you commit, Nushi warns you that files may change.
- If something else staged files after you looked (the agent, for example), **Commit** refuses, so you can check them first.
- If you remove a comment's card from the message box before sending, the comment is gone for good.
- When the agent's subagents work in their own worktrees, the details panel's **Worktrees** widget lists those still there, and a menu at the left of the bar lets you look at any of them, under **Related worktrees**. You can comment there, but you can't commit. A worktree that's gone isn't listed in the menu or the widget. One you're looking at when it goes stays on screen, marked **Removed** or **Merged, removed**, until you pick another. One still there and merged says **Merged**; a squash merge reads as merged once its pull request on GitHub is.
- The same menu lists the repository's other worktrees under **Other worktrees**, such as the main folder or another chat's. Pick one to see its branch's changes against the default branch. You can comment there, but you can't commit. **Send to agent** gives the comments to this chat's agent, never to another chat's, and tells it the worktree's folder and branch. Click **Move chat here** to make that worktree the chat's folder.
- Comments you made in another worktree show above the file list, named by its branch, with **(removed)** after the name once the worktree is gone. You can still edit, remove or send them. If a worktree switches to another branch, the comments stay with the branch you made them on.
- A workflow's subagents count too: a worktree Claude gave one of them, or one they wrote a file in, shows in the same list. Each row shows a dot while its subagent works, or for a workflow's worktree while the run works, an amber warning sign while the run has gone quiet (its card says "no activity"), and a check once it's done; hover a workflow's row for the run's name.
- A worktree the agent itself makes with `git worktree add` shows in the list too, also when it makes it from the repository's top folder or names it with `~/`. Its row has no dot or check, as no subagent works there; if a subagent or a workflow starts working there later, the row becomes theirs. A worktree the agent only works in, one made by a script, and one a workflow's subagent uses only through shell commands aren't listed.
- If the agent committed in a worktree it made itself while the chat's own folder has nothing, Changes says so: "This chat's commits are in feed-pagination, another worktree." Click **Show its changes** to look at them there. The **Changes** widget in the details panel names that worktree in a **Commits in** row.
- To make that worktree the chat's folder, click **Move chat here**, beside **Show its changes** or at the right of the bar while you look at a worktree. The agent goes on there in a new session, and Changes, **Push** and the pull request follow it. It waits until the agent is done.
- On Linux and Windows, use Ctrl where the Mac uses ⌘. ⌃⌘2 is Ctrl+Alt+2 on Linux and Ctrl+Shift+2 on Windows.
