import 'dart:async';

import 'package:nushi/completion/completion_float.dart';
import 'package:nushi/connections/template_completions.dart';
import 'package:nushi/connections/template_preview.dart';
import 'package:nushi/connections/template_syntax.dart';
import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart' show DeshiTemplateField;
import 'package:nushi/keys/composing.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/settings/setting_info.dart';
import 'package:nushi/settings/settings_file.dart';
import 'package:nushi/spelling/spell_field.dart';
import 'package:nushi/theme/theme.dart';

/// What was typed and not saved, by daemon and setting: there again with the
/// page.
final _typed = Expando<Map<String, ValueNotifier<String?>>>('texts for Deshi');

/// A long text of the settings file in a box, with Cancel and Save under it
/// while it is [editing]. It is saved by a press and not as it is typed: a chat
/// keeps for good what it began with, half a sentence too. With nothing in the
/// file it has the [standard] text, and saving that or none takes the setting
/// out of the file.
class PromptBox extends StatefulWidget {
  const new(
    this.daemon,
    this.setting, {
    required this.lines,
    required this.fields,
    required this.preview,
    required this.sample,
    super.key,
    this.standard = '',
    this.hint,
    this.advice = '',
    this.footer,
    this.code = false,
    this.editing = true,
    this.onDone,
  });

  final Daemon daemon;

  /// The id of the setting that keeps it.
  final String setting;
  final List<DeshiTemplateField> fields;
  final bool preview;
  final TemplateSample sample;

  /// How many lines it shows at least, and at most before it scrolls.
  final (int, int) lines;
  final String standard;
  final String? hint;

  /// What to mind while editing, beside the buttons.
  final String advice;
  final Widget Function(String text)? footer;

  /// In the code font.
  final bool code;

  /// Whether it can be typed in; else it is to read, at the same place and
  /// size.
  final bool editing;

  /// After Save or Cancel, for one that isn't always [editing].
  final VoidCallback? onDone;

  /// Watch drafts even while a prompt is folded or its editor is gone.
  static ValueNotifier<String?> draft(Daemon daemon, String setting) =>
      (_typed[daemon] ??= {})[setting] ??= ValueNotifier(null);

  /// The draft, saved template or default, even when the box is folded.
  static String source(Daemon daemon, String setting, {String standard = ''}) {
    final saved = daemon.settingsFile.value?.values[setting];
    final text = draft(daemon, setting).value ?? jsonOrNull(saved ?? 'null');
    return text is String && text.trim().isNotEmpty ? text : standard;
  }

  /// Whether something typed for [setting] waits to be saved.
  static bool unsaved(Daemon daemon, String setting) =>
      draft(daemon, setting).value != null;

  /// Gives up what was typed for [setting].
  static void forget(Daemon daemon, String setting) =>
      draft(daemon, setting).value = null;

  @override
  State<PromptBox> createState() => _PromptBoxState();
}

class _PromptBoxState extends State<PromptBox> {
  late final int _most = settingInfo(widget.setting)!.maxLength!;
  late final SettingsFileLink _file = widget.daemon.settingsFile;
  late final ValueNotifier<String?> _typedHere = PromptBox.draft(
    widget.daemon,
    widget.setting,
  );
  late String _kept = _inFile;
  late final _text = PromptText(system: widget.setting == 'deshi.prompt')
    ..fields = widget.fields
    ..text = _typedHere.value ?? _kept;
  final _focus = FocusNode();
  late final _suggestions = TemplateCompletions(_text, _focus);

  /// Whether the text was saved here, and not changed since.
  bool _saved = false;
  Timer? _check;
  String? _draft;
  String _problem = '';
  bool get _preview => widget.preview && widget.fields.isNotEmpty;

  /// The text as the settings file has it.
  String get _inFile =>
      switch (jsonOrNull(_file.value?.values[widget.setting] ?? 'null')) {
        final String s when s.trim().isNotEmpty => s,
        _ => widget.standard,
      };

  // Blanks around it don't count: the daemon leaves them out.
  bool get _changed => _text.text.trim() != _kept.trim();

  @override
  void initState() {
    super.initState();
    _file.addListener(_read);
    _text.addListener(_edited);
    _suggestions.plain = widget.sample.plain;
    _checkDraft();
    if (widget.onDone != null && widget.editing && !_changed) _begin();
  }

