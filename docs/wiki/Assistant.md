# Assistant

## Turn it on

The assistant is one long chat that keeps memory, runs schedules you ask for, and keeps your to-do list in a file. It looks after people and priorities more than code, and usually leaves coding to your project chats. It's a beta, off until you turn it on, and nothing of it shows before that.

1. Open **Settings › Assistant**.
2. Click **Turn on…**.
3. Pick the **Agent** it runs on. Claude is picked first.
4. Optionally, write a few lines **About you**. They go in `SOUL.md` in its home, which you can edit later.
5. Click **Turn on**. The **Assistant** place opens on **Today**.

It runs in the mode you last picked for that agent; change it in the assistant's chat. It can use everything its agent's tools reach, and gets mail, calendar and the like through MCP servers on its agent (see [MCP servers](#mcp-servers)). Its schedules run with nobody pressing anything. It runs only while your Mac is awake and Nushi is running, so if **Start at login** is off, no runs happen until you open Nushi. If git can't run, Turn on says so and changes nothing: install the Command Line Tools first.

Once it's on, **Settings › Assistant** shows its agent, with **Change…**, the **Offers** switch (replies end with up to three things it could do next; see [Offers](#offers)), and **Open home in Files**. Under **Instructions**, **Show** opens Nushi's own instructions for it, read only, then the rules it reads for your list and for focus chats: Nushi keeps them and updates them with the app. **Edit your instructions** opens `SOUL.md` in the assistant's Files pane. Your instructions come after Nushi's and win where they differ, so you can change any behaviour there.

To move it to another agent:

1. In **Settings › Assistant**, click **Change…** beside its agent.
2. Pick the **Agent**. The sheet says what changes: that agent's last mode and its MCP servers apply (mail and calendar work only if that agent has them), and the chat carries on, the new agent starting a fresh session with the assistant's memory and the latest talk.
3. Click **Switch**. An agent that can't start now is refused, and the sheet says why. Deshi also needs a model that you picked in a chat with it. It has no MCP servers, so no mail or calendar, and can't see your other chats.

While a turn runs, a question waits, a side chat is open, messages or a scheduled run wait, or the consolidation runs, the switch waits: the **Agent** row says "Switches to Codex once it is free" (or "once its side chat is closed", since only closing it frees the chat), and it switches as soon as the chat is free. To take it back, open **Change…**, pick the agent it runs on and press **Switch**. With a daemon older than the app, the sheet says what to finish first instead, and **Switch** changes nothing. The old agent's sessions stay in its own history.

Whether the assistant is on, and its agent, are in your settings file as `"assistant.enable"` and `"assistant.agent"`. Changing them there works like **Turn on**, **Turn off…** and **Change…**, without the sheet: a settings file copied from another computer with `"assistant.enable": true` turns the assistant on here, with the starter `SOUL.md` when it has no home yet. The Turn on sheet picks the agent the file names.

To turn it off, click **Turn off…** there. Schedules stop and the place hides. Its home, memory, list and chat stay, and a side or focus chat open beside it is archived as its × does; they come back when you turn it on again, on the agent it had or another you pick in the sheet. If that other agent can't take it over yet, the sheet says why and the assistant stays off. Times that passed while it was off don't run.

Turning it off deletes nothing. Its home stays in `~/.nushi/assistant` (**Open home in Files** shows it), its history and its chat in Nushi's data folder, and its agent keeps its sessions as for any chat. Nushi can't delete them from the app yet. Uninstalling, `--zap` included, leaves the home: it is the assistant's memory, and a Nushi installed again takes it up. `--zap` deletes the history and the chat with the rest of Nushi's data.

Until beta 3 the home was in Nushi's data folder. The first start of beta 3 moves it to `~/.nushi/assistant` by itself, and a line in the chat says so; the chat goes on in a fresh session there. In a terminal in the new home, Claude asks again whether to trust the folder and its MCP servers, and its list of sessions there starts at the move (an older session still resumes by its id). If the move can't happen yet, the chat says why and the home stays where it was. A few things stay outside it too, such as an MCP server's sign-in: [What stays on disk](https://github.com/afrase/nushi/blob/main/docs/assistant.md#what-stays-on-disk) lists them.

Nushi keeps every version of the home in a git store in its data folder, outside the home: it commits before each run, before and after each memory consolidation, and when a schedule changes. Your own git settings and hooks aren't used there.

**Settings › Chat history** never lists the assistant's chat: its copy is always kept, and every word is also in its home's `chat/` folder.

## Today

While the assistant is on, **Assistant** sits at the top of the sidebar, under **New chat**. Click it, or choose **View › Assistant**, to open its place. It opens on **Today**: the assistant's one chat, with today's date and its cards in a column on the right. A dot on the row means it's working, waiting on you, or has a reply you haven't read.

- **Today**, **To do**, **Schedules** and **Memory** at the top switch pages. In a narrow window they become a menu (**Today ▾**), and the column on the right hides.
- The column's first card, **To do**, shows the first five items of your list. Click one to open it on the To do page; **See all** opens the whole list. Under it come **Offers** (only while its file can't be read), **Coming up**, **Notes** and **MCP servers**; drag a card's title to move it. Drag the column's left edge to make it wider or narrower; a double click puts it back.
- **Find** (⌘F) searches the whole chat. From Schedules it goes back to Today first.
- **⋯** has **Offers**, **Open home in Files**, **MCP servers…**, the agent it runs on (opens **Settings › Assistant**), and **Turn off assistant…**.
- Files, a side chat and the browser open on the right, as in any chat, and stay there when you switch pages.

**Notes** in the column lists the documents the assistant wrote for you, newest first: meeting notes, a page that tracks something. Ask for one ("keep notes of my 1:1s with Hazel") and it writes it in its home's `notes/` folder, one file per person or topic, and keeps it up to date.

1. On **Today**, find **Notes** in the column on the right.
2. Click a note to open it in the Files pane beside the chat: Markdown shows rendered, a page in the preview.
3. With more than six, click **All N in Files** to see the whole folder in the Files pane.

Each row shows the note's title (its first heading, or the file's name) and when it last changed. The list updates as the assistant finishes a turn and as the folder changes. With none yet, Notes says so.

