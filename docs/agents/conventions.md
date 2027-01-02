# Conventions

See [`AGENTS.md`](../../AGENTS.md) for commits, pull requests and data protection.

## Go

Use plain functions and small interfaces. Declare each interface in the package that consumes it. When porting code, preserve behaviour with Go types, methods, errors and `switch` statements. Avoid closure chains, option bags, getters and utility packages.

- Wrap errors with context and `%w`. At the API boundary, return `connect.NewError` with the appropriate code.
- Use `log/slog` with key-value attributes. Never log tokens, prompts or user text.
- Pass contexts to callees. Start processes under a context with `procgroup`.
- Write whole files with `atomicfile`.

### Locks

1. Copy state under the memory mutex.
2. Release it before file operations, fsync, process calls, PATH or keychain lookups and network requests.
3. Reacquire it before applying results. Discard results if the pointer or generation changed.

For ordered writes, acquire a separate writer mutex **before** the memory mutex. See `recordMu` in servers. Document any deliberate lock across I/O beside the lock.

### Messages

Use structs with JSON tags for RPC, agent messages and Nushi files. Give each variant its own type.

Reserve `map[string]any` for tests, library types such as ACP `Meta` and data that must retain unknown keys. Examples include external configuration and agent `_meta`.

- Outside tests, use a named type. Document why it must remain open.
- Limit construction and access to small typed functions. List each declaration and reason in `tools/go-rules/open-maps.txt`.
- Pass the named type elsewhere. `make lint-go` detects literals, indexing and ranges through aliases too. See `model`’s `meta.go` for Nushi’s own keys.

### Subcommands

Register each `nushid` subcommand in `subcommands` in `cmd/nushid/subcommands.go` and in `TestSubcommands`. This includes bridges, Go agents and `tools-mcp`.

Keep `Main`, `os.Exit`, `os.Args`, `os.Stdin` and `log.Fatal` in `package main`. `tools/go-rules` checks production code. The same convention applies to `cmd/` and test programs such as `acptest/fakeagent` and `e2e/noisepeer`. Export a function such as `ante.ServeBridge` or `mcpserver.ServeDaemon`. Accept streams and inputs as arguments. Return an error or exit code on failure.

## Dart and the UI

Follow `very_good_analysis`. Keep state in `ValueNotifier` instances and the `Daemon` `ChangeNotifier`. Give each view or part its own file.

Use [shared controls and tokens](../design.md) from `controls.dart` and `theme/tokens.dart`. Follow the type scale and `NushiTheme` radii (`tag`, `control`, `card`, `panel`, `pill`, `inner`, ADR 0110). Distinguish surfaces by fill (`window`, `base`, `raised`, `lifted`, `codeBlock`). Use `line` for dividers and avoid coloured stripes (ADR 0111). Update `docs/design.md` with any rule change. `make lint-dart` runs `tools/design-check`. Inspect controls with `make gallery`.

### Restoring state

Keep each kind of saved state in its own file, including in the daemon. Register its app preference in `settings.dart`. Call the helper when a view opens, changes or closes. Keep restore flags and branches out of views and chat lifecycle paths.

| State | Files |
|---|---|
| Window and chat appearance | `where_you_were.dart`, `chat_looks.dart` |
| Transcript position and folds | `scroll_anchor.dart`, `transcript_anchor.dart`, `folds.dart` |
| Changes and diffs | `changes_place.dart`, `diff_places.dart` |
| Files | `file_places.dart`, `file_folds.dart` |
| Pull requests, GitHub and Jira | `pull_tabs_kept.dart`, `github_place.dart`, `jira_place.dart` |
| Scrolling and chat drafts | `kept_scrolls.dart`, `drafts.dart` |
| Desktop drafts before a chat exists | `desktop_drafts.dart` (restore and autosave), `local_drafts.dart` (storage) |

### Input

