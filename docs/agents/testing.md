# Testing

Use the relevant sections for what tests run against, the helpers to use, how to run them, and how UI is checked. The test rules every task obeys (invented sample data, a made-up vendor key joined from two parts, real data) are in [`AGENTS.md`](../../AGENTS.md); goldens' list, renders' details and CI's shards are in [`docs/development.md`](../development.md).

## Fakes, never the real thing

Go features are tested against fakes of their interfaces (`internal/features/chats/fake_test.go`; chats' real-git tests are `TestRelatedRefusesAForgedList`, what git lists from a gitdir an agent rewrote, and `related_gone_test.go`'s, what it lists once a worktree is gone), the API end to end against the fake agent (`internal/acptest`, `internal/e2e`), HTTP clients against recorded `testdata/`.

What a chat makes of an agent's updates is pinned in `internal/features/chats/testdata/updates`: a script of updates for each agent, and under each line every event, copy, save and meter call that came of it (`TestUpdateScripts`; `go test ./internal/features/chats -run TestUpdateScripts -update` rewrites them, and the diff is what changed). A new kind of update gets a line there.

The app's tests use `FakeDaemon` (`app/test/fake_daemon.dart`: chats, agents, recorded requests, `chatItems`, what GetChat answers for each chat, `answer` for the rest, and `on` to put an answer in front of the one before; `agentSays`, `userSays`, `wrote` and `mcpCall` build a transcript's items; `fake_shells.dart` adds a chat's terminals); call `loadFonts` in `setUpAll` for goldens.

## Temp data only

Go tests use `t.TempDir()`; an app test process makes its own data folder (`nushi-test-…` in the temp folder, even with `NUSHI_DATA` set) and deletes it when its tests end. The assistant's `~/.nushi` is named only in `internal/features/assistant/where.go` (`testcheck`'s `TestOnlyTheAssistantNamesNushisFolder` checks it); that package's TestMain refuses a `~/.nushi` outside the temp folder, and a test daemon keeps the home in its data folder unless the test gives `daemontest.Leaves.UserHome`, which must be a temp folder.

**Nothing a test checks may lean on the temp folder's path**: its length and its words differ by system and by run (`/tmp/…` on Linux, `/var/folders/…` on the Mac), so a size, a cut or a sort order that counts the path's bytes passes on one and fails on the other. Make the test's own data carry the size.

## The app's test helpers

They are `app/test/harness.dart`'s, with `renders.dart`'s, which it exports:

