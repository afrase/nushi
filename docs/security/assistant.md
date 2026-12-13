# The assistant

The assistant's home and its git store, its chat, the schedules Nushi runs with nobody pressing anything, its generated instructions, the nightly dream, and keeping the computer awake for a run ([ADR 0168](../adr/0168-the-assistant-one-endless-chat.md)).

Back to the [security notes](../security.md): the trust model, the other pages and how to add an entry.

## Git store

### The assistant's history

Nushi keeps the assistant's home in a git store of its own, outside the home, so each change to its memory can be looked at and undone. The store's git runs with none of your git setup, so nothing of yours runs or signs there.

- **Runs:** git, as you, on `<data>/assistant/history.git` with the work tree `<data>/assistant/home`: `init` when the store opens, then `add --all`, `diff --cached --quiet`, `commit` and `rev-parse` for each commit.
- **Runs:** before Turn on, a check that git can run: on a Mac whose git is `/usr/bin/git`, the stub that offers to install the Command Line Tools, `xcode-select -p` first, which opens no dialog; then `git --version`. With no git, nothing is written.
- **Runs:** with these settings:

  ```
  GIT_DIR, GIT_WORK_TREE     the store and the home
  every GIT_* variable       dropped from the environment first
  GIT_CONFIG_GLOBAL          /dev/null (NUL on Windows)
  GIT_CONFIG_NOSYSTEM=1
  GIT_CONFIG_COUNT=0
  HOME, XDG_CONFIG_HOME      an empty temp folder, removed after the call
  core.hooksPath             /dev/null, and commit --no-verify
  commit.gpgsign=false       and commit --no-gpg-sign
  core.fsmonitor=false
  log.showSignature=false
  GIT_OPTIONAL_LOCKS=0
  GIT_NO_LAZY_FETCH=1
  LC_ALL= LANGUAGE= LC_MESSAGES=C
  author and committer       Nushi <nushi@localhost>
  init --template=           no sample hooks
  ```

- **Writes:** the store, and its `info/exclude` each time it opens, from the caller's list: the assistant's `AGENTS.md`, `CLAUDE.md` and `.claude/` are never committed.
- **Writes:** removes the store's `index.lock` when it opens: one daemon holds the data folder, so one found then was left by a crash.
- **Limits:** the home holds no `.git`, so the agent's own git in the home finds no repository of the store's.
- **Limits:** every call ends with the daemon's context, with what it started (`procgroup`).
- **Not covered:** if the data folder sits inside a git repository (a home folder kept in git), the agent's own git calls in the home find that repository, and so does Nushi's worktree check. The store's own calls never touch it.
- **Not covered:** the store keeps every version of every file in the home, and nothing is pruned.
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md), `internal/gitstore/`.

## Chat changes

## Schedules

## Home and instructions

## The dream

## Keep-awake
