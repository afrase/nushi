import 'dart:js_interop';
import 'dart:math' as math;

import 'package:flutter/services.dart';
import 'package:nushi/controls/browser_editing_web.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/controls/phone_input.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/theme/theme.dart';
import 'package:web/web.dart' as web;

/// One visible editor inside the phone's card. The browser lays out the
/// text it selects, scrolls and checks for spelling (ADR 0175).
Widget browserField(
  TextEditingController text,
  FocusNode focus, {
  required String hint,
  required bool locked,
  required int lines,
}) => BrowserField._(text, focus, hint, locked, lines);

/// A multiline field in a Flutter frame. Like the draft, it grows up to
/// its line limit and scrolls from there.
Widget browserArea(TextField field) => BrowserField._(
  field.controller!,
  field.focusNode,
  field.decoration!.hintText ?? '',
  field.readOnly,
  field.maxLines!,
  field: field,
);

class BrowserField extends StatefulWidget {
  new _(this.text, this.focus, this.hint, this.locked, this.lines, {this.field})
    : super(key: ObjectKey(text));

  final TextEditingController text;
  final FocusNode? focus;
  final TextField? field;
  final String hint;
  final bool locked;
  final int lines;

  @override
  State<BrowserField> createState() => BrowserFieldState();
}

class BrowserFieldState extends State<BrowserField> {
  FocusNode? _ownFocus;
  FocusNode get _node => widget.focus ?? (_ownFocus ??= FocusNode());
  web.HTMLTextAreaElement? _area;
  final _events = web.AbortController();
  web.ResizeObserver? _resize;
  bool _reading = false;
  bool _composing = false;
  bool _current = true;
  double _line = 0;
  double _around = 0;
  int _rows = 1;

  @override
  void initState() {
    super.initState();
    widget.text.addListener(_write);
    openMenus.addListener(_cover);
  }

  @override
  void dispose() {
    _events.abort();
    _resize?.disconnect();
    openMenus.removeListener(_cover);
    widget.text.removeListener(_write);
    _focus(false);
    _ownFocus?.dispose();
    super.dispose();
  }

  /// Widget tests supply the element since they draw no platform views.
  @visibleForTesting
  void attach(Object element) {
    if (!mounted) return;
    final area = element as web.HTMLTextAreaElement;
    final correct = widget.field?.autocorrect ?? true;
    _area = area
      ..className = 'draft'
      ..rows = 1
      ..autocomplete = 'off'
      ..spellcheck = correct
      ..setAttribute('autocorrect', correct ? 'on' : 'off')
      ..setAttribute('autocapitalize', 'off');
    area.style
      ..width = '100%'
      ..height = '100%';
    final options = web.AddEventListenerOptions(signal: _events.signal);
    void listen(web.EventTarget target, String event, VoidCallback f) {
      target.addEventListener(event, ((web.Event _) => f()).toJS, options);
    }

    listen(area, 'focus', () => _node.requestFocus());
    area.addEventListener(
      'blur',
      ((web.FocusEvent e) => browserBlurred(e, area, _node)).toJS,
      options,
    );
    listen(area, 'compositionstart', () => _composing = true);
    listen(area, 'compositionend', () {
      _composing = false;
      _read();
    });
    listen(area, 'input', _read);
    if (widget.field?.onSubmitted != null) {
      area
        ..enterKeyHint = 'done'
        ..addEventListener('keydown', _key.toJS, options);
    }
    listen(area, 'select', _selection);
    listen(area, 'selectionchange', _selection);
    // Older WebKit reports caret moves on the document.
    listen(web.document, 'selectionchange', _selection);
    listen(web.document.fonts, 'loadingdone', _measure);
    _appearance();
    _updateField();
    _write();
    _resize = web.ResizeObserver(
      ((JSArray<web.ResizeObserverEntry> _, web.ResizeObserver _) {
        if (!mounted || !area.isConnected) return;
        _measure();
        if (_node.hasFocus) _focus(true);
      }).toJS,
    )..observe(area);
  }

  /// Return adds a quoted reply or saves its edit. Leave line breaks to
  /// the browser, including every Return in the main message box.
  void _key(web.KeyboardEvent event) {
    if (!browserReturn(event, composing: _composing) ||
        event.shiftKey ||
        event.altKey ||
        event.ctrlKey) {
      return;
    }
    event.preventDefault();
    if (event.repeat ||
        widget.locked ||
        openMenus.value != 0 ||
        ModalRoute.isCurrentOf(context) == false) {
      return;
    }
    _read();
    widget.field?.onSubmitted?.call(widget.text.text);
  }

  void _focus(bool focused) => focusBrowserEditor(_area, focused);

  // A Flutter menu or dialog above a platform view doesn't intercept DOM
  // touches. Keep a press on that overlay from moving the cursor.
  void _cover() {
    _area?.style.pointerEvents = _current && openMenus.value == 0
        ? 'auto'
        : 'none';
  }

