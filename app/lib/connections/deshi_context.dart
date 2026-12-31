import 'package:nushi/connections/page_parts.dart';
import 'package:nushi/connections/provider_help.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/settings/setting_info.dart';
import 'package:nushi/settings/settings_file.dart';
import 'package:nushi/settings/settings_rows.dart';
import 'package:nushi/theme/theme.dart';

const _project = 'deshi.projectInstructions';

/// Context travels with the messages, separately from the system prompt.
class DeshiContext extends StatelessWidget {
  const new(this.daemon, {super.key});

  final Daemon daemon;

  @override
  Widget build(BuildContext context) {
    final api = daemon.daemonApi;
    final current = api >= deshiProjectInstructionsApi;
    return SettingsGroup(
      title: 'Context',
      titleEnd: current
          ? const ProviderHelp(
              'With the first message, Deshi sends the folder, system, start '
              'date, MCP server names and available skills. Linked chats '
              'also include the Jira issue key.',
            )
          : null,
      actions: [
        if (current)
          Button(
            label: 'Show example',
            kind: ButtonKind.quiet,
            onPressed: () => _example(context),
          ),
      ],
      children: [
        if (api > 0 && !current)
          OlderDaemonRow(daemon, to: 'change Deshi’s project instructions')
        else
          ProviderSwitchRow(daemon, _project),
        if (api > 0 && api < deshiPruningApi)
          OlderDaemonRow(daemon, to: 'let Deshi trim old tool results')
        else
          ProviderSwitchRow(daemon, 'deshi.pruneContext'),
      ],
    );
  }

  /// Show invented data, never a project file or an actual chat.
  Future<void> _example(BuildContext context) {
    final setting = daemon.settingsFile.value?.values[_project];
    final include =
        jsonOrNull(setting ?? settingInfo(_project)!.defaultJson) == true;
    return showDialog(
      context: context,
      builder: (context) {
        final theme = NushiTheme.of(context);
        return nushiDialog(
          'Example context',
          SingleChildScrollView(
            child: SelectableText(
              [
                '<context>',
                _blocks,
                if (include) _instructions,
                '</context>',
              ].join('\n'),
              style: theme.code(theme.t.text, size: 12),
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
  }
}

const _blocks = '''
<environment>
cwd: /work/bakery
system: Linux (amd64)
started: 2026-06-12
</environment>
<mcp_servers>
- gopls
- nushi
</mcp_servers>
<skills>
Read SKILL.md when useful. Paths are relative to its folder.
"/work/bakery/.agents/skills"/NAME/SKILL.md:
- proof: Check the dough.
</skills>
<jira>
LOAF-21
</jira>''';

const _instructions = '''
<instructions file="/work/bakery/AGENTS.md">
Weigh the flour twice.
</instructions>''';
