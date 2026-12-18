# 0058. Ante's MCP servers: written in its settings, under its lock

Status: accepted, 2026-10-28. Amends 0021.

## Context
The request: edit Ante's MCP servers as Claude's are. ADR 0021 changes Claude's only through `claude mcp`, never writing its config. Ante 0.2.14 has no such CLI: its servers are `mcp_servers` in `$ANTE_HOME/settings.json`, which Ante reads at each session's start and rewrites whole (its own struct, unknown keys dropped) when its TUI or an "always allow" changes it, taking `settings.json.lock` with `flock` first (docs/facts/ante.md).

## Decision
- Nushi writes `mcp_servers` itself (`internal/antemcp`): it takes Ante's lock (waiting up to 5 s), reads the file, changes that key alone (every other key kept, the file's mode kept), and replaces it atomically. A file that isn't JSON is refused and left alone. Skills' `exclude_skills` goes through the same lock.
- Only your servers, Ante's only scope; the form says so where a scope would be picked. No off switch (Ante has none: a server is removed) and no sign-in (Ante 0.2.14 has none; once Ante had one, Nushi runs Ante's command: `docs/facts/ante.md`).
- Nushi's form says `type` as Claude does; it's dropped with `transport` when saved, Ante inferring it from the command or URL. SSE is refused (Ante doesn't speak it). A server is read back in that shape (amended 2026-11-22): Ante's `transport` goes and a URL's server says `type` `http`, so the app reads one shape whatever the agent stores. A transport the form has no word for (an `sse` one Ante fails) is the `type` and keeps Ante's `transport`, so it is saved back as stored (an edit needs that; amended 2026-11-23: an edit is one replace of the server's config under the lock, no remove, add and put-back, so the shown config is what gets saved), and a null key, which Ante writes for each unset one, is left out; only a new SSE server is refused.
- Check is a throwaway `ante serve` session in an empty temp folder, read from its MCP warm-up notice (no status elsewhere); nothing is saved.
- A change reaches new and reloaded Ante sessions; running chats get the "MCP servers changed" Reload, as Claude's.

## Consequences
- A second writer: Ante writing between Nushi's read and write is prevented only by the lock it does take; an older or newer Ante that stops taking it could lose one side's change.
- A key Ante doesn't know (headers before 0.2.15) is dropped the next time Ante rewrites the file.
- Check starts your MCP servers as Ante would, in a folder of its own.

## Amendment (2026-12-18): a project's servers, from Ante 0.4.1
Ante 0.4.1 reads a project's servers, run in a throwaway home ([facts](../facts/ante.md)): the nearest `.ante/settings.json`'s `mcp_servers` and the nearest `.mcp.json`'s `mcpServers` (Claude's format; Claude reads it too), the first winning on a name, a project's server replacing yours of its name, loaded with no trust check. Ante's own `ante mcp add` and `remove` write your settings only.
- Ante's shape has `project` beside `user`. The page lists a project's servers in a Project group; one of yours a project's replaces says so.
- An add goes in the nearest `.ante/settings.json`, made in the page's folder when there is none, and is refused for an Ante older than 0.4.1, and where the folder's `.ante` is Ante's own home (the page on your home folder, say): that file is your settings, written only under Ante's lock. An edit or a removal goes in the file that has the server, a `.mcp.json` kept in Claude's format. Each changes that key alone, every other byte kept, through `jsonsettings.EditIn` held in the file's folder, without Ante's lock, which guards only your settings.
- For an Ante older than 0.4.1, asked once per binary, a project's rows say that it doesn't read them, and replace none of yours. A project's file that doesn't read is left out and logged, as PiG's is: yours still list.
- The check still runs Ante in an empty folder: a project's servers show "Not checked", and one of yours a project's replaces isn't reported.
- A sign-in to a project's server is refused, and the app holds its Log in and Log out with the reason: Ante's guide says it signs in to one when run in the project's folder, which wasn't seen working.
- Consequence: a change to a `.mcp.json` row from Ante's part changes Claude's servers in that folder too: the Project group names both files and says Claude reads `.mcp.json`, and the edit form and the Remove confirmation name the server's own file.
- Known mismatch: an app from before this change, on a newer daemon, offers Ante's Project scope with the default words, "the repository's .mcp.json", while the daemon adds to `.ante/settings.json`. Nothing is lost; the server is listed in its file.