The assistant's chat runs for months, so a line across it marks where each day starts ("Monday 14 December"). A turn a schedule started shows a small clock with the schedule's name and the time it ran ("Morning prep, 08:47") in place of the schedule's own words, which are in its file.

When the assistant adds, changes or removes a schedule during a turn, a small chip under its reply says so ("Schedule added: Morning prep"). A scheduled run that found nothing to say leaves nothing in the chat, and the agent's own compaction of the conversation isn't shown: the assistant starts fresh sessions under the same chat instead.

The Mac notifies you as **Assistant** ("Assistant finished", "Assistant needs you"), whichever agent it runs on. Click one to open the place. A scheduled run that stayed quiet sends none.

After Nushi restarts, the assistant's chat stays asleep until you send it something, even with **Keep transcripts** off: its copy is always kept.

Its messages offer no Rewind to here or Fork from here, since the assistant keeps one chat that only goes forward. A side chat still opens from a selection, as in any chat, but it has no **Keep as chat**: it would copy the assistant's whole conversation into a chat of its own.

The assistant's chat is never forked, renamed, pinned, archived, rewound or deleted, so those aren't in its menus. It has no context meter or **Compact**: Nushi moves it to a fresh session on its own, and does so at once when its session can't be opened again, or when a reply fails before the agent ran any tool (your message then goes once more).

## To do

The assistant keeps your list in `TODO.md` in its home, plain Markdown you can also edit by hand. The **To do** page shows it. It's just a list: you decide what to do and when, and nothing picks, ranks or nudges.

1. Open the **Assistant** place and click **To do**.
2. Type in **Add to your list** and press Enter.
3. Tick an item when it's done. It stays where it was, struck, with **Undo**, until you leave the page.

- Items with a due date come first, soonest first, late ones marked ("2 days late"); the rest follow, oldest first. **Waiting**, **Someday** and **Done** are folded; click one to open it.
- Each item is a short title and its notes. A row shows the title and the first line of the notes.
- The day starts at 04:00, so late at night it's still the day before.
- The assistant adds what you said you'd do, with the why in its notes, and says so in one line. Your project chats can add an item too, when you ask them or when their work waits on you: the row says **From a chat**, and a click on that opens the chat.
- If the list changed while you looked (you edited the file, or the assistant did), Nushi says "The list changed. Here it is again." and changes nothing.

Click a row to open it in place; click it again, or press Esc, to close it. The opened item shows:

- its due date, as a button that changes it, and where it came from;
- **From the chat**: the words of a chat that added it, read only;
- **Notes**: what it is and why, in Markdown. A path to a file in the assistant's home, like `notes/orders-2026.md`, is a link that opens the file in Files.

To change the notes:

