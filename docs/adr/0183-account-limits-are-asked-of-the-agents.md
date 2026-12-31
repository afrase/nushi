# 0183. Account limits are asked of the agents, when someone looks

Status: accepted, 2026-12-31. Builds on [0136](0136-usage-in-the-daemons-sqlite-database.md) and replaces what it says of limits. The Go agents that carry the question are [0066](0066-claude-through-nushis-go-agent.md)'s and [0142](0142-codex-through-nushis-go-agent.md)'s.

## Context
Nushi knew only the limits Claude told by itself during a turn, one at a time. The Usage page said "Within the limit" of a window that had reset weeks before, and nothing at all of Codex. It should say how much of each window is used, when it resets and how old that word is, with no login of Nushi's and no button to refresh.

What the agents have (`docs/facts/`):
- Codex's app-server answers `account/rateLimits/read` with no thread and no turn, and tells a limit's new state with a model's response.
- A running `claude` answers `get_usage`, the numbers behind `/usage`, with no turn and no model call. Its SDK calls the request experimental. No command of Claude's gives them without a session.
- OpenAI documents no way for an app to read how much of a ChatGPT plan is left. So Deshi says only that a limit is reached, and links to ChatGPT's own usage page.

## Decision
- **The agent asks its service, with its own login.** Nushi asks the agent, through its Go agent (`_account/limits`, `_session/planUsage`), and takes what an agent tells by itself. It holds no token, calls no service and signs nobody in.
- **Asked when someone looks, or as a turn ends.** There is no timer. `GetAccountLimits` answers at once with what is known and asks again when the last answer is 5 minutes old. The end of a turn asks when it is 15 minutes old. Once a window has reset or the login has changed, the next look or turn asks whatever the age. Each agent has one ask at a time, of 30 seconds at most, however many chats and windows there are. After a failure the next one waits 1 minute, then 2, up to 30.
- **Nobody is woken or held up.** The awake chat whose agent started last is asked: it has the latest login. Claude is asked between turns, Codex during one too. With no Codex chat awake, an app-server started for that alone answers, in an empty folder, every 15 minutes at most and only for someone who looks. Claude has nothing like it, so its figures age until a chat of its wakes.
- **A row for each window of each limit.** An account can have several limits, each with windows of the same names, so a row's key is the agent, the limit's id and the window (`account_limits`). The old `limits` table stays for an older daemon. A row keeps when it was seen, and what the agent didn't say stays empty.
- **A newer figure isn't lost to an older one.** A full answer replaces every row seen before it was asked for, a turn's word only what it names: a name, a window or a reached limit it leaves out stays until the next full answer. What is used of a window only grows until it resets, so a lower figure from another process or a cache leaves the row alone. A full answer read after the row was seen is believed, as a provider can give a used limit back.
- **Another login drops the rows.** The Go agents send a digest that tells one login from another. It stays in memory. Of two logins, the one of the process that started last counts. A sign-out drops the rows too. A project's own API key doesn't. An answer or a failure that was on its way as the login changed says nothing of the new one, which is asked at the next look or turn.
- **Old figures say so.** A row counts as how things stand for a tenth of its window after it was seen, 15 minutes at least and 6 hours at most, and never past its reset. One that is reached or 80% used counts until the reset, since it can only grow. From the reset on the daemon sends neither its level nor its use. Nobody is told that the next window is at 0: other apps use the account too.
- **One call and one event**, `GetAccountLimits` and `limits_changed` (API 209), this computer's only. `GetUsage` still has the limits, in Claude's words, for the Usage page as it was before this and for an older app. It never causes an ask: the sidebar calls it at every turn's end.

### How a client shows them
The comments on `AccountLimits` and `AccountLimit` in `nushi.proto` are the contract. `app/lib/usage/account_limits.dart` has it in Dart (`Daemon.accountLimits`, `AccountLimit.at`). Settings › Usage reads limits from `GetAccountLimits` independently of the date range and table sort. Only with a daemon before API 209 does it use the limits in `GetUsage`.

1. Call as the limits show, each minute while they do, and on `limits_changed`. How often an agent is asked is the daemon's to say.
2. From `resets_at` on, by the client's clock, a limit is out of date: no percentage, and no 0 in its place.
3. From `stale_at` on it is old: shown with its age, neither healthy nor a warning.
4. Before both, `level` says how it stands. Only a limit that is near or reached now needs attention.
5. `state` says why there is nothing newer. It takes nothing back from a limit that still counts.
6. Name a window by `window_minutes` (300 is "5-hour", 10080 "Weekly") and by its own name only when that is 0. `name` says what a limit is for beside the plan. `individual` is what the user may spend.

## Consequences
- Claude's figures can be a minute older than `seen` says: the claudes on one login share an answer that long.
- A `claude` names the login it started with. After a sign-in elsewhere, an older chat's figures count as the old login's until its process starts again.
- After a restart the kept rows are taken for the first login told, until its first full answer.
- A later Claude may drop `get_usage`. Then the state is unsupported or failed, and what it tells with a turn still comes.
- Codex also counts the account's tokens by day (`account/usage/read`). Nushi's own turns are among them, so Usage, which counts those itself, leaves them out.

## Alternatives considered
- Asking on a timer: requests all day for a page that is rarely open.
- Reading the CLIs' tokens and calling the services: the login is the CLI's, and the endpoints aren't public.
- Sending `/usage` as a prompt: it adds a message to the user's conversation. Reading the status line's figures: it takes a change to the user's own configuration.
- Starting a `claude` to ask it: a whole session, with the user's hooks and MCP servers, for a few numbers.
- Keeping several logins' limits side by side: a digest of an email on disk, for figures that nobody can ask for again.