  @override
  void didUpdateWidget(PromptBox old) {
    super.didUpdateWidget(old);
    _text.fields = widget.fields;
    _suggestions.plain = widget.sample.plain;
    if (old.preview && !_preview && widget.editing) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted) _focus.requestFocus();
      });
    }
    if (old.fields.isEmpty != widget.fields.isEmpty) _checkDraft();
    if (old.standard != widget.standard) _follow();
    if (old.editing == widget.editing) return;
    if (widget.editing) {
      _begin();
    } else {
      _text.text = _kept; // what wasn't saved is given up
    }
  }

  @override
  void dispose() {
    _check?.cancel();
    _file.removeListener(_read);
    _suggestions.dispose();
    _text.dispose();
    _focus.dispose();
    super.dispose();
  }

  /// Puts the caret at the text's start, which is in sight. What was saved
  /// before is no news any more.
  void _begin() {
    _saved = false;
    _text.selection = const TextSelection.collapsed(offset: 0);
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted) _focus.requestFocus();
    });
  }

  /// The box follows the file, unless there is something typed in it.
  void _follow() {
    final follow = !_changed;
    _kept = _inFile;
    if (follow && _changed) _text.text = _kept;
  }

  /// The file was read again.
  void _read() {
    _follow();
    _edited();
  }

  void _edited() {
    _typedHere.value = _changed ? _text.text : null;
    _checkDraft();
    setState(() => _saved = _saved && !_changed);
  }

  /// Ignore late replies, including one for a draft the user cancelled.
  /// Saving always checks the setting again, even if this call failed.
  void _checkDraft() {
    final text = _text.text;
    final draft =
        widget.fields.isNotEmpty &&
            _changed &&
            !composingNow(_text) &&
            text.contains('{{') &&
            text.runes.length <= _most
        ? text
        : null;
    if (draft == _draft) return;
    _draft = draft;
    _problem = '';
    _check?.cancel();
    if (draft == null) return;
    _check = Timer(Waits.typing, () async {
      try {
        final r = await widget.daemon.deshiTemplate(
          draft,
          system: _text.system,
          render: false,
        );
        if (!mounted || draft != _draft) return;
        setState(() => _problem = r.problem);
      } on Object {
        // A transport error is not an error in the text.
      }
    });
  }

  Future<void> _save() => tryOrShow(context, () async {
    final text = _text.text;
    final none = text.trim().isEmpty || text.trim() == widget.standard.trim();
    try {
      if (none) {
        await _file.reset(widget.setting);
      } else {
        await _file.edit({widget.setting: text});
      }
    } on SettingsRefused {
      return; // said in a toast
    }
    if (!mounted) return;
    if (none) _text.text = _kept;
    setState(() => _saved = !_changed);
    if (_saved) widget.onDone?.call();
  });

  void _cancel() {
    _text.text = _kept;
    widget.onDone?.call();
  }

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.fromLTRB(14, 0, 14, 12),
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      spacing: 10,
      children: [
        if (_file.value == null)
          const Shimmer(
            child: Skeleton.block(
              width: double.infinity,
              height: 96,
              radius: NushiTheme.control,
            ),
          )
        else if (_preview && _text.text.runes.length > _most)
          Text(
            'Use at most $_most characters to preview this template.',
            style: NushiTheme.of(context)
                .ui(NushiTheme.of(context).t.crashed, size: 12),
          )
        else if (_preview)
          TemplatePreview(
            widget.daemon,
            source: _text.text.trim().isEmpty ? widget.standard : _text.text,
            system: _text.system,
            sample: widget.sample,
            lines: widget.lines,
          )
        else if (widget.editing)
          CompletionFloat(
            completions: _suggestions,
            focusNode: _focus,
            showKeys: true,
            child: SpellField(
              _text,
              focus: _focus,
              builder: (context, focus, menu) =>
                  _box(focus: focus, onTap: menu.tapped, toolbar: menu.toolbar),
            ),
          )
        else
          _box(),
        if (widget.editing && !_preview)
          ListenableBuilder(
            listenable: _suggestions,
            builder: (context, _) => _foot(context),
          ),
      ],
    ),
  );

  Widget _box({
    FocusNode? focus,
    VoidCallback? onTap,
    EditableTextContextMenuBuilder? toolbar,
  }) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final (least, most) = widget.lines;
    return TextField(
      key: ValueKey('box ${widget.setting}'),
      controller: _text,
      focusNode: focus,
      readOnly: !widget.editing,
      minLines: least,
      maxLines: most,
      style: widget.code || widget.fields.isNotEmpty
          ? theme.code(t.text, size: 12)
          : theme.ui(t.text),
      onTap: onTap,
      contextMenuBuilder:
          toolbar ??
          (_, state) => AdaptiveTextSelectionToolbar.editableText(
            editableTextState: state,
          ),
      decoration: widget.editing
          ? InputDecoration(hintText: widget.hint)
          : readOnlyBox(t),
    );
  }

  Widget _foot(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final long = _text.text.runes.length;
    final tooLong = long > _most;
    final why = switch (_changed) {
      false => 'Nothing changed yet.',
      _ when tooLong => 'The text is too long.',
      _ when _problem.isNotEmpty => _problem,
      _ => null,
    };
    return Row(
      spacing: 6,
      children: [
        Expanded(
          child: switch (_saved) {
            _ when tooLong => Text(
              'Too long: $long of $_most characters.',
              style: theme.ui(t.crashed, size: 12),
            ),
            _ when _problem.isNotEmpty && !_suggestions.isOpen => Text(
              _problem,
              style: theme.ui(t.crashed, size: 12),
            ),
            true => Row(
              spacing: 4,
              children: [
                Icon(Icons.check, size: 14, color: t.textMuted),
                Text('Saved', style: theme.ui(t.textMuted, size: 12)),
                if (widget.footer case final footer?)
                  Flexible(child: footer(_text.text)),
              ],
            ),
            // Anchor the tooltip to the count, not all the space before Save.
            false when widget.footer != null => Align(
              alignment: Alignment.centerLeft,
              child: widget.footer!(_text.text),
            ),
            false => Text(
              widget.fields.isEmpty
                  ? widget.advice
                  : [
                      if (widget.advice.isNotEmpty) widget.advice,
                      'Type {{ or press Ctrl+Space for suggestions.',
                    ].join(' '),
              style: theme.ui(t.textMuted, size: 12),
            ),
          },
        ),
        if (_changed || widget.onDone != null)
          Button(label: 'Cancel', kind: ButtonKind.quiet, onPressed: _cancel),
        Button(
          label: 'Save',
          runningLabel: 'Save',
          kind: ButtonKind.primary,
          tooltip: why ?? '',
          onPressed: why == null ? _save : null,
        ),
      ],
    );
  }
}
