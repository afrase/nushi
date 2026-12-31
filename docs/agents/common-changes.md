# Common changes

See [architecture](architecture.md) for file placement, [conventions](conventions.md) for code rules and [testing](testing.md) for fixtures.

## An API call

1. Add the RPC and messages to `proto/nushi/v1/nushi.proto`. Preserve existing field and call semantics (ADR 0004).
2. Run `make gen`.
3. Update `api.Version` in `internal/api/api.go` and `apiVersion` in `app/lib/daemon/daemon.dart` together. `remote_e2e_test` checks agreement.
4. Implement the handler in `internal/api/<area>.go` against a feature interface. Register Mac-only calls in `macOnly` in `api.go`.
5. Call the handler from the matching `daemon_*.dart` part.
6. Add any required test responses to `FakeDaemon` (`app/test/fake_daemon.dart`).

## A setting

Store user choices in `User/settings.json`, including menu, pane, folder and site preferences (ADR 0166, amended 2026-12-16). Exclude saved state, secrets, grants, agent configuration and the assistant’s own files.

1. Add an entry to `internal/usersettings/list.json`. Group its dotted lower camel case ID by page, group or window area.
2. Specify type, default, bounds, owner, legacy key and a short [glossary](../glossary.md) description.
3. Give the control location in `row`. Use `noRow` for menu or pane options.
4. Follow the relevant ownership rules below.
5. Run `make gen`. Default settings and Changed marks read `app/lib/gen/settings_list.dart`. Go and Dart tests check both sides.

### App