1. Click **Edit** beside **Notes**.
2. Write in the box and click **Save**. Cancel, or Esc, drops your change.
3. If the notes changed meanwhile (the assistant wrote to them), Nushi shows them under the box: **Save** again replaces them, **Cancel** keeps theirs.

The row's **⋯** has **Edit title**, **Due date…**, **Waiting on…**, **Someday** (or **Back to the list**), **Chat about this** and **Remove**. The keyboard works too: arrows move, Enter opens, Space ticks, E edits the title, Delete removes. If a new title can't be saved, **Edit title** starts from what you typed until you leave the page.

**Chat about this** gives an item its own chat, a focus chat, beside the assistant's chat:

1. On the To do page, click **Chat about this** on an opened item, or in its **⋯**. Its chat opens on the right with the item's notes as its context, and waits for you.
2. Say what you want done. When it finishes, ticks the item or needs someone, a notice in the assistant's main chat says so, with the result and **Open**, and the assistant knows it at your next message.
3. Click **Chat about this** again any time to see its chat.

To have the assistant start on an item without opening it, ask in the main chat. An item that belongs to a project is coding work: its **⋯** has **New chat in** that project, with the item in the box for you to send. One focus chat or side chat shows at a time; opening another asks first. The phone has no To do page and no focus chats: ask in the chat.

## Schedules

A schedule is a prompt the assistant runs on its own at set times: every weekday morning, every Friday afternoon, once next Tuesday. Ask for one in the chat ("every weekday morning, sometime between 8 and 10, check my mail and offer to prep me") and the assistant writes it as a file in its home's `schedules/` folder.

1. Open the **Assistant** place and click **Schedules**.
2. Each row shows the schedule's name, **When** it runs in words, its **Last run**, its **Next run**, an **On** switch and **Run now**.
3. Click a row to open its sheet on the right.

- **On** turns a schedule off or on. Turning one on never runs a time that already passed today.
- **Run now** runs it at once. While a run goes, the button reads **Running…** (**Consolidating…** on the **Memory consolidation** row), held down with a spinner on it at the same size and place, and **Last run** says **Running 4 min** (the consolidation's **Consolidating 4 min**, in Today's **Coming up** too), or **Waiting for you** when it needs an answer in the chat.
- A run that finds nothing to say stays quiet: nothing shows in the chat, and **Last run** says **stayed quiet**.
- A run waits 2 minutes after the Mac wakes or Nushi starts, so the network is back.
- A schedule that couldn't run on time, within 10 minutes of its time (or inside its "sometime" window), doesn't run late by itself. **Last run** says why, for example **Missed 09:00: the Mac was asleep**, and **Run now** beside it runs it. A schedule whose file has a `late: run` line instead runs once at the first chance after; its row says **Runs late if missed**. Ask the assistant to "run it even if I open the laptop late" to get that.
- A schedule with **Once a day** on runs at most once a day: if it already ran that day (or is running) and didn't fail, by **Run now** or at an earlier time, its time is skipped. Its row says **Once a day** under **When**, **Next run** moves to its next day's time once a run starts that day, and back if that run fails, and **Last run** says why a time was skipped, for example **Skipped 09:00: already ran at 07:12**. A run that failed doesn't count. With several times a day, only the first runs. Turn it on in the schedule's sheet, or ask the assistant ("don't run it again if I ran it already today").
- A file that doesn't read shows its error in red in place of **When**, and its switch and **Run now** stay off until it's fixed.

On **Today**, the **Coming up** card in the column lists each schedule's next run ("Tonight 03:00", "Tue 08:00 to 10:00", "Off"). A missed run comes first, with why and **Run now**. A time skipped today says why under the next run.

To change a schedule, ask the assistant, edit its file, or use its sheet:

1. Click its row on **Schedules**. Its sheet opens on the right; in a narrow window it covers the table, and the back arrow returns to it.
2. Change its **Name**, **When** (its reading in words shows under it as you type, or why it doesn't read) or the **Task**.
3. Click **Save**. Only a when that reads is saved. **Saved** shows beside the button until your next change.

- **On** in the sheet acts at once, as the row's switch does, and so do **Run late if missed** and **Once a day**. None of them saves what you typed in the fields. The **Memory consolidation** sheet has neither of the last two.
- If the file changed while the sheet was open (the assistant edited it, say), **Save**, **Run late if missed** and **Once a day** write nothing: the sheet says so and shows the file's new text, for you to change again.
- Closing the sheet, or clicking another row, with changes not saved asks first: **Discard** drops them, **Cancel** keeps the sheet. Leaving **Schedules** drops them without asking.
- **Delete…** removes a schedule's file after you confirm; the home's history keeps it. **Memory consolidation** has no **Delete…**: turn it off instead.
- A file that doesn't read shows why at the top of its sheet, with what the file holds in the fields. Fix them and click **Save** to write the file again.
- **Stop**, at the end of **Last run**, stops the run going now, with a spinner on itself while it does. It's off while nothing runs, and while a run waits behind another turn (the sheet says **Waits for the current turn**): that run starts after the turn. If the run ended just as you pressed it, the sheet says so and nothing else is stopped.
- **Open in Files** opens the file itself.
- A change saved in the sheet gets no notice in the chat, and a time already past today doesn't run because of it.

## Memory consolidation

Each night the assistant consolidates its memory from the days of its chat. It runs in a hidden session in its home, so nothing of it shows in the chat, and commits the home before and after.

- It's the **Memory consolidation** row on **Schedules**, at 03:00 unless you ask for another time. Unlike your schedules, it may run late: if the Mac was asleep or Nushi wasn't running, it runs at the first chance after. It runs only when there's new chat to consolidate.
- **Consolidate now** on its row runs it at once, today's chat included.
- Memory consolidation is the assistant's own upkeep, so it doesn't show on **Today**. What it did is on the **Memory** page ([Memory](#memory)).
- When the last consolidation failed, stalled, or did something worth a look (such as removing a large share of memory's lines), the **Memory** tab shows a small dot, and so does **Last consolidation** on the **Memory** page; point at either to see why. Both go once you've opened **Last consolidation**.
- With memory consolidation off, **Last consolidation** on the **Memory** page says **Off**; its card says **Memory is not consolidated**, with **Turn on**. A `schedules/dream.md` that's missing or can't be read shows **Off** there too, and its card has **Restore**.

To change memory consolidation, ask the assistant ("consolidate at 5 instead of 3, and never merge anything about the hiring plan"), or use its sheet:

1. Click the **Memory consolidation** row on **Schedules**.
2. Change **When**, or write **Your consolidation rules**: plain words that win over the built-in steps. **Show built-in steps** shows those steps, to read.
3. Click **Save**.

- **On** turns memory consolidation off or on at once.
- **Consolidate now** runs it at once, as on its row.
- If `schedules/dream.md` doesn't read, its sheet says why, and **Restore** writes back the newest version that read (or the default). While the file reads, **Restore** is off: there's nothing to restore.
- **See or undo in Memory** opens the **Memory** page on **Last consolidation**, where each consolidation's changes show and the last can be undone.
- **Stop** at the end of its **Last run** stops a consolidation that's running. Its days of chat are consolidated again next time.

## Memory

The **Memory** page shows what the assistant keeps and what the last consolidation changed in it, and steps a consolidation back when it got something wrong.

1. Open the **Assistant** place and click **Memory**.
2. On the left are its files: `MEMORY.md` with its line count, each topic in `memory/`, **journal** with its day count (a click shows the newest day), and `SOUL.md`. Click one to read it on the right, from its top; **Open in Files** opens it to edit, and **Open home in Files** the whole home. The page opens on `MEMORY.md`.
3. Under the files, click **Consolidation** › **Last consolidation**. Its card takes the right side: it shows when it ran ("Consolidated today at 09:13", "Consolidated yesterday at 03:00", or "Failed today at 03:04" when the last one failed), how many lines it added and removed, the days of chat it took, and each line under its file's name: added with a plus, removed struck through. Under them, **Report** shows what the consolidation said it did, as formatted text, its first few lines; **Show all** opens the rest. **Earlier consolidations** lists the ones before.

- **Undo last consolidation** puts memory back as it was before that consolidation. If a turn is running, it waits for the turn to end, with a spinner on the button. The card then shows **Undone**, strikes its lines, and names the consolidation the next press steps back ("Pressing it again undoes the consolidation of Sun 13 Dec."). The next consolidation does those days again.
- If memory changed since in a way the undo can't merge, nothing is changed: the files from before the consolidation go to `restored/` and the card says where, with **Open in Files**.
- Undo leaves `chat/`, the conversation record, alone. When a consolidation changed `chat/` itself, the card says so with **Restore**, which puts those files back and keeps what was said since.
- **Consolidate now** runs the consolidation at once; its lines show as placeholders until it ends.
- The card warns when a consolidation removed more than a quarter of memory's lines, when it was the first with new consolidation rules, when the last consolidation failed or stalled, and when `schedules/dream.md` is off (**Turn on**), missing or can't be read (**Restore** brings back its last good version).

In a narrow window the list is a menu over what you picked, **Last consolidation** under **Consolidation** at its end.

## Offers

When a reply leaves a useful next step, the assistant ends it with an offer, as a button under the reply ("Prep notes for the 1:1 with Ben"). Most replies have none; usually it is one, at most three. Press one to send its words as your message, just as if you had typed them.

- Only the latest reply has them. Once you send a message, typed or by pressing one, they go at once, and they don't come back under that reply, after a relaunch either. A scheduled run that follows the reply takes them away too, unless it stays quiet.
- If the message doesn't go after all (the send fails, you take it back out of the queue, or Stop takes it back), they come back.
- Typing works as well ("the second one, but shorter").
- A side chat opened from the assistant's chat shows its offers as buttons too, and a press sends into the side chat.
- A button always shows all its words, wrapped to at most three lines. An offer too long for that shows as plain text under the reply, with no button. One that starts with `/`, or holds hidden or direction-changing characters, gets no button either.
- A schedule that missed its time leaves one line in the chat ("Friday wrap-up did not run at 16:00. Run it now?") with **Run now**, which runs it. The button shows pressed once the schedule has run. Only its latest miss is offered; older ones are on **Schedules**. The phone shows the line without the button.

To stop offers, uncheck **Offers** in the place's **⋯**, turn off its switch in **Settings › Assistant**, or ask ("stop offering things"). The buttons go at once, on the Mac and the phone, and from its next session the assistant ends replies without them. To have them back, check **Offers** again in either place, or ask ("offer things again"). The switch is kept in `options.json` in the assistant's home, and in your settings file as `"assistant.offers"`: change either and the other follows. If that file can't be read, an **Offers** card in **Today**'s column (under **To do** unless you've moved the cards) says why, with **Restore**, which writes it again as it last read.

## MCP servers

Mail, calendar and the like reach the assistant through MCP servers on its agent. Your own servers apply as in every chat; one added for **This assistant only** goes in the home's `.mcp.json` and reaches only the assistant.

The **MCP servers** card in **Today**'s column lists the servers its agent uses in the home, each with its state. For an agent whose MCP config Nushi doesn't read, it says the servers are in that agent's own config.

To add a server for the assistant:

1. In **Today**'s **MCP servers** card, click **Add…** (or **Manage…** once it has some), or choose **MCP servers…** in the assistant's **⋯**.
2. Settings › **MCP servers** opens on the assistant's home and its agent. Click **Add server**.
3. **This assistant only** is picked. Choose **Yours** instead for a server every chat should have.
4. Fill in the server and click **Add**.

In the home, a Claude server of yours has no switch: turning it off there, in Nushi or in a terminal, would change Claude's own settings, so remove it or keep it on. A server in **This assistant only** keeps its switch. **Local** isn't offered in the home, nor PiG's project servers. On Codex, PiG, Ante and Freehand you add servers of yours there; Codex's and PiG's keep their switch, which turns one off in every folder. A Claude server in **This assistant only** reads **Ready**: Claude asks about project servers only in a terminal, and the assistant's chat loads it as it is. **Log in** signs in to a server here as anywhere else; the sign-in stays in the agent's own store.

## Other chats

The assistant can read what your other chats did, to tell you what's left or plan your day. Ask it ("what did I do yesterday?", "what's still open from this week?").

- It reads each chat's prompts and closing replies with their times, archived chats included, from Nushi's own copy of each chat. It doesn't wake a chat or ask its agent.
- A chat with **Keep transcripts** off shows only its title and when it last changed.
- While the assistant is on, your Claude, Codex, Freehand and OpenCode chats can read the same, so you can ask there too.

## On the phone

While the assistant is on, **Assistant** is the first row in the phone's chat list, above **Needs you**. Tap it to open its chat, titled **Assistant**, where you can send it a message and read what it said. Its chat shows on the phone as on the Mac: the day lines, a scheduled run's clock and name, the schedule chips, and nothing of a run that stayed quiet. While it's off, the phone doesn't list it.

The phone has only the chat: **Today**'s column, **To do**, **Schedules** and its settings are on the Mac. Its **⋯** has no **Rename**, **Fork**, **Pin** or **Archive**, as on the Mac. To change a schedule or your list from the phone, ask in the chat.

The phone's web app is updated with stable releases, so during a beta the phone shows the assistant's chat as a plain chat among the others: offers are lines of text with no buttons, and a missed run's line has no **Run now**. Its notifications come from your Mac, so they already say **Assistant**, and a run that stayed quiet sends none.
