import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/motion/disclosure.dart';
import 'package:nushi/settings/setting_info.dart';
import 'package:nushi/settings/settings_file.dart';
import 'package:nushi/settings/settings_rows.dart';
import 'package:nushi/spelling/spell_check.dart';
import 'package:nushi/spelling/spell_field.dart';
import 'package:nushi/theme/theme.dart';

/// The setting that keeps the user's text.
const _setting = 'deshi.instructions';

/// What was typed and not saved, by daemon: there again with the page.
final _typed = Expando<String>('instructions for Deshi');

/// Settings › Model providers › Instructions: what Nushi adds to the system
/// prompt of every new Deshi chat, folded and read only, and the user's own
/// text after it, to edit here. It is saved by a press and not as it is
/// typed: a chat keeps for good what it began with, half a sentence too.
class DeshiInstructions extends StatefulWidget {
  const new(this.daemon, {required this.prompt, super.key});

  final Daemon daemon;

  /// Nushi's part, as the daemon last said it; empty before.
  final String prompt;

  @override
  State<DeshiInstructions> createState() => _DeshiInstructionsState();
}

class _DeshiInstructionsState extends State<DeshiInstructions> {
  bool _open = false;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return SettingsGroup(
      title: 'Instructions',
      about:
          'Added to the system prompt of new Deshi chats. A chat keeps what '
          'it began with.',
      children: [
        Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            SettingsRow(
              "Nushi's instructions",
              description: 'Read only. Nushi updates them with the app.',
              control: Button(
                key: const ValueKey('deshi-instructions-fold'),
                label: _open ? 'Hide' : 'Show',
                roomFor: const ['Show', 'Hide'],
                tooltip: widget.prompt.isEmpty
                    ? "Nushi's daemon hasn't sent them yet."
                    : '',
                onPressed: widget.prompt.isEmpty
                    ? null
                    : () => setState(() => _open = !_open),
              ),
            ),
            Disclosure(
              open: _open,
              child: Padding(
                padding: const EdgeInsets.fromLTRB(14, 0, 14, 12),
                child: Container(
                  key: const ValueKey('deshi-instructions-text'),
                  padding: const EdgeInsets.all(12),
                  decoration: BoxDecoration(
                    color: t.codeBlock,
                    borderRadius: BorderRadius.circular(NushiTheme.control),
                  ),
                  child: SelectableText(
                    widget.prompt,
                    style: theme.code(t.text, size: 12),
                  ),
                ),
              ),
            ),
          ],
        ),
        _Own(widget.daemon),
      ],
    );
  }
}

/// The user's own text, in a box with Cancel and Save.
class _Own extends StatefulWidget {
  const new(this.daemon);

  final Daemon daemon;

  @override
  State<_Own> createState() => _OwnState();
}

class _OwnState extends State<_Own> {
  static final int _most = settingInfo(_setting)!.maxLength!;

  late final SettingsFileLink _file = widget.daemon.settingsFile;
  late String _kept = _inFile;
  late final _text = ComposerText()..text = _typed[widget.daemon] ?? _kept;

  /// Whether the text was saved here, and not changed since.
  bool _saved = false;

  /// The text as the settings file has it.
  String get _inFile =>
      switch (jsonOrNull(_file.value?.values[_setting] ?? 'null')) {
        final String s => s,
        _ => '',
      };

  // Blanks around it don't count: the daemon leaves them out.
  bool get _changed => _text.text.trim() != _kept.trim();

  @override
  void initState() {
    super.initState();
    _file.addListener(_read);
    _text.addListener(_edited);
  }

  @override
  void dispose() {
    _file.removeListener(_read);
    _text.dispose();
    super.dispose();
  }

  /// The file was read again: the box follows it, unless there is something
  /// typed in it.
  void _read() {
    final follow = !_changed;
    _kept = _inFile;
    if (follow && _changed) _text.text = _kept;
    _edited();
  }

  void _edited() {
    _typed[widget.daemon] = _changed ? _text.text : null;
    setState(() => _saved = _saved && !_changed);
  }

  Future<void> _save() => tryOrShow(context, () async {
    final text = _text.text;
    try {
      if (text.trim().isEmpty) {
        await _file.reset(_setting);
      } else {
        await _file.edit({_setting: text});
      }
    } on SettingsRefused {
      return; // said in a toast
    }
    if (mounted) setState(() => _saved = !_changed);
  });

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final long = _text.text.runes.length;
    final why = switch (_changed) {
      false => 'Nothing changed yet.',
      _ when long > _most => 'The text is too long.',
      _ => null,
    };
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        const SettingsRow(
          'Your instructions',
          description: "Read after Nushi's, in every project.",
          setting: _setting,
        ),
        Padding(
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
              else
                SpellField(
                  _text,
                  builder: (context, focus, menu) => TextField(
                    key: const ValueKey('deshi-instructions-own'),
                    controller: _text,
                    focusNode: focus,
                    minLines: 4,
                    maxLines: 14,
                    style: theme.ui(t.text),
                    onTap: menu.tapped,
                    contextMenuBuilder: menu.toolbar,
                    decoration: const InputDecoration(
                      hintText: 'For example: Answer in British English.',
                    ),
                  ),
                ),
              Row(
                spacing: 6,
                children: [
                  Expanded(
                    child: switch (_saved) {
                      _ when long > _most => Text(
                        'Too long: $long of $_most characters.',
                        style: theme.ui(t.crashed, size: 12),
                      ),
                      true => Row(
                        spacing: 4,
                        children: [
                          Icon(Icons.check, size: 14, color: t.textMuted),
                          Text('Saved', style: theme.ui(t.textMuted, size: 12)),
                        ],
                      ),
                      false => const SizedBox.shrink(),
                    },
                  ),
                  if (_changed)
                    Button(
                      label: 'Cancel',
                      kind: ButtonKind.quiet,
                      onPressed: () => _text.text = _kept,
                    ),
                  Button(
                    key: const ValueKey('deshi-instructions-save'),
                    label: 'Save',
                    runningLabel: 'Save',
                    kind: ButtonKind.primary,
                    tooltip: why ?? '',
                    onPressed: why == null ? _save : null,
                  ),
                ],
              ),
            ],
          ),
        ),
      ],
    );
  }
}
