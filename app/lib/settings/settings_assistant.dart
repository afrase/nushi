import 'dart:async';

import 'package:nushi/agents/agents.dart' show agentTitle;
import 'package:nushi/assistant/assistant.dart';
import 'package:nushi/assistant/assistant_agent_sheet.dart';
import 'package:nushi/assistant/assistant_menu.dart'
    show offersOffToast, offersOnToast;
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

/// What the Offers switch turns on and off (spec 9.3).
const offersAbout =
    'Replies end with up to three things the assistant could do next.';

/// Settings › Assistant (ADR 0168), always listed: the only part of the
/// assistant there is before Turn on. Off, the paragraph and Turn on…;
/// on, its agent with Change…, its Offers switch, its home, the Start at
/// login line while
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
        setting: 'assistant.enable',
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
/// Offers switch (and Restore while `options.json` doesn't read), its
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
              setting: 'assistant.agent',
              description: a.agentNext.isEmpty
                  ? 'Its chat and every scheduled run use it.'
                  : 'Switches to ${agentTitle(a.agentNext)} once it is '
                        'free.',
              note: a.agentProblem.isEmpty
                  ? null
                  : "Didn't switch from settings.json: ${a.agentProblem}",
              // A daemon without the switch keeps Change… in its place,
              // off, saying why (and the row under Offers).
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
            ..._offers(context, daemon, a, beta2: beta2),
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
              setting: 'assistant.enable',
              description:
                  'Schedules stop and the place hides. Everything is kept.',
              control: Button(
                key: const ValueKey('assistant-turn-off'),
                label: 'Turn off…',
                runningLabel: 'Turn off…',
                onPressed: () => turnOffAssistant(context, daemon),
              ),
            ),
          ],
        ),
      ],
    );
  }
}

/// The Offers row: its switch, which writes the home's `options.json`
/// and says so in a toast; while that file doesn't read, a row under it
/// with why and Restore, which writes it again with the last value that
/// read. A daemon without beta 2's calls keeps the switch in its place,
/// off, and a row under it says why, for Change… too.
List<Widget> _offers(
  BuildContext context,
  Daemon daemon,
  AssistantState a, {
  required bool beta2,
}) {
  final t = NushiTheme.of(context).t;
  final toasts = Toasts.maybeOf(context);
  Future<void> set({required bool on}) async {
    await daemon.setAssistantOffers(on: on);
    showToast(toasts, on ? offersOnToast : offersOffToast);
  }

  return [
    SettingsRow(
      'Offers',
      key: const ValueKey('assistant-offers'),
      setting: 'assistant.offers',
      description: offersAbout,
      control: SettingsSwitch(
        key: const ValueKey('assistant-offers-switch'),
        value: beta2 && !a.offersOff,
        run: beta2 ? set : null,
      ),
    ),
    if (beta2 && a.offersProblem.isNotEmpty)
      SettingsRow(
        'options.json',
        key: const ValueKey('assistant-offers-problem'),
        description: a.offersProblem,
        descriptionColor: t.crashed,
        note:
            'Offers stay ${a.offersOff ? 'off' : 'on'} until it reads. '
            'Restore writes it again with them ${a.offersOff ? 'off' : 'on'}.',
        stackBelow: 420,
        control: Button(
          key: const ValueKey('assistant-offers-restore'),
          label: 'Restore',
          runningLabel: 'Restore',
          onPressed: () => daemon.setAssistantOffers(on: !a.offersOff),
        ),
      ),
    // Why Change… and the switch are off, once for both, with the
    // daemon's restart where the app can do it.
    if (!beta2)
      SettingsRow(
        assistantBeta2Why,
        key: const ValueKey('assistant-beta2-older'),
        description: daemon.updatesWhenIdle
            ? 'Nushi will update its daemon when the chats are idle.'
            : null,
        descriptionColor: t.textMuted,
        control: native.install.restartsDaemon
            ? RestartDaemonButton(daemon, label: 'Restart now')
            : null,
      ),
  ];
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
