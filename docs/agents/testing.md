# Testing

Follow [`AGENTS.md`](../../AGENTS.md) for invented data, fake keys and machine safety. See [development](../development.md) for CI, builds and platform setup.

## Fakes, never the real thing

| Test | Fixture |
|---|---|
| Go features | Fake the feature’s interfaces, as in `internal/features/chats/fake_test.go`. `TestRelatedRefusesAForgedList` and `related_gone_test.go` use real Git for altered or missing worktrees. |
| End-to-end API | Use `internal/acptest` with `internal/e2e`. |
| HTTP clients | Replay recorded `testdata/`. |
| Flutter | Use `FakeDaemon` from `app/test/fake_daemon.dart`. For goldens, call `loadFonts` in `setUpAll`. |

For a new agent update, add a line to its script in `internal/features/chats/testdata/updates`. `TestUpdateScripts` records events, copies, saves and meter calls. Regenerate expectations with `go test ./internal/features/chats -run TestUpdateScripts -update`. Review the diff.

`FakeDaemon` records requests. Use `chatItems` for GetChat and `answer` for other responses. `on` gives a response priority over an earlier one. Build transcript items with `agentSays`, `userSays`, `wrote` and `mcpCall`. Add terminals with `fake_shells.dart`.

## Temp data only

- Use `t.TempDir()` in Go. Each app test process creates and removes `nushi-test-…` even if you set `NUSHI_DATA`.
- Keep the assistant home inside the test daemon’s data folder or supply a temporary `daemontest.Leaves.UserHome`. Only `internal/features/assistant/where.go` names `~/.nushi`. `testcheck` checks this with `TestOnlyTheAssistantNamesNushisFolder`. The assistant package’s TestMain rejects homes outside temporary storage.
- Make fixture data determine sizes, truncation and sort order. Temporary paths vary by run and platform (`/tmp/…` on Linux, `/var/folders/…` on Mac).

## The app's test helpers

CI shuffles tests. Restore shared state in `startAfresh` in `flutter_test_config.dart`. It clears the data folder except `app.json`. A tap that misses its widget fails the test.

Build timestamps relative to `fixtureNow`. Read `clock` in `app/lib/text/clock.dart` for displayed times and ages. `DateTime.now()` bypasses the test clock.

### Widget harness

`app/test/harness.dart` exports `renders.dart`. Use the input helpers only in widget tests. Never send synthetic input to a running app.

| Task | Helpers |
|---|---|
| Open a view | `openApp` settles on fake chat `c`. `viewport` sets and restores size, pixel ratio and brightness. `themed` isolates a widget. |
| Start a phone | `startPhone` defaults to a paired 390×844 phone at 2×. Override `size`, `ratio`, `brightness` or `insets`. Use `still: true` for Reduce Motion or `paired: false` before pairing. `PhoneNative` throws on native access. |
| Phone fixtures | `iPhones` includes safe areas. `pairedRecord` supplies pairing data. `closeView` and `endPhone` stop timers. |
| Wait or resize | Poll isolate work with `untilReal`. `narrowing` checks every eighth width and revisits individual widths around tree changes. |
| Choose platforms | `onMac`, `onLinux`, `onPhone`, `macAndLinux` |
| Advance animation | `frames` steps through motion. Spinners normally stand still so `pumpAndSettle` can finish. |
| Input | `press` takes `cmd` (from `conventions`), `ctrl`, `shift` or `alt`. `pressEnter` advances one frame. `addMouse` supplies a temporary pointer. |
| Inspect controls | `buttonLabeled` finds a `Button` by its current `shownLabel`, including running text. `viewItems` and `viewMenuLabels` inspect View after a choice. |
| Files and clipboard | `tempDir` cleans up after the test. `readSaved()` reads `app.json`. `clipboardCopies` records copies in order and supplies paste data. |
| Images and time | `decodeImages` waits on the real clock. `msAgo` counts back from `fixtureNow`. |
| Render | Use `render`, `rendering`, `withRealShadows` and `expectTextInside`. Use `rendersOnly` for a file of picture-only tests so `flutter test` reports one skip. |

### Transcript and editor

- `app/test/transcript_scroll_fixture.dart` exposes `transcriptScroll`, `firstShownItem` and `topOf`. The first shown item must have its top edge in view.
- `app/test/composer_fixture.dart` provides `composerBox` for the card and `typingInComposer` for a focused field.
- In `app/test/shown_source.dart`, `CodeViews` (`codeViews`, `macCodeViews`) exercises sumi and `SourceView` under `codeTextReadOnly` (ADR 0156). Use `shownView`, `readOnlyView`, `lineOf`, `pointAt`, `tapSource` and `shownSource`. `find.text` cannot see painted text.
- Before a golden or render, drain `SyncExecutor` work with `settleSpans` and `flushWork`. Load `cjkFallback` for Japanese text. Use `menuItem` and `menuItemOn` for context menus.
- `app/test/file_edit_helpers.dart` runs re_editor and sumi with `onMacEngines` and `onLinuxEngines`. `onNewEngine` identifies the engine. Both support `typeIn`, `composeIn`, `commitIn`, `placeCaret`, `selectionOf`, `tapEditor` and `highlightedIn`.
- Send sumi input through the text input channel. Use `typeDeltas`, `compose` and `commit` in `app/test/ime_helpers.dart`.

## Go's test helpers

Use `internal/testcheck`. Call `RunInTempHome` from TestMain for packages that read home directories, agent files, Git settings or login shells. It isolates HOME and XDG_CONFIG_HOME, clears XDG_DATA_HOME, XDG_CACHE_HOME and agent home variables, and disables global and system Git configuration.

