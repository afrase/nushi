# 0167. Content on its way shows its shape

Status: accepted, 2026-12-10. Builds on [0153](0153-every-press-shows-something.md) (a press's wait) and [0102](0102-loops-run-on-a-pulse-only-in-front.md) (loops on one clock).

## Context
At launch the details column's Worktrees widget showed, under each worktree's name, a spinner stretched into an oval the width of the row: a `BusySpinner` in an `Expanded`, whose tight width a `SizedBox` can't refuse, and a `Spinner` that drew its arc over whatever box it got. The report asked for more than the fix: loading states like it shouldn't be spinners, but the shimmering ghost pieces sites draw while content loads. The survey (2026-12-10) found spinners standing in for content in the details column (Worktrees, Changes, MCP), an empty sidebar beside the empty window's "New chat" hero before the chats were listed, and still bars made by hand in four places (the GitHub and Jira lists, Settings' chat history, the pull request tab).

## Decision
- **Content on its way is drawn as its shape**: a view's, a list's or a widget's rows that haven't come show as skeletons (`Skeleton.line`, as tall as a line of text at its size; `Skeleton.block`, a dot, a switch, a box), at the real rows' padding and height, the real count where it's known (the Changes widget's two rows) and a fixed few where not (MCP's 2, the sidebar's 5), so what comes takes their place without moving the title or what's above.
- **A spinner stays for work under way**: a press's own wait (0153) and running words over what's already shown ("Refreshing…", a server's "Checking…", the transcript's percent). A refresh keeps what shows and its words, never a skeleton. While a skeleton shows it is the wait's one moving cue: the GitHub and Jira bars' "Loading…" stands still beside it.
- **One shimmer**: a `Shimmer` around each group sweeps one soft band across it on `pulseClock` every `Shine.period`, so every skeleton moves in step, only the mask redrawn each tick, nothing ticking while none is built; still when Nushi isn't in front, under Reduce Motion, with tickers off and in goldens. It shows past `Waits.loading`, its room kept from the first frame. It wraps the pieces, never the card under them, since the band lights all it covers.
- **Colours from the surface**: `skeletonOn(surface)` and `skeletonBandOn(surface)` step off the fill the group lies on (`raised` unless given), as `lifted` is lost on the sidebar's window in the light themes; a token test holds both seen but quiet in every bundled theme. No theme gains a value.
- **The spinner keeps its shape**: its ring is drawn in a square of its box's shorter side, and `BusySpinner` and `PhoneSpinner` keep their size under a tight parent.
- `tools/design-check` fails on a `BusyWords('')`, a spinner with no words in content's place.

## Consequences
- Converted: the details column's Worktrees work line, Changes and MCP; the sidebar before the list (the main view stays blank meanwhile rather than saying nothing is open); the four still skeletons, which now sweep (the pull request tab's pieces past `Waits.loading` now, its cards at once).
- Left for later, each with its own shape to draw: the Changes tab's first load, the Files tree and a file's view, the GitHub issue page, a pull request's Files and Commits, a check's log, the Jira issue page, Settings' Usage, Skills and MCP servers bodies, a transcript image's box, the pull request widget's status line, and the phone's chats list.
- A bare `BusySpinner` stays allowed: it is also a menu's loading row's icon, which a line of code can't tell from a stand-in.

## Alternatives considered
- **A spinner kept, only made square**: fixes the oval, but a spinner says only that something runs, not what comes or where, and what comes still pushes its card taller.
- **Still bars, no shimmer**: what the four existing skeletons were; a still bar reads as a broken or empty row once it lasts.
- **Each skeleton on its own ticker**: a ticker draws the whole window every frame (0102); one clock keeps them in step and costs nothing at rest.
- **`lifted` as the fill**: lost on the light themes' window, where the sidebar's skeleton lies.
