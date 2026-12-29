import 'package:nushi/controls/browser_line_stub.dart'
    if (dart.library.js_interop) 'package:nushi/controls/browser_line_web.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/theme/theme.dart';

/// Asks a line of text in a dialog titled [title]; the text, trimmed, once
/// [action] is pressed (or Enter), null when cancelled.
///
/// The field starts with [initial], picked whole unless [pickInitial] is
/// off (the caret then at its end, as the phone's Rename has it), and
/// shows [hint] while empty; [note] is a muted line under it. [action]
/// waits for a text that is neither empty nor [initial], unless
/// [allowEmpty]. [code]: the text is a name for git and the like, in the
/// code font with no autocorrect; else [style], when given, is the field's
/// text style (the phone's). [check], when given, runs on the text before
/// the dialog closes: the error it returns stays in the dialog, under the
/// field, until the text changes; null closes it. [running] is [action]'s
/// words while the check runs ("Renaming…").
Future<String?> askText(
  BuildContext context, {
  required String title,
  required String action,
  String initial = '',
  String? hint,
  String? note,
  bool pickInitial = true,
  bool code = false,
  TextStyle? style,
  bool allowEmpty = false,
  Future<String?> Function(String text)? check,
  String? running,
}) => showDialog<String>(
  context: context,
  builder: (_) => _AskText(
    title: title,
    action: action,
    initial: initial,
    hint: hint,
    note: note,
    pickInitial: pickInitial,
    code: code,
    style: style,
    allowEmpty: allowEmpty,
    check: check,
    running: running,
  ),
);

class _AskText extends StatefulWidget {
  const new({
    required this.title,
    required this.action,
    required this.initial,
    required this.hint,
    required this.note,
    required this.pickInitial,
    required this.code,
    required this.style,
    required this.allowEmpty,
    required this.check,
    required this.running,
  });

  final String title;
  final String action;
  final String initial;
  final String? hint;
  final String? note;
  final bool pickInitial;
  final bool code;
  final TextStyle? style;
  final bool allowEmpty;
  final Future<String?> Function(String text)? check;
  final String? running;

  @override
  State<_AskText> createState() => _AskTextState();
}

class _AskTextState extends State<_AskText> {
  late final _field = TextEditingController(text: widget.initial)
    ..selection = widget.pickInitial
        ? TextSelection(baseOffset: 0, extentOffset: widget.initial.length)
        : TextSelection.collapsed(offset: widget.initial.length);
  String? _error;
  bool _checking = false;

  @override
  void dispose() {
    _field.dispose();
    super.dispose();
  }

  String get _text => _field.text.trim();

  bool get _can =>
      !_checking &&
      (widget.allowEmpty || _text.isNotEmpty && _text != widget.initial);

  /// The check's run, for the action's control to wait on; null when the
  /// dialog closed or stayed without one.
  Future<void>? _submit() {
    if (!_can) return null;
    final check = widget.check;
    if (check == null) {
      Navigator.pop(context, _text);
      return null;
    }
    return _checked(check);
  }

  Future<void> _checked(Future<String?> Function(String) check) async {
    final text = _text;
    setState(() => _checking = true);
    String? error;
    try {
      error = await check(text);
    } on Object catch (e) {
      // A check that throws leaves the dialog to try again, as one that
      // says why does.
      error = errorText(e);
    }
    if (!mounted) return;
    if (error == null) {
      // Still checking as it closes: its action takes no second press.
      Navigator.pop(context, text);
      return;
    }
    setState(() {
      _checking = false;
      _error = error;
    });
  }

  Widget _input(NushiTheme theme) {
    void changed() {
      // Rename's button is always available. Typing a title needn't
      // rebuild the dialog unless the action or an error can change.
      if (!widget.allowEmpty || _error != null) setState(() => _error = null);
    }

    if (TouchTargets.of(context) && !widget.code) {
      final field = browserLine(
        _field,
        label: widget.title,
        hint: widget.hint,
        style: theme
            .ui(theme.t.text, size: ControlSize.touch.text)
            .merge(widget.style),
        onChanged: changed,
        onSubmitted: _submit,
      );
      if (field != null) return field;
    }
    return TextField(
      controller: _field,
      autofocus: true,
      autocorrect: !widget.code,
      enableSuggestions: !widget.code,
      style: widget.code ? theme.code(theme.t.text) : widget.style,
      decoration: InputDecoration(hintText: widget.hint),
      onChanged: (_) => changed(),
      onSubmitted: (_) => _submit(),
    );
  }

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final phone = TouchTargets.of(context);
    final dialog = nushiDialog(
      widget.title,
      Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        spacing: 8,
        children: [
          _input(theme),
          if (_error case final e?)
            Text(e, style: theme.ui(t.crashed, size: 12)),
          if (widget.note case final note?)
            Text(note, style: theme.ui(t.textMuted, size: 12)),
        ],
      ),
      [
        // Off while the check runs: what it does goes on either way.
        Button(
          label: 'Cancel',
          onPressed: _checking ? null : () => Navigator.pop(context),
        ),
        Button(
          label: widget.action,
          // Its words while the check runs, from a click or Enter.
          runningLabel: widget.running,
          running: _checking,
          kind: ButtonKind.primary,
          onPressed: _can ? _submit : null,
        ),
      ],
      // Keep the same scrollable layout when the phone rotates so the
      // browser keeps its input, focus and selection.
      tight: phone,
    );
    // Esc and a click outside wait for the check too: closed meanwhile,
    // the dialog would say nothing happened while the daemon did it.
    return PopScope(
      canPop: !_checking,
      // The browser already reports the keyboard as it moves. Animating
      // from its old height on rotation can squeeze the dialog to nothing.
      child: phone
          ? Padding(
              padding: EdgeInsets.only(
                bottom: MediaQuery.viewInsetsOf(context).bottom,
              ),
              child: MediaQuery.removeViewInsets(
                context: context,
                removeBottom: true,
                child: dialog,
              ),
            )
          : dialog,
    );
  }
}