- `openApp` (the app on a fake's chat `c`, at a size and brightness, settled), `viewport` (the window's size, pixel ratio and brightness, put back after the test), `themed` (a widget on its own in a plain app of the theme).
- `startPhone` (a paired phone on a fake daemon, started, with no native edge: `PhoneNative` throws where the phone reaches one; its window 390×844 at 2× unless given a `size`, `ratio`, `brightness` or safe area `insets`, Reduce Motion on with `still: true`, unpaired with `paired: false`), `iPhones` (the iPhones phone tests run on, each screen with its safe area), `closeView` and `endPhone` (the app gone and its timers ended), `pairedRecord` (a paired phone's record).
- `untilReal` (a poll on the real clock for an isolate's work, never a fixed wait), `narrowing` (the window narrowed as a point at a time would check it: every 8th width, then every width where the widget tree changes, walked again from the start).
- `render` (a PNG to look at, below), `rendering`, `renderThemes`, `lightCopy` and `renderTest` (what runs only when it writes them; `rendersOnly` in a file of only `renderTest`s, one skipped test saying so, so `flutter test` on it passes), `withRealShadows` (shadows as the app draws them, for a picture that's looked at), `expectTextInside` (no text past the window's edge).
- `onMac`, `onLinux`, `onPhone` and `macAndLinux` (a test's platforms), `frames` (a path frame by frame, or a loop a test turns on: a spinner stands still in tests, so `pumpAndSettle` settles a busy chat), `press` (a key with modifiers held: `cmd` the app's command key as `conventions` has it, or `ctrl`, `shift`, `alt`), `pressEnter` (Enter with keys held, one frame), `addMouse` (a mouse pointer for hovers and cursors, gone when the test ends), `tempDir` (a temp folder of the test's own, deleted when it ends), `buttonLabeled` (a `Button` by the label it shows: its running words while its call runs) and `shownLabel` (what one shows), `clipboardCopies` (what the app copied, in order, and what a paste reads), `viewItems` and `viewMenuLabels` (the View menu's items, and their labels after a pick), `decodeImages` (every image in the tree decoded, on the real clock) and `msAgo` (a time before `fixtureNow`, as the daemon sends it); `readSaved()` reads `app.json`.

The transcript's scroll has `app/test/transcript_scroll_fixture.dart`'s `transcriptScroll`, `firstShownItem` and `topOf` (the transcript's scroll, the first item whose top shows, and where an item's top is); the composer has `app/test/composer_fixture.dart`'s `composerBox` (the card around its text and controls) and `typingInComposer` (the app on a chat of its own, its composer's field tapped).

A read-only file's view has `app/test/shown_source.dart`'s helpers: `CodeViews` (`codeViews`, `macCodeViews`) runs a test in sumi's code view and in `SourceView`, as `codeTextReadOnly` picks until re_editor goes (ADR 0156); `shownView`, `readOnlyView`, `lineOf`, `pointAt`, `tapSource` and `shownSource` find, build, tap and read either view (the code view paints its text, so `find.text` can't see it); `settleSpans` and `flushWork` run its queued work (the test's `SyncExecutor`) before a golden or a render; `cjkFallback` loads sumi's CJK test subset so Japanese code draws in a golden or render; `menuItem` and `menuItemOn` read the rows of a source's right-click menu.

A file being edited has `app/test/file_edit_helpers.dart`'s driver of both editing engines while the New code editor switch lives (ADR 0156, until S6): `onMacEngines` and `onLinuxEngines` run a test on re_editor and again on sumi's editor (`onNewEngine` says which), and `typeIn`, `composeIn`, `commitIn`, `placeCaret`, `selectionOf`, `tapEditor` and `highlightedIn` work on either. Text reaches sumi's editor only through the text input channel, as an input method sends it (`app/test/ime_helpers.dart`: `typeDeltas`, `compose`, `commit`), never as keys sent to a running app.

**Any order**: a test passes in any order (CI shuffles each file's): what one leaves that the next could see (a top-level value, a file in the test's data folder) is put back for every test in `flutter_test_config.dart`'s `startAfresh` (which empties the data folder but `app.json`, so a file needs no line there), not by the test after it, and a tap that misses its widget fails the test.

**The clock**: the app's `clock` (`app/lib/text/clock.dart`) stands at `fixtureNow` in every test: what shows an age or a time reads it, not `DateTime.now()`, and a test's data counts from `fixtureNow`.

## Go's test helpers

They are `internal/testcheck`'s: `NoErr`, `JSON` (a value marshalled, or the test fails), `Write` (0600, folders 0700), `Eventually` (every 10 ms, 5 s at most), `Wait` (`Eventually`, failing the test with what it waited for), `Lacks` (a missing program or capability: a skip, a failure in CI), `Git` (without the user's git config), `PutBranch` (a worktree on a branch git can't make), `Fifo`, `NamesRoots` (a skills reader's `About` names each of its roots, and only those), `Link` (a symlink, its folders made) and `RunInTempHome` (a TestMain with HOME and XDG_CONFIG_HOME temp folders, XDG_DATA_HOME, XDG_CACHE_HOME and each agent's home variable unset, and no global or system git config): the TestMain of every package whose tests read a home, an agent's folders or through git or a login shell, and of a new one that does).

