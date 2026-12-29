import 'dart:js_interop';
import 'dart:math' as math;

import 'package:flutter/services.dart';
import 'package:nushi/controls/browser_editing_web.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/theme/theme.dart';
import 'package:web/web.dart' as web;

/// A single line edited in the browser. Keep the same element across
/// rebuilds, but give each question on a card its own text and undo stack.
Widget browserLine(TextField field, {required bool inMenu, String? label}) =>
    BrowserLine._(field, label, inMenu);

class BrowserLine extends StatefulWidget {
  new _(this.field, this.label, this.inMenu)
    : assert(field.maxLines == 1, 'BrowserLine edits a single line'),
      super(key: ObjectKey(field.controller));

  final TextField field;
  final String? label;
  final bool inMenu;

  @override
  State<BrowserLine> createState() => BrowserLineState();
}

class BrowserLineState extends State<BrowserLine> {
  TextField get _field => widget.field;
  TextEditingController get _text => _field.controller!;
  FocusNode? _ownFocus;
  FocusNode get _focus => _field.focusNode ?? (_ownFocus ??= FocusNode());
  final _events = web.AbortController();
  web.HTMLInputElement? _input;
  web.ResizeObserver? _arrival;
  bool _composing = false;
  bool _current = true;

  @override
  void initState() {
    super.initState();
    _text.addListener(_write);
    openMenus.addListener(_cover);
  }

  @override
  void dispose() {
    _events.abort();
    _arrival?.disconnect();
    openMenus.removeListener(_cover);
    _text.removeListener(_write);
    focusBrowserEditor(_input, false);
    _ownFocus?.dispose();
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
      ..setAttribute('autocapitalize', 'off');
    _update();
    _write();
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

    // Focus can arrive before Flutter inserts the platform view. Only
    // catch up once: a keyboard resize must not move the selection.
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
    final input = _input!;
    if (_text.text == input.value) return;
    if (_field.readOnly) return _write();
    _text.value = TextEditingValue(
      text: input.value,
      selection: TextSelection(
        baseOffset: input.selectionStart!,
        extentOffset: input.selectionEnd!,
      ),
    );
    _field.onChanged?.call(input.value);
  }

  /// Only outside edits (clearing a filter, picking a folder, typing to
  /// focus a question) go back. Never echo keystrokes over a composition.
  void _write() {
    final input = _input;
    if (input == null || input.value == _text.text) return;
    _composing = false;
    input.value = _text.text;
    final selection = _text.selection;
    if (selection.isValid) {
      input.setSelectionRange(selection.start, selection.end);
    }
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
    if (event.repeat || !_available || _field.readOnly) return;
    if (ModalRoute.isCurrentOf(context) == false) return;
    _read();
    final submit = _field.onSubmitted;
    if (submit == null) {
      _focus.unfocus();
    } else {
      submit(_text.text);
    }
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    _current = ModalRoute.isCurrentOf(context) ?? true;
    _update();
  }

  @override
  void didUpdateWidget(BrowserLine oldWidget) {
    super.didUpdateWidget(oldWidget);
    _update();
  }

  bool get _available => _current && (widget.inMenu || openMenus.value == 0);

  void _cover() => _input?.style.pointerEvents = _available ? 'auto' : 'none';

  TextStyle get _style {
    final theme = NushiTheme.of(context);
    return theme
        .ui(theme.t.text, size: ControlSize.touch.text)
        .merge(_field.style);
  }

  // A smaller field makes iOS zoom the whole page on focus.
  double get _size =>
      math.max(16, MediaQuery.textScalerOf(context).scale(_style.fontSize!));

  void _update() {
    final input = _input;
    if (input == null) return;
    final decoration = _field.decoration!;
    input
      ..readOnly = _field.readOnly
      ..enterKeyHint = _field.textInputAction == TextInputAction.search
          ? 'search'
          : 'done'
      ..setAttribute('autocorrect', (_field.autocorrect ?? true) ? 'on' : 'off')
      ..setAttribute(
        'aria-label',
        widget.label ?? decoration.labelText ?? decoration.hintText!,
      )
      ..placeholder = decoration.hintText ?? '';
    styleBrowserEditor(
      input,
      NushiTheme.of(context).t,
      _size,
      color: _style.color,
    );
    _cover();
  }

  @override
  Widget build(BuildContext context) => Focus(
    focusNode: _focus,
    autofocus: _field.autofocus,
    onFocusChange: (focused) => focusBrowserEditor(_input, focused),
    // Return belongs to the input. Leave navigation to the menu, question
    // or dialog, except when the input method owns those keys too.
    onKeyEvent: (_, e) => switch (e.logicalKey) {
      LogicalKeyboardKey.tab ||
      LogicalKeyboardKey.escape ||
      LogicalKeyboardKey.arrowUp ||
      LogicalKeyboardKey.arrowDown when !_composing => KeyEventResult.ignored,
      _ => KeyEventResult.skipRemainingHandlers,
    },
    child: Builder(
      builder: (context) => InputDecorator(
        isFocused: Focus.of(context).hasFocus,
        // The browser draws the hint. Keep label, frame and icons here.
        decoration: _field.decoration!.copyWith(
          contentPadding: EdgeInsets.zero,
          maintainHintSize: false,
        ),
        child: SizedBox(
          height: math.max(TouchTargets.size, _size * _style.height!),
          child: HtmlElementView.fromTagName(
            tagName: 'input',
            onElementCreated: attach,
          ),
        ),
      ),
    ),
  );
}
