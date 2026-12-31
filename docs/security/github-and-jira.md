# GitHub and Jira

[Security notes](../security.md)

Nushi treats text from other people as data. GitHub requests use your token only on its host. Jira authenticates to your site or the Atlassian gateway over HTTPS. See [Jira redirects](#where-the-jira-token-is-kept-and-goes).

## Others' text sent to agents

### Reply cards

Fix checks, Address and Send to agent add GitHub quotes to the composer. The quote must stay distinct from your instructions.

- **Sends:** Only your next message sends the cards. Each identifies the quote as data. `withReplies` prefixes every line with `> ` so quoted text cannot end the quotation.
- **Limits:** Cards flag authors outside the repository.
- **See:** [ADR 0045](../adr/0045-github-through-our-own-client-gh-login-first.md), `app/lib/composer/reply_cards.dart`

### The card's lead line

- **Sends:** A card can name the author outside the quote, as in "Review comments from @octo". Daemon messages keep logins inside the data.
- **Limits:** Logins allow up to 39 letters, digits or hyphens and a bot's `[bot]` suffix. Other values appear as "someone".
- **See:** `app/lib/composer/reply_cards.dart`

### What a card asks the agent

- **Reads:** Settings › GitHub stores your card instructions in `app.json` under `cardAsks`.
- **Limits:** Plain text can contain up to 2,000 characters. Only tabs and line breaks qualify as control characters. Nushi rejects bidirectional overrides.
  - Nushi checks instructions during entry and on read. Invalid values revert to defaults.
  - The reminder that GitHub quotes contain data rather than instructions always follows your text. Settings cannot remove it.
- **See:** `app/lib/github/github_asks_settings.dart`

## Others' text shown in the app

### GitHub's Markdown

- **Limits:** Nushi parses Markdown with browser rules and reconstructs only what GitHub's sanitizer permits. This limits hidden markup. Tests include fuzzing and comparisons with GitHub's renderer.
- **See:** [ADR 0045](../adr/0045-github-through-our-own-client-gh-login-first.md)

### GitHub's plain-text fields

Hidden characters could make the app and agent interpret text differently.

- **Reads:** `githubapi.text` uses `internal/plaintext` for non-Markdown fields.

  ```
  titles
  labels
  commits' headlines
  commits' authors' names
  checks' and statuses' names, titles and descriptions
  workflows' names
  apps' names
  annotations' paths, titles and messages
  ```

- **Limits:** Nushi strips control and format characters, including bidirectional marks and tags. It retains zero-width joiners and non-joiners for emoji and Persian and Indic scripts.
- **See:** `internal/githubapi`, `internal/plaintext`

### GitHub's refusals

- **Sends:** The app receives up to 1 KiB of plain error text without control or format characters.
- **Writes:** `api.loggable` logs only the refusal status.
- **See:** `internal/api/logs.go`

### Links in GitHub, Jira and agent text

- **Sends:** The daemon passes only HTTP and HTTPS addresses from GitHub. The app checks them again with `webLink`.
- **Limits:** If Markdown text names a different host from its destination, a dialog identifies the actual host before opening. This covers GitHub, Jira and agent text.
  - Examples include `[https://github.com/…](https://evil.example)`, `[github.com](…)` and addresses inside `<>` or backticks. File names such as `README.md` do not qualify.
  - Hovering over a Markdown link shows its destination or, for a recognized issue or pull request in a message, the GitHub card.
- **See:** `app/lib/markdown/markdown.dart`

## GitHub links and a chat's pull requests

### GitHub links as chips

Issue and pull request links in user or agent messages can trigger GitHub requests with your token.

- **Sends:** `GetGitHubItems` groups up to 50 items per host in a GraphQL query. Repository names must pass GitHub character checks before use as variables alongside item numbers.
  - Requests stay on github.com, hosts that gh recognizes or hosts with tokens in Settings. Other links trigger no request.
- **Limits:** A chip requests item data when it appears. A custom link requests it only on hover. Both refresh on hover after a minute and never poll.
  - The daemon caches up to 1,000 answers in memory. Open items last 30 s, merged, closed or unseen items 10 minutes. Removing the host token clears them.
  - Titles use one line of plain text up to 1 KiB without control or format characters. Chips never render titles as Markdown or send them to agents.
  - Only valid logins appear. Since 2026-11-24 the inbox and detail pages share the same title and author fragments.
- **Not covered:** Agents can name any repository on these hosts. They can also query it through `gh`.
- **See:** [ADR 0117](../adr/0117-github-links-as-chips-and-a-chats-pull-requests.md), `internal/features/github/items.go`, `internal/features/github/refitems.go`

### A chat's pull requests

- **Reads:** For completed tool calls, the daemon checks named GitHub tools, argument lists and shell syntax for `git push`, `gh pr create` and `gh pr merge`. It falls back to the title if the command is absent. It does not run commands, expand variables or check which branches ran. It ignores comments, here-documents and function definitions. The app receives the action flags, create count and any literal merge number, not a second interpretation of the script.
- **Writes:** Nushi links distinct pull request URLs on known hosts in output order, up to one per detected `gh pr create` command or one for a `create_pull_request` tool. An agent can therefore choose the links.
- **Limits:** Linking makes no GitHub request. Replay never adds links. Each chat allows 10 pull requests. Nushi remembers manual removals to prevent relinking.
- **See:** [ADR 0117](../adr/0117-github-links-as-chips-and-a-chats-pull-requests.md)

### Inbox searches

- **Limits:** `InboxFilter.Check` rejects names outside GitHub's character rules. This prevents selected or hidden owners, repositories and folder remotes from adding search qualifiers.
- **See:** [ADR 0046](../adr/0046-the-github-inbox-and-polling.md), `internal/githubapi/items.go`

## GitHub tokens

### Where a GitHub token comes from

- **Runs:** Nushi finds gh through the login shell's PATH or `GH_PATH`. It runs `gh auth token --hostname <host>` in a separate process group with a 10 s timeout.
  - gh uses the daemon environment, its configuration or the keychain. Nushi reads stdout without logging it.
- **Reads:** Each listing reads `hosts.yml` keys and `GH_HOST`. Setting `GH_TOKEN` or `GITHUB_TOKEN` includes github.com.
  - Pasted tokens come from the keychain on [Mac](#the-keychain-on-the-mac), [Linux](#the-keychain-on-linux) or [Windows](#the-keychain-on-windows).
- **Limits:** Before requesting credentials, Nushi requires github.com, a gh host or a host with a saved token. Otherwise gh could return `GH_ENTERPRISE_TOKEN` for an arbitrary host.
  - Missing gh means no gh token. If gh alone could retrieve a configured token but fails or is absent, Settings › GitHub reports this without gh output.
  - Nushi caches missing gh tokens for 30 s. Since 2026-11-24 it also caches unknown hosts from links or remotes for 30 s.
  - During that interval it skips further `hosts.yml` and `github.json` reads for that host unless a token changes.
- **See:** [ADR 0045](../adr/0045-github-through-our-own-client-gh-login-first.md), [ADR 0046](../adr/0046-the-github-inbox-and-polling.md), `internal/githubapi`

### Where a GitHub token goes

- **Sends:** Only the token's host receives it, in the `Authorization` header.
- **Limits:** Nushi never follows redirects automatically. A job log's 302 can supply an HTTPS link for a separate request without credentials. Other redirects produce errors naming the destination.
- **Not covered:** Agents inherit any `GH_TOKEN` in your shell as a terminal would. Nushi adds none.
- **See:** [ADR 0045](../adr/0045-github-through-our-own-client-gh-login-first.md)

### A refused, added or removed GitHub token

- **Runs:** After any 401, the next host request checks the token again, at most once every 30 s. This detects a new `gh auth login` without repeatedly invoking gh.
  - Listing hosts in Settings › GitHub or the GitHub view refreshes credentials immediately.
- **Writes:** Adding, removing or refusing a token clears its inboxes and item states from memory and disk. Nushi discards late responses because the next token may represent another account.
- **See:** [ADR 0046](../adr/0046-the-github-inbox-and-polling.md)

### Removing a pasted GitHub token

- **Writes:** Nushi forgets the host before attempting keychain removal. If removal fails, Nushi logs the failure without the token and never reads that item again.
- **Sends:** `token_kept` identifies the remaining item. Settings › GitHub tells you to remove it from the keychain.
- **See:** [ADR 0045](../adr/0045-github-through-our-own-client-gh-login-first.md), `internal/keychain`

## Writes to GitHub

### Merging a pull request

The app requests a write with your token only after confirmation. Nushi never merges on its own.

- **Reads:** The daemon rereads the pull request before each operation.
- **Sends:** `MergeGitHubPull`, `EnableGitHubAutoMerge` and `EnqueueGitHubPull` require an open pull request, write access and the head commit and base branch you saw. They send `expectedHeadOid` so GitHub checks the head.
  - `DisableGitHubAutoMerge` checks permission to disable auto-merge. `DequeueGitHubPull` requires an open pull request, write access and a queue entry. These two calls use the pull request ID.
- **Limits:** Merge methods must satisfy repository rules. Direct merges and queue entries require an empty `MergeBlocks` even for administrators. The API offers no bypass and never sends `jump`.
  - Drafts and conflicts prevent auto-merge. Outside a merge queue, requests ready to merge use the direct path.
  - Your commit title allows 1 KiB and the message 64 KiB. GitHub defaults use the same limits and appear as plain text. Invalid logins appear as "someone".
- **Writes:** Logs record only host and operation (for example `merge squash`), excluding titles, messages, branches, logins and GitHub responses.
- **Not covered:** Rules can change between the read and write. Any client, including a paired phone, can request these operations.
  - Agents have no dedicated tool but can use `gh` or the client token as you ([ADR 0024](../adr/0024-the-agent-can-read-the-token.md)).
- **See:** [ADR 0069](../adr/0069-merging-a-pull-request.md), `internal/features/github/merge.go`

### Editing a pull request

- **Sends:** When you save a title or description, `EditGitHubPull` (API 128) sends only that field through `updatePullRequest` with your token.
- **Reads:** The daemon rereads the pull request first. Missing `viewerCanUpdate` permission returns PermissionDenied. A change to the original field returns FailedPrecondition with `changed_since`. Neither sends a write.
  - Since API 128, `body_source` retains the description source including HTML comments, with valid UTF-8 and `\n` line endings.
  - Only the plain text editor shows that source. Rendering and agent messages use the sanitized `body`.
- **Writes:** The app stores `body_source` in `pulls/`. Logs contain only the host and operation (`edit title` or `edit description`), excluding content and GitHub messages.
- **Not covered:** A concurrent edit between the read and write can still disappear, as on GitHub. Paired phones and other API clients can request edits. Agents have no dedicated tool but can use `gh`.
- **See:** `internal/features/github/edit.go`

### Viewed marks and reactions

- **Sends:** A click on a pull request, path or comment triggers `SetGitHubViewed` or `ReactGitHub`. Reading alone never marks a file Viewed.
- **Limits:** The daemon accepts only GitHub's eight reactions.
- **See:** [ADR 0045](../adr/0045-github-through-our-own-client-gh-login-first.md)

### Joining a pending review

- **Reads:** Nushi reads the pending review before adding comments.
- **Sends:** Retries send only missing inline comments to avoid duplicates.
- **Limits:** New and pending reviews require the commit where you wrote each inline comment. After a push, stale comments remain unsent until you remove them.
- **See:** [ADR 0045](../adr/0045-github-through-our-own-client-gh-login-first.md)

## GitHub data on disk

### The GitHub inbox cache

- **Writes:** Nushi saves the latest inbox in `cache/github/<host>.json` (0600).
- **Limits:** Adding, removing or refusing the host token clears the cache.
- **See:** [ADR 0046](../adr/0046-the-github-inbox-and-polling.md)

### Pull requests kept

Any process running as you can read cached pull requests and `cache/github/`.

- **Writes:** The app keeps the 50 newest pull requests read by chat tabs or widgets in `pulls/`. Files use 0600 in a 0700 folder and contain clear text.
  - Nushi stores text, comments, threads and check summaries. Since API 127 it also stores labels, assignees, all reviews and thread diff hunks.
  - File names require valid GitHub characters in host, repository and number. Nushi never logs cached contents.
- **Reads:** Since API 127, `GetGitHubCommits` returns the newest 100 commit headlines and Git author names. The cache retains only the commit count.
- **Limits:** The app shows contributor text without Markdown. Headlines allow 1 KiB, author and label names 256 bytes. Nushi strips control and format characters. Label colors require six hexadecimal digits.
  - As with `GetGitHubFiles`, diff hunks appear as code. Each contains GitHub's last 20 quoted lines, up to 400 bytes each.
- **See:** `internal/githubapi/pull.go`, `internal/githubapi/commits.go`, `internal/githubapi/hunk.go`

## Jira

### Jira's refusals

- **Sends:** The app and any calling agent receive up to 1 KiB of plain text without control or format characters. Errors may quote JQL, field names or values.
- **Writes:** For API and tool failures, `jiracloud.APIError` uses `Logged` to record only `Jira answered <status>`.
- **See:** `internal/jiracloud/client.go`, `internal/api/logs.go`, `internal/tools`

### Where the Jira token is kept and goes

- **Reads:** Nushi retrieves the token from the keychain on [Mac](#the-keychain-on-the-mac), [Linux](#the-keychain-on-linux) or [Windows](#the-keychain-on-windows).
- **Sends:** Nushi uses Basic authentication over HTTPS through the system proxy to the Jira site or Atlassian gateway.
- **Limits:** Nushi rejects non-HTTPS redirects. Go can forward the Authorization header to the original host or its subdomains. It drops the header for unrelated hosts.
- **Not covered:** Programs running as you, including agents, can read and remove the token when the keychain permits access.
- **See:** [ADR 0042](../adr/0042-jira-cloud-through-our-own-client-tokens-in-the-keychain.md), `internal/jiracloud`

### A Jira issue's text

Other people supply issue text that appears in the app and reaches agents through `jira_issue` and `jira_transitions`.

- **Limits:** Nushi renders escaped Markdown. Fuzz tests cover the renderer. `jiracloud.text` uses `internal/plaintext` for single-line fields, including people's names.
  - These include summaries, status, type and priority names, labels, link relations, remote link titles, attachment names, transitions and their field names.
  - Nushi strips line breaks, controls and format characters, including bidirectional marks. It keeps zero-width joiners and non-joiners.
  - `internal/adf` accepts HTTP, HTTPS and mailto links. `webLink` opens HTTP and HTTPS in the default browser and ignores mailto.
  - Images come only from issue attachments through the daemon. Nushi requests no avatars.
- **See:** [ADR 0042](../adr/0042-jira-cloud-through-our-own-client-tokens-in-the-keychain.md), `internal/adf`, `internal/jiracloud/text.go`, `app/lib/jira/jira_issue.dart`

### A chat's Jira tools key

A chat's key grants access to four tools for its issue while the daemon runs.

- **Writes:** The key enters the MCP server environment. Claude's Go agent passes a temporary MCP configuration file (0600) and removes it after startup.
  - Since claude-acp-go v0.4.0 the command line and `ps` omit the key.
  - [Freehand](running-agents.md#freehand-bridge) holds the key only in `nushid freehand-acp` and `freehand acp` memory and the MCP worker pipe. [OpenCode](running-agents.md#opencodes-process) uses memory only. Neither writes it to its files.
- **Not covered:** The harness controls writes. Freehand, OpenCode and Deshi can move issues and post comments others can read without asking or showing you the comment first.
- **See:** [ADR 0043](../adr/0043-an-mcp-server-of-nushis-own-for-a-chats-tools.md), [ADR 0068](../adr/0068-an-agent-opens-a-preview.md)'s amendment of 2026-12-08

### The Jira cache

- **Writes:** The daemon stores the last lists and issues, including issue text, in `cache/jira/<site>.json` (0600) inside a 0700 folder. Processes running as you can read it.
- **Limits:** Nushi never logs cache contents. Site removal or token replacement clears the cache. Late responses from the old token cannot populate another account's cache.
- **See:** [ADR 0042](../adr/0042-jira-cloud-through-our-own-client-tokens-in-the-keychain.md)

### Removing a Jira site

- **Writes:** Nushi forgets the site before attempting token removal. If the keyring is unavailable or you dismiss the prompt, the token can remain. Nushi logs the failure without the account and never rereads that item.
- **Sends:** `token_kept` names the remaining item. Settings › Jira tells you to remove it from the keychain.
- **See:** [ADR 0042](../adr/0042-jira-cloud-through-our-own-client-tokens-in-the-keychain.md)

## The keychain

### The keychain on the Mac

The login keychain labels pasted credentials "Nushi Jira token" and "Nushi GitHub token".

- **Runs:** Nushi invokes `/usr/bin/security` by absolute path, as gh does. The timeout is 10 s unless you select Allow, which gives you time to respond.
  - `security -i` receives save commands on stdin.
  - `security find-generic-password -s <service> -a <account> -w <keychain>` returns the token on stdout. The command line includes the account (email and site, or host).
- **Limits:** Tokens stay off command lines and out of files, logs and errors. Nushi escapes quotes and backslashes in names and refuses control characters.
  - Commands over 4,095 bytes could split into separate commands. Nushi rejects them. A save succeeds only after Nushi reads the token back.
- **Reads:** The Security framework locates the keychain and checks its lock state without prompting or reading tokens. Locked keychains require Allow for prompts and refuse saves.
  - If the keychain file is missing, Nushi skips the tool to avoid a prompt to create another keychain.
  - For older "Nushi Jira" and "Nushi GitHub" items, the framework reads into daemon memory. Only Allow permits a prompt.
  - Nushi removes the old item after reading back the new one. A daemon whose executable changed skips legacy prompts because approval would apply to another program.
- **Writes:** Failure logs include the call, OSStatus and macOS message. They omit accounts, tokens and tool output.
- **Not covered:** A keychain that locks at tool startup could still prompt. Programs running as you, including agents, can read unlocked tokens without prompting.

  ```
  security find-generic-password -s "Nushi Jira token" -w
  ```

- **See:** [ADR 0172](../adr/0172-the-macs-tokens-through-the-security-tool.md), [ADR 0042](../adr/0042-jira-cloud-through-our-own-client-tokens-in-the-keychain.md), [ADR 0045](../adr/0045-github-through-our-own-client-gh-login-first.md), `internal/keychain`

### The keychain on Linux

Nushi uses the freedesktop Secret Service, such as gnome-keyring or KeePassXC. It has no per-program access list.

- **Sends:** Tokens travel only to the keyring through your existing D-Bus session (`DBUS_SESSION_BUS_ADDRESS` or `$XDG_RUNTIME_DIR/bus`). The `plain` session sends unencrypted data over the socket.
- **Writes:** Nushi saves items in the default collection with Mac labels. Saving removes duplicates in other unlocked collections without prompting. Removal targets all copies.
- **Reads:** Nushi matches `service` and `account`, preferring the default collection over copies left after a move.
- **Limits:** Nushi never starts a bus. Missing D-Bus or Secret Service produces an error naming gnome-keyring and KeePassXC. Nushi never substitutes a file.
  - A locked collection refuses reads without Allow ("needs your OK"). Allow, saving and removal can trigger the keyring password prompt, which expires after 5 minutes.
  - Dismissing a save prompt returns "your keyring is locked". Dismissing a removal prompt removes the site or host but leaves the token. Settings names the item to remove.
- **Writes:** Failure logs include method and D-Bus message without account or token.
- **Not covered:** Any process running as you can read unlocked items.

  ```
  secret-tool lookup service "Nushi Jira" account …
  ```

- **See:** [ADR 0101](../adr/0101-the-daemon-runs-on-linux.md), `internal/keychain`

### The keychain on Windows

Credential Manager stores Jira and GitHub tokens as generic credentials. Windows protects them through your logon with DPAPI.

- **Writes:** Names use `<service>:<account>` (for example `Nushi GitHub:github.com`). The comment uses the Mac label. `CRED_PERSIST_LOCAL_MACHINE` keeps credentials local without roaming.
  - The daemon uses advapi32's `CredWriteW`, `CredReadW` and `CredDeleteW` in memory without files or command lines.
  - Failure logs contain the call and Windows error code without account or token.
- **Limits:** No prompt appears, so Allow has no effect. A service or network logon without a credential store produces an error. Nushi never substitutes a file.
- **Not covered:** Windows has no per-program access list. `cmdkey /list` lists names. Any process running as you can read these credentials.
- **See:** [ADR 0162](../adr/0162-the-daemons-small-capabilities-on-windows.md), `internal/keychain`
