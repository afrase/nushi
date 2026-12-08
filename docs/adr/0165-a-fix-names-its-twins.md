# 0165. A fix names its twins

Status: accepted, 2026-12-08; proposed in pull request 163.

## Context
Some logic is copied on purpose and stays copied: each agent's bridge, each agent's MCP writer, GitHub's and Jira's clients, a rule the app and the daemon both keep. The 2026-12-08 review found that a fix tends to land in the copy where the bug was seen and nowhere else: Ante never got Pi's handling of a dead program, Pi never got Ante's Stop that interrupts only its own turn, jsonsettings was hardened and the TOML, YAML and JSONC writers were not, cmd/nushid's Windows owner check missed regularfile's nil-owner guard. A rule in AGENTS.md alone did not stop it.

## Decision
- **A list of named groups.** `tools/twins/twins.txt` holds each group as its siblings' files and the declarations in them (a Go name or `Type.method`, a Dart top-level name, a Makefile target), with a `seen:` line for the commit or review item that shows the drift or the rule written down as shared. A group earns its place by evidence.
- **The check.** `make twins` (in `make check`) and CI's Twins job, on every pull request and push, fail a change that changes the code of some siblings of a group and not the others, until a commit of the change says `Twins: <group>: <what was done for the others>`. Comments, spacing, tests, renames that keep the code and merges don't count. A pull request is judged on its merge commit, so the list is read as main will have it.
- **The list can't rot or be edited around.** Every file and declaration it names must be at the head. What a change takes out of the list (a group, a sibling, a file, a declaration) needs a Twins line for that group too.
- **The escape** is the one line, which a reviewer reads. Nothing else switches the check off.

## Measured
Judged commit by commit against the list of 2026-12-08, 17 of main's last 300 commits would have stopped (the review's own fixes among them) and 45 of the last 3000. A `per-os` family (every `_darwin.go`, `_linux.go`, `_windows.go` and `_unix.go` of one stem) was tried and dropped: on the first list it raised the 3000 from 46 to 69, 23 of them stopped on it alone, nearly all platform-only by design, and it missed the Windows owner drift it cited, which a named pair caught. Groups whose copies became one piece of code (the config writers, the capped writers, others' text, the Windows owner check) left the list.

## Consequences
- A fix to one copy costs one line in a commit message, or the fix in every copy.
- A new agent kind, config format or service joins its groups in the commit that adds it; nothing notices a copy left out (`docs/agents/common-changes.md` lists the groups an agent joins).
- A squash-merged pull request keeps its commits' messages in the squash's body (the repository's squash message is the commits' messages), so its Twins lines answer on main's push too; a squash whose message drops them fails main's Twins job.
- Drift between app views and helpers copied by hand is out of reach; those are fixed by sharing the code.

## Alternatives considered
- Marker comments in the copies: a marker can be deleted with its code and nothing notices; a named declaration that goes fails the list's own test.
- Path patterns and file families: they stop changes that are one-sided by design and teach throwaway lines (the `per-os` measurement above).
- Line ranges: code moves inside its file freely.
- Sharing every copy: the right fix where the copies can be one piece of code, and the review proposes it for several; the bridges and the formats' writers stay separate on purpose.
