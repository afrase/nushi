import 'package:nushi/composer/composer_code.dart' show paintedSpan;
import 'package:nushi/connections/prompt_box.dart';
import 'package:nushi/connections/provider_checks.dart';
import 'package:nushi/connections/sample_variables.dart';
import 'package:nushi/connections/template_preview.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/editor/syntax.dart' show codeCaptures;
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/settings/setting_info.dart';
import 'package:nushi/theme/theme.dart';

/// Snapshot both drafts on the explicit press, just like TemplatePreview.
/// Switching samples must not execute a newer template from disk.
Future<void> showFirstMessageExample(
  BuildContext page,
  Daemon daemon,
  TemplateSample sample, {
  required bool include,
}) {
  final checks = ProviderChecks.of(daemon);
  final fields = checks.templateFields;
  final fixed = checks.prompt;
  final system = PromptBox.source(
    daemon,
    'deshi.prompt',
    standard: checks.deshisPrompt,
  );
  final own = PromptBox.source(daemon, 'deshi.instructions');
  final unsaved =
      PromptBox.unsaved(daemon, 'deshi.prompt') ||
      PromptBox.unsaved(daemon, 'deshi.instructions');
  var plain = sample.plain;
  var overrides = const <String, String>{};
  Future<String>? result;
  return showDialog(
    context: page,
    builder: (context) => StatefulBuilder(
      builder: (context, update) {
        final theme = NushiTheme.of(context);
        final t = theme.t;
        final values = {
          for (final f in fields) f.name: plain ? f.plain : f.git,
          ...overrides,
        };
        void change(bool value) {
          if (value == plain) return;
          update(() {
            plain = value;
            result = null;
          });
          if (page.mounted) sample.change(value);
        }

        return nushiDialog(
          'What Deshi sees in a new chat',
          SingleChildScrollView(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              spacing: 10,
              children: [
                if (daemon.daemonApi >= deshiSampleValuesApi)
                  SampleVariables(
                    (plain: plain, change: change),
                    fields,
                    onChanged: (values) => update(() {
                      overrides = values;
                      result = null;
                    }),
                  )
                else
                  TemplateSampleBar((plain: plain, change: change)),
                Wrap(
                  spacing: 8,
                  crossAxisAlignment: WrapCrossAlignment.center,
                  children: [
                    Text(
                      'System prompt',
                      style: theme.ui(t.text, weight: FontWeight.w600),
                    ),
                    if (unsaved) const NotePill('Unsaved edits', small: true),
                  ],
                ),
                FutureBuilder(
                  future: result ??= _system(
                    daemon,
                    system,
                    fixed,
                    own,
                    plain: plain,
                    overrides: overrides,
                  ),
                  builder: (context, snapshot) {
                    if (!snapshot.hasData &&
                        snapshot.connectionState != ConnectionState.done) {
                      return const Text('Rendering preview…');
                    }
                    if (snapshot.hasError) {
                      final problem = switch (snapshot.error!) {
                        FormatException(:final message) => message,
                        final e => errorText(e),
                      };
                      return Text(problem, style: theme.ui(t.crashed));
                    }
                    return _block(theme, snapshot.requireData);
                  },
                ),
                Text(
                  'First user message',
                  style: theme.ui(t.text, weight: FontWeight.w600),
                ),
                _block(theme, _message(values, include: include)),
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
          width: 660,
        );
      },
    ),
  );
}

/// Match Deshi's systemText and internal/deshi/system_unix.go: omit empty
/// expansions and only add the heading when the user's template produced text.
Future<String> _system(
  Daemon daemon,
  String template,
  String fixed,
  String own, {
  required bool plain,
  required Map<String, String> overrides,
}) async {
  Future<String> expand(String text, {required bool system}) async {
    if (text.isEmpty) return '';
    final name = system ? 'System prompt' : 'Your instructions';
    final limit = settingInfo(system ? 'deshi.prompt' : 'deshi.instructions')!
        .maxLength!;
    if (text.runes.length > limit) {
      throw FormatException('$name: Use at most $limit characters.');
    }
    final r = await daemon.deshiTemplate(
      text,
      system: system,
      render: true,
      plain: plain,
      overrides: overrides,
    );
    if (r.problem.isNotEmpty) throw FormatException('$name: ${r.problem}');
    return r.result;
  }

  final first = await expand(template, system: true);
  final last = await expand(own, system: false);
  return [
    if (first.isNotEmpty) first,
    fixed,
    if (last.isNotEmpty) 'From the user, for every chat:\n$last',
  ].join('\n\n');
}

/// Deshi sends the context and the user's words as consecutive text parts.
String _message(Map<String, String> values, {required bool include}) {
  final root = values['ProjectRoot'];
  return [
    '''
<context>
<environment>
cwd: ${values['Folder']}
system: ${values['System']}
started: ${values['Date']}
</environment>
<mcp_servers>
- gopls
- nushi
</mcp_servers>
<skills>
Read SKILL.md when useful. Paths are relative to its folder.
"$root/.agents/skills"/NAME/SKILL.md:
- proof: Check the dough.
</skills>
<jira>
LOAF-21
</jira>''',
    if (include)
      '''
<instructions file="$root/AGENTS.md">
Weigh the flour twice.
</instructions>''',
    '</context>',
    '\nHow do I know when the dough is ready?',
  ].join('\n');
}

/// Use the code viewer's XML colours, with a second layer for the keys
/// inside the environment block. Neither layer changes the copied text.
final _keys = RegExp('^(cwd|system|started):', multiLine: true);

Widget _block(NushiTheme theme, String text) {
  final t = theme.t;
  final xml = codeCaptures('xml', text) ?? const <int>[];
  TextStyle ink(Capture kind) => TextStyle(color: t.ink(kind).color);
  return Container(
    padding: const EdgeInsets.all(12),
    decoration: BoxDecoration(
      color: t.codeBlock,
      borderRadius: BorderRadius.circular(NushiTheme.control),
    ),
    child: SelectableText.rich(
      paintedSpan(text, theme.code(t.text, size: 12), [
        [
          for (var i = 0; i < xml.length; i += 3)
            (xml[i], xml[i] + xml[i + 1], ink(Capture.values[xml[i + 2]])),
        ],
        [
          for (final m in _keys.allMatches(text))
            (m.start, m.end, ink(Capture.field)),
        ],
      ]),
    ),
  );
}
