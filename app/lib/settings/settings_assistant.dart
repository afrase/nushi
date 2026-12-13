import 'dart:async';

import 'package:nushi/assistant/assistant.dart';
import 'package:nushi/assistant/assistant_agent_sheet.dart';
import 'package:nushi/assistant/assistant_turn_off.dart';
import 'package:nushi/assistant/assistant_turn_on.dart';
import 'package:nushi/controls/folder_button.dart' show tildePath;
import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/app_install.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/daemon/login_item.dart';
import 'package:nushi/daemon/restart_daemon.dart';
import 'package:nushi/files/files_open.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/native/native.dart';
import 'package:nushi/settings/assistant_instructions.dart';
import 'package:nushi/settings/settings.dart' show filesTree;
import 'package:nushi/settings/settings_rows.dart';
import 'package:nushi/theme/theme.dart';

/// What the assistant is, in one paragraph, while it's off (spec 2.1).
const assistantAbout =
    'A personal assistant in one long chat. It keeps memory, runs '
    'schedules you ask for, and keeps a to-do list.';

/// Settings › Assistant (ADR 0168), always listed: the only part of the
/// assistant there is before Turn on. Off, the paragraph and Turn on…;
/// on, its agent with Change…, its home, the Start at login line while
/// that's off, its instructions, and Turn off…. A daemon without the
/// assistant's calls gets the usual words for an older daemon, and Turn
/// on waits for its restart.
class AssistantSection extends StatelessWidget {
  const new({required this.daemon, super.key});

  final Daemon daemon;

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: Listenable.merge([daemon, daemon.assistant]),
    builder: (context, _) => SettingsPage(
      title: SettingsSection.assistant.title,
      children: [
        switch (daemon.assistant.value) {
          _ when !daemon.hasAssistant => _OlderDaemon(daemon),
          null => const _Loading(),
          final a when !a.on => _Off(daemon, a),
          final a => _On(daemon, a),
        },
      ],
    ),
  );
}

/// The off page's one row: the paragraph and Turn on…, with why the last
/// Turn on failed under it.
class _Off extends StatelessWidget {
  const new(this.daemon, this.state);

  final Daemon daemon;
  final AssistantState state;

  @override
  Widget build(BuildContext context) => SettingsGroup(
    children: [
      SettingsRow(
        'Personal assistant',
        description: assistantAbout,
        note: state.problem.isEmpty ? null : state.problem,
        stackBelow: 420,
        control: Button(
          key: const ValueKey('assistant-turn-on-open'),
          label: 'Turn on…',
          kind: ButtonKind.primary,
          // Its own Turn on runs the call.
          // design: the sheet opening is the press's effect
          onPressed: () => unawaited(turnOnAssistant(context, daemon)),
        ),
      ),
    ],
  );
}

/// The off page with a daemon from before the assistant: Turn on muted,
/// saying why, and the update bar's restart where the app can do it.
class _OlderDaemon extends StatelessWidget {
  const new(this.daemon);

  final Daemon daemon;

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    final answering = daemon.daemonApi > 0;
    final why = answering
        ? "Restart Nushi's daemon to turn on the assistant."
        : "Nushi's daemon isn't answering.";
    return SettingsGroup(
      children: [
        SettingsRow(
          'Personal assistant',
          description: assistantAbout,
          stackBelow: 420,
          control: Button(
            key: const ValueKey('assistant-turn-on-open'),
            label: 'Turn on…',
            kind: ButtonKind.primary,
            tooltip: why,
            onPressed: null,
          ),
        ),
        SettingsRow(
          why,
          key: const ValueKey('assistant-older'),
          description: answering && daemon.updatesWhenIdle
              ? 'Nushi will update its daemon when the chats are idle.'
              : null,
          descriptionColor: t.textMuted,
          control: answering && native.install.restartsDaemon
              ? RestartDaemonButton(daemon, label: 'Restart now')
              : null,
        ),
      ],
    );
  }
}

