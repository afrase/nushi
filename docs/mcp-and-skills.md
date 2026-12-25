# MCP servers and skills

## MCP servers

Settings › MCP servers (also a chat's ⋯ › MCP servers…, or the palette) lists the servers Claude, Codex, Ante, PiG and Freehand use in a folder, by scope, each with its state. Only agents installed on this machine have a part (ADR [0037](adr/0037-agents-you-set-up.md)'s note of 2026-12-09): one whose CLI isn't found has none, though its config stays, and a chat of it says so in its MCP widget, its ⋯ without MCP servers…. The page asks who is installed as it opens, and on Check again, before it checks: no check runs for an agent removed while the app ran. As it opens, the daemon answers from what each CLI said last, asking again only one whose program changed since, so the page doesn't wait for them (API 185); Check again asks them all.

Each agent's servers are under a header of its own: its mark, its name and a summary at the end ("2 servers", "None", or nothing while the first check runs), with each problem in a pill of its state's colour, what failed first ("Couldn’t check", "1 failed", "2 need login", "1 waiting for approval", "Folder not trusted"). Where they don't all fit, the count goes first, then the last pills into one saying how many more ("2 more"), which names them on hover. A click on the header folds that agent's groups away, the header staying under the pointer (at the page's end the room left stays, blank, until you scroll up); the app remembers which agents are folded (`mcpFolded` in `app.json`), and the summary stays the same folded, so a failure still shows. With only one agent on the page its header stays but doesn't fold.

**Switches.** Claude's user, project and local servers each have a switch, "in this project" (PiG's are below; Ante and Freehand have none):

- A **project** server's switch approves or rejects its `.mcp.json` entry, in the project's `.claude/settings.local.json`.
- A **user or local** server is turned off as `/mcp` does it in a terminal, by Claude itself, so the terminal sees it too ([ADR 0050](adr/0050-mcp-servers-off-through-claudes-own-toggle.md)).
- A **plugin's** server or a **claude.ai connector** says "Off only with /mcp in a terminal". Or turn its plugin off in Skills.

A server that's off stays listed, dimmed. A running chat keeps its servers until it restarts: the details panel's MCP widget says "Applies when the chat restarts", with Reload.

**Ante's servers** are listed under Ante (Add server ▾ › For Ante…) ([ADR 0058](adr/0058-antes-mcp-servers-in-its-settings.md)):

- **User**: yours, in `~/.ante/settings.json` (or `$ANTE_HOME`), which Nushi changes under Ante's own lock. **Project** (Ante 0.4.1 and later): the nearest `.ante/settings.json`'s servers and the nearest `.mcp.json`'s (Claude's too); a project's server replaces one of yours of the same name, and Ante loads them without asking. An added one goes in the nearest `.ante/settings.json`, made in the folder when there is none; an edit or a removal goes in the file that has the server, the rest of the file as it was. A project's servers say "Not checked", and their sign-in is left to `ante auth login` in a terminal in that folder.
- stdio or HTTP; Ante doesn't speak SSE. An HTTP server's headers are sent from Ante 0.2.15 on; 0.2.14 saves them but doesn't send them.
- No switch, since Ante has no off: remove one instead.
- A server that asks for a sign-in (HTTP 401) shows "Needs login" with **Log in**, which runs Ante's own command and waits for the browser. Ante keeps the token. **⋯ › Log out** forgets it. Both take Ante 0.2.15 or later; on an older one the row stays "Failed to connect" and Log out fails, saying to update Ante.
- A change applies to new Ante sessions, or a running chat's Reload.

**PiG's servers** are listed under PiG (Add server ▾ › For PiG…), as PiG keeps them ([facts](facts/pig.md)):

- **User**: yours, in `mcp.json` in PiG's agent folder (`~/.pig/agent`, or `$PIG_CODING_AGENT_DIR`). **Project**: the folder's own `.pig/mcp.json` (that folder's only, not a parent's), which, once loaded, wins over one of yours of the same name. Nushi writes each file itself, a server at a time, keeping the keys it doesn't show (`exposure`, `timeout`, `oauth`…).
- PiG loads a project's servers only once you've trusted the folder in PiG (its prompt when `pig` starts there in a terminal, or `/trust`); until then each says "Folder not trusted" and has no switch, and one line under the Project group says how to trust it (there before the folder has a server too, and the add form says it as well). Nushi asks PiG's `trust.json`, so these follow PiG's own answer. Nushi can't trust a folder for PiG.
- stdio or HTTP; PiG doesn't speak SSE.
- The switch is PiG's own `enabled`, written in the file that has the server, and only when you flip it: on one of yours, "in every folder", in your own `mcp.json` (for you only, no trust needed); on a project server, "in this project", in the folder's `.pig/mcp.json`, which everyone on the repository shares. Nushi writes no override entries; where a trusted folder's file overrides one of yours, that row shows what holds there, its switch greyed out in its place with no words beside it, and a line under the row says why ("Set by this folder's .pig/mcp.json").
- **Check again** runs `pig mcp list --json` in the folder, which starts every server. **Log in** and **⋯ › Log out** run `pig mcp login` and `pig mcp logout`; PiG keeps the token.
- A change applies to new PiG sessions, or a running chat's Reload.

