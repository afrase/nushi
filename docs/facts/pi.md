# Pi facts

PiG ports Pi’s RPC mode. See [PiG’s facts](pig.md) for shared behaviour.

## Agent facts (Pi 1.4.0, 2026-11-01, through the bridge)

Sources include bundled documentation and ACP tests through `nushid pi-acp`. The tests used `@earendil-works/pi-coding-agent` 1.4.0 from npm (`--ignore-scripts`), a clean environment, temporary `HOME` and a local OpenAI-compatible fake.

The bridge handled initialization, session creation, model selection, streaming, usage, `bash`, `write` and `_pi/context`. Listing, `/name`, closing, loading with replay and timestamps, and both whole-session and message forks worked.

An early `/compact` returned "Nothing to compact (session too small)". Successful compaction, extension dialogs, images and steering passed only with fake Pi in these tests. No real model ran.

### Installation and state

- `pi --version` printed only `1.4.0`. Both installation methods require Node 22.19 or later. The installer can supply Node.
  - `curl -fsSL https://pi.dev/install.sh | sh`
  - `npm install -g --ignore-scripts @earendil-works/pi-coding-agent`
- Pi uses `PI_CODING_AGENT_DIR` or `~/.pi/agent`. It ignores `PI_HOME` and `XDG_CONFIG_HOME`.
- Session storage follows `PI_CODING_AGENT_SESSION_DIR`, then `sessionDir`, then `<agent dir>/sessions`. `normalizePath` resolves a relative `sessionDir` from the working folder.
- Without a configured model, `get_state` returns a stub `model` with `id: "unknown"` and `provider: "unknown"`. `get_available_models` returns nothing. The bridge omits the model option.
- `PI_SKIP_VERSION_CHECK` suppresses checks against `pi.dev`. `PI_TELEMETRY` controls install and update telemetry. Nushi sets neither.

### Trust and skills

Pi uses `<agent dir>/trust.json` and `defaultProjectTrust`. RPC mode cannot ask for trust. The changelog dates project trust to 0.79.0, `get_entries` to 0.80.3 and `agent_settled` to 0.80.4.

Pi uses `.pi` where PiG uses `.pig`. In get_commands, project skills appeared only after trust.

- In the working folder’s `.pi/settings.json`, `-skills/<folder>` disabled `.agents/skills/<folder>`. The skill remained active from a subfolder without its own `.pi`.
- The checks also covered `!<glob>` and user exclusions by `-skills/<folder>` or `-<absolute path>`.
- Pi skipped `SKILL.md` files without a description.

## Moving a session

Nushi uses `pi --mode rpc --fork <file>` from the destination folder (ADR 0014). Pi added `--fork` in 0.60.0. With `--session <file>`, `bash pwd` still reported the original folder, so `--session` followed by `clone` cannot move a chat.

The 2026-12-11 checks covered Pi 1.4.0 and 1.9.1 from npm with `--ignore-scripts`. They used a temporary prefix, isolated daemon data, home and agent folders, `env -i` and `tools/fakemodel` through a loopback logging proxy. The tests used a dummy key. Source checks covered `main.js` and `session-manager.js` in both versions.

### What the fork preserves

- Before RPC replies, Pi writes a new ID and header `{type: "session", version, id, timestamp, cwd, parentSession}`. `cwd` uses Node’s real path (`/private/tmp/…` for `/tmp/…`). `parentSession` holds the source path.
- Pi copies all branches and keeps entry IDs. The first prompt included every earlier message. `bash pwd` confirmed the destination.
- Pi 1.9.1 appends a `system` message on that prompt. Its `sections.cwd` contains `<cwd>…</cwd>` for the destination. The copied message still names the old folder. Pi 1.4.0 stores no system message.
- After daemon restart, `--session` resumed the full copy in the destination (`pwd`). The original resumed in its own folder without subsequent turns.

### Failure cases

- A normal fork left the source checksum unchanged. Both versions skip invalid JSON lines, including incomplete final lines. **Pi 1.9.1 appends `\n` to an incomplete final line in the source.** Pi 1.4.0 leaves it alone.
- If Pi cannot create the sessions folder, it exits 1 before RPC and writes no session. stderr reports `Error: EACCES: permission denied, mkdir '<sessions folder>'`.
- `--fork` rejects `--session`, `--continue`, `--resume` and `--no-session`. `--fork <id>` searches across folders. Nushi passes a path because an ID prefix can match another session.
