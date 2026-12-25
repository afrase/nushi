# Conventions

Read this before you write Go or Dart, comments or docs in Nushi: how code is written here, what words it uses, and where each kind of writing goes. The rules every task obeys (commits, pushing, real data) are in [`AGENTS.md`](../../AGENTS.md).

## Go

- **Style**: plain functions and small interfaces declared by their user; errors wrapped with `%w` and context, returned as `connect.NewError` with a fitting code at the API; `log/slog` with key-value attributes (never a token, a prompt or a user's text); contexts passed down, processes started under one (`procgroup`); files written whole (`atomicfile`).
- **Locks hold memory**: a mutex covers memory only: copy under it, run I/O (a file write, an fsync, a process, a PATH or keychain lookup, the network) outside it, and write back under it only if what was copied is still current (the same pointer or generation), else drop it. Writes whose order matters take a writer-only mutex, before the memory lock and never inside it (servers' `recordMu`); a lock held across I/O on purpose says why beside it.
- **Typed messages, not maps**: a message the code builds or reads (JSON-RPC, an agent's protocol, a file Nushi owns) gets a struct with json tags, and a one-of message (one key naming the variant) a small type per variant. A `map[string]any` hides the shape from the compiler and the reader, and the next change copies it. It stays only behind a named type, with a comment saying why, where unknown keys must survive a round trip (another tool's config file Nushi edits, an agent's `_meta` passed through) or the library's own type is a map (acp's `Meta`), built and read only in small typed functions named in `tools/go-rules/open-maps.txt` with why (Nushi's own `_meta` keys in `model`'s `meta.go`), and passed on by its name elsewhere (`make lint-go` fails on a literal, an index or a range of one anywhere else, under any name). Tests may use maps.
- **Subcommands live in one table**: `nushid`'s subcommands (the bridges, the Go agents, `tools-mcp`) are rows in `cmd/nushid/subcommands.go`'s `subcommands`, looked up once from `os.Args`; a new one is a row there and in `TestSubcommands`, never another `os.Args` check in `main`, so the daemon's own arguments are read in one place.
- **No `Main` outside `package main`**: a package run as a subcommand exports a function named for what it does (`ante.ServeBridge`, `mcpserver.ServeDaemon`) that takes its streams and inputs and returns an error or an exit code if it can fail; `os.Exit`, `os.Args`, `os.Stdin` and `log.Fatal` stay in package `main` (`cmd/`'s commands, and test programs such as `acptest/fakeagent` and `e2e/noisepeer`). So the package is testable on pipes and buffers, and one place decides how the process ends. `tools/go-rules` fails on a `Main`, or one of those four, outside package `main`.
- **Ports are rewrites**: code taken from another language (claude-agent-acp's JS, the Python SDK, a vendor's CLI) is written as idiomatic Go, not translated line by line: typed structs over maps (above), small types with methods over closure chains, errors as values, `switch` where it reads better than tables of funcs, no getters, option bags or utils packages. Keep the behaviour, not the source's shape.

## Dart and the UI

- **UI**: read [`docs/design.md`](../design.md) before any UI work: the tokens, the shared components, the patterns and the house rules; update it in the same commit when a UI rule changes. `tools/design-check` (in `make lint-dart`) and `make gallery` hold it.
- **Dart**: `very_good_analysis`; state in `ValueNotifier`s and the `Daemon` `ChangeNotifier`; colors only from `theme/tokens.dart`, corners only from `NushiTheme`'s radius tokens (`tag`, `control`, `card`, `panel`, `pill`, `inner`; ADR 0110, `tools/design-check` checks), text only at the type scale's sizes (`docs/design.md`'s Type), surfaces told apart by fill (`window`, `base` a pane, `raised` a card, `lifted`, `codeBlock` code's sunk surface), a hairline (`line`) only as a divider and never a colored stripe down a side (ADR 0111), controls only from `controls.dart`; one file per view or part.
- **What's kept across a relaunch or a daemon restart lives in its own file**, one per kind: where the window was (`where_you_were.dart`), a chat's look (`chat_looks.dart`), the transcript's scroll anchor (`scroll_anchor.dart`, `transcript_anchor.dart`), the Changes view's place (`changes_place.dart`) and a diff's (`diff_places.dart`), the transcript's folds (`folds.dart`), a Files pane file's place (`file_places.dart`) and folds (`file_folds.dart`), a pull request's tab, file and folds (`pull_tabs_kept.dart`), the GitHub and Jira views' pages (`github_place.dart`, `jira_place.dart`), where plain lists and pages were scrolled (`kept_scrolls.dart`), kept drafts (`drafts.dart`), each with its pref in `settings.dart`; in the daemon, one file per kept thing. A view or a feature path calls it with one line where it opens, is left or changes: no restore-specific fields, flags or branches in views, nor in a chat's resume, sleep and close paths.
- **A key handler over a text field leaves an input method's keys alone while it composes**: one that acts on ⏎, Esc, Tab, Space, Backspace or an arrow starts with `composingKey(e)` (`composing.dart`), or has `ComposingKeys` (or `leaveComposingKeys` on its `Focus`) between it and the fields; else ⏎ that confirms a Japanese candidate sends (ADR 0147).
- **A press's handler returns its Future** (`onPressed: () => cleanUp(…)`, never wrapped in `unawaited`), so its control guards it, shows it busy and shows its error (ADR 0153); one that has nothing to wait on returns nothing, and one that waits on the user, not on work (the system's file panel), drops it (`() => unawaited(…)`, marked `// design: <why>`: `tools/design-check` fails on `unawaited(` or `.ignore()` in a press's argument). The Future must end: a control waits on it.

## Comments and words

- **Comments** are plain sentences that say what a thing is and why, not what the next line does; they name the ADR or `docs/facts` page behind a choice (a commit's short sha only when a pointer to the change itself is needed; never a step number). Types, functions and settings carry a doc comment saying so (lint requires them only in `noiseconn` and `relay`, which could be published).
- **Words**: [`docs/glossary.md`](../glossary.md) names Nushi's parts and ideas for the UI, the code and the docs (the details panel is made of widgets, a side pane isn't a side chat). A new user-facing term goes there first, and everything uses its word; an old word goes under its Synonyms, and code that still says it under Renames to do.

## Twins

Some logic is copied on purpose and stays copied: each agent's bridge, each config format's writer, GitHub's and Jira's clients, a system's file, a rule the app and the daemon both keep. Before fixing one, look for the same logic in its siblings and say in the commit what was done for each (why, and the measured cost: [ADR 0165](../adr/0165-a-fix-names-its-twins.md)). `tools/twins/twins.txt` lists the known groups. `make twins` (in `make check`, and CI's Twins job on every pull request and push) fails a change that touches some siblings of a group and not the others, until one of its commits carries a line:

```
Twins: <group>: <what was done for the others, in a few words>
```

For example `Twins: bridge-cancel: pi fixed in the next commit`, or `Twins: skill-files: opencode checked, it already refuses it`. The line may sit in any commit of a pull request or of a push. A change that touches every sibling needs none. Comments, spacing, line breaks, tests and a rename that keeps the code are no change; merges are never judged. A change that takes a group, a sibling, a file or a declaration out of the list needs a line for that group too, so a list edit can't switch the check off for the code beside it; a file the change renames may move in the list freely. A line naming no group, or saying fewer than three words, fails.

The check reaches only copies the list names by file and declaration: the daemon's bridges, MCP writers, settings links and skill readers, GitHub's and Jira's refusals, the lint rules per system and the rules kept in both Go and Dart. Drift between app views (a reload one pane has and its sibling lacks, the accounts pages, a double click left in one tab bar) and a helper copied by hand (a path check beside `realpath.Under`, a rule only one agent enforces) is out of its reach; those are fixed by sharing the code.

- **A new copy** (an agent kind, a config format, a system's file) goes into its groups in the commit that adds it.
- **A group** is added where a fix was seen landing in one copy only, or a rule is written down as shared: `name: what the siblings share`, a `seen:` line with the commit or review item, and each sibling's files with the declarations that hold the copy (a Go name, a method as `Type.method`, a Dart top-level name, a Makefile target). The list's test fails when a named file or declaration is gone, so code that moves takes its entry along in the same commit.
- **Copies merged into one shared piece of code** leave their group in the same commit.

## Lint exclusions

ADR 0040: a report wrong for one line takes `//nolint:<linter> // <why>` on it (or on the function's line), a Dart one `// ignore: <rule>` under a comment saying why; a path exclusion in `.golangci.yml` or a rule off in `analysis_options.yaml` only with the reason beside it. The whole rule: [`docs/development.md`](../development.md)'s Lint exclusions.

**Flutter's Material and Cupertino libraries** come only through the package's own `flutter_ui.dart` (`package:nushi/flutter_ui.dart` in the app, `package:markdown_view/flutter_ui.dart` in `packages/markdown`), never `package:flutter/material.dart` or `cupertino.dart` directly. Flutter 3.50 deprecates both for the `material_ui` and `cupertino_ui` packages, whose classes are copies, not the same ones, so Nushi can't move before re_editor, xterm2, flutter_markdown_plus and diff_view do; `flutter_ui.dart`'s exports hold the only ignores of that deprecation. `go run ./tools/flutter-ui` rewrites direct imports (safe to run again, as after a rebase brings new files), and its `-check`, in `make lint-dart`, fails on one, naming the file to import. Once all four have moved to `material_ui`, the two files export the new packages, the imports go to them directly, and the files and `tools/flutter-ui` go.

## Docs

Where each kind of writing goes:

- **A change people see** belongs in the relevant reference page, such as `docs/chats.md`. Update that page in the same commit. Reserve `docs/wiki/Home.md` for features people might miss. Use the app's exact labels and keep each tip short. If a change affects an existing tip, update it in the same commit.
- **A decision someone might undo** gets an ADR (`docs/adr/`, a page at most, one line in its README), never restated elsewhere.
- **A vendor's behaviour** goes in `docs/facts/`.
- **A security-sensitive change** adds or updates its entry in the right page under [`docs/security/`](../security/), in the entry format, in the same commit ([How to add an entry](../security.md#how-to-add-an-entry); the rule is in `AGENTS.md`).
- **A new dependency** goes under [`docs/development.md`](../development.md)'s Dependencies.
- **A plan** is a [GitHub issue](https://github.com/afrase/nushi/issues) with its area and size labels, an open decision goes in [`docs/roadmap.md`](../roadmap.md), nowhere else.

A gap is checked against the code before it's written down, the commit that ships a plan's work closes its issue (`Closes #N`), and a decision's entry goes in the same commit as its work.
