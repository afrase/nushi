import 'package:nushi/flutter_ui.dart';
import 'package:nushi/theme/theme.dart';
import 'package:web/web.dart' as web;

/// Flutter draws the frame. The browser draws the text and the selection
/// in the same element, at the phone's text scale (ADR 0175).
void styleBrowserEditor(
  web.HTMLElement field,
  Tokens t,
  double size, {
  Color? color,
}) {
  field.style
    ..color = _css(color ?? t.text)
    ..setProperty('color-scheme', t.brightness.name)
    ..setProperty('--size', '${size}px')
    ..setProperty('--hint', _css(t.hintOn(t.raised)))
    ..setProperty('--selection', _css(t.textSelection));
}

/// CSS puts alpha last.
String _css(Color color) {
  final hex = color.toARGB32().toRadixString(16).padLeft(8, '0');
  return '#${hex.substring(2)}${hex.substring(0, 2)}';
}

/// Flutter focus can arrive before the element is on the page.
void focusBrowserEditor(web.HTMLElement? field, bool focused) {
  if (field == null || !field.isConnected) return;
  if (focused && web.document.activeElement != field) {
    field.focus(web.FocusOptions(preventScroll: true));
  } else if (!focused && web.document.activeElement == field) {
    field.blur();
  }
}

/// A tap on Flutter's canvas can move DOM focus to the field's host
/// before the app knows whether this is a tap or a scroll. Keep focus
/// through a scroll. Another field that gains it keeps it.
void browserBlurred(web.FocusEvent e, web.HTMLElement field, FocusNode focus) {
  if (!focus.hasFocus) return;
  final to = e.relatedTarget;
  if (to != null && (to as web.Node).contains(field)) {
    field.focus(web.FocusOptions(preventScroll: true));
  } else {
    focus.unfocus();
  }
}

/// Match the phone's tap-outside rule for Flutter fields. The draft has
/// its own card; elsewhere Flutter draws the label, icons and focus ring
/// but not the hint (the browser puts it where the text starts).
Widget browserEditor(
  BuildContext context, {
  required FocusNode focus,
  required TextField? field,
  required ValueChanged<bool> onFocusChange,
  required FocusOnKeyEventCallback onKeyEvent,
  required Widget child,
}) => Focus(
  focusNode: focus,
  autofocus: field?.autofocus ?? false,
  onFocusChange: onFocusChange,
  onKeyEvent: onKeyEvent,
  child: TextFieldTapRegion(
    onTapOutside: (e) {
      if (focus.hasFocus) {
        Actions.maybeInvoke(
          context,
          EditableTextTapOutsideIntent(focusNode: focus, pointerDownEvent: e),
        );
      }
    },
    onTapUpOutside: (e) {
      if (focus.hasFocus) {
        Actions.maybeInvoke(
          context,
          EditableTextTapUpOutsideIntent(focusNode: focus, pointerUpEvent: e),
        );
      }
    },
    child: field == null
        ? child
        : Builder(
            builder: (context) => InputDecorator(
              isFocused: Focus.of(context).hasFocus,
              decoration: field.decoration!.copyWith(
                // Leave a floating label clear of the outline's corner.
                contentPadding: field.decoration!.labelText == null
                    ? EdgeInsets.zero
                    : const EdgeInsets.symmetric(horizontal: 8),
                maintainHintSize: false,
              ),
              child: child,
            ),
          ),
  ),
);

/// Safari can finish composition before delivering the candidate's Enter
/// with keyCode 229. Leave that key to the input method too.
bool browserReturn(web.KeyboardEvent event, {required bool composing}) =>
    event.key == 'Enter' &&
    !composing &&
    !event.isComposing &&
    event.keyCode != 229;
