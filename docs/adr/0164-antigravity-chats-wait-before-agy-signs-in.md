# 0164. Antigravity chats wait for each other before agy signs in

Status: accepted, 2026-12-08. Amends [0031](0031-warn-before-a-folder-runs-code-for-ante-and-omp.md) (its Antigravity amendment: the card covers one folder's hooks).

## Context
agy (`agy acp`, issue 1872) resumes, once per process as it signs in, every conversation of its home it takes as unfinished: a turn still running in another process, and one whose process ended mid-turn or right after the turn's answer. It calls the model for each with no client watching and runs that conversation's folder's hooks in its own process. A signed-in agy signs in at its first session request; `initialize` alone signs nothing in. Seen on the fake model's API-key route on 1.5.25 and 1.5.26 every way a turn can be left; with the browser login on 1.5.26 not in four tries, which a later agy or another timing may change. No flag or variable turns it off, and `--process-per-session`'s worker does it too (`docs/facts/antigravity.md`).

Each Antigravity chat ran its own `agy acp`, so a second chat opening while the first worked could run the first's turn again, with the first folder's hooks, whose card the second folder's start never showed. One agy for every chat was the plan, but agy keeps hooks per process, not per session: a plain folder's chat ran another folder's hooks on every turn of a shared process, even after that folder's chat closed (seen signed in on 1.5.26). One process per folder still signs in once per folder, so it doesn't avoid the pickup either.

## Decision
- Each Antigravity chat keeps its own `agy acp`. Every agy a chat, the Sessions list or a sign-in starts goes through one `antigravity.Gate` per daemon (wrapped in `knownagents.Gated`).
- **A sign-in waits.** A process's first session request (`session/new`, `load`, `list`, `fork`, `close`, `delete`) and an `authenticate` wait until no other agy of the daemon has a turn running, or one that ended less than 10 s ago (agy left a turn unfinished when its process exited at once after the answer, and not after 10 s idle). After 2 minutes the start fails, saying another chat's turn runs.
- **Prompts wait for a sign-in.** While another agy's sign-in is under way, and 2 s after its answer, a prompt waits, so no turn is running as agy looks for unfinished ones.
- **A gentle stop settles.** A chat's agy stopped gently has its running turns cancelled, waits for them to end and for 10 s after the last (at most 20 s), and only then has its input closed.
- **A turn its process ended under is unclean.** When agy dies or is killed mid-turn, every other sign-in is refused, naming the session, until a reopen or fork of one of that agy's sessions has signed in: that new agy then resumes it in the same folder (a chat's side chats run in its agy and its folder; agy's chats don't move). Deleting the chat that agy was started for forgets its unclean turns, as a daemon restart does, since nothing can reopen it.
- Nothing is kept on disk: a daemon restart forgets an unclean turn.

## Consequences
- A second Antigravity chat, a reopen, a sign-in or the Sessions list waits while another Antigravity chat's turn runs; a long turn makes it fail after 2 minutes, and it can be started again once the turn ends. Stopping a chat that has just answered takes up to 10 s more.
- Turns of chats that are already open run side by side, each in its own agy.
- Not covered: an agy the daemon didn't start (a terminal's, another daemon's) signing in while a turn runs, or one of theirs left unfinished; a daemon that dies, or quits without stopping its chats, mid-turn; a turn left running by a killed agy after the daemon restarts.
- The fake shaped like agy plays the pickup (`acptest`'s `antigravity_pickup.go`); `internal/e2e`'s `TestAntigravityChatsKeepToThemselves` runs two chats in two folders with hooks through the gate and without it.

## Alternatives considered
- One agy for every chat: each folder's hooks would run in, see and steer every other folder's chats, and the card vouches for one folder.
- One agy per folder or repository: its chats share hooks the card showed, but every new folder still signs in a process, so the pickup stays; it needs the gate as well.
- Reading agy's own record of conversations (`conversation_summaries.db`'s `status` and `not_fully_idle`) to see what a sign-in would resume: a turn shows `RUNNING` there while it runs and idle 0.5 s after the answer, but a turn whose process got `SIGTERM` showed idle and was still resumed (fake model, 1.5.26), so the record doesn't say what agy resumes.
- `--process-per-session`: its worker picks up too. Another `HOME`: agy then isn't signed in (it finds its login by `HOME`). Another `--app-data-dir` (not tried): the chats would live where the user's `agy` and its settings don't look.
- A warning instead: the chat would still run the other folder's hooks, which the card never showed.
