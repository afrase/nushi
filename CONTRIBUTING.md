# Contributing to Nushi

Thanks for taking a look. This is the short version; each section links to the page with the detail.

## Read this first

See [AGENTS.md](AGENTS.md) for the project rules and [task references](AGENTS.md#references). Claude Code reads the same instructions through `CLAUDE.md`.

Some existing code predates these conventions. Follow the current guidance when working in older files.

## Set up and build

You need Go (the version on the `go` line of `go.mod`; the go command fetches it if yours is older) and Flutter 3.50.4 on `PATH`. On a Mac, Xcode's command-line tools too, since the daemon builds with cgo there. The linters and generators are pinned and built into `bin/` by `make`.

Every target, and Linux and Windows notes: [docs/development.md](docs/development.md)'s What you need and Make targets.

## Run a dev build without touching your data

Without `NUSHI_DATA`, `make run` and `make stop` use your real data folder (`~/Library/Application Support/Nushi` on a Mac). Give a dev build its own:

```sh
(
  NUSHI_DATA=$(mktemp -d /tmp/nushi.XXXXXXXX) || exit 1
  export NUSHI_DATA
  echo "Dev data folder: $NUSHI_DATA"
  make run
  make stop
)
```

Keep the path short: the daemon's socket path has a length limit. Stop what you start, and remove its folder when you're done.

## Testing

Run focused tests for the code you changed or push your branch and let GitHub Actions check it. Agents run the full local `make check` only when the user explicitly requests it.

CI (`.github/workflows/ci.yml`) runs checks in parallel on Linux and Windows. It selects jobs by changed path. Mac checks run nightly and on demand, so test macOS changes on a Mac or run Mac CI on your branch. Docs-only changes still run Changes and Twins. Details: [docs/development.md](docs/development.md)'s Lint and CI.

## How a change is shaped

- **One change a commit.** The subject is at most 72 characters and says what changed, starting with its area as in `git log` (`docs: …`, `composer: …`). The body says why. No line counts.
- [AGENTS.md](AGENTS.md#code-and-documentation) gives size guidelines and exceptions for generated code, fixtures and mechanical migrations.

## Pull requests

- Open a PR against `main` by default. Keep it focused on one change. [AGENTS.md](AGENTS.md#git-and-pull-requests) covers direct pushes and when an agent may merge its own PR.
- The description says what changed and why, how you checked it, renders for material visual changes, and the security notes entry if one applies. The template asks for these.
- The maintainer may ask you to rebase on `main`.
- No AI attribution lines or session links in titles or descriptions. In commits, a `Co-Authored-By` line is fine; a `Claude-Session:` trailer or a session URL is not.

## Rules that trip first contributions

- **Invented sample data only.** Tests, fixtures, goldens and docs never copy a real name, path, title or ticket key, yours included: the repository is public.
- **Use fake credentials in tests.** Agents need explicit user authorization for [live tests](docs/agents/testing.md#live-tests) with real credentials. Keep tokens out of logs and fixtures.
- **A made-up vendor-shaped key is written as two joined parts** (`"sk_" + "live_…"`), never one literal: GitHub's push protection refuses a push that holds one whole, made up or not.
- **A security-sensitive change adds its entry to the right page of the [security notes](docs/security.md) in the same commit**: anything that reads, writes, runs or sends on the user's behalf. That page is how users and reviewers know what Nushi does.
- **UI changes follow [the design guide](docs/design.md).** For a new view or a material change to layout or appearance, inspect renders at the affected sizes with `make renders TEST=…`.
- **Generated code is regenerated, never edited.** Change `proto/` and run `make gen`; CI checks the output is current.

### Go house rules

Three rules a review will ask for, whatever nearby code does:

- **Typed structs, not `map[string]any`, outside tests** (truly open JSON such as `_meta` aside), so the compiler checks the shape.
- **No `func Main` outside package `main`**: a package exposes what it does, and `cmd/nushid` owns the program's entry points.
- **A new subcommand goes in `cmd/nushid`'s table**, so every command the binary runs is listed in one place.

The rest of how Go and Dart are written here is in [docs/agents/conventions.md](docs/agents/conventions.md).

## Adding an agent kind

[docs/agents/common-changes.md](docs/agents/common-changes.md)'s An agent kind lists every place the change touches: its package, trust and skills, its row in `internal/knownagents`, a fake in `internal/acptest`, its mark and words in the app, its facts for the tests and its page in `docs/facts/`. Read it before you start, so none is missed.

## How releases work

Work merges into `main`. A merged change ships first in a beta: a GitHub pre-release (`vX.Y.Z-beta.N`) tagged on `main`, which people follow through the `nushi@beta` Homebrew cask. Once the beta is approved, the stable `vX.Y.Z` follows. More in [docs/install.md](docs/install.md)'s Beta versions.

## Where to ask

Open a [GitHub issue](https://github.com/afrase/nushi/issues). Plans are issues too, so search them before starting something large. Report a vulnerability privately instead, as [SECURITY.md](SECURITY.md) says.

## Licence

Nushi is under the MIT licence ([LICENSE](LICENSE)). By opening a pull request you agree your contribution is under the same licence.
