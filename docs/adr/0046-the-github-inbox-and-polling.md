# 0046. The GitHub view is an inbox the app polls while it shows; a pull request's details poll faster; a chat's status chip once a minute

## Context
The GitHub view should be a place to see what needs the user (reviews asked of them or their teams, their pull requests, issues assigned to them) and to work on a pull request without leaving Nushi. A desktop app gets no webhooks. GitHub's limits are shared with the user's own tools.

## Decision
- **The view is an inbox** in the chat's place, as Jira's (⌘G): three searches in one GraphQL query (about two points), the latest 50 each, by when they changed; on one host at a time; all repositories, or only those of the folders Nushi knows (`repo:` qualifiers, six at most, then filtered). An item's details replace the list (a pull request: header, Conversation, Checks, Files; an issue: its text and comments).
- **Polling follows what shows:** the inbox every minute while the view shows; a pull request's details every 30 s while open; a chat's status chip (its pull request's or issue's state, checks, review, threads not resolved) every minute while the chat shows, one query a host for the states asked (by node id). The daemon keeps answers 20 s (the inbox) and 30 s (states), so two windows ask once, and feeds the states from the inbox. Every poll is quiet: held back while its bucket is low, and a failure keeps what shows, saying when it's from. Nothing polls when nothing shows.
- **Files are read once a head:** a comparison of two commits and files' texts at a commit don't change, so the daemon keeps them (32 MB of texts) and asks again only for a new head. A failed job's log is read when its check is opened, and kept.
- **No notifications API, no background sync:** the inbox is what the user looks at; notifications as a source are a later idea.

## Consequences
- With the view, a pull request and a chat open, Nushi spends at most about 3 GraphQL points a minute on polls (the inbox about 2, a pull request about 2 every 30 s, states 1), under 400 an hour of the 5,000; REST only when a log or files are opened.
- What happens on GitHub shows within a minute (30 s for an open pull request), not at once.
- A closed view costs nothing.
- 2026-11-24: a pull request's details poll as a chat's pull request does (ADR 0140): each minute, every 15 once merged or closed, every 5 while the window isn't in front, no longer every 30 s.
- 2026-11-24: "what shows" now also means seen: the inbox, an issue and a pull request page poll only while Nushi's window is in front (`viewPoll`), and the inbox not while an item's details cover it; one catch-up ask as the window comes back. A failed quiet poll keeps the last answer, its line saying "Couldn't refresh · as of 3m ago". A chat's pull requests still poll in the background, slower (ADR 0140).
- 2026-11-24: a pull request's page always says how fresh it is ("Updated 2m ago", "· refreshing" with a spinner while it's asked, the failure's line once an ask failed), in the GitHub view and in a chat's Pull request tab alike; the line ticks with the app's minute clock.
- 2026-11-26: a failed refresh's line reads "Couldn't refresh, as of 3m ago", and a refresh asked for "Updated 2m ago, refreshing": no dot between a line's parts (issue 119).
- 2026-12-09: an issue's page says how fresh it is as a pull request's does ("Updated 2m ago", "refreshing", the failure's line with why on hover, in place of "Not current"), and with an issue or a pull request open, the GitHub bar's Refresh and ⌘R ask for that page, not the inbox behind it. A Refresh's line says it's asked ("Refreshing…" where it says no time, as a current list), so its button doesn't spin as well (ADR 0153).
- 2026-12-09: Jira's view does the same: with an issue open, the bar's Refresh and ⌘R ask for that issue, not the list behind it, and the bar shows no line of the list's. A Jira issue always says how fresh it is above its key, as a GitHub page does, so a Refresh's "refreshing" doesn't move the issue down and back.
