import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/transcript/command_parts.dart';
import 'package:nushi/transcript/message_actions.dart';
import 'package:nushi/transcript/tool_calls.dart';

import 'fake_daemon.dart';
import 'harness.dart';

const _script =
    'cd project\n'
    'git diff --stat origin/main...HEAD && '
    'go test ./internal/catalog -run TestEmptyBasket -count=1';

Item _call(String id, String summary, String script, {bool failed = false}) =>
    Item(
      id: id,
      kind: ItemKind.ITEM_KIND_TOOL_CALL,
      toolKind: 'execute',
      title: 'cd project …',
      commandSummary: summary,
      input: jsonEncode({'command': script}),
      status: failed ? 'failed' : 'completed',
      text: failed
          ? 'Exit code 8\n\n```\nCheck failed\nMissing fixture\n```'
          : '```\nPassed\n```',
    );

void main() {
  setUpAll(loadFonts);
  test('use the script, not a description, and fall back on a cut input', () {
    for (final key in ['command', 'cmd', 'CommandLine']) {
      expect(commandTextOf(Item(input: jsonEncode({key: _script}))), _script);
    }
    expect(commandTextOf(Item(input: '{"command":"…', title: 'date')), 'date');
  });
  testWidgets('command and output open independently and copy without markup', (
    tester,
  ) async {
    final it = _call('basket', 'cd; git diff && go test', _script);
    expect(runFolded([it]), '$_script\n${it.text}');
    await tester.pumpWidget(themed(ToolCallView(it)));
    await tester.tap(find.text(it.commandSummary));
    await tester.pumpAndSettle();
    expect(find.text(_script, findRichText: true), findsOne);
    expect(find.text('Passed'), findsNothing);
    expect(
      tester.widgetList<CopyAction>(find.byType(CopyAction)).map((c) => c.text),
      [_script, 'Passed'],
    );
    await tester.tap(find.text('Output (1 line)'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Command'));
    await tester.pumpAndSettle();
    expect(find.text(_script, findRichText: true), findsNothing);
    expect(find.text('Passed'), findsOne);
  });
  testWidgets('a long command wraps past the shortened title', (tester) async {
    final script = 'echo ${'x' * 300}\necho last';
    final it = _call('long', 'echo; echo', script);
    Collapsible.opened.add('long');
    await tester.pumpWidget(themed(ToolCallView(it)));
    final full = find.text(script, findRichText: true);
    expect(full, findsOne);
    expect(tester.getSize(full).height, greaterThan(40));
    expect(find.text(it.title), findsNothing);
  });
  testWidgets('background failure counts once and opens its output', (
    tester,
  ) async {
    final it = _call('bg', 'go test', 'go test ./...')
      ..backgroundCommand = BackgroundCommand(state: 'failed')
      ..text = 'Exit code 3';
    Collapsible.opened.addAll(['group bg', 'bg']);
    await tester.pumpWidget(themed(RunView([it])));
    expect(find.text('1 failed'), findsOne);
    expect(find.text('in the background: failed'), findsOne);
    expect(find.text('Exit code 3'), findsOne);
  });
  for (final width in [350.0, 820.0]) {
    testWidgets('failure shows the exit and output at $width', (tester) async {
      viewport(tester, Size(width, 390));
      final calls = [
        _call(
          'a',
          'cd; git switch; for { gh pr checks }; tail',
          'cd project; git switch test; for n in 1 2; '
              r'do gh pr checks "$n"; done; tail report',
        ),
        _call('b', 'cd; git diff && go test', _script, failed: true),
        _call('c', 'gh run view', 'gh run view 123 --json jobs'),
      ];
      Collapsible.opened.addAll(['group a', 'b']);
      await tester.pumpWidget(
        themed(
          Padding(padding: const EdgeInsets.all(12), child: RunView(calls)),
          banner: false,
        ),
      );
      if (width == 350) {
        expect(
          tester.getSize(find.text(calls.first.commandSummary)).height,
          greaterThan(22),
        );
      }
      expect(find.text('Exit code 8'), findsOne);
      expect(find.text('Check failed\nMissing fixture'), findsOne);
      expect(find.text('Output (2 lines)'), findsOne);
      await render(tester, find.byType(MaterialApp), 'commands_$width');
    });
  }
}
