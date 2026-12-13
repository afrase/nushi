import 'dart:async';

import 'package:nushi/agents/agent_mark.dart';
import 'package:nushi/agents/agents.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/daemon/login_item.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/native/conventions.dart';
import 'package:nushi/theme/theme.dart';

/// The plain note of what the assistant can do (spec 2.1), in the app's
/// own word for this machine ("this Mac", "this computer").
String get assistantReachNote =>
    "The assistant can use everything its agent's tools reach, mail and "
    'calendar included, and runs at set times with nobody pressing '
    'anything. It runs only while this ${conventions.machine} is awake '
    'and Nushi is running.';

/// What Settings › Assistant and the sheet say while Start at login is
/// off (ADR 0036): no run happens while Nushi isn't running.
const loginOffNote =
    'Start at login is off, so no runs happen until Nushi starts.';

/// Opens the Turn on sheet (spec 2.1) over Settings. Its own Turn on
/// runs the call; once on, the sheet and Settings close and the
/// Assistant place opens on Today. Ends when the sheet closes.
Future<void> turnOnAssistant(BuildContext context, Daemon daemon) async {
  listAgents(daemon.client).ignore(); // as they are now, while it shows
  await showDialog<void>(context: context, builder: (_) => TurnOnSheet(daemon));
}

/// The Turn on sheet: the agent (installed ones, Claude picked; turning
/// on again, the agent it had, fixed until the agent switch ships), the
/// mode it runs in, About you for a home made now, the plain note, and
/// the Start at login line while that's off. Turn on shows its spinner on
/// itself; a problem the user can fix (git missing) shows beside it.
class TurnOnSheet extends StatefulWidget {
  const new(this.daemon, {super.key});

  final Daemon daemon;

  /// Its content's width.
  static const width = 500.0;

  @override
  State<TurnOnSheet> createState() => _TurnOnSheetState();
}

class _TurnOnSheetState extends State<TurnOnSheet> {
  Daemon get daemon => widget.daemon;

  /// The agent it had, turned on before; '' for a first Turn on.
  late final String _kept = daemon.assistant.value?.agent ?? '';

  /// The agent picked; null until one is installed.
  String? _picked;

  final _about = TextEditingController();

  /// Why the last Turn on from here failed, in the daemon's words.
  String? _problem;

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

  @override
  void dispose() {
    _about.dispose();
    super.dispose();
  }

  List<String> get _installed => [
    for (final a in knownAgents.values)
      if (installed(a)) a.name,
  ];

  /// The agent it turns on with: the kept one, else the one picked, else
  /// Claude when it's installed, else the one a new chat would pick.
  String get _agent {
    if (_kept.isNotEmpty) return _kept;
    final offered = _installed;
    if (_picked case final p? when offered.contains(p)) return p;
    if (offered.contains('claude')) return 'claude';
    return defaultAgent(daemon, offered);
  }

  Future<void> _turnOn() async {
    final again = _kept.isNotEmpty;
    final now = await daemon.setAssistant(
      on: true,
      agent: again ? '' : _agent,
      about: again ? '' : _about.text.trim(),
    );
    if (!now.on) {
      if (mounted) setState(() => _problem = now.problem);
      return;
    }
    await _chatCame(daemon, now.chatId);
    if (!mounted) return;
    Navigator.pop(context);
    daemon.go(const AssistantPlace(AssistantPage.today));
  }

  @override
  Widget build(BuildContext context) => ValueListenableBuilder(
    valueListenable: agentList, // found again as the sheet opened
    builder: (context, _, _) => _sheet(context),
  );

