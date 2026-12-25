# Common changes

Read the section for your change before you start it: each one lists every place the change touches, so none is missed. Where the code goes is in [`architecture.md`](architecture.md); how it's written in [`conventions.md`](conventions.md); how it's tested in [`testing.md`](testing.md).

## An API call

Add the rpc and its messages to `proto/nushi/v1/nushi.proto` (additive only, ADR 0004: new fields and calls, never a changed meaning), `make gen`, write the handler in `internal/api/<area>.go` against an interface the feature satisfies, and call it from the `daemon_*.dart` part it belongs to.

- Bump `api.Version` in `internal/api/api.go` and `apiVersion` in `app/lib/daemon/daemon.dart` together (`remote_e2e_test` fails when they differ).
- A call only the Mac may make goes in `macOnly` in `api.go`.
- Teach `FakeDaemon` (`app/test/fake_daemon.dart`) its answer when tests need it.

## A setting

Every preference is a setting of the settings file, `User/settings.json` (ADR 0166 and its 2026-12-16 amendment), whether a row in Settings, a menu item or a pane's option changes it; only kept state, secrets, grants, the agents' own config and the assistant's own files stay out. One entry in `internal/usersettings/list.json` (its dotted id in lower camel case, grouped by its page, group or part of the window, its type, default, bounds, a line of what it does in the glossary's words, where its control is in `row`, with `noRow` for a menu's or a pane's option, the program that applies it and its key in that program's old file), plus its row where it has one, then `make gen`, which writes the list as Dart for the app (`app/lib/gen/settings_list.dart`: Default settings and the rows' Changed mark read it). The Go and Dart tests check the list against both sides, so either alone fails.

