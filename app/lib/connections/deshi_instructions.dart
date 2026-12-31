import 'package:nushi/completion/completion_float.dart';
import 'package:nushi/connections/prompt_box.dart';
import 'package:nushi/connections/prompt_tokens.dart';
import 'package:nushi/connections/template_completions.dart';
import 'package:nushi/connections/template_preview.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart'
    show DeshiTemplateField, SettingsFile;
import 'package:nushi/motion/disclosure.dart';
import 'package:nushi/settings/setting_mark.dart';
import 'package:nushi/settings/settings_file.dart';
import 'package:nushi/settings/settings_rows.dart';
import 'package:nushi/theme/theme.dart';

/// Older daemons expand only the three single-brace system prompt fields.
const deshiTemplatesApi = 198;

bool _templates(Daemon daemon) => daemon.daemonApi >= deshiTemplatesApi;

/// The editable system prompt and the user's separate instructions.
const _prompt = 'deshi.prompt';
const _own = 'deshi.instructions';

/// Settings › Model providers › Instructions: all that a new Deshi chat's
/// system prompt says, in order: the editable default, Nushi's fixed
/// instructions and the user's own instructions.
class DeshiInstructions extends StatefulWidget {
  const new(
    this.daemon, {
    required this.deshis,
    required this.nushis,
    required this.fields,
    super.key,
  });

  final Daemon daemon;

  /// The editable default and Nushi's fixed text from the daemon; empty
  /// before. [deshis] is null with a daemon that can't replace it.
  final String? deshis;
  final String nushis;
  final List<DeshiTemplateField> fields;

  /// API 199 supplies the fields and supports checks and sample previews.
  List<DeshiTemplateField> get _fields =>
      daemon.canPreviewDeshi ? fields : const [];

  @override
  State<DeshiInstructions> createState() => _DeshiInstructionsState();
}

class _DeshiInstructionsState extends State<DeshiInstructions> {
  bool _preview = false;
  bool _plain = false;

  TemplateSample get _sample =>
      (plain: _plain, change: (value) => setState(() => _plain = value));

  @override
  Widget build(BuildContext context) => SettingsGroup(
    title: 'Instructions',
    titleEnd: Text(
      'New chats only',
      style: NushiTheme.of(context)
          .ui(NushiTheme.of(context).t.textMuted, size: 12),
    ),
    actions: [
      if (_templates(widget.daemon))
        TextFieldTapRegion(
          child: Button(
            label: 'Template fields',
            kind: ButtonKind.quiet,
            onPressed: () async {
              final field = FocusManager.instance.primaryFocus?.context
                  ?.findAncestorWidgetOfExactType<CompletionFloat>();
              final menu = field?.completions;
              if (menu is TemplateCompletions && menu.openFields()) return;
              await _showFields(context);
            },
          ),
        ),
    ],
    children: [
      if (widget.deshis case final deshis?)
        _SystemPrompt(widget.daemon, deshis, widget._fields, _sample),
      _Nushis(widget.nushis),
      Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          SettingsRow(
            'Your instructions',
            setting: _own,
            control: widget._fields.isEmpty
                ? null
                : PreviewButton(
                    open: _preview,
                    toggle: () => setState(() => _preview = !_preview),
                  ),
          ),
          PromptBox(
            widget.daemon,
            _own,
            fields: widget._fields,
            preview: _preview,
            sample: _sample,
            lines: const (4, 14),
            footer: (text) => PromptTokens(
              widget.daemon,
              standard: widget.deshis,
              fixed: widget.nushis,
              instructions: text,
            ),
            hint: 'For example: Answer in British English.',
          ),
        ],
      ),
    ],
  );
}

/// Examples are selectable so they can go straight into either box.
Future<void> _showFields(BuildContext context) => showDialog(
  context: context,
  builder: (context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    Widget fields(String label, String text) => Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      spacing: 4,
      children: [
        Text(label, style: theme.ui(t.textMuted, size: 12)),
        SelectableText(text, style: theme.code(t.text, size: 12)),
      ],
    );
    return nushiDialog(
      'Go template fields',
      SingleChildScrollView(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          spacing: 14,
          children: [
            const Text(
              'Use these in System prompt or Your instructions. Deshi fills '
              'them in once, when the chat starts. Switching models or '
              'changing the trimming setting later won’t rewrite the prompt.',
            ),
            fields('Chat folder', '{{.Folder}} {{.FolderName}}'),
            fields(
              'Project (the Git root, or the chat folder outside Git)',
              '{{.ProjectRoot}} {{.ProjectName}} {{.InGit}}',
            ),
            fields(
              'System and app',
              '{{.System}} {{.OS}} {{.Arch}} {{.Program}}',
            ),
            fields(
              'Local start time',
              '{{.Date}} {{.Time}} {{.Weekday}} {{.TimeZone}}',
            ),
            fields(
              'Initial model ID and display name (empty if none selected)',
              '{{.ModelID}} {{.ModelName}}',
            ),
            fields(
              'Token limit including overrides (0 if unknown)',
              '{{.ContextWindow}}',
            ),
            fields(
              'True if trimming was on at chat start. The current setting '
                  'controls whether Deshi can use the tool.',
              '{{.PruneContext}}',
            ),
            fields(
              'Example: trim more often below 128,000 tokens',
              '{{if and .PruneContext (gt .ContextWindow 0) '
                  '(lt .ContextWindow 128000)}}\n'
                  'Save the facts you need, then use prune_context to drop '
                  'large tool results you’ve finished with.\n'
                  '{{end}}',
            ),
            fields(
              'Example: instructions for Git repositories only',
              '{{if .InGit}}\n'
                  'Check for changes in {{.ProjectRoot}} before editing.\n'
                  '{{end}}',
            ),
          ],
        ),
      ),
      [
        Button(
          label: 'Done',
          kind: ButtonKind.primary,
          autofocus: true,
          onPressed: () => Navigator.pop(context),
        ),
      ],
    );
  },
);

