# 0162. Freehand's MCP servers: changed through its own command

Status: accepted, 2026-12-08. Follows [0021](0021-claude-config-is-the-mcp-source.md); unlike [0058](0058-antes-mcp-servers-in-its-settings.md), Nushi writes nothing of the agent's.

## Context
The request: configure Freehand's MCP servers in Nushi, as Claude's, Ante's and PiG's are. Freehand 0.1.3 keeps your servers under `mcp_servers` in `$FREEHAND_HOME/config.json` (no project's, no session's) and has its own commands for them: `freehand mcp add`, `freehand mcp remove`, `freehand mcp list` and `freehand mcp tools` ([facts](../facts/freehand.md)'s Your MCP servers, read from its source, not run). Ante had no such command, so 0058 had Nushi write Ante's settings under its lock. The owner doesn't want Nushi modifying an agent's files, and a design goal is that Nushi never touches your setup.

## Decision
- **Nushi never writes Freehand's `config.json`** (`internal/freehandmcp`). It reads `mcp_servers` (a regular file, the size cap every agent's settings have), and adds, edits and removes a server only by running Freehand's own command as the chats' `freehand`, with their environment, in an empty temporary folder, its process group bound and its time capped, and what it leaves in that group killed when it exits (Freehand stops only a server's own process): `freehand mcp add NAME [--env=K=V]... [--persistent] -- COMMAND [ARGS...]`, `freehand mcp add NAME --url=URL [--header=K=V]...`, `freehand mcp remove NAME`. The write, its lock and its atomic replace are Freehand's.
- **Listing reads the file, not `freehand mcp list`**, whose human text can't say env, headers or `cwd`.
- **An edit is one `freehand mcp add` over the name**, which Freehand replaces whole, so no remove comes first. Since Freehand's add drops what it can't write, a config holding another key (a hand-written `cwd`) or a key of the other kind (env on a URL) is refused, saying so, rather than losing it. A new name that is already there is refused (Freehand would replace it), as is a name Freehand's add doesn't take, legacy SSE, a pair name with `=`, a line end in a header and NUL anywhere.
- **The check is `freehand mcp tools NAME --json`** per server, four at a time, 45 s each: connected on exit 0, else failed in Freehand's words, cleared of that server's env and header values and masked as every agent's are. A persistent server isn't checked: Freehand would start its background process outside the check's process group, in the check's temporary folder, and a chat's next call would reuse it. An entry Freehand skips fails, saying so.
- **Yours only, no off switch, no sign-in**: Freehand has neither; SetOn, Login and Logout are refused. A change reaches new Freehand sessions and a running chat's Reload, as the other agents' do.
- **Freehand still gets none of Nushi's tools** ([0068](0068-an-agent-opens-a-preview.md)): Freehand calls MCP tools from its `bash` tool without asking, which the page says.

## Consequences
- A server's env and header values go on `freehand mcp add`'s command line, Freehand's own interface: other processes of the same user can see them while it runs. Nushi never logs them and keeps them out of any error it shows.
- Freehand reads your servers before it takes its lock, so a change made at the same moment elsewhere (a terminal, Freehand's browser settings) can lose one of the two. Nushi makes its own changes one at a time.
- The daemon checks a Freehand server's name by Freehand's own rule (letters, digits, `.`, `-` and `_`, from a letter or digit), so a dotted name made in a terminal is edited and removed in Nushi. The add form keeps every agent's narrower rule, without the dot.
- A check starts a command's server in a temporary folder, where a chat starts it in the chat's folder, so a server that depends on its folder can check otherwise than it runs.
- On native Windows every `freehand` command fails, saying Freehand needs WSL2.
- The row menu still offers Log out on a URL's server, as for every agent; for Freehand it fails, saying there's no sign-in.
