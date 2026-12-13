# 0087. Settings is a modal over the window

## Context
ADR 0053 made Settings a view in the chat's place, so its pages had room. With themes (ADR 0086) a pick should be judged on the app itself, and Settings in the chat's place hid the very chat a theme repaints. The request: "I'm thinking we should make the settings a modal instead."

## Decision
- **Settings opens over the window**, which stays in sight, dimmed, behind it: about 960×720 at most, centered, 40 px from the window's edges when the window is smaller; the same nav of sections and pages (`settings_rows.dart`'s layout, ADR 0053's), under a title bar with Close. A theme picked repaints the app behind it at once.
- **It's state, not a place**: `Daemon.settingsOpen` (its section and the agent Agents marks), beside `place`, which it never changes. Closing it (Esc, Close, ⌘, again, a click on the dim) leaves the window as it was, the focus back where it was. Every way in is still `Daemon.openSettings(section:, folder:, agent:)`; the sidebar's Settings row opens it and is never marked as the place.
- **Nothing behind it takes keys or focus** while it's open: the app behind is out of focus traversal, and the app's own keys (⌘K, ⌘N, ⌘1–⌘9…) stop at the modal, but ⌘,. A menu bar item, or anything in Settings that starts work elsewhere (a chat from a skill, a chat's copy opened from Chat history, a trust card asking), shuts it first; going to a place or picking a chat does too. A sheet opened from a page (Set up, Add server) is a dialog over the modal and keeps it.

## Consequences
- A page has about 700 px for its content at most, less in a small window: pages are laid out for that width (Appearance's cards are three across at most).
- ADR 0053's "Esc goes back to what showed before" is the modal's own: nothing in the main area moved.
- The window's size no longer sets Settings' size; a long page scrolls inside the modal.

## Alternatives considered
- Keep Settings in the chat's place: a theme can't be judged on the chat it repaints.
- A separate window (macOS's usual Settings window): ADR 0053's reasons stand (focus moving between windows on every deep link).
- A modal route on the navigator: its open and closed state would live beside the daemon's and the deep links that switch a page while it's open would have to reach into the route.

## Amendment (2026-11-19): it grows with the window, one title, a grouped nav
- **Its size follows the window**: 40 px in from each edge, as before, but up to 1120 wide (past that a page's column, 740 at most, would only leave space) and as tall as the window lets it, not 960×720. At 1700×1000 it was about 40% of the window, and long pages scrolled inside a small box.
- **One title**: the bar that said "Settings" over the page's own title is gone. "Settings" heads the nav; the page's name is the page's title; Close (Esc) sits in the page's top right corner, and a title's actions keep clear of it.
- **The nav is grouped**: App (General, Appearance, Terminal), Agents (Agents, MCP servers, Skills, Chat history), Connections (GitHub, Jira, Remote access), then Logs & advanced set apart. A connection with an account that works (a GitHub host signed in, a Jira site whose token Jira took) has a solid dot in the done color. Opening Settings asks nothing for it: the dot is what this launch already knows (a GitHub view's listing of the hosts, Settings › Jira's check of each site), and each page moves it as it finds otherwise, so a token Jira turns down loses its dot.
- The direction picked of three mocked ("Tidy modal", picked as "it's easier and looks good"); the other two, one searchable page and Settings in the main area, were larger changes, the second undoing this ADR.


## Amendment (2026-12-09): Open in…, and rows that follow the file
By [0166](0166-settings-in-one-json-file.md): each page whose rows the settings file keeps (General, Appearance, Terminal, Chat history, GitHub, Logs & advanced) has **Open in…** among its title's actions, which opens `User/settings.json` in the user's editor or shows it in Finder. The daemon's rows no longer wait for the next open to see a change made elsewhere: Settings asks again whenever the file changes, a hand edit included. Since 2026-12-10 (0166's last amendment) no page has it: one **Edit as JSON** sits beside Close on every page (since replaced by the **Settings** and **JSON** segments), and Open in… is in the file's view.

## Amendment (2026-12-10): 1020 wide at most
By [0166](0166-settings-in-one-json-file.md)'s last amendment: 1120 left an empty band of about 150 points right of a page's 740-point column, the corner's controls floating over it. The modal is now as wide as its nav and that column with its margins need (1020), and every page ends under the right edge of the Settings and JSON segments.

## Amendment (2026-12-13): Assistant in the Agents group
By [0168](0168-the-assistant-one-endless-chat.md): **Assistant** is always listed, after Usage in the Agents group, with no badge or "new" dot: it is the one part of the assistant that exists before Turn on. Off, it holds a paragraph and **Turn on…**, which opens its sheet as a dialog over the modal; once on, Turn on closes both and opens the Assistant place on Today. Its page asks the daemon nothing of its own: it shows what `Daemon.assistant` holds, and a daemon without the assistant's calls gets the words the JSON segment uses for an older daemon.

## Amendment (2026-12-13): the assistant's agent switch and Offers
By [0168](0168-the-assistant-one-endless-chat.md)'s beta 2: once the assistant is on, its **Agent** row has **Change…**, which opens the switch's sheet as a dialog over the modal; Switch closes it and the row names the new agent. Under it, **Offers** is a switch for the home's `options.json`, with **Restore** in a row under it while that file doesn't read. A daemon without beta 2's calls keeps Change… and the switch in their places, off, and one row under them says why.