- **One the app applies**: a `Pref` in `app/lib/settings/settings.dart` (as an app preference, below), named in `appFileSettings` (`file_settings.dart`), with converters only when the file's shape isn't `app.json`'s. Its row, menu or pane changes the pref; the link writes it into the file and the file's changes come back to it, so every view that uses it follows the pref (a listener, not a read only when it asks). One that joins after the first move goes in `settingsAddedLater`, and in the set of the API gate whose daemon first knows it (`settingsOfAllApi`). Where only the app can tell what is wrong with a value the daemon takes (a key it can't read, by binding), the app adds it to the file's Problems on its line and lists what it takes in Default settings, as `keys_in_file.dart` does for the keys.
- **One the daemon applies** (it needs it while the app is quit): its id's constant and getter in `internal/usersettings/daemon.go`, for one an earlier release kept (one that begins in the file, as `deshi.instructions`, has no `old`, `value: null`, an API gate, and a row that reads and writes it through `SettingsFileLink`): its key in the `settings` struct of `internal/store/settings.go` (the old file's copy), its field in the proto's `Settings` (`optional`), carried through `GetSettings`/`SetSettings` for an older app, its entry in `daemonFileSettings`, and its row in the matching `app/lib/settings/settings_*.dart` page, which reads the `DaemonSettings` Settings hands it. What a change calls for goes in `internal/daemon/wiring.go`'s `settingsChanged`.
- **One a service of the daemon keeps in a file of its own** (remote access's switch and relay in `remote.json`, the assistant's switch and agent in its `assistant.json`, its Offers switch in its home's `options.json`): its id's constant in `internal/usersettings/daemon.go`, an `owned` in `internal/daemon/owned.go` (the service's value, and what gives it the file's, under the file's lock: one whose change takes long, as a Turn on, only keeps the value there for a goroutine of the service's own), the service writing its own change into the file (a row's call first, so a broken file refuses it; the Offers switch's after, from a goroutine that waits out a broken file), and `value: null` in `daemonFileSettings`: its row keeps its own call, and its id goes in the API gate's set (`settingsOfAllApi`).
- **One the system keeps** (Start at login, the system's login item): a `Pref` the app applies as above, and what gives the system its value and takes back a change made in the system's own settings (`login_item_sync.dart`), with what it last saw kept in `app.json` as state.

## An app preference

What the app remembers that is no setting (kept state: what was open, where, how wide, in what order, last picks, seen marks, anything by chat; a choice the user makes is a setting, above, even one kept by folder or by site): a `Pref` in `app/lib/settings/settings.dart` from one of its makers (`_plain`, `_set`, `_list`, `_places`, `_enum`, `_jsonMap`, `_byChat`) or its own read (one that never throws on a wrong type), with a doc comment of its own; it saves itself in `app.json`.

- Every pref goes in `allPrefs` (a test counts them), which only tests read (the wrong-type test goes through it), and in `file_settings_test.dart`'s `_notInTheFile` with its reason, or in `appFileSettings`.
- One kept by chat also goes in `chatPrefs`, so a deleted chat is forgotten there (a test checks the two agree).
- Tests start each with the prefs as at launch (`resetAppSettings` in `flutter_test_config.dart`).

## An agent kind

- Its package in `internal/<agent>` (CLI, page, a `Harness` type: `Info`, `Start` and the methods of each interface in `features/chats/harness.go` it can meet, and a `Local` around it for what reads its files on the Mac).
- If Nushi brings it a bridge or runs it in `nushid` (`agentproc.SelfCommand`), its subcommand's row in `cmd/nushid/subcommands.go` and `TestSubcommands`, calling the package's `ServeBridge`-like function: no `Main` in the package, no new `os.Args` check in `main`, and its protocol's messages as structs, not `map[string]any` ([`conventions.md`](conventions.md)'s Go).
- If it is a Go library that runs in the daemon's own process, as deshi is (ADR 0173): no `Start` and no bridge. Its `Agent` meets `chats.Agent`, its row has `Open` (`knownagents.Agent.Open`) and its `agents.Agent` has `BuiltIn`, and it tells the chat what happens as `model.AgentEvent`s. The e2e tests run it as it is, on a fake server of its library's.
- Its trust (`internal/<agent>trust`) and skills (`internal/<agent>skills`), whose reader fills `model.Skills.About` from its `places()` (its `roots()` and a project's linked folder, which the agent reads and Nushi doesn't list): each place carries the words that name it, and `testcheck.NamesRoots` holds the lines to them (the line under each group of the Skills page).
- Its packages' prefix in `.golangci.yml`'s `features-name-no-agent` rule, unless an entry there already starts it (`internal/ante` doesn't start `internal/antigravity`), so no feature imports them.
- Its row in `internal/knownagents` (`Harness`, `Local`, its `agents.Agent`, skills, trust, MCP) and its lines in `capabilities.go` and its test, which main and the e2e tests build from (main runs `Local`, the e2e tests `Harness`).
- A fake: a native ACP agent's is a flavour of `internal/acptest`'s agent; a bridged one's is a `<agent>test` fake of its CLI (as `antetest` and `pitest` are), which its bridge's tests and its e2e share, the e2e's row running the real bridge on it (`ante.Serve` on `antetest` in `internal/e2e/e2e_test.go`). Freehand's e2e still runs a hand copy of its bridge in `acptest/freehand.go`.
- A bridge of Nushi's own (as Ante's, Pi's and Freehand's) writes its stderr through `agentproc.Log` (`NewLog` on its `Config.ErrOut`, closed when `Serve` returns; `Last` for the line that says why it ends), gives its program `agentproc.StopGrace` to end before it kills it, and runs `acptest.BridgeLifecycle` on its fake from its tests (a few lines: `Serve`, the fake's waiting prompt, what counts a Stop that reached the program, `Die`, which ends its programs as a crash would, its packages), and its own tests on `acptest.Connect`'s client, and on a program of its own with its pids where it starts one, as `internal/ante/lifecycle_unix_test.go` does.
- Its mark in `app/lib/agents/agent_mark.dart`, its words in `app/lib/agents/agent_words.dart` and `skills_list.dart` (where its switch acts).
- Its facts in `internal/e2e/testdata/agents.json` (which the app's `FakeDaemon` lists and `agent_facts_test.go` checks against the daemon's list).
- Its behaviour in `docs/facts/<agent>.md`.
- Its copies in every twin group of `tools/twins/twins.txt` that lists another agent's packages (`internal/<agent>`, `<agent>skills`, `<agent>mcp`; today `bridge-cancel`, `bridge-end`, `bridge-reopen`, `settings-links`, `mcp-write` and `skill-files`), in the same commit ([`conventions.md`](conventions.md)'s Twins). Nothing notices a new copy left out, so this step is the only place it joins.

## A system's file, a config format or a service

A copy of logic that already exists for another system, format or service goes into its twin groups in `tools/twins/twins.txt` in the same commit ([`conventions.md`](conventions.md)'s Twins): a service's client beside GitHub's and Jira's joins `outside-errors`. A system's file joins a group only for logic seen drifting between systems, as `lint-os` does. Shared code needs no group: a config format's file is written through `jsonsettings.EditText`, a program's output kept in `capped.Head`, others' words cleaned by `plaintext`.

## A view

A widget file in its feature's folder of `app/lib/` ([`architecture.md`](architecture.md)'s The app's files), built from `controls.dart` and the theme's tokens (no raw colors, corner radii or ad hoc buttons); read the relevant sections of [the design guide](../design.md) first.

- If it takes the chat's place: a `Place` (`place.dart`; `Daemon.go` and `back`) and a branch in `main.dart`'s main area, and an `Act` in `app_actions.dart` for its key and menu item.
- Widget tests and full-size renders, with goldens only for a main path or shared control ([`testing.md`](testing.md)'s Goldens and Renders).