**Freehand's servers** are listed under Freehand (Add server ▾ › For Freehand…) ([ADR 0163](adr/0163-freehands-mcp-servers-in-its-config.md), [facts](facts/freehand.md)):

- Yours only, since Freehand reads no project's. They're kept in `~/.freehand/config.json` (or `$FREEHAND_HOME`). Add, Edit and Remove change only its `mcp_servers`, as `freehand mcp add` and `freehand mcp remove` do: under Freehand's own lock, the rest of the file as it was, in Freehand's format. Nushi doesn't run Freehand's add, which would put a server's tokens on its command line.
- stdio or HTTP; Freehand doesn't speak SSE. A key the form doesn't show (`"persistent": true`, a `cwd` added by hand) stays through an edit; change it in Edit as JSON.
- No switch, since Freehand has no off: remove one instead. No sign-in: an HTTP server takes static headers, and `${NAME}` in an env or header value is filled in from the environment at each call, by Freehand.
- **Check again** runs `freehand mcp tools <name> --json` for each server, which starts it or posts to its URL and stops it again. A persistent server shows "Not checked", with the reason under its row: a check would leave Freehand's background process running.
- Freehand calls MCP tools from its `bash` tool, without asking first.
- A change applies to new Freehand sessions, or a running chat's Reload.

**Codex's servers** are listed under Codex (Add server ▾ › For Codex…) ([ADR 0171](adr/0171-codexs-mcp-servers-through-its-own-writer.md), [facts](facts/codex.md)):

- **User**: yours, `[mcp_servers.<name>]` in `~/.codex/config.toml` (or `$CODEX_HOME`). **Project**: a project's `.codex/config.toml` files, from the project's root (its `.git`) down to the folder, which Nushi's Codex chats always load and Codex in a terminal once the folder is trusted there; one is merged with one of yours of the same name key by key, its keys winning. Other layers Codex reads (a profile's, the system's, a managed one) show under Other.
- Add, Edit, Remove and the switch go through Codex's own config writer: Nushi runs it on a copy of the file, Codex reads the result back, and only a result that is the file with exactly that change replaces it, and only if the file is still as it was read. Order, keys Nushi doesn't know and the comments elsewhere in the file stay. Removing a server drops all the comments directly above its table, a commented-out server and the file's header included. An edit Codex's writer would save broken is saved as a remove and an add, which drops them too and moves that server to the end; if that fails too, nothing is saved and the page says to change the file by hand.
- A project's server is added to the project root's `.codex/config.toml` (made, with its folder, when missing); any other change goes in the file that has the server. A project's file is usually committed: the form says to keep tokens out of it, in your environment, named by `env_vars` or `bearer_token_env_var`. A project file holding keys Codex takes only from a project (a legacy `profile`, say) can't be changed this way, and the page says so in Codex's words.
- stdio or HTTP; Codex doesn't speak SSE. Keys the form doesn't show (`bearer_token_env_var`, `env_vars`, `cwd`, timeouts, tool lists, `oauth`) stay through an edit; change them in Edit as JSON. A server can't be named `nushi`: Codex would merge it into Nushi's own tools server.
- The switch is Codex's own `enabled`, in the file that has the server: on one of yours "in every folder", on a project's "in this project", for everyone on it. On takes the key out, or writes `enabled = true` where your file turns it off.
- **Check again** has Codex start your servers as a new session would, in an empty folder. A project's servers say "Not checked": Codex starts them only in a chat in that folder. **Log in** and **⋯ › Log out** run `codex mcp login` and `codex mcp logout`; Codex keeps the token (the Keychain, or `.credentials.json` in its folder). A project's server with a URL has both in its ⋯, run in the folder; in a folder Codex in a terminal doesn't trust they are greyed out, saying so, since Codex finds a project's server only where you trust the folder.
- A change applies to new Codex sessions, or a running chat's Reload.

**The other agents' servers** aren't listed: change them with the agent itself (`agy mcp` for Antigravity).

