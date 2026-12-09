// An agent whose CLI is gone (never installed, or removed with its config
// left behind), for the tests and renders of the pages that leave it out:
// a fake daemon with the agents whose MCP servers Nushi shows, and the MCP
// page on it.
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/agents/mcp/mcp.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/theme/theme.dart';

import 'fake_daemon.dart';
import 'harness.dart';

/// The agents whose MCP servers Nushi shows, with each one's CLI.
const mcpKinds = {
  'claude': 'claude',
  'ante': 'ante',
  'pig': 'pig',
  'freehand': 'freehand',
};

/// A fake daemon whose agents with MCP are [mcpKinds], each with a server
/// of yours; one whose CLI isn't found (its `Agent.path` empty, as the
/// daemon lists it) still has its config, and its check fails as the
/// daemon's does, "PiG isn't installed: there's no pig on PATH";
/// PiG doesn't trust the folder (no trust.json). [checkError] is what an
/// installed agent's check says went wrong.
FakeDaemon goneDaemon({Map<String, String> checkError = const {}}) {
  late final FakeDaemon fake;
  fake = FakeDaemon([])
    ..answer = (input) {
      if (input is! ListMcpServersRequest) return null;
      final a = fake.agents.firstWhere((a) => a.name == input.agent);
      final gone = a.path.isEmpty; // as the daemon lists it
      return ListMcpServersResponse(
        servers: [
          McpServer(
            name: '${a.name}-notes',
            scope: 'user',
            configJson: '{"command":"${a.name}-notes-mcp"}',
            state: input.checkHealth && !gone ? 'connected' : '',
          ),
        ],
        checkError: !input.checkHealth
            ? ''
            : gone
            ? "${a.title} isn't installed: there's no ${mcpKinds[a.name]} "
                  'on PATH'
            : checkError[a.name] ?? '',
        folderTrusted: a.name == 'pig' ? !gone : null,
      );
    };
  for (final a in fake.agents) {
    a.mcp = mcpKinds.containsKey(a.name);
  }
  return fake;
}

/// [fake]'s [agent] as the daemon lists it once its CLI is gone: a copy,
/// so the app's list keeps what it was told before.
void uninstall(FakeDaemon fake, String agent) {
  final i = fake.agents.indexWhere((a) => a.name == agent);
  fake.agents[i] = fake.agents[i].deepCopy()
    ..path = ''
    ..version = ''
    ..ready = false
    ..problem = 'Not installed';
}

/// [fake]'s [agent] installed again.
void reinstall(FakeDaemon fake, String agent) {
  final i = fake.agents.indexWhere((a) => a.name == agent);
  fake.agents[i] = fake.agents[i].deepCopy()
    ..path = '/bin/$agent'
    ..ready = true
    ..problem = '';
}

/// The MCP page on [d], settled, at [size].
Future<void> goneMcpPage(
  WidgetTester tester,
  Daemon d, {
  Size size = const Size(1000, 1400),
  Tokens tokens = Tokens.dark,
}) async {
  viewport(tester, size, ratio: 3);
  await tester.pumpWidget(
    themed(
      McpView(daemon: d, folder: '/Users/me/garden'),
      tokens: tokens,
      banner: false,
    ),
  );
  await tester.pumpAndSettle();
}

/// The agents [fake] was asked for the MCP servers of.
Set<String> askedFor(FakeDaemon fake) => {
  for (final r in fake.calls.whereType<ListMcpServersRequest>()) r.agent,
};
