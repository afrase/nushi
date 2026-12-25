# 0060. A chat keeps its picks

## Context
"Does the model selection get remembered? Mine's stuck on a specific model even after changing." Only the mode was kept. Claude reopens a session (`session/load`) on its default model and effort, and a chat reopens after every sleep, daemon restart (one each update) and reload; sleep put the options back from memory, so a restart dropped them silently.

## Decision
- A chat keeps its picks (`Session.Picks`): each option the user changed other than the mode and Ultracode (model, effort, fast, ...), by option ID. A new session's defaults aren't picks.
- A pick follows what the agent then says that option is on (its own `/model`, as Ante's bridge has; a fallback it makes for the session), but not while a session is being opened and put back.
- Every open of the chat's session (load after sleep, restart or reload; a rewind's or a move's fork) sets each pick the agent still offers, before a prompt can run: the model first (the effort's values depend on it), then the rest in the agent's order, then the mode. A value already current isn't set again (Ante, PiG and omp keep the model in their sessions). One the agent no longer offers (a retired model) is dropped from the chat and logged.
- Each agent remembers its last picks beside its mode (`agents.json`): a new chat starts on those it offers, else on its defaults. A session opened from elsewhere gets only the mode: Ante, PiG and omp keep the model it was on.

## Consequences
- Side chats get nothing set: they have no options of their own (until 2026-11-05: see the amendment).
- Chats from before this ADR have no picks: they come back on the agent's defaults once, until something is picked.

## Amendment (2026-11-05): side chats start on their chat's
"A side chat doesn't inherit the permissions of the parent and there isn't a way to change it." The fork ran on whatever mode and options the agent gives a fork (its defaults), from a chat in Manual or Plan too, and the side chat had no options to show: the fork's answer was dropped.
- A side chat starts on its chat's mode (what the agent says the chat is on) and picks, put on its session as on any open of a chat's (`Fork`, `reapply`). What the agent then reports is what it shows: one it refuses leaves the side chat on the agent's. None opens while the chat's own session is opened again (a reopen, move or rewind: until its mode is back on it, the agent reports the new session's defaults), and the app hears of a side chat only from Fork's answer.
- Its composer has the chat's mode and option pickers (not Ultracode, its agent's process's, its chat's). A change sets its session only: not its chat's, and not its agent's remembered mode or picks (`agents.json`), since an aside isn't what the user picks to work in. Keep as chat keeps what it is on.

## Alternatives considered
- Restoring the whole set of options from before (what sleep did): it kept agent defaults as if picked, and lived only in memory.

## Amendment (2026-11-24): a refused mode leaves the record's
A fork or a session opened from elsewhere whose agent refuses the mode put on it runs on the agent's, as before, but its record keeps the mode it was to have, as a reopen's does: the next open tries it again. A chat with no mode yet takes the agent's. An opened session takes no prompt until its mode is back on it (a message sent meanwhile waits, queued), as a new chat and a fork don't.

## Amendment (2026-12-17): a change the chat can't take now waits
"Instead of saying this could we just queue the action?" Ultracode answered a press during a turn with a red toast ("Ultracode changes once the agent is done") and did nothing, as did an effort change Freehand's bridge refuses mid-turn ("Cannot change model or effort while a prompt is running.") and any change pressed while a step ran on the session ("the chat is still …; try again in a moment").
- Such a press waits in the daemon instead: `chat.pending`, one value per option, shown to every client as `ConfigOption.pending` (API 183). Which ones wait isn't listed per agent: Ultracode while the agent can't be restarted (a turn, a background task, a side chat, a question), any option during a session step, and any option the agent refuses while a turn of the user's or its own runs, but for invalid params (a value it doesn't have) and an agent that ended. An option the agent changes mid-turn changes at once, as before. A terminal command's change (`/plan`) is refused as before: it says it changed the option.
- A press of a waiting option replaces its value; the option's current value cancels it.
- It is put on the session as soon as the chat can take it (a turn's or a step's end, the agent's own turn's, a hidden prompt's, the quiet after a background task it didn't answer, any status change), as an op of its own (`opApply`), so a message sent meanwhile is queued, and before the queue's next message; the model first, Ultracode last, which reloads the agent as Reload does with the op handed on, so nothing comes between the stop and the reopen. While one waits for the turn's end the queue isn't steered into the running turn; an Ultracode held by background work or a side chat doesn't hold it, since it goes after the turn anyway. Nor does any change hold it while a question of Deshi's waits (2026-12-25): the turn waits for the user then, and a message takes the question back. A roll waits for the changes as for a reopen, so a failed turn's fresh-session retry still goes, and a refusal that comes as the turn ends still waits, since the press came while the agent worked. Stop keeps it. A failure is one notice ("Effort didn't change to High: …"). Set, it is a pick as any.
- It lives in memory only: it outlasts a sleep and a reopen (set once the agent is back; an asleep chat's Ultracode is just kept) and is dropped by a daemon restart, which ends the turn it waited on anyway; storing it would need a record field read back on every open path for a case that rare.
- The app shows a waiting value in its pill in the accent's ink with a clock in the ▾'s place (the size kept), its tooltip saying when; the menu row has an accent **Queued** pill (the glossary keeps "waiting" for **Needs you**), the check staying on the value in force; one of ⋯'s waits as a note after it.
- Not done: Ultracode set on a chat whose turn ended while a background task still runs waits for that task, and the queued message goes first, on the old setting; holding the queue behind a background task the user may not see was judged worse.
