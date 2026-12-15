# 0169. A code box in the prompt box

Status: accepted, 2026-12-15.

## Context
Slack and Claude Code turn three backticks into a box for code, which the arrows leave. Nushi's box already drew a fenced block in the code font with its fences muted (ADR 0160), but it stayed prose to the keys: Enter sent a half-written block, and a block at the end of the text had no line after it to move to. Slack makes its box as the third backtick is typed; here the box should come only on ⇧⏎, so typing backticks in prose never changes anything by itself. The box's text stays the Markdown that is sent.

## Decision
- **A code box** is a closed fenced block whose opening fence starts its line (`code_box.dart`'s `codeBoxes`, from `markRuns`). One in a quote, a list item or indented keeps ADR 0160's look and keys, so a panel always means the box's keys apply. However the block came (typed, pasted, a draft, Up), closed it is a box.
- **Made by the line key**: ⇧⏎ (⏎ with "Enter starts a new line" on) with the caret at the end of a line holding only a fence and maybe a language word adds a closing fence of the same run on its own line and puts the caret between. It is decided by trying it: the text with the closer put in is read as the panels read it, and the box is made only when no fence is left open and the new box runs from the caret's line to that closer. So a fence typed above a block, the opener of a block already closed, a closer, or a fence under a quote's open fence gets no closer, and the key does what it did before.
- **Drawn behind the text**: a render object behind the `TextField` paints each box's panel (code's sunk fill, the hairline, the transcript's code-block corner; on a light theme, where code's fill is only a step off the card, a step deeper and a firmer hairline) from just above its opening row to the bottom of its closing row, 4 px past the text on each side where the card has room. The field's text, strut and padding never change, so nothing moves. The fence lines stay drawn, muted, inside the panel: the strut keeps a hidden line's row, and the caret would land where nothing shows. The language word is a label: the code font a size down, semibold, in the secondary ink.
- **Keys** (`code_box_keys.dart`, before Enter's own): Enter keeps its keys in a box, whatever "Enter starts a new line" says: the send key sends the whole message, the block closed as it is, and the line key (⇧⏎, ⌥⏎, ⌃⏎, or ⏎ with that setting on) from the end of the opening line to the start of the closing one adds a line with its indent; past the closing fence it starts a line as in prose. ↓ on the last row of the code or the closing fence goes to the line after, ↑ on the first row or the opening fence to the line before; a line is added when the box ends or starts the text or meets another box. ⌫ in an empty box removes it; at the box's edges (the code's first and last line, the lines around the box) ⌫ and ⌦ only move the caret, and their repeats stop there: the rest of a hold that began with such a press does nothing, since each repeat would start from the moved caret and go on. Tab and ⇧Tab indent and outdent code by four spaces. Each edit sets the value once, one undo step.
- **A closing fence typed by hand** on the box's last line steps over the closer that's there (`CloserTypedThrough`), as editors do for a closing bracket, so the old habit of typing both fences ends with one block.
- **Around it**: `@` offers no files inside a box; a character typed elsewhere in the chat (ADR 0121) goes on a line after a box, never onto its fence; the + menu's `/` goes on a line before a fence at the text's start.
- **Where**: the desktop prompt box, the side chat's too; not command mode, not the phone (it only sends prompts), not comment, reply, subagent or question boxes, which keep ADR 0160's look.

## Consequences
- Flutter's undo groups changes in half-second windows: a fence and ⇧⏎ typed quickly come back with one ⌘Z together.
- A fence typed above a block pairs with that block's opener while it's being typed, and the panel briefly wraps the text between, as ADR 0160 already has the code font do; ⇧⏎ then puts things right.
- The panel reaches 3 px above the opening row, behind the descenders of the line before; a box on the field's first row reaches only into the field's padding, so its top edge is never cut.

## Alternatives considered
- Making the box on the third backtick, as Slack does: asked against; prose with backticks would turn into a box.
- Hiding the fence lines as the panel's edges: the strut keeps their rows, so the caret could sit on a row with nothing drawn and one ⌫ would take a hidden backtick (ADR 0160's rule).
- Enter adding a line in a box, with ⌘⏎ sending there (a beta had it on 2026-12-15): asked against; ⇧⏎ stays the line key everywhere, so sending never depends on where the caret is, and the closer already in place keeps what ⏎ sends a closed block.
- Padding the field around a box: prose would jump as a box appeared.
- A separate code field inside the box: two fields, two undo histories, and the text sent would no longer be what the box holds.
