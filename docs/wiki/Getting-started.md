# Getting started

Nushi is a Mac and Linux app for coding agents. It runs the agents you already use as chats in one window. Each chat sits next to the agent's changes, your pull requests and a terminal. You can keep several chats going at once.

## Install Nushi

**On a Mac** (Apple silicon, macOS 13 or later), either:

- install it with Homebrew: `brew install --cask afrase/tap/nushi`, or
- download `Nushi-X.Y.Z.zip` from the [Releases page](https://github.com/afrase/nushi/releases), unzip it, and move **Nushi.app** to Applications. macOS blocks it the first time you open it. To allow it, go to **System Settings › Privacy & Security** and click **Open Anyway**.

**On Linux** (x86_64 or arm64), download `nushi-X.Y.Z-linux-amd64.tar.gz` (or `-arm64`) from the same [Releases page](https://github.com/afrase/nushi/releases), then run:

```sh
tar -xzf nushi-X.Y.Z-linux-amd64.tar.gz
nushi/install.sh
```

It installs into your home folder and doesn't need root. Open Nushi from your applications menu.

## Try a beta version

A beta is a version you can try before it's released. To switch to betas with Homebrew on a Mac, run:

```sh
brew uninstall --cask nushi && brew install --cask afrase/tap/nushi@beta
```

Your chats and settings stay. From then on, Nushi tells you about each new beta the same way it tells you about an update.

To go back to releases only:

```sh
brew uninstall --cask nushi@beta && brew install --cask afrase/tap/nushi
```

Without Homebrew, or on Linux, download a beta from the [Releases page](https://github.com/afrase/nushi/releases) and install it the same way you installed Nushi. It tells you about newer betas too.

## Update Nushi

When a new version is out, a small card appears in the bottom right corner of the window (above the message box, if one is there).

1. Click **Update**. The button reads "Updating…" while Homebrew downloads and installs it.
2. Nushi closes and opens again as the new version. Your chats keep running.

If the card shows an error instead, click **Retry**. A new release can take a few minutes to reach Homebrew. To run the update in a terminal instead, click **Copy**. It copies the Homebrew command.

If macOS asks whether Nushi Daemon may update other apps, allow it. If the card says the new version is installed, quit Nushi and open it again.

To look for a new version now, click **Check now** in **Settings › General › Updates**. The row under it says what it found, for example "Last checked just now, up to date". From the command palette, **Check for updates** says it in a message at the top of the window. Click **×** to close the message, or let it go by itself after a few seconds.

After an update, Nushi opens where you were: the same chat (or GitHub or Jira, on the pull request, issue or list you had open), with Back and Forward as they were, and each chat on its tab with its panes, browser tabs and terminal tab, scrolled to where you were reading, Changes on the same diff. After an update, the daemon (what runs your chats) moves to the new version by itself once no chat is working, background tasks included (when one ends, it also waits for the agent to start answering it, up to 30 seconds). Meanwhile a bar says **Nushi will update its daemon when the chats are idle**, with **Restart now**, and **Settings › General › Updates** names both versions, the app's and the daemon's, with the same **Restart now**. If the daemon is much older than the app, the window shows only **The daemon is older than this app** until it has moved over, with what it's waiting for. Wait for your chats to finish, or click **Restart daemon**. Restarting stops running turns and restarts terminals, so it asks first when something is running.

You see **Update** only if you installed Nushi with Homebrew. Otherwise the card has **Download**. It opens the release's page. Install the new version the same way you installed Nushi.

## What you need

You need a coding agent that you already use in the terminal, installed and signed in. Nushi works with Claude, Codex, Ante, oh-my-pi, OpenCode, Pi, PiG, Freehand and Antigravity.

Nushi runs your own copy of the agent, with your login, settings and history.

No agent installed? Use Deshi, the small one built into Nushi. It needs only a key: see [Set up Deshi](#set-up-deshi).

## Check that Nushi sees your agent

1. Open **Settings** (⌘, or **Settings** at the bottom of the sidebar).
2. Click **Agents**.
3. Find your agent. **Ready** means you're set.

If it says **Not installed**, Nushi couldn't find the command. Check that it runs in a new terminal window, then come back and click **Reload** (under **Shell environment** at the bottom). If it says **Not signed in**, sign in to the agent in a terminal.

Codex can also sign in from Nushi. If it isn't signed in when a chat starts, you see **Codex isn't signed in**:

1. Click **Sign in with ChatGPT**. Your browser opens.
2. Sign in there. Nushi shows **Waiting for you to finish in the browser…** meanwhile; **Cancel** stops it.
3. Once you're done, the chat starts on its own.

Antigravity works the same way: **Antigravity isn't signed in** has **Sign in with Google** and **Sign in with Gemini Enterprise**. Or run `agy` in a terminal and sign in there. To use a Gemini API key instead, put `GEMINI_API_KEY` in your shell's environment and `"modelProvider": "gemini"` in `~/.gemini/antigravity-cli/settings.json`; agy then signs itself in. Antigravity's sign-in hasn't been tried with a real Google account yet.

Nothing else needs setting up: Nushi runs Claude and Codex through agents built into it, with no Node.

## Set up Deshi

Deshi gets its models from a server you have a key for: Anthropic's own, or a gateway that speaks its Messages API, such as one at work.

1. Open **Settings › Connections**.
2. Paste your key. For a gateway, also put the base URL it gave you in **Address**.
3. Click **Add**. **Works, 12 models** means you're set. If not, it shows the address it asked and what the server said.
4. Click **New chat**, then **Deshi**.
5. Click **Pick a model** under the message box, and write.

Good to know:

- Deshi runs commands without asking first.
- Your key is kept in your Mac's keychain, or your keyring on Linux. Other programs you run can read it there.
- Is your key in an environment variable? Click **Environment variable** and type its name.
- Does the server list no models? Open **⋯ › Change…** and click **Add an id**.
- Deleting a connection (**⋯ › Delete…**) deletes its key too. Chats that used its models need another model to go on.

## Your first chat

### 1. Start a chat

Click **New chat** at the top of the sidebar, or press ⌘N. A list of your agents opens. The one you used last is already picked. Click an agent, or press Enter.

![The New chat dialog listing the agents](https://raw.githubusercontent.com/afrase/nushi/main/docs/images/agents.png)

### 2. Pick a folder

The agent works in a folder, usually your project. A chat from **New chat** starts with **No folder**. To work in your project, pick its folder before your first message:

1. Under the message box, click the folder name (**No folder**).
2. Pick a recent folder, or **Choose folder…**.

In a git repository you also see a **No worktree** chip. A worktree is a separate copy of the repository on its own branch. Click the chip and pick **New worktree…**, and the chat works there, so your own checkout stays untouched.

You can also start a chat right in a folder:

- When no chat is open, click **Open a folder…** or one of the **Recent folders**.
- Hover a project in the sidebar and click its **+** (**New chat here**).

### 3. Send a message

Type in the box at the bottom and press ⏎. ⇧⏎ starts a new line.

Each step the agent takes, like reading a file or running a command, shows as a row. Click a row to open it. The agent's own pickers, such as its model and mode, sit under the box.

### 4. Answer a permission prompt

Some actions, like editing a file or running a command, need your OK. The agent stops and asks. A **Permission** card shows what it wants to do, with the agent's own choices as buttons (for example, allow once, allow always, or reject).

Click one. The card shrinks to a line saying what you answered, and the agent carries on.

The prompts come from the agent, and Nushi never answers them for you. To be asked less or more often, change the agent's mode under the box.

### 5. Stop the agent

Click the stop button (a square in a circle) at the right of the message box, or press Esc. If the agent hadn't answered yet, your message goes back into the box so you can change it.

You can still type while the agent works. ⏎ queues your message until the agent is done. ⌘⏎ stops the agent and sends your message now.

## Good to know

- On Linux, press Ctrl wherever this guide says ⌘.
- Nushi runs your agents in a background helper (the daemon). It keeps running after you quit the app, so a long task keeps going.
- A chat is the agent's own session. You can resume it in a terminal with the agent's usual resume command. It works the other way too: to open a session you started in a terminal, pick an agent in the **New chat** list and click **Sessions** (or press →).
- Agents get the same environment as a new terminal. After you change your shell's setup, click **Reload** in **Settings › Agents**.
- Some folders bring code that runs when an agent starts there, such as hooks, MCP servers (programs that give the agent extra tools) or extensions. Nushi lists that code on a trust card first. Click **Start anyway** only if you trust it.
- Pi and PiG have no permission prompts. Their tools run without asking.

## Edit your settings as a file

Your settings are also a file, `settings.json`, as in VS Code. It holds only what you changed, and you can add comments. Change a setting in Settings and the file changes; save the file and Nushi applies it at once.

1. Open **Settings** and click **JSON** at the top right, beside the ×. It's there on every page. The file opens in Settings, in place of the rows.
2. Change a value, for example `"terminal.fontSize": 14`, and press ⌘S. It applies at once.
3. Click **Settings**, beside JSON, to go back to the rows. Or pick a page on the left.

As you type, a list suggests what can go there, as in VS Code. Type `"` where a setting goes to see every setting you haven't set, each with its default and, for the picked one, what it does; keep typing to narrow it (`"tfs` finds `terminal.fontSize`). After a setting's `:`, it lists the values it takes.

- Press ↑ or ↓ to pick, and Enter or Tab to put it in. Its default comes in selected, so you can type over it; press Tab to go to the end of the line.
- Press Esc to close the list, or ⌃Space (⌘I on a Mac) to open it where you are.
- ⌘Z takes back the whole suggestion at once.

To edit it in your own text editor instead, click **Open in…** (the icon beside **Save**) › **Your editor**. A save there applies the same way.

The **Default settings** tab beside the file lists every setting at its default, with what it does. Copy a line from it into settings.json to change that setting.

What you pick in a menu or a pane is a setting too, with no row in Settings: the sidebar's Arrange menu (`sidebar.groupBy`, `sidebar.sortBy`, `sidebar.sortAscending`, `sidebar.rowShows`) and each project's own sort (`sidebar.projectSorts`), the Files pane's tree, Word wrap, Blame and what git ignores (`files.showTree`, `files.wordWrap`, `files.blame`, `files.showIgnored`), the GitHub inbox's filters (`github.inbox.*`), the Jira lists' assignee menu (`jira.lists.assignee`) and the span on Settings › Usage (`usage.range`). Pick one and the file changes; save the file and the menu shows it.

Your keys from **Settings › Keyboard shortcuts** are in the file too, only the ones you changed: `keyboard.shortcuts` for the app's and `vim.bindings` for Vim mode's. **Default settings** lists every action's name with its key.

A row you changed says **Changed**. Hover over it and click **⋯** (or right-click the row) to reset it, show it in settings.json, or copy it.

Switches that start something are settings too: **Start at login** (`startup.startAtLogin`, kept by macOS in Login Items, or Linux's autostart folder; turn it off there and the file follows), **Remote access** (`remote.enable`) and the assistant (`assistant.enable`, `assistant.agent`).

To copy your settings to another computer, use **Open in…** › **Show in Finder** beside **Save** and copy the file into the same folder there, or link it from your dotfiles. The file holds no account, token, allowed site or paired phone. A file that turns on Start at login, Remote access or the assistant turns them on there too.

If you save a mistake, such as a missing comma, **Problems** under the file says **Error, Line 4: A comma is missing**; click it to go to the line. Saved from another editor, a notice says **settings.json has an error on line 4, so the last good settings are used**; click **Edit as JSON** and fix that line. Until then the rows can't change, and each page says so.

If the file changes while you have unsaved changes in Settings, a bar says **Changed on disk**. Click **Compare** to see both, **Use theirs** to drop yours, or **Overwrite with mine** to save yours over it. A value Nushi can't use, such as a font size of 40, uses its default until you fix it; a key Nushi doesn't know is kept as you wrote it.

The file is `User/settings.json` in Nushi's data folder. The phone doesn't use it.

If you go back to an older Nushi and change settings there, updating again replaces those changes with the file's values.

## If Nushi can't read one of its files

Nushi keeps your window's state, drafts, review comments and comment drafts in files in its data folder (`~/Library/Application Support/Nushi`, on Linux `~/.local/share/nushi`); your settings are in `settings.json` (above). If one of these files can't be read when Nushi starts, a red notice at the top of the window says so, once, and nothing in the file is lost.

- **Nushi couldn't read app.json, where it keeps the window's state, so the window starts fresh. Your settings in settings.json are unchanged. The old file is kept as app.json.unreadable-…**: the file was damaged (cut short, or edited by hand). Nushi moved it aside and started fresh; your settings come from `settings.json` as before, so there is nothing to fix there. The same for drafts (`drafts.json`), review comments (`reviews.json`) and comment drafts (`comment_drafts.json`), which start empty. If only some review comments or comment drafts couldn't be read, the notice says some are missing, and a copy of the whole file is kept beside it.
- **Nushi can't read app.json, where it keeps the window's state, so changes to the window won't be saved until it can.**: the file is there but couldn't be opened (its permissions, a disk error). Nushi leaves it as it is, keeps your changes while it runs, and saves them once it can read the file again. Settings changes still go into `settings.json`.

To get something back from a kept copy, open it in a text editor. Delete it when you no longer need it. Close a notice with its ×.

## Where to go next

- [Chats](Chats): the window, the sidebar, keys and the command palette.
- [Reviewing changes](Reviewing-changes): see the agent's diff and leave comments for it.
- [Previews and terminals](Previews-and-terminals): files the agent writes, and shells under each chat.
- [GitHub](GitHub) and [Jira](Jira): pull requests and issues inside Nushi.
- [Phone](Phone): follow chats and answer prompts from your phone.
- [Skills and MCP servers](Skills-and-MCP-servers): give your agents more tools.