- A package keeps at most a wrapper of one, on `Wait` (chats' `eventually`, under the chat's lock, and `idle`; e2e's `until`).
- A chats test makes its service with `newService` (`fake_test.go`), whose work ends with the test; its agent is a `model.HarnessInfo`, a plain ACP agent, or `testHarness`, Claude's, and it opts into a capability by embedding that capability's fake.
- Tests never run a `Local`, but for `internal/e2e`'s Claude kinds, which read Claude's transcripts (search) and workflows' files with `claudehistory.Local` in the test daemon's own Claude config folder: those readers look at files only, not this machine's processes.

## Running the tests

Run only the tests relevant to the change locally, or push and use GitHub Actions. For example, run `go test ./tools/test-shards` for the shard tool or `cd app && flutter test test/controls_test.dart` for control behavior. Run the complete local suite (`make check`) only when the user asks for it.

- `make test-go`: Go with `-race` and `-timeout 5m` (CI adds `GOTESTFLAGS=-shuffle=on`; a failure's log has the seed for `-shuffle=<seed>`). CI runs the full race suite on Linux and Mac-specific packages on macOS. For individual test timings and Linux setup see [`docs/development.md`](../development.md)'s CI.
- `make stress`: the Go tests the change touches (from `BASE`, `origin/main` by default, to the working tree), many times, with `-race`, uncached, in rounds: each a `go test` in its own shuffled order, handed to the next free worker, so a package's rounds run side by side and under load. A package whose code, tests or `testdata` the change touches runs whole, 6 to 10 times by its time in `tools/stress/times.tsv`, and each test the change adds or changes (a test function git's diff adds or has a hunk in) runs by name too, 20 times at `-cpu 1,4`; a package with no tests of its own (`internal/acptest`, a test kit, generated code) runs the suites of the packages that import it; `internal/e2e` runs too when a package it imports changed its code. Use it locally to investigate a race or a flaky test in the change. It's planned to about 5 minutes and prints what that cut; a failure prints its seed and the `go test` line that runs it again. `STRESSFLAGS=-plan` prints the plan only. CI's stress job runs it on Linux on every pull request and push; `make stress-all N=<runs>` runs every package, as the nightly Stress workflow does, which opens or updates an issue for each failing test.
- `make test-packages`: each Dart package, in random order within each file for `sumi`; where Chrome is found, `noise`, `daemon_transport` and `sumi` also run in it (`sumi`'s core tests compiled once with dart2js through the generated `test/core_web.dart`, and its widget test folders by path; `test/vm` never). `PARTS=other`, `sumi-vm` or `sumi-web` runs one part, as CI's three jobs do. `make test-web`: the web app in Chrome (skipped without one).
- The app: `make test-app SET=macos` runs the golden and Mac font tests, `SET=linux` the rest, split by `app/test/timings.tsv`, slowest first; `make test-timings RUN=<id>` rewrites the table from a CI run's app shards; `FLUTTER_TEST_FLAGS=--concurrency 3`; CI adds `--test-randomize-ordering-seed=random`, each file's tests in a random order, and a failure's log has the seed to pass in its place.
- `make test-window`: the Mac window's placement maths (swiftc, no window).

## Goldens

- **Where they run**: one macOS job compares `app/test/goldens` and tests the Mac's emoji font. Put pixel comparisons in dedicated test files so the same view's interactions and layout run on Linux. `onMac` selects the platform Flutter simulates, regardless of host.
- **What to commit**: the main paths and shared controls in both themes ([the list](../development.md#goldens-and-renders)). For feature states use assertions and optional renders. `cd app && flutter test --update-goldens test/<file>` rewrites a file's images.
- **`make golden-diff`**: each golden changed against `BASE=<ref>` (default `HEAD`; `TO=<ref>` instead of the working tree): size, changed box and pixel count, identical boxes grouped, outliers listed. `ROWS=0-44` fails on a change outside those rows; a changed size always fails.
- **Before committing**, run `make golden-diff`: every change must be inside the area you meant to change. Open every changed window golden, one in each group of identical changes plus every outlier, and say in the commit or report how many you opened.

## Renders: UI is looked at, full size

- For new views and material changes to layout or appearance, render the affected sizes (desktop around 1700 and 720 wide, phone at 390×844, 430×932 or landscape) with `render` and `make renders TEST=test/<file>_test.dart` (PNGs in `app/build/renders`, never committed), and read the PNGs.
- A render is not a test: checks run once, in dark, and a light copy or a picture-only test runs only when rendering (`renderThemes`, `lightCopy`, `renderTest`; [`docs/development.md`](../development.md)'s Goldens and renders); assert key positions (a bar's trailing buttons at its edge, nothing clipped).
- In a `Row`, never a `Flexible` beside a `Spacer` (it takes half the free width): put the flexible part in an `Expanded` row of its own (`github_wide_test.dart`).

## Live tests

They run only with their variables set: `NUSHI_GITHUB_LIVE` (the throwaway repository `afrase/nushi-gh-test`), `NUSHI_JIRA_TEST_SITE`/`_EMAIL`/`_TOKEN`, `NUSHI_KEYCHAIN_TEST` (on the Mac a keychain the tests make in a throwaway `HOME`, never the login keychain), `NUSHI_CODEX_LIVE=1` (`internal/codexmcp`: the `codex` on `PATH` on a throwaway `HOME` and `CODEX_HOME`, sign-in tokens in a file there, never the Keychain; its stdio server is the test binary serving `internal/mcpserver`).