During text composition, leave Enter, Esc, Tab, Space, Backspace and arrows to the input method. Otherwise, confirming a Japanese candidate can send the message (ADR 0147). Check `composingKey(e)` from `composing.dart` first. Alternatively, insert `ComposingKeys` between the handler and fields or use `leaveComposingKeys` on `Focus`.

Return a Future that completes, for example `onPressed: () => cleanUp(…)`. The control prevents repeated presses and shows progress and errors (ADR 0153). Synchronous handlers return nothing. For user input such as a file picker, explain `() => unawaited(…)` with `// design: <why>`. Otherwise the checker rejects `unawaited(` and `.ignore()` in press arguments.

## Comments and words

Document types, functions and settings. Explain purpose and rationale. Cite the ADR or `docs/facts` page. Use a short commit hash only to identify a specific change. Omit step numbers. Lint requires doc comments only in `noiseconn` and `relay`.

Add new UI terms to the [glossary](../glossary.md) first. Use those names in code and docs. Record old terms under Synonyms and remaining code references under Renames to do.

## Twins

Before fixing a bug, check sibling agents, formats, platforms and services. Describe the result for each in the commit ([ADR 0165](../adr/0165-a-fix-names-its-twins.md)).

`make twins` checks `tools/twins/twins.txt` in `make check` and on every push and pull request. If you change only some members of a group, include this line in any commit in the range.

```
Twins: <group>: <what was done for the others, in a few words>
```

Name a valid group and give at least three words of explanation. Examples include `Twins: bridge-cancel: pi fixed in the next commit` and `Twins: skill-files: opencode checked, it already refuses it`.

- Changing every sibling requires no line. The check ignores comments, formatting, tests, merges and renames that preserve code.
- Removing a group, sibling, file or declaration from the list requires a line for that group. A renamed file can move with its entry.
- Add new copies and move entries in the same commit as the code. The list test rejects missing files and declarations.
- Create a group for observed drift or a documented shared rule. Include `name: what the siblings share` and a `seen:` line with the commit or review. List files with Go names, `Type.method`, Dart top-level names or Makefile targets.
- When you consolidate copies, remove their group in the same commit.

The check sees only listed declarations. Share code to prevent drift between views or duplicate checks such as `realpath.Under`.

## Lint exclusions

Follow [Lint exclusions](../development.md#lint-exclusions) in [the development guide](../development.md) (ADR 0040). Explain each `//nolint:<linter> // <why>` or `// ignore: <rule>`. Document broader exceptions in `.golangci.yml` or `analysis_options.yaml`.

Import Flutter controls through the package’s `flutter_ui.dart`. The app uses `package:nushi/flutter_ui.dart` and `packages/markdown` uses `package:markdown_view/flutter_ui.dart`. Only these exports can suppress Flutter 3.50 deprecations for `package:flutter/material.dart` and `cupertino.dart`.

`go run ./tools/flutter-ui` rewrites direct imports. Its `-check` mode runs in `make lint-dart`. The replacement packages `material_ui` and `cupertino_ui` define distinct types. Wait for re_editor, xterm2 and diff_view to migrate. Then update the exports, switch to direct imports and remove the wrappers and `tools/flutter-ui`.

## Docs

Update the relevant page in the same commit as the change.

| Change | Destination |
|---|---|
| Behaviour or usage | Reference guide such as `docs/chats.md`. Keep `docs/wiki/Home.md` for short tips about features people might miss. Use exact UI labels. |
| Architectural decision | One page in `docs/adr/` and one line in its README. Link to the decision elsewhere. |
| Vendor behaviour | `docs/facts/` |
| Security impact | [Security page](../security/) in the [entry format](../security.md#how-to-add-an-entry) required by `AGENTS.md` |
| Dependency | [Dependencies](../development.md#dependencies) |
| Plan | [GitHub issue](https://github.com/afrase/nushi/issues) with area and size labels. Check the gap against code first. Close it with `Closes #N` in the shipping commit. |
| Open decision | [Roadmap](../roadmap.md) |
