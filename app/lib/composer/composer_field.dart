import 'package:nushi/chats/chat.dart';
import 'package:nushi/composer/code_box.dart';
import 'package:nushi/composer/code_box_guard.dart';
import 'package:nushi/composer/code_box_panels.dart';
import 'package:nushi/composer/fences.dart';
import 'package:nushi/controls/browser_field_stub.dart'
    if (dart.library.js_interop) 'package:nushi/controls/browser_field_web.dart';
import 'package:nushi/controls/phone_input.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/spelling/spell_check.dart';
import 'package:nushi/spelling/spell_field.dart';
import 'package:nushi/theme/theme.dart';

/// The phone edits plain text in the browser. Desktop adds code boxes
/// and a spelling menu whose keys come before the box's ([SpellField]).
class ComposerField extends StatelessWidget {
  const new({
    required this.text,
    required this.focus,
    required this.hint,
    required this.roomy,
    super.key,
    this.chat,
    this.onChanged,
    this.locked = false,
    this.lines,
  });

  /// The current chat, or null for a local draft.
  final ChatState? chat;
  final ValueChanged<String>? onChanged;
  final ComposerText text;
  final FocusNode focus;
  final String hint;

  /// Whether it's read-only for now ([ChatState.rewinding]).
  final bool locked;

  /// Whether the controls sit below the text (`roomyRows`). In this layout,
  /// code panels extend into the card padding. The desktop field also needs
  /// less vertical padding because it no longer shares a row with buttons.
  final bool roomy;

  /// The most lines that fit above the phone keyboard. Resize the field
  /// in place so a change of height leaves composition alone.
  final int? lines;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final touch = TouchTargets.of(context);
    if (touch && lines != null) {
      final field = browserField(
        text,
        focus,
        hint: hint,
        locked: locked,
        lines: lines!,
      );
      if (field != null) return field;
    }
    // Apply the phone's scale once in widget tests and renders too.
    final size = touch
        ? MediaQuery.textScalerOf(context).scale(PhoneArea.textSize)
        : PhoneArea.textSize;
    final line = PhoneArea.textHeight(context);
    final around = PhoneArea.lineHeight(context) - line;
    return SpellField(
      text,
      focus: focus,
      chat: chat,
      locked: chat?.rewinding,
      builder: (context, focus, menu) => CodePanels(
        text: text,
        focus: focus,
        bleed: roomy ? 4 : 0,
        child: ConstrainedBox(
          constraints: BoxConstraints(
            maxHeight: switch (lines) {
              final n? => n * line + around,
              null => double.infinity,
            },
          ),
          child: _field(
            touch,
            TextField(
              controller: text,
              onChanged: onChanged,
              focusNode: focus,
              readOnly: locked,
              inputFormatters: [
                KeepFences(text),
                FenceKeeper(isCommand: text.isCommand),
                CloserTypedThrough(on: (t) => text.boxes.isNotEmpty),
                LineAfterBox(text),
              ],
              onTap: menu.tapped,
              contextMenuBuilder: menu.toolbar,
              autofocus: !touch, // no keyboard popping up
              minLines: 1,
              maxLines: 10,
              style: theme.ui(t.text, size: size),
              textAlignVertical: TextAlignVertical.center,
              decoration: InputDecoration(
                hintText: hint,
                hintStyle: theme.ui(t.hintOn(t.raised), size: size),
                // The box is one row: a hint never makes it two, even hidden
                // under what's typed (a long one ends in "…").
                hintMaxLines: 1,
                border: InputBorder.none,
                contentPadding: EdgeInsets.symmetric(
                  horizontal: 6,
                  vertical: touch
                      ? around / 2
                      : roomy
                      ? 2
                      : 6,
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }

  Widget _field(bool touch, TextField field) =>
      touch ? MediaQuery.withNoTextScaling(child: field) : field;
}

/// The editable field attached to [focus], or null if none is mounted.
EditableTextState? editableOn(FocusNode focus) =>
    focus.context?.findAncestorStateOfType<EditableTextState>();

/// Whether the global [point] is above the center of the caret at offset [at].
/// Used to place the caret after a click on a code fence. Returns null if
/// [field] has no layout yet.
bool? aboveCaretRow(EditableTextState? field, int at, Offset point) {
  final e = field?.renderEditable;
  if (e == null || !e.attached || !e.hasSize) return null;
  final row = e.getLocalRectForCaret(TextPosition(offset: at));
  return e.globalToLocal(point).dy < row.center.dy;
}
