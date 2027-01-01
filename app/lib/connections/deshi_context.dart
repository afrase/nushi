import 'package:nushi/connections/first_message_example.dart';
import 'package:nushi/connections/page_parts.dart';
import 'package:nushi/connections/provider_checks.dart';
import 'package:nushi/connections/provider_help.dart';
import 'package:nushi/connections/template_preview.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/settings/setting_info.dart';
import 'package:nushi/settings/settings_file.dart';
import 'package:nushi/settings/settings_rows.dart';

const _project = 'deshi.projectInstructions';

/// Context travels with the messages, separately from the system prompt.
class DeshiContext extends StatelessWidget {
  const new(this.daemon, {required this.sample, super.key});

  final Daemon daemon;
  final TemplateSample sample;

  @override
  Widget build(BuildContext context) {
    final api = daemon.daemonApi;
    final current = api >= deshiProjectInstructionsApi;
    final prompts = ProviderChecks.of(daemon);
    final ready =
        daemon.canPreviewDeshi &&
        prompts.deshisPrompt.isNotEmpty &&
        prompts.prompt.isNotEmpty &&
        prompts.templateFields.isNotEmpty;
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
          ValueListenableBuilder(
            valueListenable: daemon.settingsFile,
            builder: (context, file, _) => Button(
              label: 'Show example',
              kind: ButtonKind.quiet,
              tooltip: ready && file != null
                  ? 'See the system prompt and first user message.'
                  : "Nushi's daemon hasn't sent the prompts yet.",
              onPressed: ready && file != null ? () => _example(context) : null,
            ),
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
        if (api > 0 && api < deshiLivePlansApi)
          OlderDaemonRow(daemon, to: 'change Deshi’s live plans')
        else
          ProviderSwitchRow(daemon, 'deshi.livePlans'),
      ],
    );
  }

  /// Follow the switch without reading a project file or a chat.
  Future<void> _example(BuildContext context) {
    final setting = daemon.settingsFile.value?.values[_project];
    final include =
        jsonOrNull(setting ?? settingInfo(_project)!.defaultJson) == true;
    return showFirstMessageExample(context, daemon, sample, include: include);
  }
}
