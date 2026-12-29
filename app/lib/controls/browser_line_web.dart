import 'dart:js_interop';
import 'dart:math' as math;

import 'package:flutter/services.dart';
import 'package:nushi/controls/browser_editing_web.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/theme/theme.dart';
import 'package:web/web.dart' as web;

/// A dialog's single line of text, edited entirely in the browser like
/// the phone's draft (ADR 0175). Copy edits to the dialog, but never
/// write them back over the browser's selection or composition.
Widget browserLine(
  TextEditingController text, {
  required String label,
  required TextStyle style,
  required VoidCallback onChanged,
  required VoidCallback onSubmitted,
  String? hint,
}) => BrowserLine._(text, label, style, onChanged, onSubmitted, hint);

class BrowserLine extends StatefulWidget {
  new _(
    this.text,
    this.label,
    this.style,
    this.onChanged,
    this.onSubmitted,
    this.hint,
  ) : super(key: ObjectKey(text));

  final TextEditingController text;
  final String label;
  final TextStyle style;
  final VoidCallback onChanged;
  final VoidCallback onSubmitted;
  final String? hint;

  @override
  State<BrowserLine> createState() => BrowserLineState();
}

class BrowserLineState extends State<BrowserLine> {
  final _focus = FocusNode();
  final _events = web.AbortController();
  web.HTMLInputElement? _input;
  web.ResizeObserver? _arrival;
  bool _composing = false;

  @override
  void dispose() {
    _events.abort();
    _arrival?.disconnect();
    focusBrowserEditor(_input, false);
    _focus.dispose();
    super.dispose();
  }

  /// Widget tests supply the element since they draw no platform views.
  @visibleForTesting
  void attach(Object element) {
    if (!mounted) return;
    final input = element as web.HTMLInputElement;
    _input = input
      ..className = 'line'
      ..type = 'text'
      ..autocomplete = 'off'
      ..spellcheck = false
      ..enterKeyHint = 'done'
      ..setAttribute('autocorrect', 'on')
      ..setAttribute('autocapitalize', 'off')
      ..setAttribute('aria-label', widget.label)
      ..placeholder = widget.hint ?? ''
      ..value = widget.text.text;
    _appearance();
    final selection = widget.text.selection;
    if (selection.isValid) {
      input.setSelectionRange(selection.start, selection.end);
    }
    final options = web.AddEventListenerOptions(signal: _events.signal);
    void listen(String event, VoidCallback f) {
      input.addEventListener(event, ((web.Event _) => f()).toJS, options);
    }

    listen('focus', _focus.requestFocus);
    listen('blur', _focus.unfocus);
    listen('input', _read);
    listen('compositionstart', () => _composing = true);
    listen('compositionend', () {
      _composing = false;
      _read();
    });
    input.addEventListener('keydown', _key.toJS, options);

    // The dialog can have focus before Flutter inserts the platform view.
    // Only catch up once: a keyboard resize must not move the selection.
    _arrival = web.ResizeObserver(
      ((JSArray<web.ResizeObserverEntry> _, web.ResizeObserver observer) {
        if (!mounted || !input.isConnected) return;
        observer.disconnect();
        if (_focus.hasFocus) focusBrowserEditor(input, true);
        // WebKit can leave the start of a long title in view even with
        // the caret at its end. Leave any other selection alone.
        if (input.selectionStart == input.value.length) {
          input.scrollLeft = input.scrollWidth.toDouble();
        }
      }).toJS,
    )..observe(input);
  }

  void _read() {
    final value = _input!.value;
    if (widget.text.text == value) return;
    widget.text.text = value;
    widget.onChanged();
  }

  void _key(web.KeyboardEvent event) {
    // Safari can end composition before delivering the candidate's Enter
    // with keyCode 229. Leave that key to the input method too.
    if (event.key != 'Enter' ||
        _composing ||
        event.isComposing ||
        event.keyCode == 229) {
      return;
    }
    event.preventDefault();
    if (event.repeat || ModalRoute.isCurrentOf(context) == false) return;
    _read();
    widget.onSubmitted();
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    _appearance();
  }

  double get _size =>
      MediaQuery.textScalerOf(context).scale(widget.style.fontSize!);

  void _appearance() {
    final input = _input;
    if (input == null) return;
    styleBrowserEditor(input, NushiTheme.of(context).t, _size);
    input.style.pointerEvents = ModalRoute.isCurrentOf(context) == false
        ? 'none'
        : 'auto';
  }

  @override
  Widget build(BuildContext context) => Focus(
    focusNode: _focus,
    autofocus: true,
    onFocusChange: (focused) => focusBrowserEditor(_input, focused),
    // Outside composition, let Flutter move focus and dismiss the dialog.
    onKeyEvent: (_, e) =>
        !_composing &&
            (e.logicalKey == LogicalKeyboardKey.tab ||
                e.logicalKey == LogicalKeyboardKey.escape)
        ? KeyEventResult.ignored
        : KeyEventResult.skipRemainingHandlers,
    child: Builder(
      builder: (context) => InputDecorator(
        isFocused: Focus.of(context).hasFocus,
        decoration: const InputDecoration(contentPadding: EdgeInsets.zero),
        child: SizedBox(
          height: math.max(TouchTargets.size, _size * widget.style.height!),
          child: HtmlElementView.fromTagName(
            tagName: 'input',
            onElementCreated: attach,
          ),
        ),
      ),
    ),
  );
}
