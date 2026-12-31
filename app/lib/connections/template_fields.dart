import 'package:flutter/services.dart';
import 'package:nushi/composer/composer_code.dart' show paintedSpan;
import 'package:nushi/connections/template_syntax.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart' show DeshiTemplateField;
import 'package:nushi/theme/theme.dart';

typedef _Group = (IconData, String, List<String>);

const _model = <_Group>[
  (Icons.memory, 'Initial model', ['ModelID', 'ModelName']),
  (Icons.tune, 'Context', ['ContextWindow', 'PruneContext']),
];

const _environment = <_Group>[
  (Icons.folder_open_outlined, 'Chat folder', ['Folder', 'FolderName']),
  (
    Icons.account_tree_outlined,
    'Project',
    ['ProjectRoot', 'ProjectName', 'InGit'],
  ),
  (Icons.computer, 'System and app', ['System', 'OS', 'Arch', 'Program']),
  (Icons.schedule, 'Local start time', ['Date', 'Time', 'Weekday', 'TimeZone']),
];

const _trim =
    '{{if and .PruneContext (gt .ContextWindow 0) '
    '(lt .ContextWindow 128000)}}\n'
    'Save the facts you need, then use prune_context to drop large tool '
    'results you’ve finished with.\n'
    '{{end}}';
const _git =
    '{{if .InGit}}\n'
    'Check for changes in {{.ProjectRoot}} before editing.\n'
    '{{end}}';

/// A daemon before the preview API knows only the original fields.
Future<void> showTemplateFields(
  BuildContext context,
  List<DeshiTemplateField> fields,
) {
  final descriptions = {
    for (final field in fields) field.name: field.description,
  };
  final model = descriptions.containsKey('ModelID');
  final groups = [if (model) ..._model, ..._environment];
  final names = groups.expand((g) => g.$3).toSet();
  return showDialog(
    context: context,
    builder: (context) {
      final theme = NushiTheme.of(context);
      final t = theme.t;
      return nushiDialog(
        'Go template fields',
        SingleChildScrollView(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            spacing: 14,
            children: [
              const Text(
                'Click a field to copy it, then paste it into System prompt or '
                'Your instructions. Deshi fills in both templates once, when '
                'the chat starts.',
              ),
              DecoratedBox(
                decoration: BoxDecoration(
                  color: t.base,
                  borderRadius: BorderRadius.circular(NushiTheme.card),
                ),
                child: Padding(
                  padding: const EdgeInsets.all(12),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    spacing: 10,
                    children: [
                      for (final (icon, title, keys) in groups)
                        _FieldRow(icon, title, keys, descriptions),
                    ],
                  ),
                ),
              ),
              if (model)
                Text(
                  'The token limit includes overrides and is 0 if unknown. '
                  'Switching models or toggling trimming won’t rewrite the '
                  'prompt. The current setting controls access to '
                  'prune_context.',
                  style: theme.ui(t.textMuted, size: 12),
                ),
              Text(
                'Examples',
                style: theme.ui(t.text, size: 14, weight: FontWeight.w600),
              ),
              if (model)
                _Example('Trim more often below 128,000 tokens', _trim, names),
              _Example('Check for changes in Git projects', _git, names),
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
        width: 604,
      );
    },
  );
}

Future<void> _copy(BuildContext context, String text) =>
    tryOrShow(context, () async {
      final toasts = Toasts.maybeOf(context);
      await Clipboard.setData(ClipboardData(text: text));
      showToast(toasts, 'Copied');
    });

class _FieldRow extends StatelessWidget {
  const new(this.icon, this.title, this.names, this.descriptions);
  final IconData icon;
  final String title;
  final List<String> names;
  final Map<String, String> descriptions;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final label = Row(
      mainAxisSize: MainAxisSize.min,
      spacing: 8,
      children: [
        Icon(icon, size: 16, color: t.textMuted),
        Flexible(
          child: Text(title, style: theme.ui(t.text, weight: FontWeight.w500)),
        ),
      ],
    );
    final fields = Wrap(
      spacing: 6,
      runSpacing: 6,
      children: [
        for (final name in names)
          Tap(
            fill: t.lifted,
            radius: NushiTheme.tag,
            padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 4),
            tooltip: descriptions[name] ?? 'Copy {{.$name}}',
            onTap: () => _copy(context, '{{.$name}}'),
            child: Text('{{.$name}}', style: theme.code(t.link, size: 12)),
          ),
      ],
    );
    return LayoutBuilder(
      builder: (context, constraints) {
        if (constraints.maxWidth < 460) {
          return Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            spacing: 6,
            children: [label, fields],
          );
        }
        return Row(
          children: [
            SizedBox(width: 144, child: label),
            Expanded(child: fields),
          ],
        );
      },
    );
  }
}

class _Example extends StatelessWidget {
  const new(this.title, this.source, this.names);
  final String title;
  final String source;
  final Set<String> names;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final syntax = TemplateSyntax(source, system: false);
    return Container(
      padding: const EdgeInsets.fromLTRB(12, 6, 12, 12),
      decoration: BoxDecoration(
        color: t.codeBlock,
        borderRadius: BorderRadius.circular(NushiTheme.card),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        spacing: 6,
        children: [
          Row(
            children: [
              Expanded(
                child: Text(
                  title,
                  style: theme.ui(t.text, weight: FontWeight.w600),
                ),
              ),
              Button(
                label: 'Copy',
                icon: Icons.copy,
                kind: ButtonKind.quiet,
                onPressed: () => _copy(context, source),
              ),
            ],
          ),
          SelectableText.rich(
            paintedSpan(source, theme.code(t.text, size: 12), [
              syntax.paint(t, names),
            ]),
          ),
        ],
      ),
    );
  }
}
