# 0175. The phone edits plain text

Status: accepted, 2026-12-27. Amends [0160](0160-the-box-draws-markdown-and-hides-its-markers.md) on the phone.

## Context

Flutter drew the draft while a hidden browser field handled text input. A long link could wrap to different lines in the two layouts even with the same font. Hiding Markdown markers made the difference larger. The phone could put a selection handle or spelling mark over the wrong word.

## Decision

Put one visible HTML text area in the message card. The browser draws the text, caret, selection and spelling marks and handles touch, scrolling, composition and undo. Flutter sizes the box from the browser's wrapped lines and the room above the keyboard. It keeps the card, buttons and suggestions.

Keep the same element across layout changes. Copy edits and selection changes into the chat's draft. Write back only when the app changes the draft, for example when the user recalls a message or picks a file suggestion. Writing keystrokes back to the field can interrupt composition or move the caret.

## Consequences

Markdown markers stay visible while writing on the phone. Return inserts a plain line break in the message box. The desktop editor and the transcript keep their formatting. A browser test covers editing with the shipped font and stylesheet. Widget renders on the VM use a Flutter field to check the surrounding layout.

## Amendment (2026-12-29): Renaming a chat

Two selections could appear over different parts of a title, even without Markdown or line breaks. Flutter scaled the text while iOS selected text in a separate input at 16px. Use one visible HTML input for the title. Set its text and selection once when the dialog opens. The browser handles scrolling, selection and edits. Return confirms the title unless the input method is composing.

## Amendment (2026-12-29): Other phone inputs

Use the same visible input for chat search, long menus and **Another folder**. Keep search and filtering local. Let the app clear a filter or replace a typed path when the user picks a folder. While a menu covers the screen only its own filter accepts touches.

Use the single-line input for the device name and the draft’s growing text area for the pairing link. The link still shows at most three lines and takes updates from the scanner. Unlike the draft, it must stay out of spelling and autocorrection. Ask the browser not to save or suggest form values.

Questions use a single line for an answer or a note on a choice. Give each question its own field so Undo cannot restore another question’s answer. Keep Return with the input method during composition, including a final candidate key that WebKit reports after composition ends.

Use the growing text area both to write a quoted reply and to edit its card. Return adds or saves a reply in the draft. It never sends the draft. Keep the focused editor visible when its content grows or the dialog loses room on rotation, even if the keyboard gets shorter.