| Task | Helpers |
|---|---|
| Errors and data | `NoErr` checks errors. `JSON` fails on marshal errors. `Write` creates files with mode 0600 and directories with 0700. |
| Files | `Fifo`, `Link` for symlinks and parent directories, `NamesRoots` for exact skills roots in `About` |
| Timing | `Eventually` polls every 10 ms for up to 5 seconds. `Wait` reports what timed out. Wrap only for local needs, such as `eventually` under a chat lock, `idle` or `until`. |
| Missing tools | `Lacks` skips locally and fails in CI. |
| Git | `Git` ignores user config. `PutBranch` supplies a worktree on a branch Git cannot create. |

Create chat services with `newService` in `fake_test.go`. The service stops when the test ends. Use `model.HarnessInfo` for plain ACP or `testHarness` for Claude. Embed a fake for each capability you need.

Avoid `Local` in tests. Claude tests in `internal/e2e` use `claudehistory.Local` only to read transcripts and workflow files in the test daemon’s Claude folder.

## Running the tests

Run focused tests such as `go test ./tools/test-shards` or `cd app && flutter test test/controls_test.dart`. Leave full suites to [CI](../development.md#ci). Run `make check` locally only on explicit request.

| Target | Coverage |
|---|---|
| `make test-go` | `-race` and `-timeout 5m`. Replay a failure with `GOTESTFLAGS=-shuffle=<seed>` from the log. |
| `make test-go-ci` | CI shuffles the full race suite on Linux. Mac CI shuffles the Mac-specific packages. See [individual test timings](../development.md#test-distribution-and-replay). |
| `make test-packages` | Workspace packages. Chrome also runs `noise` and `daemon_transport` when available. [Sumi](https://github.com/afrase/sumi) runs its own VM and Chrome suites. |
| `make test-web` | Web app in Chrome. Skips without Chrome. |
| `make test-app SET=macos` | Mac goldens and Apple Color Emoji. `SET=linux-goldens` compares the same views on Linux x64 against Linux images. `SET=linux` runs the other test files. See [test distribution](../development.md#test-distribution-and-replay) for `app/test/timings.tsv`, `make test-timings RUN=<id>` and `--test-randomize-ordering-seed=random`. The default is `FLUTTER_TEST_FLAGS=--concurrency 3`. |
| `make test-window` | Window placement with swiftc, without opening a window. |

Use `make stress` for races and intermittent failures. It compares the working tree with `BASE` (default `origin/main`). `STRESSFLAGS=-plan` previews the roughly five-minute plan and its omissions.

- Changes to code, tests or `testdata` trigger 6–10 shuffled, uncached `go test` rounds with `-race`. `tools/stress/times.tsv` determines the count. Rounds can overlap.
- New or changed tests also run 20 times by name at `-cpu 1,4`.
- For packages without tests, such as `internal/acptest`, the tool runs importing suites. Changes to code imported by `internal/e2e` also trigger that suite.
- Failures include a seed and replay command. Nightly Stress runs `make stress-all N=<runs>` and opens or updates an issue for each failure.

## Goldens

Keep pixel comparisons in dedicated files. CI runs them on Linux x64 for app changes. [Mac CI](../development.md#mac-ci) runs them on a Mac, nightly and on demand. `onMac` selects Flutter’s simulated platform independently of the host.

1. Commit only [main paths and shared controls](../development.md#goldens-and-renders) in both themes under `app/test/goldens`.
2. Update both baselines. No pull request check compares the Mac images. On a Mac run `cd app && flutter test --update-goldens test/<file>`. On Linux x64 use `make test-app SET=linux-goldens FLUTTER_TEST_FLAGS=--update-goldens` for `app/test/goldens/linux/`. See [Goldens and renders](../development.md#goldens-and-renders) for the Linux CI artifact.
3. Run `make golden-diff` before committing. Compare `BASE=<ref>` (default `HEAD`) with the working tree or `TO=<ref>`. `ROWS=0-44` rejects changes outside those rows and any size change.
4. Check each changed area and pixel count against the intended change. Inspect every changed window golden, one image per identical group and every outlier. Report how many you opened in the commit or handoff.

## Renders: UI is looked at, full size

For new views or material visual changes, use `render` and `make renders TEST=test/<file>_test.dart`. Inspect the affected sizes at full resolution. Desktop widths are about 1700 and 720. Phone sizes include 390×844, 430×932 and landscape. Never commit PNGs from `app/build/renders`.

Assert positions and clipping in tests. Use `renderThemes`, `lightCopy` and `renderTest` for [additional images](../development.md#goldens-and-renders). In a `Row`, a `Spacer` beside a `Flexible` takes half the free width. Give the flexible content its own `Expanded` row (`github_wide_test.dart`).

## Live tests

Use fake credentials unless the user explicitly authorizes real ones. These variables enable live tests.

- GitHub uses `NUSHI_GITHUB_LIVE` with the disposable repository `afrase/nushi-gh-test`.
- Jira uses `NUSHI_JIRA_TEST_SITE` and the matching `_EMAIL` and `_TOKEN` variables.
- `NUSHI_KEYCHAIN_TEST` uses a temporary keychain in a temporary `HOME` on Mac. Never use the login keychain.
- `NUSHI_CODEX_LIVE=1` in `internal/codexmcp` runs `codex` from `PATH` with temporary `HOME` and `CODEX_HOME`. Sign-in tokens stay in a file there, outside Keychain. The test binary serves `internal/mcpserver` over stdio.