Register a [preference](#an-app-preference) in `appFileSettings` (`file_settings.dart`). Add converters only if the representation differs from `app.json`. Controls update the preference. Views must listen for changes from both controls and the file.

For later additions, update `settingsAddedLater` and the API set for the first supporting daemon, such as `settingsOfDeshiApisApi`. For app-only validation, report Problems on the affected line. List accepted values in Default settings as `keys_in_file.dart` does.

### Daemon

Use this path for settings that apply after the app quits.

1. Define the ID and getter in `internal/usersettings/daemon.go`.
2. Keep the legacy key in `settings` in `internal/store/settings.go`.
3. Add an `optional` field to proto `Settings`. Support older clients through `GetSettings` and `SetSettings`.
4. Register the setting in `daemonFileSettings`. Read `DaemonSettings` in the matching `app/lib/settings/settings_*.dart` row.
5. Apply changes in `settingsChanged` in `internal/daemon/wiring.go`.

A setting that no earlier release kept, such as `deshi.instructions`, skips steps 2 to 4. Use `value: null`, add an API gate and let its row read and write through `SettingsFileLink`.

### Service or operating system

For `remote.json`, `assistant.json` or `options.json`, keep the service’s own API call.

- Define the ID in `internal/usersettings/daemon.go`. Register an `owned` entry in `internal/daemon/owned.go`.
- Synchronize values under the file lock. For slow operations, save the value there and delegate work to a service goroutine.
- Write row changes to the file first so a broken file blocks them. Offers writes afterward in a goroutine that waits for a readable file.
- Use `value: null` in `daemonFileSettings`. Add the ID to the appropriate API set (such as `settingsOfDeshiApisApi`).

For system settings, follow the app path. Synchronize changes in both directions and keep the last observed value as state in `app.json`. See `login_item_sync.dart` for Start at login.

## An app preference

Use `Pref` in `app/lib/settings/settings.dart` for settings and saved state such as open tabs, widths, order or read marks.

- Document the preference. Use `_plain`, `_set`, `_list`, `_places`, `_enum`, `_jsonMap` or `_byChat`. A custom reader must tolerate incorrect types.
- Add every preference to `allPrefs` for tests. Register settings in `appFileSettings`. For state, explain the exclusion in `_notInTheFile` in `file_settings_test.dart`.
- Add per-chat values to `chatPrefs` so deleting a chat clears them.
- `Pref` saves to `app.json`. `resetAppSettings` in `flutter_test_config.dart` restores launch defaults for each test.

## An agent kind

### Choose the execution model

Create `internal/<agent>`. Implement `Harness` with `Info` and the supported interfaces in `features/chats/harness.go`. Put local file access in `Local`.

| Model | Implementation | Tests |
|---|---|---|
| External ACP | Implement `Start` for the CLI. | Add a variant to `internal/acptest`. |
| Bridge or daemon subcommand | Use `agentproc.SelfCommand`. Register `ServeBridge` or its equivalent in `cmd/nushid/subcommands.go` and `TestSubcommands`. | Share a `<agent>test` fake CLI between bridge and end-to-end tests. |
| In-process library | Implement `chats.Agent`. Set `knownagents.Agent.Open` and `BuiltIn` on `agents.Agent`. Emit `model.AgentEvent` values. Skip `Start` and the bridge. | Run the library against a fake server, as Deshi does (ADR 0173). |

Keep `Main` and `os.Args` handling in `main`. Use protocol structs instead of `map[string]any`. See [Go conventions](conventions.md#go).

### Register the agent

1. Register `Harness`, `Local`, `agents.Agent`, skills, trust and MCP in `internal/knownagents`. Update `capabilities.go` and its test. Set `HarnessInfo.OwnTitles` if a model of the agent's titles its sessions over ACP.
2. Check `features-name-no-agent` in `.golangci.yml`. Add the package prefix if necessary. `internal/ante` does not cover `internal/antigravity`.
3. Implement `internal/<agent>trust` and `internal/<agent>skills`. Derive `model.Skills.About` from `places()`, including `roots()` and any linked project folder the agent reads. Check the names with `testcheck.NamesRoots`.
4. Add the mark to `app/lib/agents/agent_mark.dart` and labels to `app/lib/agents/agent_words.dart`. Explain switch scope in `skills_list.dart`.
5. Update `internal/e2e/testdata/agents.json` for `FakeDaemon`. `agent_facts_test.go` compares it with the daemon. Record observations in `docs/facts/<agent>.md`.
6. Register copies in `tools/twins/twins.txt` in the same commit. Check [Twins](conventions.md#twins) for `internal/<agent>`, `<agent>skills` and `<agent>mcp`. Relevant groups include `bridge-cancel`, `bridge-end`, `bridge-reopen`, `move-copy`, `settings-links`, `mcp-write` and `skill-files`. The checker cannot discover missing copies.

### Test a bridge

- Run the real bridge against its fake CLI. See `ante.Serve` with `antetest` in `internal/e2e/e2e_test.go` and Pi’s `pitest`. Freehand uses `fhbridge` for the real bridge and `acptest/freehand.go` for simulated responses.
- Route stderr through `agentproc.Log`. Use `NewLog` on `Config.ErrOut`, close it when `Serve` returns and read `Last` for the exit reason.
- Allow `agentproc.StopGrace` before killing a program. Exercise Stop and `Die` with `acptest.BridgeLifecycle`. Use `acptest.Connect` for protocol tests. Check child PIDs as in `internal/ante/lifecycle_unix_test.go`.

## A system's file, a config format or a service

Register duplicated logic in its twin groups in the same commit. Service clients join `outside-errors` alongside GitHub and Jira. Group platform files when implementations diverge, as in `lint-os`.

Shared code needs no group. Use `jsonsettings.EditText` for config edits, `capped.Head` for bounded output and `plaintext` for external text.

## A view

1. Read the [design guide](../design.md). Put the widget in its [feature folder](architecture.md#the-apps-files) under `app/lib/`.
2. Use `controls.dart` and theme tokens.
3. For a view that replaces the chat, add a `Place` in `place.dart` with `Daemon.go` and `back`. Update the main area in `main.dart`. Register an `Act` in `app_actions.dart` for its shortcut and menu.
4. Add widget tests and inspect full-size renders. Reserve [goldens](testing.md#goldens) for main paths and shared controls.
