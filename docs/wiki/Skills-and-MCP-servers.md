# Skills and MCP servers

A **skill** is a short set of instructions an agent picks up when a task needs it, like "how we write release notes". An **MCP server** is a small program that gives an agent extra tools, like reading a database. Nushi lists the ones your agents already have, so you can check them, switch them off and tidy them up in one place.

## Open them

- Click **Settings** at the bottom of the sidebar (or press ⌘,, or Ctrl+, on Linux), then **Skills** or **MCP servers**.
- From a chat, open its **⋯** menu and pick **Skills…** or **MCP servers…**. The page opens on that chat's folder. **MCP servers…** shows only for Claude, Codex, Ante, PiG and Freehand chats.

## See an agent's skills

1. Go to **Settings › Skills**.
2. Click the agent's tab under the title. The tabs show the agents installed on this Mac. The page starts on the chat's agent, or with no chat on the agent a new chat would use. When the tabs don't all fit, the last ones are under **More**.
3. Click the folder bar under the tabs to pick the folder.
4. Skills are grouped: **Yours** (every folder), **This project**, **Shared**, and the agent's own. Claude also shows **Built in**, a group for each plugin, and **Plugins**. The line under each group says which folders the agent reads them from here, as its own settings and folder have it.

Each skill shows its description and roughly how many tokens it adds to every chat. Type in the search box to filter the list.

## Switch a skill off

Flip the switch on its row. The words next to it say where the change is saved, such as **everywhere** or **in this project**. Running chats pick up the change when they restart.

A plugin's skill says **with its plugin**. Switch the plugin off under **Plugins** instead. A plugin you installed for yourself also has **⋯ › Uninstall…**.

## Open or delete a skill

Click **⋯** at the end of a skill's row:

- **Open SKILL.md** opens the skill's file in your text editor.
- **Show in Finder** (**Show in Folder** on Linux) shows where it is.
- **Delete…** moves it to the Trash. For a shared skill, the dialog says which agents lose it. It isn't offered for skills that came with the agent or a plugin.

## Share a skill with Claude

The **Shared** group holds skills that several agents read. Each row lists the agents that load it. Claude doesn't read this group yet, so with Claude picked its rows say **Not read by Claude**. To give a skill to Claude too, pick **⋯ › Link for Claude…**, then **Link**. Nushi adds a link where Claude looks; the skill stays where it is. When the link can't be made (something is already at `~/.claude/skills/<name>`, often a broken link), **Link for Claude…** is greyed out: point at it, or at **Not read by Claude**, to see why.

## Write a new skill

Click **New skill…**. Nushi opens a new chat with the picked agent and puts a request to write a skill in the message box. Read it, change it if you like, and send it. For Claude you first pick **In .agents/skills** (shared with the other agents) or **In .claude/skills** (Claude only).

## See MCP servers

1. Go to **Settings › MCP servers**.
2. Click the folder bar under the title to pick the folder.
3. Claude's servers are grouped by where they're saved: **User** (yours, every folder), **Project** (the repository's, shared with everyone on it), **Local** (yours, this project only), **Plugins** and **claude.ai**. Codex's, Ante's, PiG's and Freehand's servers have their own lists. Only agents installed on this Mac are shown: after you uninstall one, its servers no longer show here, even if its settings folder is still there. PiG's are **User** (yours) and **Project** (this folder's `.pig/mcp.json`). Nushi writes PiG's files only when you change something here. Codex's are **User** (your `config.toml`) and **Project** (the project's `.codex/config.toml`). Ante's are **User** (your `settings.json`) and, from Ante 0.4.1, **Project** (the nearest `.ante/settings.json`, and the nearest `.mcp.json`, which Claude reads too).

Each agent's servers sit under its own header: its icon, its name and how many servers it has. Click the header to fold that agent's servers away, and again to show them. The header stays where it is, even at the bottom of the page. Nushi remembers which agents you folded. A folded agent still shows a problem in its header, such as **1 failed**, **2 need login**, **1 waiting for approval**, **Folder not trusted** or **Couldn’t check**. In a narrow window the last ones share one pill, such as **2 more**: hover over it to see them.

Each server shows its state, such as **Connected**, **Failed to connect**, **Needs login** or **Off**. **Check again** checks them all. In a folder that brings code Claude would run and nobody trusted yet, Claude's servers show **Not checked**: checking runs Claude there, so start a chat in the folder and choose **Start anyway** first. Where Nushi asks about the folder on every start (it can't read or vouch for its settings), the servers stay unchecked. For **Needs login**, click **Log in** and finish in your browser.

Codex's **Project** servers show **Not checked**: Codex checks a project's servers only as a chat starts there. A server from another of Codex's settings files, such as a profile's, shows under **Other**.