/// The page before the daemon said: the off row's shape.
class _Loading extends StatelessWidget {
  const new();

  @override
  Widget build(BuildContext context) => const SettingsGroup(
    children: [
      Shimmer(
        child: Padding(
          padding: EdgeInsets.symmetric(horizontal: 14, vertical: 10),
          child: Row(
            children: [
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  spacing: 2,
                  children: [
                    Skeleton.line(width: 140),
                    Skeleton.line(widthFactor: 0.8, size: 12),
                  ],
                ),
              ),
              SizedBox(width: 16),
              Skeleton.block(width: 76, height: 26),
            ],
          ),
        ),
      ),
    ],
  );
}

/// The page while it's on: its agent and the switch's Change…, its
/// home, the Start at login line while that's off, Nushi's instructions
/// and the user's, then Turn off….
class _On extends StatefulWidget {
  const new(this.daemon, this.state);

  final Daemon daemon;
  final AssistantState state;

  @override
  State<_On> createState() => _OnState();
}

class _OnState extends State<_On> {
  bool _loginOff = false;

  @override
  void initState() {
    super.initState();
    unawaited(_checkLogin());
  }

  Future<void> _checkLogin() async {
    final off = await startAtLoginOff();
    if (mounted && off) setState(() => _loginOff = true);
  }

  Daemon get daemon => widget.daemon;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final a = widget.state;
    final beta2 = daemon.hasAssistantBeta2;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        SettingsGroup(
          children: [
            SettingsRow(
              'Agent',
              description: 'Its chat and every scheduled run use it.',
              // A daemon without the switch keeps Change… in its place,
              // off, saying why.
              note: beta2 ? null : assistantBeta2Why,
              control: Row(
                mainAxisSize: MainAxisSize.min,
                spacing: 12,
                children: [
                  AssistantAgentName(
                    a.agent,
                    key: const ValueKey('assistant-agent-text'),
                  ),
                  Button(
                    key: const ValueKey('assistant-agent-change'),
                    label: 'Change…',
                    tooltip: beta2 ? '' : assistantBeta2Why,
                    // design: the sheet opening is the press's effect
                    onPressed: beta2
                        ? () => unawaited(switchAssistantAgent(context, daemon))
                        : null,
                  ),
                ],
              ),
            ),
            SettingsRow(
              'Home',
              description: tildePath(a.home),
              descriptionLines: 1,
              stackBelow: 420,
              control: Button(
                key: const ValueKey('assistant-open-home'),
                label: 'Open home in Files',
                onPressed: () => openAssistantHome(daemon),
              ),
            ),
            if (_loginOff)
              SettingsRow(
                'Start at login',
                key: const ValueKey('assistant-login-off'),
                description: 'Off, so no runs happen until Nushi starts.',
                descriptionColor: theme.t.needs,
                control: LinkText(
                  'Settings › General',
                  onTap: () =>
                      daemon.openSettings(section: SettingsSection.general),
                ),
              ),
          ],
        ),
        AssistantInstructions(daemon: daemon, instructions: a.instructions),
        SettingsGroup(
          children: [
            SettingsRow(
              'Turn off',
              description:
                  'Schedules stop and the place hides. Everything is kept.',
              control: Button(
                key: const ValueKey('assistant-turn-off'),
                label: 'Turn off…',
                onPressed: () => turnOffAssistant(context, daemon),
              ),
            ),
          ],
        ),
      ],
    );
  }
}

/// Opens the Assistant place on Today with its Files pane showing its
/// home's tree (Settings closes, as for anything that goes elsewhere).
void openAssistantHome(Daemon daemon) {
  final chat = daemon.assistantChat;
  if (chat == null) return;
  daemon.go(assistantPlaceNow(daemon));
  filesTree.value = true;
  if (!filesShown(chat)) showOrHideFiles(chat);
}
