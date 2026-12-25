import 'package:nushi/agents/agent_mark.dart';
import 'package:nushi/agents/agents.dart';
import 'package:nushi/agents/shell_env_line.dart';
import 'package:nushi/controls/folder_button.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/settings/settings_rows.dart';
import 'package:nushi/theme/theme.dart';

/// Settings › Agents: each agent as found on this Mac (its version and
/// path, "Built into Nushi" or "Not installed"), and whether a chat
/// can start it. Nothing is set up: Claude and Codex run through Nushi's
/// Go agents (ADR 0066, 0142), deshi in the daemon (ADR 0173), the others
/// speak ACP themselves or through Nushi's bridges. The [marked] agent's
/// row stands out: a chat that couldn't start it sent you here.
class AgentsPage extends StatefulWidget {
  const new(this.daemon, {super.key, this.marked});

  final Daemon daemon;
  final String? marked;

  @override
  State<AgentsPage> createState() => _AgentsPageState();
}

class _AgentsPageState extends State<AgentsPage> {
  @override
  void initState() {
    super.initState();
    // As they are now, the shell's environment read again if it's old.
    listAgents(widget.daemon.client, refreshEnvironment: true).ignore();
  }

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: agentList,
    builder: (context, _) => Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (agentList.value case final agents when agents.isNotEmpty)
          SettingsGroup(
            children: [
              for (final a in agents.values)
                AgentRow(
                  a,
                  marked: a.name == widget.marked,
                  onConnections: () => widget.daemon.openSettings(
                    section: SettingsSection.connections,
                  ),
                ),
            ],
          ),
        ShellEnvLine(widget.daemon.client),
      ],
    ),
  );
}

/// How far an agent's name sits from its row's padding: past its mark
/// and the gap after it.
const agentTextIndent = 32.0;

/// One agent: its mark and name, what was found, and whether it's ready;
/// for one built into Nushi (deshi), whose models come from its
/// connections, the way there ([onConnections]).
class AgentRow extends StatelessWidget {
  const new(
    this.agent, {
    required this.onConnections,
    super.key,
    this.marked = false,
  });

  final Agent agent;
  final VoidCallback onConnections;
  final bool marked; // a chat that couldn't start it sent you here

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final a = agent;
    final here = installed(a);
    final muted = theme.ui(t.textMuted, size: 12);
    final found = a.builtIn
        ? 'Built into Nushi'
        : [if (a.version.isNotEmpty) a.version, tildePath(a.path)].join(', ');
    // An agent that isn't installed says so on its own line, not again as
    // its problem.
    final problem = here ? a.problem : '';
    return Container(
      padding: const EdgeInsets.symmetric(vertical: 10, horizontal: 14),
      color: marked ? t.accentSoft : null,
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Padding(
            padding: const EdgeInsets.only(top: 1),
            child: AgentMark(a.name, size: 20, ink: t.text),
          ),
          const SizedBox(width: agentTextIndent - 20),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(a.title, style: theme.ui(t.text, weight: FontWeight.w600)),
                Text(
                  here ? found : 'Not installed',
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: muted,
                ),
                if (problem.isNotEmpty)
                  Text(problem, style: theme.ui(t.needs, size: 12)),
                if (a.signedIn == 'no' && problem.isEmpty)
                  Text('Not signed in', style: theme.ui(t.needs, size: 12)),
              ],
            ),
          ),
          const SizedBox(width: 12),
          if (here && a.ready)
            const Padding(
              padding: EdgeInsets.only(top: 2),
              child: NotePill('Ready', tone: NoteTone.done),
            ),
          if (a.builtIn)
            Padding(
              padding: const EdgeInsets.only(left: 8),
              child: Button(label: 'Model providers', onPressed: onConnections),
            ),
        ],
      ),
    );
  }
}
