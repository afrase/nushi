# Jira

## Adding a site

1. Open **Settings › Jira**.
2. Enter your Jira Cloud site address and email.
3. Add a classic or scoped API token from id.atlassian.com.
4. For a reminder before the token expires, enter its expiry date.

Nushi checks the token with Jira. It stores the token in your login keychain and never writes it to a file ([ADR 0042](adr/0042-jira-cloud-through-our-own-client-tokens-in-the-keychain.md)).

On Mac, Nushi uses the macOS `security` tool. This lets Nushi read the token after updates without asking you again. **Any program running as you, including an agent, can also read the token.** This applies on Linux and Windows too ([ADR 0172](adr/0172-the-macs-tokens-through-the-security-tool.md)).

A token from an earlier version may need your permission once more. A locked keychain needs you to unlock it. Select **Allow…** for either prompt.

If the daemon started before the update or outside your login session, it can't accept that permission. Nushi offers **Restart daemon** instead.

## The task list

Press **⌘J** or choose **View › Jira** to replace the chat with the task list. You can also open Jira from the command palette (**⌘K**). Without a site, the view links to **Settings › Jira**.

**Jira** appears at the bottom of the sidebar when you add your first site. It disappears when you remove the last one.

### Choose a list

**Mine** groups your open issues by status. Drag a card by its title to change the order. Click the title to collapse the card. Nushi remembers both choices for each site.

You can also choose a board's active sprint, a saved search or a Jira Query Language (JQL) query. As you type JQL, Nushi suggests fields, operators and values.

For these three lists, use "Everyone ▾" to filter by **Me**, **Unassigned** or a person on the list. Nushi remembers the assignee filter for each site and list.

"All sites" combines your open issues across sites. Each row shows the site before the summary so you can distinguish issues with the same key. If one site fails, the error names the site and gives the reason. The other sites still show their issues. On a failed refresh, Nushi keeps the site's previous rows. The bar shows "Couldn't refresh, as of" with the last time all sites answered.

### Read or move an issue

Each row shows the issue key, summary, linked chats, priority and status. Click the chat indicator to open the newest chat. Click the status to see which moves the workflow allows.

Outside **Mine**, a circle shows the assignee's initials. Hover over it for the name. A dashed circle means the issue has no assignee.

Click a row or press **⏎** to open the issue. The details include the description, comments, subtasks, parent, links, attachments and remote links. You can write comments in Markdown. If Nushi can't read a description or comment, a notice replaces just that item.

Press **Esc** to return to the list. You can also [swipe back or use the mouse's back button](github.md#the-inbox).

| Action | Shortcut |
| --- | --- |
| Select an issue | ↑ or ↓, or j or k |
| Open details | ⏎ |
| Start work | ⌘⏎ |
| Refresh | ⌘R |
| Switch lists | ⌥⌘1–9 on Mac, Alt+1–9 on Linux |
| Focus the JQL field | / |
| Return to the list or close Jira | Esc |

### When Jira refreshes

The daemon keeps a copy of each site's lists and issues in its data folder. Nushi shows the last copy immediately while it requests an update ("Updated 5m ago, refreshing").

Nushi refreshes the visible list or issue once a minute. Opening an issue pauses refreshes for the list. Both pause while the Nushi window is in the background. Nushi refreshes once when you return.

If a refresh fails, the previous results stay visible with a notice such as "Couldn't refresh, as of 3m ago". Otherwise, Nushi contacts Jira only on request. It writes to Jira only when you or an agent takes action.

## Starting work on an issue

1. Choose **Start work** in the issue details or on its row. The button appears on hover and on the selected row. You can also right-click the row or press **⌘⏎**.
2. Choose a folder. **New chat** opens with the issue selected.
3. Check the proposed worktree and branch before you choose an agent.

Nushi proposes a new worktree on a branch named after the issue, such as `ABC-12-fix-the-login`. Press **W** to use the current folder instead. Press **B** to change the branch name or **⌫** to clear the issue.

You can also start in **New chat**. Press **I** to paste a link (`https://<site>/browse/ABC-12`), enter a key or search across sites by keyword. If you already copied the link, press **⌘V** directly in **New chat**.

### What goes into the chat

Nushi puts only the issue link (`https://<site>/browse/ABC-12`) in the message box. The cursor starts on the next line. Add your instructions before you send the message. GitHub's **Start work** leaves the box empty.

Nushi inserts the link once when the chat starts, even if you need to sign in first. It never replaces existing text. Reopening a chat, restarting Nushi or opening a session from the sessions list won't insert the link.

The chat shows the issue key. The issue details list its chats.

## The agent's tools

Nushi tells Claude, Codex, Freehand, OpenCode and Deshi which issue belongs to the chat ([ADR 0043](adr/0043-an-mcp-server-of-nushis-own-for-a-chats-tools.md)). It gives the agent four tools for that issue alone.

- Read the issue.
- Add a comment.
- List the moves the workflow allows.
- Move the issue.

These tools never give the agent your token or access to another issue. Claude and Codex use their own permission prompts before the tools run. **Freehand, OpenCode and Deshi can read, comment on and move the issue without asking.** The issue view identifies comments and moves from an agent.
