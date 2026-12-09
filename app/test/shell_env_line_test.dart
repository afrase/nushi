import 'dart:async';

import 'package:connectrpc/connect.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/agents/agents.dart';
import 'package:nushi/agents/shell_env_line.dart';
import 'package:nushi/controls/toast.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

import 'fake_daemon.dart';
import 'harness.dart';

void main() {
  tearDown(() => shellEnvironment.value = null);

  testWidgets("Settings' Reload reads Reloading… while it runs, at its "
      'width; a second press reloads once; a failure toasts and it can go '
      'again', (tester) async {
    final held = Completer<ListAgentsResponse>();
    var asked = 0;
    final fake = FakeDaemon(const [])
      ..on((input) {
        if (input is! ListAgentsRequest || !input.reloadEnvironment) {
          return null;
        }
        asked++;
        return held.future;
      });
    final d = await fake.connect(tester);
    shellEnvironment.value = ShellEnvironment(
      shell: '/bin/zsh',
      readUnixMs: msAgo(const Duration(minutes: 12)),
    );
    await tester.pumpWidget(themed(ShellEnvLine(d.client)));
    await tester.pumpAndSettle();
    final rest = tester.getRect(buttonLabeled('Reload'));
    final said = tester.getRect(find.textContaining("zsh's environment"));

    await tester.tap(buttonLabeled('Reload'));
    await tester.pump();
    expect(buttonLabeled('Reloading…'), findsOne);
    expect(tester.getRect(buttonLabeled('Reloading…')), rest);
    expect(tester.getRect(find.textContaining("zsh's environment")), said);
    await tester.tap(buttonLabeled('Reloading…'));
    await tester.pump();
    expect(asked, 1);

    held.completeError(ConnectException(Code.unavailable, 'no shell'));
    await tester.pumpAndSettle();
    expect(find.byType(ToastLine), findsOne);
    expect(tester.getRect(buttonLabeled('Reload')), rest);
    await tester.tap(buttonLabeled('Reload'));
    await tester.pump();
    expect(asked, 2);
    await tester.pump(const Duration(seconds: 10));
    await closeView(tester, d);
  });
}
