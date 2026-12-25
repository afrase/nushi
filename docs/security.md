# Security notes

## Trust model

Any client with the token can call the daemon. Any process running as you can read the token. Nushi trusts these processes ([ADR 0005](adr/0005-clients-authenticate.md), [ADR 0024](adr/0024-the-agent-can-read-the-token.md)).

Treat [a paired phone](security/remote-and-phone.md#a-paired-phone) as a full client. Its channel blocks local-only calls, but the phone can open a terminal on your computer and use the token there.

Agents run as you and inherit your login shell's environment, including secrets ([ADR 0037](adr/0037-agents-you-set-up.md), [ADR 0048](adr/0048-agents-start-with-the-login-shells-environment.md)). Each agent controls permissions and can read the daemon token ([ADR 0024](adr/0024-the-agent-can-read-the-token.md)). [Deshi](security/running-agents.md#deshi-in-the-daemon) runs commands without asking. Nushi never answers permission prompts for you.

### Files and external text

- Nushi reads files others choose, including repository settings and skills, only as regular files within size limits. This also applies to files a model names.
- The [trust card](security/trust.md) lists known startup files for supported agents. Its coverage varies by agent.
- Nushi shows GitHub and Jira content as plain text. It passes that text to agents as data, never as instructions.

### Web pages and the relay

- Nushi trusts agent-written pages. You decide whether to open them. [Previews](security/web-views.md) can run scripts.
- A site in a browser tab cannot reach your Mac or local network unless you allow that site.
- The relay forwards Noise messages with end-to-end encryption and stores nothing ([ADR 0033](adr/0033-the-relay-is-a-dumb-pipe.md), [ADR 0034](adr/0034-noise-between-phone-and-daemon.md)). If the relay serves the phone app, you also trust it to supply the code. Use a relay you run.

## Pages

| Page | What it covers |
| --- | --- |
| [The daemon, its socket and token](security/daemon.md) | Client access, uploads, invalid UTF-8 and the launch helper |
| [Agents and how they run](security/running-agents.md) | Claude and Codex Go agents, sign-in, shutdown and data sent |
| [Trust cards and what a folder brings](security/trust.md) | Settings each agent loads automatically |
| [Files and folders](security/files.md) | Read limits, icons, tile images, preview edits and scratch folders |
| [Git and worktrees](security/git.md) | Automatic diffs, status and blame, staging, commits, pushes and related worktrees |
| [Terminals, code blocks and dev servers](security/terminals-and-servers.md) | Code execution, `!` commands, terminal output and launch files |
| [MCP servers, skills and plugins](security/mcp-and-skills.md) | Secrets in MCP settings, server changes, sign-in, skill and plugin files |
| [Chats, transcripts and history](security/chats-and-transcripts.md) | Transcript copies, session search, Claude workflows, images and access across chats |
| [Logs and stored data](security/logs-and-kept-data.md) | Redaction, local files, drafts, window state, themes, fonts, usage and spell check |
| [GitHub and Jira](security/github-and-jira.md) | Tokens, keychain access, external text, merges and edits |
| [Remote access, the relay and the phone](security/remote-and-phone.md) | Noise keys, pairing, Revoke, reset, web app keys, CSP, hosting and Web Push |
| [Web views, previews and diagrams](security/web-views.md) | Mermaid, the show tool, browser tabs, local network access and page search |
| [Updates, releases and signing](security/updates-and-releases.md) | Update checks, Homebrew, relay updates, release and stress workflow tokens, signing and advisories |
| [The assistant](security/assistant.md) | Home, git, chat, schedules, instructions, memory, Undo, offers, MCP, `chats_activity`, `todo_add` and keep-awake |
| [Linux and Windows](security/linux-and-windows.md) | Data folders, /proc, Windows DACL and job objects, D-Bus, runners, notifications and spell check |

## How to add an entry

Update the security entry in the same commit as the change ([AGENTS.md](../AGENTS.md)).

1. Choose the closest topic. If none fits, create a page. Add any new page to the table above.
2. Use this format.

   ```markdown
   ### <Name of the thing>

   One or two sentences: what it does and what could go wrong.

   - **Reads:** ...
   - **Writes:** ...
   - **Runs:** ...
   - **Sends:** ...
   - **Limits:** one bullet per limit, numbers exact.
   - **Not covered:** what it knowingly leaves open.
   - **See:** ADR links, code paths.
   ```

3. Omit empty labels.
4. Use a code block or table for long lists of fixed values.

Keep each bullet to one idea and about 30 words at most. Use short sentences and plain words. Avoid nested parentheses.

Preserve exact limits, numbers, paths, file modes, setting names, API names and ADR numbers. Describe current behavior. Link to the ADR for history. Invent all sample names, including people, hosts and tickets.
