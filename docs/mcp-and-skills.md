# MCP servers and skills

## MCP servers

Open **Settings › MCP servers**. You can also use the command palette or choose **⋯ › MCP servers…** in a chat. Nushi groups the folder's servers by agent and scope.

Only installed agents appear ([ADR 0037](adr/0037-agents-you-set-up.md)). Removing a CLI leaves its configuration intact. The chat's MCP widget reports the missing agent and the menu no longer offers **MCP servers…**.

**Check again** checks all CLIs for changes before testing servers. Opening the page uses cached CLI results unless a program changed. **A server check can start programs or contact remote servers.** See [what Nushi runs and writes](security/mcp-and-skills.md).

Click an agent's heading to collapse its groups. Nushi remembers your choice and keeps problems visible. Hover over a count such as "2 more" for hidden details. With only one agent, the heading stays open.

Changes apply to new sessions. To update an existing chat, choose **Reload** in its MCP widget when you see "Applies when the chat restarts". Deshi chats need no reload and pick up a change with the next message.

### Choose an agent and scope

Use **Add server ▾** to choose an agent. Ante, PiG, Freehand, Codex and Deshi support stdio and HTTP, without SSE. For agents outside this table, use the agent's own tools, such as `agy mcp` for Antigravity.

| Agent | User settings | Project settings | Switch |
| --- | --- | --- | --- |
| [Claude](#claude) | Claude's own configuration | `.mcp.json` | Per project |
| [Codex](#codex) | `~/.codex/config.toml` or `$CODEX_HOME` | `.codex/config.toml` | User or project |
| [Ante](#ante) | `~/.ante/settings.json` or `$ANTE_HOME` | Nearest `.ante/settings.json` and `.mcp.json` from Ante 0.4.1 | Remove the server to disable it |
| [PiG](#pig) | `mcp.json` in `~/.pig/agent` or `$PIG_CODING_AGENT_DIR` | Current folder's `.pig/mcp.json` only | User or project |
| [Freehand](#freehand) | `~/.freehand/config.json` or `$FREEHAND_HOME` | None | Remove the server to disable it |
| [Deshi](#deshi) | `~/.deshi/mcp.json` or `$DESHI_HOME` | Nearest `.mcp.json` | User or project |

For Codex and PiG, a user switch applies "in every folder" for you. A project switch applies "in this project" for everyone sharing the file. Both write the agent's `enabled` setting in the file that defines the server. Deshi's user switch works the same way. Its project switch is yours alone: it covers all worktrees of the repository and leaves `.mcp.json` unchanged.

### Claude

Claude's switches apply "in this project". Disabled servers stay visible but dimmed.

- **Project**. The switch approves or rejects the server in `.claude/settings.local.json`.
- **User or local**. Claude makes the same change as `/mcp` in a terminal ([ADR 0050](adr/0050-mcp-servers-off-through-claudes-own-toggle.md)).
- **Plugin or claude.ai connector**. The row says "Off only with /mcp in a terminal". You can also disable a plugin in **Skills**.

### Codex

**Keep tokens out of project files.** These files usually go into version control. Reference environment variables with `env_vars` or `bearer_token_env_var`. Reserve the name `nushi` for Nushi's own tools server.

Codex merges each `[mcp_servers.<name>]` entry by key. Project values override user values. Nushi's Codex chats load project files from the repository root (`.git`) down to the chat folder. Terminal Codex requires trust first. Profiles, system settings and managed layers appear under **Other**.

New project servers go into the root configuration. Later edits go to the defining file. Enabling a server clears its disabled setting or writes `enabled = true` to override a user setting.

**Before editing**, check comments directly above the server table. Removing the server also removes those comments, including file headers and commented server entries. If Codex can't edit the entry safely in place, Nushi tries removing and adding it again. That drops the same comments and moves the entry to the end.

Nushi checks Codex's edits on a copy before replacing an unchanged original. If validation fails, edit the file manually. Some legacy project keys such as `profile` can prevent edits. **Edit as JSON** exposes extra fields such as `cwd`, timeouts, tool lists and `oauth`. See [ADR 0171](adr/0171-codexs-mcp-servers-through-its-own-writer.md) and [Codex facts](facts/codex.md).

**Check again** starts user servers in an empty folder. Project servers show "Not checked". Codex starts them only in a chat in that folder.

**Log in** and **⋯ › Log out** run `codex mcp login` and `codex mcp logout`. Codex stores credentials in the keychain or `.credentials.json`. For project URLs, both actions appear under **⋯** and require terminal Codex to trust the folder.

### Ante

**Ante loads project servers without asking.** A project entry replaces a user entry with the same name. Claude also reads `.mcp.json`.

Nushi adds project servers to the nearest `.ante/settings.json` or creates one in the current folder. Edits and removals affect only the defining file. Nushi uses Ante's lock for user settings ([ADR 0058](adr/0058-antes-mcp-servers-in-its-settings.md)).

- **User servers**. An HTTP 401 response shows "Needs login". Choose **Log in** to open Ante's browser login. Ante keeps the token until you choose **⋯ › Log out**.
- **Project servers**. These show "Not checked". Run `ante auth login` in a terminal in the project folder.

HTTP headers and login controls require Ante 0.2.15 or later. Version 0.2.14 saves headers without sending them, shows "Failed to connect" for login requests and can't log out.

### PiG

For "Folder not trusted", start `pig` in the folder. Accept PiG's trust prompt or run `/trust`. Nushi reads `trust.json` and can't grant trust for you. Project switches appear only after trust.

A trusted project's server overrides a user server with the same name. The user switch becomes unavailable with "Set by this folder's .pig/mcp.json". Nushi writes no overrides. Edits preserve hidden keys such as `exposure`, `timeout` and `oauth`.

**Check again** runs `pig mcp list --json` in the folder, which starts every server. **Log in** and **⋯ › Log out** run `pig mcp login` and `pig mcp logout`. PiG stores the token. See [PiG facts](facts/pig.md).

### Freehand

Freehand uses static HTTP headers and offers no login flow. It expands `${NAME}` in environment and header values on each call.

Nushi edits only `mcp_servers` under Freehand's lock. It avoids `freehand mcp add` so tokens stay off the command line. Removals follow `freehand mcp remove`. **Edit as JSON** lets you change hidden fields such as `"persistent": true` and `cwd`. Ordinary edits preserve them.

**Check again** runs `freehand mcp tools <name> --json` per server. It starts and stops a local server or posts to a URL. Persistent servers show "Not checked" because a check would leave a background process running. See [ADR 0163](adr/0163-freehands-mcp-servers-in-its-config.md) and [Freehand facts](facts/freehand.md).

### Deshi

**Deshi calls MCP tools without asking.** The first message lists only server names, including `nushi`. Deshi can look up a short description of each tool on a server, then the full description and inputs for one tool. A lookup can start a server but doesn’t run the tool. Chats started before Deshi supported MCP servers can't use them. Start a new chat.

Deshi reads the nearest `.mcp.json` from the chat's folder up to the repository root. Outside a repository, it reads only the folder's own file. Claude and other tools read this file too, so additions, edits and removals affect them. If there is no file, Nushi creates one at the repository root. A project server replaces a user server with the same name.

For "Folder not trusted", start a new Deshi chat in the folder. Check the servers on the trust card, then choose **Start with them**. Deshi loads no project servers until then. This also covers the repository's worktrees with the same servers. **Start without them** starts the chat and leaves them out. If the file changes, the card asks again. Changes you make in Nushi keep the folder trusted. In the assistant's home, Deshi loads only your own servers.

**Keep tokens out of `.mcp.json`.** Write `${NAME}` to take a value from your environment, or `${NAME:-default}` to add a fallback. Both files accept this. **Edit as JSON** exposes extra fields such as `timeout` and `oauth`. `timeout` is in seconds in your own file and in milliseconds in `.mcp.json`. Reserve the name `nushi` for Nushi's own tools.

**Log in** opens the server's sign-in page in your browser. Deshi keeps the sign-in in the system key store until you choose **⋯ › Log out** or remove the server. A sign-in belongs to a name and an address, so both also sign out other projects that have the same server. A server with an `Authorization` header uses that header and offers no sign-in.

### Nushi's tools

Nushi supplies its own MCP server to Claude, Codex, Freehand and OpenCode sessions. Deshi gets the same tools inside the daemon, plus `ask` for [question cards](chats.md#answer-a-question) and, by default, `update_plan` for [live plans](agent-setup.md#let-deshi-show-live-plans). The tools for other chats are in beta.

| Task | Tools |
| --- | --- |
| Open a preview | [`show`](adr/0068-an-agent-opens-a-preview.md) |
| Read, comment on or move the linked issue | [Jira tools](jira.md#the-agents-tools) |
| Find and read other chats | `chats_list`, `chat_read` |
| List agents and their models | `agents_list` |
| [Change chats](chats.md#what-agents-can-change-across-chats) | `chat_rename`, `chats_archive`, `chats_delete`, `chats_update` |
| Message or start chats when you allow agents to message chats | `chat_send`, `chat_new` |
| With the assistant on | `chats_activity` for a time range. Outside the assistant's own chat, `todo_add` adds one to-do item. |

**Freehand, OpenCode and Deshi can use these tools without asking.** A preview can open immediately. Reading another chat can send its contents to the model provider. A chat deleted with `chats_delete` can't be restored.

Freehand calls tools through `bash`, for example `freehand mcp call nushi show …`. OpenCode runs a script through `execute` and shows individual calls only after it finishes.

## Skills

Open **Settings › Skills** and choose an agent beside the title. Claude appears first. **⋯ › Skills…** in a chat selects that chat's agent.

The page groups personal, project, shared and built-in skills separately. Search covers skills and plugins. Each skill shows its description and estimated context cost. Files appear immediately. "Reading plugins…" means Nushi is waiting for `claude` to list plugins. Reopen the section or click **Refresh** after terminal edits.

### What the switch changes

| Agent | Scope |
| --- | --- |
| Claude | "everywhere" or "in this project" through `skillOverrides` |
| Codex | "in config.toml" |
| Pi | "in your settings" or "in .pi/settings.json" |
| PiG | "in your settings" or "in .pig/settings.json" |
| Ante, oh-my-pi, Deshi | "by name, everywhere" |
| OpenCode | "in your OpenCode config" through a `skill.use` deny in `opencode.json`, by name across projects |
| Freehand | No switch |
| Antigravity | Only exclusion patterns in `skills.json` |

OpenCode uses the first matching policy. An earlier allow in system configuration, a management profile or your organization's login configuration can keep a disabled skill active.

### Shared skills

Codex, Pi, PiG, oh-my-pi, Ante, OpenCode and Deshi read both project `.agents/skills` and user `~/.agents/skills`. Antigravity reads project skills. Freehand reads project skills at the repository root and in the chat folder after you grant trust.

Each **Shared** row lists the agents that load the skill and shows the name and description that the selected agent has for it. The switch affects only the selected agent.

Claude needs a relative link. Choose **⋯ › Link for Claude…** to create `.claude/skills/<name>`. An existing name blocks the link, even if the existing link is broken. Only folders directly inside the shared folder qualify. Hover over the unavailable action or **Not read by Claude** for the reason.

### Skills in Deshi

**Deshi automatically lists project skills.** It checks shared folders in this order, nearest first.

1. `.agents/skills` in the chat's folder and each folder above it up to the repository root. Outside a repository, only the chat's folder counts.
2. `~/.agents/skills` for all chats.

If a worktree's root lacks `.agents/skills`, Deshi uses the main checkout's. Of two skills with one name, the first counts. The page says why Deshi can't use a skill, such as a broken file.

- **Load a skill yourself.** Start a message with `/name`, for example `/proof the rye page`. Quotes and review comments can come first. The chat shows **Load skill: proof** below your message. If the skill is off or broken, Nushi sends nothing to the model and says why.
- **Let the model choose.** The first message lists skill names, file locations and descriptions of up to 160 characters each. The model can read the file with Bash when useful. A very long list is shortened, your own skills first. The page marks skills that chats know only by name or not at all. `/name` still loads them.
- **Change a skill.** Open chats pick up changes with the next message, without a reload. A skill written during a turn joins the `/` menu when the turn ends. One added outside the chat works at once if you type its name.
- **Turn a skill off.** The switch covers every skill of that name in all folders. Deshi keeps it in `~/.deshi/skills.json` or `$DESHI_HOME`, and `deshi skills` shares it. Skill files stay unchanged.

`disable-model-invocation: true` in `SKILL.md` leaves a skill to you (**Only by /name**). `user-invocable: false` leaves it to the model (**Not by /name**).

Deshi skips agent-specific folders, plugins, single files and groups of skills. Existing files stay where they are. To use a skill from elsewhere, link its folder into `~/.agents/skills`.

Delete a skill that a worktree has from the main checkout there. If a project's skills folder is a link, delete its skills by hand.

### Create, inspect or delete a skill

- **New skill…** starts a chat in the folder with a draft request to write a skill in `.agents/skills`. For Claude, choose `.claude/skills` or a shared skill with a link.
- Open **⋯** to read `SKILL.md` or reveal it in Finder. **Delete…** names the agents that lose access and moves the folder or link to the Trash.
- **Plugins** lists each plugin's skills, commands, agents and MCP servers. You can enable or disable plugins and uninstall plugins installed for your account.

OpenCode also reads single files and groups of skills. These exceptions affect what you can change.

| Layout | Actions |
| --- | --- |
| `<name>.md` directly in a skills folder | Open the file. No Delete or Link. A directory named `x.md` still counts as a folder. |
| `SKILL.md` at the skills root | OpenCode treats the whole folder as one skill named `skills`. The single-file restrictions apply. |
| Skills inside a group | No Link. Delete works only in shared folders. Nushi omits linked groups in project skills folders even when OpenCode loads them. |

See [ADR 0051](adr/0051-the-skills-manager.md) and [ADR 0052](adr/0052-skills-for-every-agent-and-the-shared-folder.md) for the design of the skills manager.