**Nushi's own tools** (`show`, the previews, a Jira issue's, and as a beta `chats_list` and `chat_read`, which read your other chats, and `chat_send` and `chat_new`, which message them or start one, and `chat_rename`, which sets a chat's title; while the assistant is on, `chats_activity`, what each chat did between two times, and `todo_add`, which puts one item on your To do list, for every chat but the assistant's own) come through an MCP server Nushi hands the agent with each session. Claude, Codex, Freehand, OpenCode and Deshi chats get them. Freehand calls them from its `bash` tool (`freehand mcp call nushi show …`) and asks nothing, as for every command: the call shows as that command, and a page it shows opens unasked ([ADR 0068](adr/0068-an-agent-opens-a-preview.md)). OpenCode calls them from a script in one tool call (`execute`), asking nothing and showing each call only at the end. Ante, oh-my-pi, Pi and PiG take no servers from a client. Deshi runs in Nushi itself, so it calls them there, with no server and unasked. It has one more, `ask`, which puts a question to you on a question card. Antigravity gets none: how agy takes a client's servers hasn't been seen.

## Skills

Settings › Skills (or ⋯ › Skills…, which opens that chat's agent) lists an agent's skills for a folder. Pick the agent beside the title; Claude comes first ([ADR 0051](adr/0051-the-skills-manager.md), [ADR 0052](adr/0052-skills-for-every-agent-and-the-shared-folder.md)).

**Groups:** yours, the project's (where that agent reads them), **Shared**, the agent's own, and for Claude each plugin's and its built-in ones together.

**Each skill** shows its description, about what it costs every chat's context, and a switch that says how it acts:

| Agent | The switch says |
|---|---|
| Claude | "everywhere" or "in this project" (Claude's `skillOverrides`) |
| Codex | "in config.toml" |
| Pi | "in your settings" or "in .pi/settings.json" |
| PiG | "in your settings" or "in .pig/settings.json" |
| Ante, oh-my-pi | "by name, everywhere" |
| OpenCode | "in your OpenCode config" (a `skill.use` deny in your `opencode.json`, by name, everywhere) |
| Freehand | no switch (Freehand has no setting to turn a skill off) |
| Antigravity | No switch: agy has none for one skill, only exclude patterns in a `skills.json` |

OpenCode reads some policies before your config's, and the earliest decides: those in the system's config folder, in an MDM profile, or in a config your sign-in delivers (your organization's). An allow there keeps a skill loading though Nushi shows it as off.

**Shared** is `.agents/skills` (the project's, as the agents walk it) and `~/.agents/skills`, which Codex, Pi, PiG, oh-my-pi, Ante and OpenCode read; Antigravity reads the project's (Freehand reads the project's `.agents/skills` in the repository root and the chat's folder once trusted, not `~/.agents/skills`).

- Each shared skill says which agents load it ("Off for Codex", "PiG loads it once the folder is trusted"); its switch is the picked agent's.
- Claude doesn't read `.agents/skills` yet. A shared skill's ⋯ › Link for Claude… makes `.claude/skills/<name>`, a relative link to it, so Claude loads it too. Where the link can't be made (`.claude/skills` has that name already, a broken link included, or the skill isn't a folder right in the shared folder: OpenCode's one-file skills and groups) it shows greyed out with the reason as its tooltip, which Not read by Claude shows too; Delete… refused shows the same way.

**Other actions:**

- Search filters skills and plugins.
- Skills are read from files, so they show at once. Claude's plugins, which only `claude` can list, follow: the page says "Reading plugins…" until then.
- A skill's ⋯ opens its `SKILL.md` as text, shows it in Finder, or deletes it: its folder, or the link in its place, goes to the Trash, naming every agent that loses it.
- OpenCode also reads a skill that is one file, `<name>.md` right in a skills folder, and skills in a folder inside one (a group). A `SKILL.md` right in a skills folder makes that whole folder one skill, named for it (`skills`), and counts as a one-file skill. A one-file skill's ⋯ opens that file and has no Delete or Link; a skill in a group has no Delete in OpenCode's own folders (a shared one has) and no Link. The daemon says which skills these are, by the checks that would refuse the Delete or the Link, so a skill folder that happens to be named `x.md` is still a folder. A group that is a link, inside a project's skills folder, isn't listed, though OpenCode loads its skills.
- **Plugins** lists what each brings (skills, commands, agents, MCP servers), turns it on or off, or uninstalls one installed for you.
- **New skill…** opens a chat with the picked agent in the folder, with a request in the box to write one in `.agents/skills`. For Claude, it asks first: `.claude/skills`, or `.agents/skills` and a link.

What you change in a terminal shows when the section opens, or on Refresh.
