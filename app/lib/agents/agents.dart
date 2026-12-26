import 'package:flutter/foundation.dart';

import 'package:nushi/chats/chat.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/gen/nushi/v1/nushi.connect.client.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/run_state.dart';
import 'package:nushi/text/plain_text.dart';

/// The agents the daemon runs (ListAgents), by name, the default first,
/// as last found on this Mac.
final ValueNotifier<Map<String, Agent>> agentList = runValue({});

Map<String, Agent> get knownAgents => agentList.value;

/// How the daemon last read the login shell's environment, which agents
/// start with (ADR 0048); null until Settings › Agents asked.
final ValueNotifier<ShellEnvironment?> shellEnvironment = runValue(null);

/// Has the daemon find the agents again; with [refreshEnvironment], read
/// the shell's environment first if it was read over a minute ago, with
/// [reloadEnvironment] whatever its age. [remembered]: who is installed
/// now, with no wait on the CLIs that answered before (API 185): for a page
/// opening on it. An older daemon asks them all.
Future<void> listAgents(
  NushiServiceClient client, {
  bool remembered = false,
  bool refreshEnvironment = false,
  bool reloadEnvironment = false,
}) async {
  final resp = await client.listAgents(
    ListAgentsRequest(
      refreshEnvironment: refreshEnvironment,
      reloadEnvironment: reloadEnvironment,
      remembered: remembered,
    ),
  );
  agentList.value = {for (final a in resp.agents) a.name: a};
  if (resp.hasEnvironment()) shellEnvironment.value = resp.environment;
}

/// [agent]'s name to show: "Claude".
String agentTitle(String agent) => switch (agent) {
  _ when knownAgents[agent] != null => knownAgents[agent]!.title,
  '' => 'The agent',
  _ => capital(agent),
};

/// Whether [agent] is on this machine: its CLI was found (`Agent.path`), or
/// it runs in the daemon and has none (`Agent.builtIn`, deshi). One
/// that isn't installed, never or no more (its config folder may stay),
/// gets no part of a page of one agent's things (Settings › MCP servers,
/// Skills' tabs), as the new chat dialog doesn't offer it (ADR 0037);
/// Settings › Agents lists it with "Not installed".
bool installed(Agent agent) => agent.path.isNotEmpty || agent.builtIn;

/// Where [agent] is made ready: Settings › Model providers for one built into
/// Nushi (deshi), which needs a model server, else Settings › Agents.
SettingsSection setUpIn(String agent) =>
    (knownAgents[agent]?.builtIn ?? false) ? .connections : .agents;

/// The installed agents whose MCP servers Nushi shows and changes
/// (Claude, Ante, PiG, Freehand).
List<Agent> get mcpAgents =>
    knownAgents.values.where((a) => a.mcp && installed(a)).toList();

/// The agent new chats start with: the newest of [chats]'s that the user
/// started (an agent's chat_new names its own, ADR 0170), else the
/// default.
String lastAgent(Iterable<ChatState> chats) {
  ChatState? newest;
  for (final c in chats) {
    if (knownAgents.containsKey(c.agent) &&
        c.startedBy.isEmpty &&
        (newest == null || c.created.isAfter(newest.created))) {
      newest = c;
    }
  }
  return newest?.agent ?? knownAgents.keys.firstOrNull ?? '';
}

/// The agent a new chat's dialog picks among [offered], on the Mac and the
/// phone alike: the last used ([lastAgent]) if it's ready and didn't fail
/// to start in this run ([Daemon.cantStart]), else the first that is,
/// else the last used anyway (or the first offered); '' when none is. Last
/// used among [chats], for a dialog that keeps to those there as it opened.
String defaultAgent(
  Daemon d,
  List<String> offered, {
  Iterable<ChatState>? chats,
}) {
  bool ok(String a) =>
      (knownAgents[a]?.ready ?? false) && !d.cantStart.containsKey(a);
  final last = lastAgent(chats ?? d.chats.values);
  final picked = offered.contains(last) ? last : offered.firstOrNull ?? '';
  if (picked.isEmpty || ok(picked)) return picked;
  return offered.where(ok).firstOrNull ?? picked;
}