A PiG **Project** server says **Folder not trusted** until you trust the folder in PiG: run `pig` in that folder in a terminal and trust it when it asks, or type `/trust` there. Then click **Check again**.

## Add, edit or remove a server

1. Click **Add server**, then pick the agent: **For Claude…**, **For Codex…**, **For Ante…**, **For PiG…** or **For Freehand…**.
2. Enter a **Name**. Pick a **Scope**: **User**, **Project** or **Local** for Claude, **User** or **Project** for PiG, Codex and Ante. Freehand takes **User** only. A project's file is usually committed, so keep tokens out of it: the form says so under the environment variables and headers. A Codex name can also have `:`, `@`, `/` and `.`.
3. Pick a **Transport**. For **stdio**, enter the **Command** and the **Arguments, one per line**. For **HTTP** or **SSE**, enter the **URL** and any **Headers**. Only Claude offers SSE; for the others the form says so beside **Transport**. Ante sends headers only from version 0.2.15 on: on an older Ante, run `ante update` first. For Freehand, Nushi changes only the servers in Freehand's `config.json`, the way Freehand's own `freehand mcp add` does. For Codex, Nushi has Codex's own config writer make the change, and keeps the comments in the file, except those directly above a server you remove, and at times above one you edit; a server can't be named `nushi`. A Codex **Project** server goes in the `.codex/config.toml` at the root of the repository.
4. Click **Add**.

Have a config to paste? Click **Edit as JSON**. To change a server later, use **⋯ › Edit…** or **⋯ › Remove…** on its row. Codex keys the form doesn't show, such as `bearer_token_env_var`, `env_vars` or `startup_timeout_sec`, stay as they are and can be changed with **Edit as JSON**. If Codex refuses a change, the form says why in Codex's words and nothing is saved. Secret values show as ••••: they stay as they are if you change nothing else, else type them again. A server whose OAuth settings hide something says so under its URL: change it with **Edit as JSON**, where those settings are.

## Turn a server off

Claude's User, Project and Local servers have a switch marked **in this project**. A new Claude Project server says **Waiting for approval** and shows **Approve** and **Reject** until you pick one.

PiG's switches write PiG's own files, and only when you flip one. On one of your servers it's marked **in every folder**: it turns the server on or off in your own `mcp.json`, for every folder, for you only. On a Project server it's marked **in this project**: it changes the folder's `.pig/mcp.json`, which everyone on the repository shares. Hover over a switch to see the file. Where the folder's own `.pig/mcp.json` sets one of yours, its switch is greyed out and the row says so: change that file instead.

Codex's switch on one of your servers is marked **in every folder**: it sets `enabled` in your `config.toml`. On a **Project** server it's marked **in this project** and sets `enabled` in the project's `.codex/config.toml`, for everyone on it. A server under **Other** says **Off only where it’s set**: hover over it to see the file.

Plugin servers go on and off with their plugin, under **Settings › Skills › Plugins**. Plugin servers and claude.ai connectors say **Off only with /mcp in a terminal**: Nushi can't switch them one by one. Ante and Freehand have no off switch, so remove the server instead.

A running chat keeps its servers until it restarts. After a change, the chat's **MCP** widget in the details panel says **Applies when the chat restarts**. Click **Reload** there to restart the chat now.

## Which agents this covers

| | Skills | MCP servers |
|---|---|---|
| Claude | Yes | Yes |
| Ante | Yes | Yes |
| PiG | Yes | Yes |
| Freehand | Yes | Yes (yours only) |
| Codex | Yes | Yes |
| OpenCode, Pi, oh-my-pi | Yes | Not listed: change them with the agent itself |
| Antigravity | Yes, with no switches | Not listed: change them with `agy mcp` |
| Deshi | No | No |

## Good to know

- Changed something in a terminal? Click **Refresh** on Skills or **Check again** on MCP servers.
- A greyed-out switch is set in another file. Hover over it to see which one.
- A server with a URL has **⋯ › Log out**, which forgets its sign-in. Ante needs 0.2.15 or later for it; an older one says to update. Freehand has no sign-in, so its servers have no Log out. Codex keeps its sign-ins in the Keychain. A Codex **Project** server signs in only in a folder you've trusted in Codex; an Ante **Project** server, with `ante auth login` in a terminal in its folder.
- Freehand calls MCP tools from its bash tool without asking first.
- Claude, Codex, Freehand and OpenCode chats also get a few tools from Nushi itself, such as opening a file in the Files pane. They don't show in these lists.
- To see which agents Nushi found, open **Settings › Agents**. [Getting started](Getting-started) walks through it.