  void _selection() {
    if (web.document.activeElement == _area) _read();
  }

  /// Browser offsets and Dart string offsets both count UTF-16 code units.
  /// Preserve the moving end when the user selects back toward the start.
  void _read() {
    final area = _area!;
    final start = area.selectionStart;
    final end = area.selectionEnd;
    final back = area.selectionDirection == 'backward';
    final text = area.value;
    final changed = widget.text.text != text;
    // An input method can finish after a rewind has locked the draft.
    if (widget.locked && changed) {
      _write();
      return;
    }
    _reading = true;
    try {
      widget.text.value = TextEditingValue(
        text: text,
        selection: TextSelection(
          baseOffset: back ? end : start,
          extentOffset: back ? start : end,
        ),
      );
    } finally {
      _reading = false;
    }
    if (changed) {
      _measure();
      widget.field?.onChanged?.call(text);
    }
  }

  /// Only outside edits (Paste, a completion, recall, clearing on send)
  /// go back to the browser. Echoing an input can end composition, clear
  /// undo or move the selection under a finger.
  void _write() {
    final area = _area;
    if (_reading || area == null) return;
    final value = widget.text.value;
    final changed = area.value != value.text;
    if (changed) {
      _composing = false;
      area.value = value.text;
    }
    final range = value.selection.isValid
        ? value.selection
        : TextSelection.collapsed(offset: value.text.length);
    final back = range.baseOffset > range.extentOffset;
    if (range.start != area.selectionStart ||
        range.end != area.selectionEnd ||
        back != (area.selectionDirection == 'backward')) {
      area.setSelectionRange(
        range.start,
        range.end,
        back ? 'backward' : 'forward',
      );
    }
    if (changed) {
      _measure();
      if (range.start == value.text.length) {
        area.scrollTop = area.scrollHeight.toDouble();
      }
    }
  }

  /// Ask this same element where its lines wrap. Once it's scrolling,
  /// leave it alone unless the text might have shrunk to fit again.
  void _measure() {
    final area = _area!;
    if (!area.isConnected || area.clientWidth == 0) return;
    // scrollHeight is at least clientHeight. Only when several rows
    // fit could that hide a shrink. Measure at one row in that case.
    final shrink =
        area.clientHeight > (_line + _around).round() &&
        area.scrollHeight <= area.clientHeight;
    if (shrink) area.style.height = 'auto';
    final count = area.value.isEmpty
        ? 1
        : math.max(1, ((area.scrollHeight - _around) / _line).round());
    if (shrink) area.style.height = '100%';
    if (_rows == count) return;
    final growing = count > _rows && _rows < widget.lines;
    setState(() => _rows = count);
    // A pasted link can grow under an already-open keyboard. Reveal the
    // new lines once Flutter has laid them out. The draft is pinned above
    // the keyboard and scrolls its own text.
    if (growing && widget.field != null && _node.hasFocus) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted && _node.hasFocus) {
          context.findRenderObject()?.showOnScreen();
        }
      });
    }
  }

  @override
  void didUpdateWidget(BrowserField oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.hint != widget.hint || oldWidget.locked != widget.locked) {
      _updateField();
    }
  }

  void _updateField() {
    _area
      ?..placeholder = widget.hint
      ..setAttribute(
        'aria-label',
        widget.field?.decoration?.labelText ?? widget.hint,
      )
      ..readOnly = widget.locked;
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    _appearance();
  }

  void _appearance() {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final size = MediaQuery.textScalerOf(context).scale(PhoneArea.textSize);
    final line = PhoneArea.textHeight(context);
    final resized = line != _line;
    _line = line;
    _around = PhoneArea.lineHeight(context) - line;
    _current = ModalRoute.isCurrentOf(context) ?? true;
    final area = _area;
    if (area == null) return;
    styleBrowserEditor(area, t, size);
    area.style
      ..setProperty('--line', '${line}px')
      ..setProperty('--pad', '${_around / 2}px');
    _cover();
    if (resized) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted) _measure();
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    return browserEditor(
      context,
      focus: _node,
      field: widget.field,
      onFocusChange: _focus,
      onKeyEvent: (_, e) {
        if (_composing || widget.locked) {
          return KeyEventResult.skipRemainingHandlers;
        }
        if (widget.field != null &&
            e.logicalKey != LogicalKeyboardKey.escape &&
            e.logicalKey != LogicalKeyboardKey.tab) {
          return KeyEventResult.skipRemainingHandlers;
        }
        return KeyEventResult.ignored;
      },
      child: SizedBox(
        height: _around + math.min(_rows, widget.lines) * _line,
        child: HtmlElementView.fromTagName(
          tagName: 'textarea',
          onElementCreated: attach,
        ),
      ),
    );
  }
}