  Widget _sheet(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final again = _kept.isNotEmpty;
    final agent = _agent;
    final none = !again && _installed.isEmpty;
    final title = agentTitle(agent);
    Widget label(String text, {bool first = false}) => Padding(
      padding: EdgeInsets.only(top: first ? 0 : 14, bottom: 4),
      child: Text(text, style: theme.ui(t.textSecondary, size: 12)),
    );
    final note = theme.ui(t.textMuted, size: 12);
    final body = theme.ui(t.textSecondary);
    final agentNote = again ? null : _agentNote(agent);
    final problem = _problem;
    return nushiDialog(
      'Turn on the assistant',
      SingleChildScrollView(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            label('Agent', first: true),
            if (none)
              Text('No agents found. Install one first.', style: body)
            else if (again)
              _AgentName(agent, key: const ValueKey('assistant-agent-kept'))
            else
              Align(
                alignment: Alignment.centerLeft,
                child: MenuField(
                  key: const ValueKey('assistant-agent'),
                  label: _AgentName(agent),
                  entries: [
                    for (final a in _installed)
                      MenuEntry(
                        agentTitle(a),
                        mark: AgentMark(a, size: 16),
                        checked: a == agent,
                        onPick: () => setState(() => _picked = a),
                      ),
                  ],
                ),
              ),
            if (again)
              Padding(
                padding: const EdgeInsets.only(top: 6),
                child: Text(
                  'Your memory, list, schedules and chat are kept.',
                  style: body,
                ),
              ),
            if (agentNote case final n?)
              Padding(
                padding: const EdgeInsets.only(top: 6),
                child: Text(n, style: note),
              ),
            if (!none)
              Padding(
                padding: const EdgeInsets.only(top: 6),
                child: Text(
                  'Runs in the mode you last picked for $title. Change it '
                  "in the assistant's chat.",
                  style: note,
                ),
              ),
            if (!again) ...[
              label('About you (optional)'),
              TextField(
                key: const ValueKey('assistant-about'),
                controller: _about,
                minLines: 3,
                maxLines: 6,
                style: theme.ui(t.text),
                decoration: const InputDecoration(
                  hintText:
                      "I'm Mika. I run the design team at a small studio. "
                      'Keep replies short.',
                ),
              ),
              Padding(
                padding: const EdgeInsets.only(top: 4),
                child: Text('Kept in SOUL.md in its home.', style: note),
              ),
            ],
            const SizedBox(height: 16),
            Text(assistantReachNote, style: body),
            if (_loginOff)
              Padding(
                padding: const EdgeInsets.only(top: 10),
                child: _LoginOffLine(
                  onOpen: () {
                    Navigator.pop(context);
                    daemon.openSettings(section: SettingsSection.general);
                  },
                ),
              ),
          ],
        ),
      ),
      [
        SizedBox(
          width: TurnOnSheet.width,
          // A problem left of the buttons, beside them: the sheet keeps
          // its height as it comes (two lines at most), so nothing moves.
          child: Row(
            spacing: 8,
            children: [
              Expanded(
                child: problem == null || problem.isEmpty
                    ? const SizedBox()
                    : Row(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        spacing: 6,
                        children: [
                          Icon(Icons.error_outline, size: 15, color: t.crashed),
                          Expanded(
                            child: Text(
                              problem,
                              key: const ValueKey('assistant-problem'),
                              style: theme.ui(t.crashed, size: 12),
                            ),
                          ),
                        ],
                      ),
              ),
              const SizedBox(width: 4),
              Button(label: 'Cancel', onPressed: () => Navigator.pop(context)),
              Button(
                key: const ValueKey('assistant-turn-on'),
                label: 'Turn on',
                runningLabel: 'Turning on…',
                kind: ButtonKind.primary,
                autofocus: true,
                onPressed: none ? null : _turnOn,
              ),
            ],
          ),
        ),
      ],
      width: TurnOnSheet.width,
    );
  }
}

/// An agent's mark and name, as the sheet shows the one picked.
class _AgentName extends StatelessWidget {
  const new(this.agent, {super.key});

  final String agent;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    return Row(
      mainAxisSize: MainAxisSize.min,
      spacing: 8,
      children: [
        AgentMark(agent, size: 16, ink: theme.t.text),
        Text(agentTitle(agent), style: theme.ui(theme.t.text)),
      ],
    );
  }
}

/// The note shown beside an agent with a real gap for the assistant
/// (spec 11.2); none for the others.
String? _agentNote(String agent) => switch (agent) {
  'freehand' =>
    "Run freehand once in a terminal in the assistant's home, or it "
        'forgets between sessions. Each dream leaves one session in '
        "${agentTitle(agent)}'s session list.",
  'omp' =>
    "Each dream leaves one session in ${agentTitle(agent)}'s session list.",
  _ => null,
};

/// "Start at login is off, …" with Settings › General, where it's turned
/// on, as a link.
class _LoginOffLine extends StatelessWidget {
  const new({required this.onOpen});

  final VoidCallback onOpen;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    return Wrap(
      spacing: 6,
      crossAxisAlignment: WrapCrossAlignment.center,
      children: [
        Text(loginOffNote, style: theme.ui(theme.t.needs)),
        LinkText(
          'Settings › General',
          key: const ValueKey('assistant-login-link'),
          onTap: onOpen,
        ),
      ],
    );
  }
}

/// Ends once [d] holds the assistant's chat [id], which the daemon's
/// answer to Turn on brings a moment after it, or after a few seconds
/// without it: the place then fills in as it comes.
Future<void> _chatCame(Daemon d, String id) {
  if (id.isEmpty || d.assistantChat?.id == id) return Future.value();
  final came = Completer<void>();
  void heard() {
    if (d.assistantChat?.id == id && !came.isCompleted) came.complete();
  }

  d.addListener(heard);
  return came.future
      .timeout(const Duration(seconds: 5), onTimeout: () {})
      .whenComplete(() => d.removeListener(heard));
}
