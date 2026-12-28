<p align="center"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/brand/mark-dark.svg"><img src="docs/brand/mark.svg" width="88" alt="Nushi"></picture></p>

<h1 align="center">Nushi</h1>

<p align="center">Run coding agents on Mac or Linux. Review changes and pull requests beside each chat, or follow the work from your phone.</p>

<p align="center"><a href="#install">Install</a> · <a href="#what-it-does">What it does</a> · <a href="#docs">Docs</a> · <a href="https://github.com/afrase/nushi/releases">Releases</a></p>

<p align="center"><img src="docs/images/hero.png" alt="Claude chat with tools and a plan beside an Explore subagent. The details panel shows context, a pull request and background tasks."></p>

## Install

On a Mac with Homebrew, run the following command.

```sh
brew install --cask afrase/tap/nushi
```

Open Nushi. Check **Settings › Agents** to see which agents Nushi found.

For the Mac zip, upgrades and removal instructions, see [Installing Nushi](docs/install.md). For the Linux tarball, see [On Linux](docs/install.md#on-linux).

## What it does

<table>
<tr>
<td width="44%"><b>Agents.</b> Chat with Claude, Codex, Ante, oh-my-pi, OpenCode, Pi, PiG, Freehand or Antigravity. Nushi uses the <a href="https://agentclientprotocol.com">Agent Client Protocol</a> (ACP) to run your own command-line tools. Each agent keeps its login and history, so you can resume a chat in a terminal. You can also use Deshi, Nushi's built-in agent, with a key for a model server.</td>
<td><a href="docs/images/agents.png"><img src="docs/images/agents.png" width="440" alt="The New chat dialog listing the agents"></a></td>
</tr>
<tr>
<td><b>Changes and review.</b> Compare files side by side or read a unified diff. Leave comments on individual lines. The agent gets all your comments in one message.</td>
<td><a href="docs/images/changes.png"><img src="docs/images/changes.png" width="440" alt="The Changes tab: a file tree and a side-by-side diff with two review comments"></a></td>
</tr>
<tr>
<td><b>Artifacts and previews.</b> Preview Markdown, HTML, images, PDFs, CSVs and Mermaid diagrams beside the chat. The agent can open files in separate tabs. Each preview updates as the agent edits the file. To edit the source yourself, click and type.</td>
<td><a href="docs/images/preview.png"><img src="docs/images/preview.png" width="440" alt="A Markdown design note previewed beside the chat that wrote it"></a></td>
</tr>
<tr>
<td><b>Pull requests.</b> The Pull request tab shows what blocks the merge above the checks, reviews and threads. A click adds a check, review or thread to the agent's message box. You can merge from the same tab.</td>
<td><a href="docs/images/pull-request.png"><img src="docs/images/pull-request.png" width="440" alt="The Pull request tab: the merge status card, the description and the comments"></a></td>
</tr>
<tr>
<td><b>Jira.</b> Browse your issues and sprints in a task list. <b>Start work</b> opens a chat in a worktree named after the issue. A worktree gives you a separate checkout on its own branch.</td>
<td><a href="docs/images/jira.png"><img src="docs/images/jira.png" width="440" alt="The Jira view: a sprint's issues by status, with their assignees"></a></td>
</tr>
<tr>
<td><b>Terminals.</b> Open a shell under any chat. Nushi's background service (the daemon) keeps your shells running after you quit the app.</td>
<td><a href="docs/images/terminal.png"><img src="docs/images/terminal.png" width="440" alt="A terminal under a chat, showing a test run"></a></td>
</tr>
<tr>
<td><b>Phone.</b> Follow your chats and answer questions from your phone. The connection uses end-to-end encryption and passes through a relay, a small server you run.</td>
<td align="center"><a href="docs/images/phone.png"><img src="docs/images/phone.png" width="200" alt="The phone's web app: an agent's question, answered with a tap"></a></td>
</tr>
</table>

## Requirements

Use a Mac with Apple silicon and macOS 13 or later. On Linux, you need x86_64 or arm64 and glibc 2.34 or later ([On Linux](docs/install.md#on-linux)).

Choose how to run an agent.

- For Deshi, use a key for OpenAI's or Anthropic's API, a ChatGPT plan, or a server that takes the same requests.
- For other agents, install the agent's command-line tool (CLI). Nushi supports `claude`, `codex`, `ante`, `omp`, `opencode`, `pi`, `pig`, `freehand` and `agy` (Antigravity). Pi needs Node. Nushi runs Claude and Codex through built-in agents, so neither needs Node.

## Docs

The [wiki](https://github.com/afrase/nushi/wiki) covers features you might miss, like sending review comments to a side chat for a second opinion.

- [Installing Nushi](docs/install.md) covers the Mac zip, Linux tarball, updates, removal, daemon and logs.
- [Chats](docs/chats.md) covers the window, keys, Changes, previews, terminals, worktrees, history and notifications.
- [Agents](docs/agent-setup.md) explains which features Nushi uses for each agent.
- [MCP servers and skills](docs/mcp-and-skills.md)
- [Jira](docs/jira.md) and [GitHub](docs/github.md)
- [Remote access and the phone](docs/remote.md) explains how to run a relay and pair your phone.
- [The assistant](docs/assistant.md) is a single chat with schedules and memory that it consolidates each night. It's in beta.
- [Development](docs/development.md) covers builds, tests and the decisions in [`docs/adr/`](docs/adr/README.md).
- [Contributing](CONTRIBUTING.md) covers setup, checks and pull requests.
- [Security policy](SECURITY.md) lists supported versions and explains how to report a vulnerability privately.

Nushi isn't affiliated with Anthropic, OpenAI, or the maker of any agent it runs.

MIT. See [LICENSE](LICENSE).
