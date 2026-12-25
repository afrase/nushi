# Agents

Nushi runs ten coding agents. Nine speak the [Agent Client Protocol](https://agentclientprotocol.com): Claude, Codex, Ante, oh-my-pi, OpenCode, Pi, PiG, Freehand and Antigravity. Each is your own CLI, with its own login, settings and history: Nushi offers the ones you have installed, and never brings a copy of one ([ADR 0037](adr/0037-agents-you-set-up.md)). The tenth, Deshi, is built into Nushi ([ADR 0173](adr/0173-an-agent-in-the-daemons-own-process.md)).

## Finding them

Settings › Agents shows each agent as Nushi finds it on your login shell's `PATH`: its version and path, or "Not installed". Finding them asks each CLI its version (and Claude whether it's signed in, Freehand whether it has `freehand acp`), run as you with nothing denied, as a chat runs it, for 10 s at most ([ADR 0037](adr/0037-agents-you-set-up.md)'s note of 2026-11-08). Nushi changes nothing itself; a CLI may write what it writes whenever it starts.

## Their environment

Agents start with your login shell's environment, as a new terminal has it, however the daemon was started ([ADR 0048](adr/0048-agents-start-with-the-login-shells-environment.md)).

- The daemon runs your shell (fish, zsh, bash…) as a login, interactive shell and reads what it exports, fish's universal variables included. The daemon takes it as its own too, so what it runs itself (`claude mcp`, `gh`) finds the same programs and folders as the agents. Agents' own folders (`CLAUDE_CONFIG_DIR`, `CODEX_HOME`, `ANTE_HOME`, `OPENCODE_CONFIG_DIR`, `PI_CODING_AGENT_DIR`, `FREEHAND_HOME` and the like) are looked up in it each time Nushi reads their history, skills, trust or MCP servers, never kept from the start.
- It reads it again when you open Settings › Agents (if it's over a minute old) or press Reload there. A variable you add reaches the agents started after that, with no restart; a chat whose agent runs keeps what it started with.
- The last line of Settings › Agents says when it was read, or why it couldn't be ("Couldn't read your shell's environment: fish took over 5s"). Agents then get the last one read, else what your shell exports as a plain login shell (`-l -c`, without `.zshrc` or fish's interactive blocks), else what the daemon was started with.
- While it's read, `NUSHI_RESOLVING_ENVIRONMENT=1` is set, so your config can skip what only a terminal wants: `if not set -q NUSHI_RESOLVING_ENVIRONMENT; …`.
- Nushi never logs or writes down the values, and gives them only to the agents' processes.

## Each agent

### Claude

Nushi runs your `claude` through its own ACP agent, `nushid claude-acp` ([ADR 0066](adr/0066-claude-through-nushis-go-agent.md)): no Node and nothing to set up once `claude` is on your login shell's `PATH`. It uses Claude Code's own login and settings. Until 2026-11-04 Claude ran through the Node adapter, claude-agent-acp; chats from then reopen and resume as they were, and the adapter Set up installed is removed.

- **Code review.** Claude's `/code-review` reports its findings as a card in the transcript (Nushi sets `CLAUDE_CODE_REPORT_FINDINGS` for Claude Code). A review that writes them as JSON gets the same card, with Show JSON. A row opens to how the finding fails; its `file:line` opens the chat's Changes at that line, or the file as it is when it isn't changed.
- **Ultracode**, in the ⋯ menu under the box, turns on Claude Code's standing multi-agent workflows for the chat. It's off by default; "Ultracode" shows beside the model while it's on. Changing it reopens the chat's session (a second or so), so while a turn, a background task or a side chat runs the change waits for them, shown with a clock after ⋯, and is made before your next queued message. The word "ultracode" in a message opts just that turn in, as in the terminal.

### Codex

Nushi runs your `codex` through its own ACP agent, `nushid codex-acp` (the library [codex-acp-go](https://github.com/afrase/codex-acp-go), [ADR 0142](adr/0142-codex-through-nushis-go-agent.md)), which talks to Codex's app-server directly: no Node and nothing to set up once `codex` is on your login shell's `PATH`. When npm installed your `codex`, it runs the native program inside it, not npm's Node launcher. Until 2026-12-07 Codex ran through the Node adapter, `@agentclientprotocol/codex-acp`, unless **Run Codex without Node** was on; chats from then reopen on the Go agent by the same Codex thread id, which both use (read in the code, not yet tried on a real chat codex-acp ran). The folder Set up installed codex-acp in is left in Nushi's data folder for now (about 18 MB) and removed in a later release. What the Go agent doesn't do yet, or hasn't been seen to do on a real Codex, is in [Codex facts](facts/codex.md#the-go-agent-codex-acp-gos-codexacp).

- It uses Codex's own login or config (`$CODEX_HOME`, else `~/.codex`): sign in with `codex login`, or name a provider in `config.toml`. [Codex config](user/codex-config.md) has one for Fireworks.
- **Sign in from Nushi.** When Codex isn't signed in, starting or reopening a chat shows **Codex isn't signed in** with **Sign in with ChatGPT**: Codex opens your browser for its own ChatGPT login, and once you've finished there the chat starts. **Cancel** stops the login. Nushi offers only the ways an agent signs itself in, never an API key, and never sees your password ([ADR 0145](adr/0145-agents-sign-in-through-their-own-login.md)). Any ACP agent that lists such a way gets the same.
- A provider's key comes from the environment, which agents get from your login shell (above).
- A Codex chat resumes in a terminal with `codex resume <session id>`.

### Ante

Through Nushi's own bridge, `nushid ante-acp`, which runs an `ante serve --stdio` per session ([ADR 0030](adr/0030-our-own-bridge-for-ante.md)). Nothing to set up.

- It needs Ante 0.2.14 or newer: the `ante` on `PATH`, else `~/.ante/bin/ante`. The bridge follows 0.2.14 and was run on 0.3.2 and 0.4.1 too. 0.4 changed how Ante reports its MCP servers and words its errors, which Nushi reads from 0.59 on: with an older Nushi the MCP servers' check never ends on Ante 0.4, an error of Ante's shows empty, and `/compact` never ends (fixed in 0.60).
- It uses Ante's own settings, providers and sign-in (`~/.ante`, or `$ANTE_HOME`), so your default model until you pick another in the chat. A provider's key, such as `FIREWORKS_API_KEY`, comes from the environment.
- With more than one provider set up, the chat's model menu lists each one's models under its name, and picking a model of another provider moves the chat to it from the next message. A provider is listed when it needs no key, its key is in the environment, or you've stored a key or signed in for it (`ante auth add <provider>`, `ante auth login <provider>`); it shows when you next open a chat or pick a model. A provider you add to Ante's catalog shows after Nushi restarts. Needs Ante 0.3 or newer.
- An Ante chat resumes in a terminal with `ante --resume <session id>`.
- An Ante chat with messages moves to another folder as a Claude chat does: Ante forks its session, Nushi points the fork at the new folder, and the original stays in the old folder. When the chat's folder is gone (a removed worktree), Ante won't open the session to fork it, so Nushi copies it into the new folder as Ante's fork would.
- Ante leaves out a prompt's images when they don't fit what's left of the chat's context, and says nothing. So the bridge scales a big image down first (usually a JPEG of 1568 px at most), smaller as the chat fills. When even that won't fit, a note in the chat says so; `/compact` or a new chat makes room.

### oh-my-pi

Nushi runs your `omp --mode acp`. Nothing to set up once `omp` is on your login shell's `PATH`. Nushi was tried with 18.12.6.

- It uses omp's own config and keys: `~/.omp`, and the environment (`FIREWORKS_API_KEY` for Fireworks, whose models it then lists).
- To pick the model it starts on, set `modelRoles` in `~/.omp/agent/config.yml`:

  ```yaml
  modelRoles:
    default: fireworks/deepseek-v4.1-flash
  ```

- An omp chat resumes in a terminal with `omp --resume <session id>`. Nushi can't delete an omp session's history.
- An omp chat with messages moves to another folder as a Claude chat does: `omp --fork`, run once in the new folder with nothing of the project loaded, copies its session there under a new id, and the original stays in the old folder. The folder must be spelled as omp names it: its real path, `/tmp/x` rather than `/private/tmp/x`, not through a link.

### OpenCode

Nushi runs your `opencode acp`. Nothing to set up once `opencode` is on your login shell's `PATH`. Nushi follows opencode 2.2.6 and needs 2.0.0 or newer: opencode 1 (npm's `opencode-ai`) isn't supported.

- It uses opencode's own config, providers and sign-in (`~/.config/opencode`, `~/.local/share/opencode`): sign in with `opencode auth login` in a terminal. Settings › Agents doesn't say whether you're signed in: opencode starts either way, with free models of its own.
- Model, effort and mode are opencode's. So are its permission prompts (`permissions` in its config): as installed it asks almost nothing, and its `plan` mode still runs shell commands.
- opencode loads a folder's config, plugins and MCP servers without asking, the folder's own and those of every folder above it. Nushi's trust card lists them before a chat starts there ([ADR 0031](adr/0031-warn-before-a-folder-runs-code-for-ante-and-omp.md)).
- **Only `/compact` is offered.** opencode 2.2.6 answers its other commands (`/init`, `/review`, `/goal`, your own) at once over ACP and then runs them where Nushi can't see, so the menu leaves them out. One typed by hand still goes out, and the next message waits behind it. If it needs a permission, opencode never asks, and the next message hangs until you press Stop. After the daemon restarts, the chat also shows what the command sent the model and what it answered.
- A subagent shows as a subagent row named by its description, with its steps under it and its last words as its result, running on after the turn as opencode 2.4 runs every subagent in the background. Nushi can't stop one or send it a message: nothing opencode offers a client does that.
- Background commands aren't listed, and they end when the chat goes to sleep ([ADR 0032](adr/0032-idle-chats-sleep.md)) or its agent stops.
- An opencode chat gets Nushi's tools (`show`, the previews, Jira's, reading other chats) and calls them from a script in its `execute` tool, asking nothing: a page it shows opens, and another chat it reads goes to its model's provider, unasked ([MCP servers and skills](mcp-and-skills.md)).
- An opencode chat resumes in a terminal with `opencode --session <session id>`. Delete deletes its session, as opencode does. New chat's Sessions list also holds its subagents' sessions, which opencode doesn't mark.
- An opencode chat with messages moves to another folder, a worktree of the same repository included, with opencode 2.4.5 or newer: your opencode forks its session and moves the fork there, and the original stays in the old folder with its subagents' sessions. The moved chat's cost in opencode starts again at 0.

### Pi

[Pi](https://pi.dev) runs through the same bridge as PiG, `nushid pi-acp`, which runs your `pi --mode rpc` per session ([ADR 0078](adr/0078-pi-and-pig-share-a-bridge.md)). Nothing to set up once `pi` is on your login shell's `PATH`. Nushi follows Pi 1.4.0 and needs 0.80.4 or newer; Settings › Agents then says Ready.

- It uses Pi's own settings, providers and keys in `~/.pi/agent` (or `$PI_CODING_AGENT_DIR`).
- **Pi has no permission prompts**: its tools run without asking.
- A folder's `.pi` settings, extensions and MCP servers load only once you've trusted the folder in Pi (`/trust` in a terminal `pi`).
- A Pi chat resumes in a terminal with `pi --session <session id>`. Delete moves its session file to the Trash, as Pi does.
- A Pi chat with messages moves to another folder as a Claude chat does: `pi --fork` copies its session there under a new id, and the original stays in the old folder.

### PiG

[PiG](https://pi-in-go.dev) runs through Nushi's own bridge, `nushid pig-acp`, which runs your `pig --mode rpc` per session ([ADR 0039](adr/0039-our-own-bridge-for-pig.md)). Nothing to set up once `pig` is on your login shell's `PATH`. Nushi follows PiG 0.8.0 and still runs 0.5.3; Settings › Agents then says Ready, with PiG's own version (from `pig version`, as 0.8.0's `pig --version` prints the Pi it ports).

- It uses PiG's own settings, providers and keys: `~/.pig` (or `$PIG_HOME`), and the environment (`FIREWORKS_API_KEY` for Fireworks).
- To pick what new chats start on, set it in `~/.pig/agent/settings.json`:

  ```json
  { "defaultProvider": "fireworks", "defaultModel": "accounts/fireworks/models/deepseek-v4p1-flash", "defaultThinkingLevel": "low" }
  ```

- **PiG has no permission prompts**: its tools run without asking.
- A folder's `.pig` settings, extensions and MCP servers load only once you've trusted the folder in PiG (`/trust` in a terminal `pig`).
- Settings › MCP servers lists and changes PiG's servers, yours and the folder's ([MCP servers and skills](mcp-and-skills.md)).
- A PiG chat resumes in a terminal with `pig --session <session id>`. Delete moves its session file to the Trash, as PiG does.
- A PiG chat with messages moves to another folder as a Claude chat does: `pig --fork` copies its session there under a new id, and the original stays in the old folder.

### Freehand

[Freehand](https://github.com/microsoft/FreeHand) runs through Nushi's thin wrapper `nushid freehand-acp` over your `freehand acp`. Nothing to set up once `freehand` is on your login shell's `PATH`. Nushi needs Freehand 0.1.6 or newer (`freehand update`, or `uv tool upgrade freehand-ai`); Settings › Agents says so for an older one.

- It uses Freehand's own config and login in `~/.freehand` (or `$FREEHAND_HOME`): sign in with `freehand login` in a terminal.
- **Freehand has no permission prompts and no sandbox**: every command runs with your permissions without asking.
- Freehand has no project configuration. A folder's `AGENTS.md`, `CLAUDE.md` and project skills load only once you've trusted the folder in a terminal `freehand`.
- Model and reasoning effort come from Freehand's configured provider (`freehand models`, or the active connection's saved model list) and apply to the chat's session without changing your global Freehand config. Freehand doesn't list, fork or delete sessions over ACP; the wrapper forks one itself, by copying its folder.
- A Freehand chat gets Nushi's tools (`show`, the previews, Jira's, reading other chats) and calls them from its `bash` tool, unasked like every command: a page it shows opens, and another chat it reads goes to its model's provider, with nothing asked ([MCP servers and skills](mcp-and-skills.md)).
- **`/compact`** summarizes the conversation to free context, with what to keep after it if you like. Freehand has no such command: Nushi runs Freehand's own compaction, which keeps your recent messages as Freehand's settings say. After a failed turn it keeps only the last message, so a chat whose requests grew too big for its service can go on.
- A Freehand chat resumes in a terminal with `freehand --resume <session id>`.
- A Freehand chat with messages moves to another folder as a Claude chat does, and forks whole (Fork chat, a side chat), not at a message: Nushi copies its session under a new id for the new folder, and the original stays in the old one. The copy keeps the conversation, not the undo checkpoints of earlier turns, and its first message still names the old folder, whose `AGENTS.md` it loaded then.

### Antigravity

Nushi runs your `agy acp`, Google's Antigravity CLI. Nothing to set up once `agy` is on your login shell's `PATH`, or in `~/.local/bin`, where its installer puts it. Nushi needs agy 1.5.25 or newer. It was built and tried against 1.5.25 on a stand-in model on this computer, with a made-up key: no Google account was used, so neither Google's own models nor its sign-in have been tried through Nushi ([Antigravity facts](facts/antigravity.md)).

- It uses agy's own sign-in, settings and conversations (`~/.gemini`). Nushi starts it with its telemetry off (`--disable-telemetry`) and its self-update off (`AGY_CLI_DISABLE_AUTO_UPDATE=true`, unless your environment sets that variable), for that process only, and never writes agy's settings.
- **Signing in.** When agy isn't signed in, starting a chat shows **Antigravity isn't signed in** with **Sign in with Google** and **Sign in with Gemini Enterprise**: agy opens your browser for its own login. Or run `agy` in a terminal and sign in there. Not yet tried with a real account.
- **With a Gemini API key**, agy signs itself in as each chat starts when your login shell's environment has `GEMINI_API_KEY` and agy's `~/.gemini/antigravity-cli/settings.json` has `"modelProvider": "gemini"` (seen on 1.5.25, with a made-up key). The key alone isn't enough, and Nushi doesn't offer it as a sign-in button: that would sign in a process of Nushi's own, not the chat's.
- Model, thinking level and mode (Default, Accept edits, Plan) are agy's. agy forgets them when a chat reopens; Nushi sets the chat's picks again.
- agy asks with Allow and Deny only, and a Deny ends the turn, as agy ends it. Its questions are cards; the Other box is a note on your pick.
- Plan mode writes the plan as a file in agy's own folder, so no plan card shows. A subagent shows as a plain call: its own steps don't reach Nushi, and the turn stays open until it's done.
- **Antigravity chats wait for each other's turns.** Each chat runs its own `agy acp`, and a new one, as it signs in, picks up every conversation it takes as unfinished, another chat's running turn included, and runs it with that chat's folder's hooks (agy's issue 1872). So a chat that starts, reopens or signs in while another Antigravity chat's turn runs waits until that turn has ended (and 10 s more), up to 2 minutes; stopping a chat that has just answered takes up to 10 s. An `agy` you run in a terminal meanwhile can still pick up a chat's turn ([ADR 0164](adr/0164-antigravity-chats-wait-before-agy-signs-in.md)).
- agy runs a folder's `hooks.json` commands and starts its `mcp_config.json` servers at the first prompt, asking nothing, from `.agents`, `.agent`, `_agents` or `_agent`, and from plugins (in `plugins`, or named by `plugins.json`). Nushi's trust card lists them all before a chat starts there ([ADR 0031](adr/0031-warn-before-a-folder-runs-code-for-ante-and-omp.md)).
- Settings › Skills lists its skills, with no switch: agy has none for one skill. Its MCP servers aren't listed (change them with `agy mcp`), and its chats get none of Nushi's tools.
- An Antigravity chat resumes in a terminal with `agy --resume <session id>`.

What each agent can do (fork, rewind, steering, questions, the context breakdown, MCP) follows what it reports. A control it lacks isn't shown.

### Deshi

[Deshi](https://github.com/afrase/deshi) is a small coding agent built into Nushi, on macOS and Linux: nothing to install. It works through shell commands, with your own key for a model server.

- **It needs a model provider first**: a server that speaks Anthropic's Messages API, and a key for it. Open Settings › Model providers, choose Anthropic, paste the key and press Add. The key goes to the system's key store. Nushi then asks the server for its models and says **Connected**, or what is wrong and what the server answered.
  - **For a gateway**, choose Gateway or other server and put its base URL in Address. With `/v1` at its end it works too. One that takes the key only as `Authorization: Bearer` works as well: Nushi sends it that way when the server refuses it as `X-Api-Key`. In a terminal, Deshi's own command needs that header in `connections.json`: `"headers": {"Authorization": "Bearer ${WORK_KEY}"}`, with the key in that variable. An `http` address works, and the page says that the key and the chats go there unencrypted.
  - **For a key in a variable**, open More options and name it in Variable. It is read from your login shell's environment.
  - **For a model the server doesn't list**, press Add an id in More options. Its window and its longest reply, in tokens, can stay empty.
  - **The page asks every provider once** as it opens: Connected, Key refused, Can't connect, Not working, Busy, No key or No models listed. It asks for the list of models, which costs nothing. **⋯** has Check again, Change… and Delete…. Another scheme, host or port in Address drops the stored key: paste the one for that server.
  - **A gateway that records chats** can group them: each request carries the chat's id as `X-Session-Id`. For another header name, add it to the entry's `headers` in `~/.deshi/connections.json`: `"headers": {"X-Session-Id": "", "X-Conversation": "${DESHI_SESSION}"}`.
  - **When a gateway's list has no context sizes**, Nushi looks for them where LiteLLM's proxy has them. Without a size a chat has no context meter. You can type one under More options.
  - An Anthropic entry can't become a gateway: add the gateway, then delete the other.
  - Deshi's own command adds the same ones in a terminal (`deshi connect add`).
- **Pick a model** in the chat before the first message. The menu groups the models by connection, and nothing is sent before one is picked. When a server is down, its models stay in the menu and a chat keeps its pick. When the server doesn't say which efforts a model takes, all of the API's are offered, and the chat says so if one isn't taken.
- When a turn fails over a key or an address, **Model providers…** beside the message opens the page.
- **Deshi has no permission prompts and no sandbox**: every command runs with your permissions, without asking.
- A message you send while it works goes in with its next request. A command that runs long goes on in the background, with a Stop.
- When the server is busy or the connection breaks, it tries again by itself, and a chip counts down to it. A turn that failed or was cut off, by a restart of Nushi too, goes on with **Continue** or **Try again**.
- Its chats and connections are in `~/.deshi` (or `$DESHI_HOME`), shared with its command: a chat goes on in a terminal with `deshi --resume <id> -p "…"`. Only one program works in a chat at a time. Nushi says which one does, and sends your message once it is done.
- It gets [Nushi's own tools](mcp-and-skills.md) and uses them unasked: it opens a page beside the chat, runs dev servers, reads and messages other chats. When only you can decide something, it asks with a question card. A message to the chat instead takes the question back: the box says so, and its button is **Send instead**. A chat begun with an earlier Nushi stays without them: start a new one.
- **Your own instructions** for every Deshi chat go in Settings › Model providers › Instructions, up to 8,000 characters. They are added to the system prompt of new chats, after a few lines of Nushi's own, which **Show** unfolds there. A chat keeps what it began with. In [the settings file](chats.md) they are `deshi.instructions`.
- It reads a repository's `AGENTS.md`, or else `CLAUDE.md`. It has no skills and no MCP servers of yours.
- `/compact`, with what to keep after it if you like, or **Compact** on the Context card sums the chat up to make room. It also does so by itself when the chat gets too full.
- Rewind goes to any of your messages and to after any step of the agent's, and can be undone. Files are not changed back.

## Sessions started elsewhere

New chat also opens a session started elsewhere, such as `claude` or `codex` in a terminal ([ADR 0035](adr/0035-open-sessions-started-elsewhere.md)).

- Press → (or "Sessions →" on the highlighted agent's row) to list the agent's sessions in the folder; from No folder, every folder's. Enter opens one as a chat.
- The agent replays it, and Nushi keeps its own copy of what shows from then on, as for every chat. It goes on in the same history the terminal resumes.
- A session still open elsewhere is marked. Claude and Ante let both write (Nushi asks first); Codex and oh-my-pi only one. Pi and PiG leave no mark, and both write. OpenCode and Antigravity leave none either: neither locks anything. Freehand lists no sessions here, and lets only one process write: a chat whose session is open in another Freehand process can't load it while that one runs (Freehand answers "Session is running in another Freehand process.").
