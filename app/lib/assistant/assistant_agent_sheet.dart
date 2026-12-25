import 'dart:async';

import 'package:flutter/services.dart' show Clipboard, ClipboardData;
import 'package:nushi/agents/agent_mark.dart';
import 'package:nushi/agents/agents.dart';
import 'package:nushi/assistant/assistant.dart' show AssistantState;
import 'package:nushi/controls/menu.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart' show ItemKind;
import 'package:nushi/settings/settings_file.dart' show settingsAllApi;
import 'package:nushi/text/plain_text.dart';
import 'package:nushi/theme/theme.dart';

/// The switch's refusals the app sees coming (spec 5.6), one line each:
/// what is in the assistant's chat, and what to do first.
const switchBusy = 'Wait for the current turn to end, then switch.';
const switchSideChat = 'Close the side chat first, then switch.';
const switchQueued =
    'Wait until the queued messages and runs have gone, then switch.';
const switchQuestion = "Answer the assistant's question first, then switch.";
const switchDream = 'Wait for the consolidation to end, then switch.';

/// What the switch sheet says of the chat's carrying on.
const switchCarriesOn =
    'The chat carries on. The new agent starts a fresh session with the '
    "assistant's memory and the latest talk.";

/// The line saying [a]'s agent switch waits for the chat, as Settings'
/// Agent row and the switch's sheet show it: for an open side chat, which
/// only closing it frees, it says so (API 181); null when none waits.
String? switchWaits(AssistantState a) {
  if (a.agentNext.isEmpty) return null;
  final next = agentTitle(a.agentNext);
  return a.agentNextSideChat
      ? 'Switches to $next once its side chat is closed.'
      : 'Switches to $next once it is free.';
}

/// Opens the agent switch's sheet (spec 5.6) over Settings › Assistant.
/// Its Switch runs the call and closes it. Ends when the sheet closes.
Future<void> switchAssistantAgent(BuildContext context, Daemon daemon) async {
  listAgents(daemon.client).ignore(); // as they are now, while it shows
  await showDialog<void>(
    context: context,
    builder: (_) => AgentSwitchSheet(daemon),
  );
}

/// Why the assistant can't switch its agent now, in the sheet's words, as
/// far as the app knows: a question waiting, a side chat open, messages or
/// a scheduled run waiting, the dream, or a turn; null when nothing is in
/// the way. The daemon checks again, and says its own words for what the
/// app didn't see.
String? switchRefusal(Daemon d) {
  final chat = d.assistantChat;
  final runs = d.schedules.value;
  final permission =
      chat?.items.any(
        (i) => i.kind == ItemKind.ITEM_KIND_PERMISSION && i.status == 'pending',
      ) ??
      false;
  if (chat != null && chat.waiting && !permission) return switchQuestion;
  if (chat?.side.value != null) return switchSideChat;
  if ((chat?.queue.isNotEmpty ?? false) ||
      runs.any((s) => !s.dream && s.running != null)) {
    return switchQueued;
  }
  if (runs.any((s) => s.dream && s.running != null)) return switchDream;
  if (chat != null &&
      (chat.waiting ||
          chat.busy ||
          chat.ownTurn ||
          chat.workflows > 0 ||
          chat.background > 0)) {
    return switchBusy;
  }
  return null;
}

/// Why [agent] can't start a chat now, as Settings › Agents says it; ''
/// when it can.
String _cantStart(String agent) {
  final a = knownAgents[agent];
  return a == null || a.ready ? '' : a.problem;
}

/// The row of a sheet's agent menu for [agent]: [detail] after its name, or
/// that it isn't ready, with why on hover.
MenuEntry assistantAgentRow(
  String agent, {
  required bool checked,
  required VoidCallback onPick,
  String detail = '',
}) {
  final why = _cantStart(agent);
  return MenuEntry(
    agentTitle(agent),
    mark: AgentMark(agent, size: 16),
    detail: detail.isEmpty && why.isNotEmpty ? 'Not ready' : detail,
    tooltip: why,
    checked: checked,
    onPick: onPick,
  );
}

/// Whether [agent] has permission modes. The one built into Nushi has none.
bool agentHasModes(String agent) => !(knownAgents[agent]?.builtIn ?? false);

/// Whether [agent] uses MCP servers of the user's. One whose config Nushi
/// doesn't read has its own; the one built into Nushi has them only where
/// the daemon says so.
bool agentHasMcp(String agent) => switch (knownAgents[agent]) {
  final a? => a.mcp || !a.builtIn,
  null => true,
};

