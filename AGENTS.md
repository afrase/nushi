# Working on Nushi

These instructions apply to every coding agent. Claude Code reads them through `CLAUDE.md`.

## Project

Nushi runs coding agents as chats on macOS and Linux. The Go daemon (`cmd/nushid`) manages sessions, worktrees and terminals. The Flutter app (`app/`) talks to it over Connect RPC. The phone uses the web app through the relay.

- The agent owns chat history. Preserve terminal resume and Nushi's read-only transcript. The assistant keeps one chat across sessions.
- The harness owns permissions. Show its prompts and questions to the user. Never answer them on the user's behalf.
- Prefer options and warnings over enforced workflows.

## Protect the user's machine

- Keep tests and dev runs away from real data, including `~/Library/Application Support/Nushi` and `~/.nushi`. Set `NUSHI_DATA` to a fresh, short temporary path for both `make run` and `make stop`. Without it, both use real data.
- Never send clicks, keystrokes or mouse events to a running app, including installed and development builds. Use the daemon API, widget tests, goldens and renders.
- Use fake credentials in tests unless the user explicitly authorizes real ones. Never print, log or store tokens. Never set or erase the machine's fish variables. Use `env -u` for a child process.
- Invent sample data for tests, fixtures, goldens and docs. Never copy real names, paths, tickets or text. Assemble fake vendor keys from separate strings at runtime.
- Stop processes you started and remove your temporary files before reporting. Leave other sessions alone.

## Working on a task

Work in your own git worktree. Check the branch and local changes first. Preserve other people's work. Keep changes focused on the request and report unrelated improvements separately.

## Git and pull requests

- **Use a PR by default.** Start a dedicated branch from current `origin/main`, commit by path, push the branch and open a PR against `main`. Follow [the PR guide](CONTRIBUTING.md#pull-requests).
- **Direct pushes to `main` are fine for simple, low-risk changes** such as a typo or broken link, or when the user asks. Fetch and rebase on `origin/main` first. When in doubt, use a PR.
- **You may merge your own PR** once applicable checks pass, required reviews are complete and review comments are resolved. Leave it open if the user asks for review or a hold. Never bypass checks, force-push or rewrite published history.
- Make one logical change per commit. Keep the subject within 72 characters and explain why in the body. Omit step numbers and line counts. Keep session links out of commits and PRs. Leave `docs/history/` frozen. Commit co-authors are fine. Never include a `Claude-Session:` trailer or put attribution in a PR title or body.

## Testing and reporting

Run only focused local checks for changed code, or push your branch and use GitHub Actions. Leave full suites and builds to CI. Run `make check` locally only at the user's explicit request. Avoid competing with other agents for CPU and memory.

Report what changed, what passed and what remains unverified. Link the PR or commit and any pending CI run. You can hand off with checks pending unless asked to monitor or complete the merge. Distinguish runner shortages from test failures.

## Code and documentation

- Aim for about 500 changed lines per commit including tests, and 400 lines per source file. Exclude generated code, fixtures and mechanical migrations. Explain larger changes in the commit body. Split large files at natural boundaries. Use `make lines` to check size.
- Before fixing a bug, check sibling agents, platforms, formats and services. Say what you found in the commit and follow the [Twins rules](docs/agents/conventions.md#twins).
- When code reads, writes, runs or sends something on the user's behalf, update the relevant [security entry](docs/security.md#how-to-add-an-entry) in the same commit.
- Update reference docs when behavior or usage changes. Inspect renders for new views or material visual changes. Record significant architectural decisions in [an ADR](docs/adr/README.md). Use [GitHub issues](https://github.com/afrase/nushi/issues) for plans and [the roadmap](docs/roadmap.md) for open decisions.

## References

Read the sections relevant to your change. Search long guides by topic.

| Task | Start here |
| --- | --- |
| Find code or cross layers | [Repository map](docs/agents/architecture.md#repository-map) and [layering](docs/agents/architecture.md#layering) |
| Add a view, API, setting, preference, agent or integration | [Common changes](docs/agents/common-changes.md) |
| Write code, comments or docs | [Go](docs/agents/conventions.md#go), [Dart](docs/agents/conventions.md#dart-and-the-ui), [words](docs/agents/conventions.md#comments-and-words), [docs](docs/agents/conventions.md#docs), [lint exclusions](docs/agents/conventions.md#lint-exclusions) |
| Change UI or labels | [Design](docs/design.md), [glossary](docs/glossary.md) and [goldens and renders](docs/development.md#goldens-and-renders) |
| Write or run tests | [Testing](docs/agents/testing.md) and [CI](docs/development.md#ci) |
| Build, run or change dependencies | [Setup](docs/development.md#what-you-need), [targets](docs/development.md#make-targets), [dependencies](docs/development.md#dependencies), [ACP](docs/development.md#acp) and [working notes](docs/development.md#working-notes) |
