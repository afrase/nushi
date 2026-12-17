# 0171. Codex's MCP servers: changed through its own writer, on a copy

Status: accepted, 2026-12-17. Follows [0021](0021-claude-config-is-the-mcp-source.md), as [0058](0058-antes-mcp-servers-in-its-settings.md) and [0163](0163-freehands-mcp-servers-in-its-config.md) do for Ante and Freehand.

## Context
The request: "I need to be able to edit mcp servers for codex." Codex keeps your servers as `[mcp_servers.<name>]` tables in `$CODEX_HOME/config.toml`, and a project's in the `.codex/config.toml` of each folder from the project root down, merged key by key with yours ([facts](../facts/codex.md)'s Your MCP servers, run on Codex 0.160.1, 0.172.0 and 0.178.0).

Codex has two ways to change them. Its CLI's `codex mcp add` rewrites the whole `[mcp_servers]` section (comments, unknown keys and `enabled` dropped), replaces a name without asking, puts env values on its command line and can't write headers, timeouts or `enabled`. Its app-server's `config/batchWrite` keeps comments, order and unknown keys, and writes only your file. But that writer can save a `config.toml` it then can't read (a comment just above an inline `env`, in every version checked), after which every `codex` fails.

## Decision
- **Listing is Codex's `config/read`** with the folder as `cwd`, which parses every layer by Codex's rules and runs nothing: a project's servers (scope `project`, read-only, their switch held), yours (`user`), and every other layer's (a profile's, the system's, managed ones: `other`). A name a higher layer has too is shadowed.
- **A change is Codex's writer's, on a copy.** Nushi copies `config.toml` into a throwaway home (0700), runs the chats' `codex app-server` on it, sends the change through `config/batchWrite` (a whole server, `null` to remove it, its `enabled` key alone), and reads it back with `config/read`. Only a result that is the old config with exactly this change is swapped in, through `jsonsettings.EditText`, under the lock every agent-file write of Nushi's takes, and only if the real file still holds the bytes the copy was made from. An edit that fails that is made again on a fresh copy as a remove and an add in one batch, which Codex writes whole; if that fails too, nothing is saved and the page says to change the file by hand. The copy's home also gets a link to each file inside Codex's home that your config names, as Codex's own `config/read` on the real home resolves it (an instructions file, which Codex reads as the config loads), never a folder. Codex writes LF: a file whose every line ends in CRLF keeps CRLF when Codex reads that text back as the same change. Codex's words on the copy name `config.toml`, and a quoted value in them is masked.
- **A project's `.codex/config.toml` is never written**: Codex's writer refuses it, and Nushi doesn't edit a file everyone on the repository shares. Its servers are listed, and a change to one is refused naming the file (`McpShape.read_only_scopes`, API 182).
- **The check is Codex's thread-less `mcpServerStatus/list`** in an empty temporary folder: it starts every enabled server of yours as a new session would, reads no folder's config or hooks, and needs no trust card. A project's servers aren't in it and show "not checked".
- **Sign-in and sign-out are Codex's `codex mcp login` and `logout`**, as Claude's and PiG's are: Codex opens the browser and keeps the tokens.
- **A server named `nushi` is refused on Add, Edit and turning it off**: Codex merges it into Nushi's own tools server, and one with a URL stops every Codex chat from starting, one turned off turns Nushi's tools off. One added in a terminal can still be removed or turned on.
- **The switch is Codex's `enabled`**, in your file, so it reaches every folder; on takes the key out.

## Consequences
- Nushi is a second writer of `config.toml`, with no lock of Codex's to take: a write by Codex or another tool between Nushi's read and its replace refuses the change, and one after the replace's read but before its write can be lost.
- An edit Codex's writer would break moves that server to the end of the servers and drops the comment line above it.
- The edited server's table is Codex's own text: an inline table may become a table of its own, and a whole-number timeout a float.
- A project's servers are unchecked on the page. A name in two layers is merged by Codex, the higher layer's keys winning: the row of the higher one is the one used, off as the merge says, and the other row says it is merged into it.
- 0163's "Nushi writes the file itself" stays Freehand's: Codex's text is Codex's own.
- Each list and check starts a Codex app-server, about 0.1 s, and a change two (one on Codex's home, for the files the config names, one on the copy), which opens Codex's state files in the home it runs on, as a chat's start does.
