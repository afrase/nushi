# 0062. Drafts kept on disk

## Context
"Save what the user types into the input box. I have a large message, and if the app crashed or reset, it would suck to lose it." A chat's draft (the box's text, @-mentioned files, reply cards, images, the subagents' boxes) lived on the chat in memory only: it outlived the box, not the app.

## Decision
- The Mac keeps every chat's draft in `drafts.json` in the data folder (0600, written whole: a file beside it renamed over it), with each image as a file in `drafts/` (0600; the folder 0700) named in the draft. Saved 500 ms after the draft stops changing, at once when it empties (sent or cleared), and when the app goes to the back or quits; put back when the app lists the chat.
- What's kept: the text with its cursor, the mentions, the reply cards, the images, a quote not yet taken, the subagent a taken-back message was for, and each subagent box's text. Not the reply box over a selection or a review comment being written: both are short and tied to what's on screen.
- An empty draft isn't written (no drafts: no file). A draft goes with its chat: deleted (here or while the app was away) or archived. Nothing is truncated: a draft over 1 MB is kept whole.
- The phone keeps the text and the reply cards (no images) in IndexedDB, one record beside its pairing, saved the same way and when the page hides; Forget this Mac removes it.
- `Drafts` (the app's `drafts.dart`) does the when; a `DraftStore` does the where (`drafts_mac.dart`, `phone/phone_drafts.dart`), given to the `Daemon` at start. Tests get none.

## Consequences
- What you write sits on disk in clear until sent, as the transcripts' copies do (ADR 0047).
- A crash loses at most the last 500 ms of typing.

## Amendment (2026-11-01)
GitHub's and Jira's comment boxes are kept too, in a file of their own: [ADR 0073](0073-comment-drafts-kept-on-disk.md).

## Amendment (2026-12-02)
A chat's draft also keeps its Changes view's commit message (`commit`: its text and cursor) and its side chat's box (`side`: its text and reply cards), saved and cleared as the box's draft is (a commit or a send empties them). A side chat ends with the daemon and is orphaned by a relaunch, so the side chat's box is kept until a side chat of the chat opens with an empty box, which takes it back ([ADR 0027](0027-what-lives-only-in-memory.md)'s amendment of the same day).

## Amendment (2026-12-22)
The side chat's slot also holds focus chats now ([ADR 0168](0168-the-assistant-one-endless-chat.md)), each on a To do item, and the kept box didn't say whose it was: words half written about one item showed in the next item's focus chat, or in a plain side chat. A focus chat's kept box now names its item's note and its chat (`todo`, `id`), and only a focus chat on that item takes it back, or the same chat after a relaunch or a restart, which doesn't know its item until it loads. A plain side chat's goes to the chat's next plain one, as before. There is still one kept box: it waits while another item's chat is open with nothing written, and what is written there replaces it. Keep as chat, which moves the words to the kept chat, drops it.

## Amendment (2026-12-26)
An archived chat keeps its draft, whoever archived it. An archive keeps the rest of the chat, and an agent can do it now too ([ADR 0174](0174-an-agent-archives-and-deletes-chats.md)), while words are being written there. An archived chat has no box, so they show again once it is unarchived. They go when the chat is deleted. The phone keeps its own drafts the same way.

## Amendment (2027-01-02)
A draft can exist before the chat itself. On the desktop, `LocalDrafts(dataDir)` gives each `LocalDraft` an opaque ID on this device. It uses `Random.secure()` to generate 32 lowercase hexadecimal digits. Each `LocalDraft` uses the composer's `Draft` and adds the folder, worktree request, agent, model and effort. An empty folder path means a scratch folder. Saving the draft creates no chat, agent session, scratch folder, branch or worktree.

Each draft has its own `local-drafts/<id>/draft.json` and its own `drafts/` folder for images. The store does not filter drafts by the daemon's chat list. After a downgrade, older versions can clean up images for `drafts.json` without deleting local draft images.

The store uses `Draft.isEmpty` to check the composer. Non-whitespace text, a file or an image counts as content. A missing image still counts until the caller removes its reference. When no first Send is pending, clearing the content immediately removes the saved copy but keeps the draft open. Discarding it cancels the autosave and closes the draft.

The desktop app creates one `DesktopDrafts` at startup. It waits until after the first frame to restore drafts so that reading images does not delay that frame. Switching chats or reconnecting to the daemon leaves drafts open. Each draft saves 500 ms after its last change. The app tries all pending saves and discards when it becomes inactive, hides or quits.

If a write fails, the app keeps the latest edits in memory. `retry()` always scans for saved drafts before it retries pending writes. It keeps open drafts and their edits. If a missing image becomes available again, the app reads it on the next launch. A failed write does not prevent the app from quitting. Only saved edits survive a restart.

### Saving the first Send

By the time the app learns whether the daemon accepted a message, the user may have changed the draft. `DesktopDrafts.prepare` takes an immutable snapshot of the exact text, folder, worktree choice, agent, model and effort. It generates a fresh request ID of 32 lowercase hexadecimal digits, independent of the draft ID.

Only plain text qualifies. `prepare` requires nonblank text and an agent. It rejects cards, file mentions and attachments, including missing images and files still loading.

`prepare` bypasses the 500 ms delay. The store writes the draft and snapshot together, then atomically replaces `draft.json`. Only then does `prepare` return the snapshot. If the write fails, `prepare` returns null and keeps the edits in memory. Restoring a snapshot makes no request and proves nothing about delivery.

Each draft can have one pending Send. Edits and autosaves keep the snapshot intact, even if the user clears the box. While `LocalDraft.pendingSend` holds a snapshot, `DesktopDrafts.discard` leaves the draft open. `DesktopDrafts.resolve` removes only the snapshot with the matching request ID. It keeps the current text even if it matches the snapshot.

After the daemon confirms acceptance, check that the request ID still matches. If the draft is unchanged, clear the original text before calling `resolve`. Resolving first risks a crash that leaves the accepted message looking unsent. If the user edited the draft, keep those edits. Matching text alone cannot establish that the draft is unchanged.

The store omits `pendingSend` when no Send is pending. After a downgrade, older versions of `LocalDrafts` treat the field as unknown. They list the draft ID in `unread` and leave the entire record untouched. They can still open ordinary drafts.

## Alternatives considered
- The daemon keeping drafts: one store for both, but a round trip per pause and a draft per device is what each wants.
- `app.json`: rewritten whole on every setting; a 1 MB draft would ride along each time.
