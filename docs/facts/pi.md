# Pi facts

What Nushi depends on, as seen when it was built against the versions named below. Read it before changing the code that talks to it. Pi's RPC mode is what PiG ports, so [PiG's facts](pig.md) hold unless this page says otherwise.

## Agent facts (Pi 1.4.0, 2026-11-01, through the bridge)

Seen from `@earendil-works/pi-coding-agent` 1.4.0 from npm (`--ignore-scripts`) in a throwaway `HOME` with a clean environment, `nushid pi-acp` driven over ACP, the model a local fake OpenAI-compatible server, and from its bundled docs.

- **Worked through the bridge:** initialize, new session, model option, streamed reply, usage, `bash` and `write` tool calls, `_pi/context`, list, `/name`, `/compact` (asked too early: "Nothing to compact (session too small)", as PiG), close, load with its replay and message times, fork whole, fork after a message.
- `pi --version` prints `1.4.0`, nothing else.
- Install: `curl -fsSL https://pi.dev/install.sh | sh` or `npm install -g --ignore-scripts @earendil-works/pi-coding-agent`. Both run under Node 22.19 or newer (the installer can install it).
- Agent folder: `PI_CODING_AGENT_DIR`, else `~/.pi/agent`. No `PI_HOME`, no `XDG_CONFIG_HOME`. Sessions: `PI_CODING_AGENT_SESSION_DIR`, else the settings' `sessionDir`, else `<agent dir>/sessions`. **A relative `sessionDir` resolves from the working folder** (`normalizePath`), not the agent folder.
- With no model configured, `get_state`'s `model` is a stub (`id: "unknown"`, `provider: "unknown"`) and `get_available_models` is empty; the bridge offers no model option then.
- Trust as PiG's: `<agent dir>/trust.json`, `defaultProjectTrust`; RPC mode can't ask.
- Skills as PiG's, with `.pi` for `.pig`. Seen on get_commands: the project's only once trusted; a project's `-skills/<folder>` in the cwd's `.pi/settings.json` turns off `.agents/skills/<folder>`, from that folder only (from a subfolder, with no `.pi` of its own, it stays on); `!<glob>`; in your settings `-skills/<folder>` and `-<absolute path>`; a `SKILL.md` without a description isn't loaded.
- A version check goes to `pi.dev` unless `PI_SKIP_VERSION_CHECK` is set, and install and update telemetry unless `PI_TELEMETRY` says no. Nushi sets neither: they're the user's settings.
- Project trust came in 0.79.0 (changelog), `get_entries` in 0.80.3, `agent_settled` in 0.80.4.

**Not run:** extensions' dialogs, images, steering, a compaction that compacts, a real model. The protocol is PiG's, and those pass on the fake pi.

## Moving a session

`--fork`, seen with Pi 1.4.0 and 1.9.1 on 2026-12-11 from npm (`--ignore-scripts`, a throwaway prefix), a dev daemon with its data folder, `HOME` and agent folder in throwaway folders, `env -i`, and `tools/fakemodel` behind a logging proxy on loopback with a dummy key; and in 1.4.0's and 1.9.1's `main.js` and `session-manager.js`. A chat's move (ADR 0014) runs it.

- `pi --mode rpc --fork <file>` (since 0.60.0, by its changelog) starts on a copy of the session in the process's own folder: a new id, a header `{type: "session", version, id, timestamp, cwd, parentSession}` with `cwd` the process's folder as Node reads it (its real path: `/private/tmp/…`, not `/tmp/…`) and `parentSession` the source's path, then every entry of every branch, ids kept, written at once (before RPC mode answers anything). The source isn't written (its checksum unchanged), but see the torn line below.
- `--session <file>` of a session from another folder runs in the header's folder, whatever the process's folder (a `bash pwd` printed the old one), so the move can't be `--session` and `clone`.
- The fork runs in the new folder: `bash pwd` printed it. Every earlier message reached the model on the first prompt after the move. Pi 1.9.1 appends a new stored `system` message whose `sections.cwd` is `<cwd>…</cwd>` of the new folder on that prompt (the copied one names the old folder); 1.4.0 has no stored system message.
- The fork later resumes in the new folder with `--session` (after a daemon restart: the whole history, `pwd` the new folder), and the original still resumes in its own folder, without the turns made after the move.
- A sessions folder that can't be made: pi exits 1 before RPC mode, saying `Error: EACCES: permission denied, mkdir '<sessions folder>'` on stderr; nothing written.
- A line that isn't JSON is passed over when a session is read (a last line torn as it was written included), so the fork lacks it. **Pi 1.9.1 repairs such a last line as it reads the file**, the `--fork` source's too: it appends `\n` (nothing else) to the source. 1.4.0 doesn't.
- `--fork` refuses `--session`, `--continue`, `--resume` and `--no-session` beside it; `--fork <id>` (not a path) finds the session in any folder, but Nushi passes the path, as an id prefix could match another.
