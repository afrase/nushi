# Nushi features you might miss

On Linux, use Ctrl in place of ⌘.

## Get a second opinion on a diff

Press **⇧⌘B** to open a side chat. It starts with the main conversation and keeps your questions separate. You can even choose a different model for the side chat.

1. Leave comments on the diff in **Changes**.
2. Open the ▾ beside **Send to agent**.
3. Choose **Send to side chat**.
4. Add your question to the draft.
5. Send it when you're ready.

This also works if you hide the side chat with **⇧⌘B**. To continue the discussion in its own sidebar entry, choose **Keep as chat**.

## Try another approach from an earlier message

**Fork from here** starts a new chat at an agent's reply. Hover over the reply to see the button. The original conversation stays intact.

**Rewind to here** discards your selected message and everything after it from the conversation. Your message returns to the box for editing. **The agent's changes stay on disk.**

If your agent supports rewind and Vim mode is off, press **Esc** twice quickly in the message box. Type to filter your messages. Selecting a message rewinds immediately.

## Quote several passages in one message

In the Files pane, select part of a file and click **Quote**. In a read-only file or Markdown preview, you can also press **Q**.

Type a comment. Press Return to add the passage, file name and comment to your draft. You can repeat this across files before you send the message. Quotes from source include line numbers. Quotes from a Markdown preview preserve the Markdown instead.

## Give the agent the actual command output

The **▷** beside a shell code block runs the command in one of the chat's terminals. Check the command before you run it.

When the command finishes, click the card in the message box to inspect the output. Your next message includes that output unless you remove the card with **✕**.

## Change what GitHub feedback asks the agent to do

**Ask to fix** adds the failing sections of the check logs to your draft. By default, each card asks the agent to fix the cause locally and avoid commits, pushes and check reruns.

You can change those instructions separately for failed checks, review threads and other feedback under **Settings › GitHub › What reply cards ask**. The change applies to new cards. Cards already in the message box keep their original instructions.

## Start from a Jira issue without switching branches

Select the issue and press **⌘⏎**. Choose your repository. Nushi proposes a new worktree on a branch named after the issue.

Before you choose an agent, press **B** to rename the branch. Press **W** only if you want to work in your current checkout instead. The issue link goes into the draft so you can add instructions before you send it.

## Use a shared skill in Claude

If a shared skill says **Not read by Claude**, choose **⋯ › Link for Claude…**. Click **Link**. Nushi creates a link where Claude looks for skills, so you still maintain one copy.

If the option is unavailable, hover over it to see why. Even a broken link at `~/.claude/skills/<name>` can block a new one.

## Find unfinished work across chats

Ask the beta assistant "what's still open from this week?" It can read prompts and closing replies from Nushi's transcript copies, including archived chats, without waking the agents.

With **Keep transcripts** off for a chat, the assistant sees only its title and last change time. While the assistant is on, Claude, Codex, Freehand, OpenCode and Deshi can also check [activity across chats](https://github.com/afrase/nushi/blob/main/docs/assistant.md#other-chats).