/// Show or Hide, for what a row folds; off, and saying why, until it is here.
class _Fold extends StatelessWidget {
  const new({
    required this.open,
    required this.known,
    required this.onPressed,
    super.key,
  });

  final bool open;
  final bool known;
  final VoidCallback onPressed;

  @override
  Widget build(BuildContext context) => Button(
    label: open ? 'Hide' : 'Show',
    roomFor: const ['Show', 'Hide'],
    tooltip: known ? '' : _notHere,
    onPressed: known ? onPressed : null,
  );
}

const _notHere = "Nushi's daemon hasn't sent it yet.";

/// Show the saved template or [deshis], the default. Edit works in place.
class _SystemPrompt extends StatefulWidget {
  const new(this.daemon, this.deshis, this.fields, this.sample);

  final TemplateSample sample;

  final Daemon daemon;
  final String deshis;
  final List<DeshiTemplateField> fields;

  @override
  State<_SystemPrompt> createState() => _SystemPromptState();
}

class _SystemPromptState extends State<_SystemPrompt> {
  late bool _editing = PromptBox.unsaved(widget.daemon, _prompt);
  late bool _open = _editing;
  bool _preview = false;

  Future<void> _reset() async {
    if (!await confirm(
          context,
          'Use the default system prompt?',
          'Your text is deleted. Chats that began with it keep it.',
          'Reset',
          destructive: true,
        ) ||
        !mounted) {
      return;
    }
    try {
      await widget.daemon.settingsFile.reset(_prompt);
    } on SettingsRefused {
      return; // said in a toast
    }
    PromptBox.forget(widget.daemon, _prompt);
    if (mounted) setState(() => _preview = _editing = false);
  }

  /// Its row. Reset comes and goes at the buttons' free end, so the others
  /// stay where they are.
  Widget _head({required bool known, required bool own, required bool narrow}) {
    final editing = _editing && _open;
    final reset = own
        ? Button(label: 'Reset', kind: ButtonKind.quiet, onPressed: _reset)
        : null;
    return SettingsRow(
      'System prompt',
      labelEnd: known && !own ? const NotePill('Default', small: true) : null,
      description: _templates(widget.daemon)
          ? null
          : '{folder}, {system} and {date} are filled in.',
      setting: _prompt,
      stackBelow: narrow ? double.infinity : null,
      control: Wrap(
        spacing: 6,
        runSpacing: 6,
        children: [
          if (!narrow) ?reset,
          if (_open && known && widget.fields.isNotEmpty)
            PreviewButton(
              open: _preview,
              toggle: () => setState(() => _preview = !_preview),
            ),
          Button(
            key: const ValueKey('edit-system-prompt'),
            label: 'Edit',
            tooltip: !known
                ? _notHere
                : editing
                ? 'You are editing it below.'
                : '',
            onPressed: known && !editing
                ? () => setState(() {
                    _preview = false;
                    _open = _editing = true;
                  })
                : null,
          ),
          _Fold(
            key: const ValueKey('deshi-prompt-fold'),
            open: _open,
            known: known,
            onPressed: () => setState(() {
              _preview = false;
              _open = !_open;
            }),
          ),
          if (narrow) ?reset,
        ],
      ),
    );
  }

  @override
  Widget build(BuildContext context) => ValueListenableBuilder<SettingsFile?>(
    valueListenable: widget.daemon.settingsFile,
    builder: (context, file, _) {
      final known = widget.deshis.isNotEmpty;
      final own = settingChanged(file, _prompt);
      return Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          LayoutBuilder(
            builder: (context, room) =>
                _head(known: known, own: own, narrow: room.maxWidth < 480),
          ),
          Disclosure(
            open: _open && known,
            child: PromptBox(
              widget.daemon,
              _prompt,
              fields: widget.fields,
              preview: _preview,
              sample: widget.sample,
              lines: const (8, 32),
              standard: widget.deshis,
              code: true,
              editing: _editing,
              advice: 'Your text replaces the entire default prompt.',
              onDone: () => setState(() => _editing = false),
            ),
          ),
        ],
      );
    },
  );
}

/// What Nushi adds, to read.
class _Nushis extends StatefulWidget {
  const new(this.text);

  final String text;

  @override
  State<_Nushis> createState() => _NushisState();
}

class _NushisState extends State<_Nushis> {
  bool _open = false;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        SettingsRow(
          "Nushi's instructions",
          labelEnd: tooltip(
            context,
            'Read only. Nushi updates these instructions with the app.',
            Icon(Icons.lock_outline, size: 14, color: t.textMuted),
          ),
          control: _Fold(
            key: const ValueKey('deshi-instructions-fold'),
            open: _open,
            known: widget.text.isNotEmpty,
            onPressed: () => setState(() => _open = !_open),
          ),
        ),
        Disclosure(
          open: _open,
          child: Padding(
            padding: const EdgeInsets.fromLTRB(14, 0, 14, 12),
            child: TextFormField(
              key: ValueKey(widget.text),
              initialValue: widget.text,
              readOnly: true,
              maxLines: null,
              style: theme.code(t.text, size: 12),
              decoration: readOnlyBox(t),
            ),
          ),
        ),
      ],
    );
  }
}