/// The note shown with an agent that has a real gap for the assistant (spec
/// 11.2): Freehand forgets in a home it doesn't trust, an agent that can't
/// delete a session keeps each consolidation's, and one that can't use the
/// user's MCP servers has no mail; null for the others.
String? assistantAgentNote(String agent) => switch (agent) {
  'freehand' =>
    "Run freehand once in a terminal in the assistant's home, or it "
        'forgets between sessions. Each consolidation leaves one session in '
        "${agentTitle(agent)}'s session list.",
  'omp' =>
    "Each consolidation leaves one session in ${agentTitle(agent)}'s "
        'session list.',
  _ when !agentHasMcp(agent) =>
    "${agentTitle(agent)} can't use your MCP servers, so it has no mail or "
        'calendar.',
  _ => null,
};

/// [agent]'s note ([assistantAgentNote]), with Copy path for Freehand's
/// once the home is known: it is where the user runs it once.
class AssistantAgentNote extends StatelessWidget {
  const new(this.agent, {required this.home, super.key});

  final String agent;

  /// The assistant's home; '' before it was first made.
  final String home;

  @override
  Widget build(BuildContext context) {
    final note = assistantAgentNote(agent);
    if (note == null) return const SizedBox.shrink();
    final theme = NushiTheme.of(context);
    final toasts = Toasts.maybeOf(context);
    final words = Text(note, style: theme.ui(theme.t.textMuted, size: 12));
    if (agent != 'freehand' || home.isEmpty) return words;
    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      spacing: 10,
      children: [
        Expanded(child: words),
        Button(
          key: const ValueKey('assistant-copy-home'),
          label: 'Copy path',
          icon: Icons.copy,
          onPressed: () async {
            await Clipboard.setData(ClipboardData(text: home));
            showToast(toasts, 'Copied');
          },
        ),
      ],
    );
  }
}

/// Why [agent], picked in a sheet, can't start now; nothing when it can.
class AssistantAgentProblem extends StatelessWidget {
  const new(this.agent, {super.key});

  final String agent;

  @override
  Widget build(BuildContext context) {
    final why = _cantStart(agent);
    if (why.isEmpty) return const SizedBox.shrink();
    final theme = NushiTheme.of(context);
    return Padding(
      padding: const EdgeInsets.only(top: 6),
      child: Text(why, style: theme.ui(theme.t.needs, size: 12)),
    );
  }
}

/// An agent's mark and name, as a sheet or Settings shows the one picked.
class AssistantAgentName extends StatelessWidget {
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

/// A sheet's problem, left of its buttons and beside them: the sheet
/// keeps its height as it comes (two lines at most), so nothing moves.
/// Nothing while [problem] is null or empty.
class SheetProblem extends StatelessWidget {
  const new(this.problem, {super.key});

  final String? problem;

  @override
  Widget build(BuildContext context) {
    final p = problem;
    if (p == null || p.isEmpty) return const SizedBox();
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      spacing: 6,
      children: [
        Icon(Icons.error_outline, size: 15, color: t.crashed),
        Expanded(
          child: Text(
            p,
            key: const ValueKey('assistant-problem'),
            style: theme.ui(t.crashed, size: 12),
          ),
        ),
      ],
    );
  }
}

/// The agent switch's sheet (spec 5.6): the agent, the installed ones to
/// pick from, then what the switch means for the one picked: its last
/// mode, its MCP servers, the chat carrying on, and its note (11.2).
/// Switch shows its spinner on itself, then the sheet closes; a refusal
/// shows beside it, in one line. From API 179 a switch the chat can't take
/// now waits for it, and Settings' Agent row says so: the sheet then opens
/// on the agent it waits to switch to, says so, and Switch on the agent
/// it runs on drops the waiting switch.
class AgentSwitchSheet extends StatefulWidget {
  const new(this.daemon, {super.key});

  final Daemon daemon;

  /// Its content's width.
  static const width = 500.0;

  @override
  State<AgentSwitchSheet> createState() => _AgentSwitchSheetState();
}

class _AgentSwitchSheetState extends State<AgentSwitchSheet> {
  Daemon get daemon => widget.daemon;

  /// The agent it runs on now.
  String get _now => daemon.assistant.value?.agent ?? '';

  /// The agent a switch that waits for the chat goes to; '' for none.
  String get _next => daemon.assistant.value?.agentNext ?? '';

  /// The agent the chat ends up on with no Switch from here: the waiting
  /// switch's, or the one it runs on.
  String get _bound => _next.isEmpty ? _now : _next;

  /// The agent picked; it runs on until another is.
  late String _picked = _bound;

  /// Why the last Switch from here didn't switch.
  String? _problem;

