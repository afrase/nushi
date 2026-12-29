import 'package:flutter/widgets.dart';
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