  Future<void> _switch() async {
    // A daemon that keeps the agent in settings.json waits for the chat
    // to be free instead (the Agent row says so); an older one refuses.
    if (daemon.daemonApi < settingsAllApi) {
      if (switchRefusal(daemon) case final why?) {
        setState(() => _problem = why);
        return;
      }
    }
    setState(() => _problem = null);
    try {
      await daemon.setAssistantAgent(_picked);
    } on Exception catch (e) {
      // The daemon's own words, for what the app didn't see coming.
      if (mounted) setState(() => _problem = _sentence(errorText(e)));
      return;
    }
    if (mounted) Navigator.pop(context);
  }

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    // The agents found again as the sheet opened; the assistant as it
    // goes.
    listenable: Listenable.merge([agentList, daemon.assistant]),
    builder: (context, _) => _sheet(context),
  );

  Widget _sheet(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final picked = _picked;
    final title = agentTitle(picked);
    final home = daemon.assistant.value?.home ?? '';
    final body = theme.ui(t.textSecondary);
    final offered = [
      for (final a in knownAgents.values)
        if (installed(a)) a.name,
    ];
    final mcp = knownAgents[picked]?.mcp ?? false;
    final same = picked == _bound;
    // Switch on the agent it runs on drops a switch that waits.
    final dropsNext = _next.isNotEmpty && picked == _now;
    final state = daemon.assistant.value;
    final waits = state == null ? null : switchWaits(state);
    Widget line(Widget child) =>
        Padding(padding: const EdgeInsets.only(top: 10), child: child);
    return nushiDialog(
      "Switch the assistant's agent",
      SingleChildScrollView(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Padding(
              padding: const EdgeInsets.only(bottom: 4),
              child: Text('Agent', style: theme.ui(t.textSecondary, size: 12)),
            ),
            Align(
              alignment: Alignment.centerLeft,
              child: MenuField(
                key: const ValueKey('assistant-switch-agent'),
                label: AssistantAgentName(picked),
                entries: [
                  for (final a in offered)
                    assistantAgentRow(
                      a,
                      detail: a == _now
                          ? 'Now'
                          : a == _next
                          ? 'Next'
                          : '',
                      checked: a == picked,
                      onPick: () => setState(() {
                        _picked = a;
                        _problem = null;
                      }),
                    ),
                ],
              ),
            ),
            AssistantAgentProblem(picked),
            if (waits != null)
              line(
                Text(
                  waits,
                  key: const ValueKey('assistant-switch-waits'),
                  style: body,
                ),
              ),
            if (dropsNext)
              line(
                Text(
                  'Switch keeps it on $title and drops the switch to '
                  '${agentTitle(_next)}.',
                  style: body,
                ),
              )
            else ...[
              if (agentHasModes(picked))
                line(
                  Text(
                    "$title's last mode applies. Change it in the assistant's "
                    'chat.',
                    style: body,
                  ),
                ),
              if (agentHasMcp(picked))
                line(
                  Text(
                    "$title's MCP servers apply. Mail and calendar work only "
                    'if $title has them.',
                    style: body,
                  ),
                ),
              if (mcp && home.isNotEmpty)
                Padding(
                  padding: const EdgeInsets.only(top: 4),
                  child: Align(
                    alignment: Alignment.centerLeft,
                    child: LinkText(
                      "$title's MCP servers",
                      key: const ValueKey('assistant-switch-mcp-link'),
                      onTap: () {
                        Navigator.pop(context);
                        daemon.showMcp(home, agent: picked);
                      },
                    ),
                  ),
                ),
              line(Text(switchCarriesOn, style: body)),
              if (assistantAgentNote(picked) != null)
                line(AssistantAgentNote(picked, home: home)),
            ],
          ],
        ),
      ),
      [
        SizedBox(
          width: AgentSwitchSheet.width,
          child: Row(
            spacing: 8,
            children: [
              Expanded(child: SheetProblem(_problem)),
              const SizedBox(width: 4),
              Button(label: 'Cancel', onPressed: () => Navigator.pop(context)),
              Button(
                key: const ValueKey('assistant-switch'),
                label: 'Switch',
                runningLabel: 'Switch',
                kind: ButtonKind.primary,
                tooltip: !same
                    ? ''
                    : _next.isEmpty
                    ? 'It runs on $title now. Pick another.'
                    : 'A switch to $title waits already. Pick another.',
                onPressed: same ? null : _switch,
              ),
            ],
          ),
        ),
      ],
      width: AgentSwitchSheet.width,
    );
  }
}

/// [s] as a sentence: a capital first, a full stop last.
String _sentence(String s) {
  final t = capital(s.trim());
  return t.isEmpty || t.endsWith('.') ? t : '$t.';
}
