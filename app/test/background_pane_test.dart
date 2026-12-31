import 'dart:convert';

import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/controls/widgets.dart' show IconTap;
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/motion/spinner.dart';
import 'package:nushi/tasks/background_commands.dart';
import 'package:nushi/transcript/message_actions.dart';

import 'fake_daemon.dart';
import 'harness.dart';

// A background command's pane beside the chat: the command, its state,
// its output as far as the daemon read it; Stop while it runs, × closes.

Item _command(String state, {String output = ''}) => Item(
  id: 'call-1',
  title: 'npm run dev',
  backgroundCommand: BackgroundCommand(
    state: state,
    started: Int64(
      fixtureNow.subtract(const Duration(seconds: 12)).millisecondsSinceEpoch,
    ),
    output: output,
  ),
);

/// The pane on chat c, which holds [items]; the list is a 1 per ×.
Future<(FakeDaemon, Daemon, ChatState, List<int>)> _pane(
  WidgetTester tester,
  List<Item> items,
) async {
  final fake = FakeDaemon([]);
  final d = await fake.connect(tester);
  final chat = ChatState('c', '/Users/me/nushi')..items.addAll(items);
  final closed = <int>[];
  await tester.pumpWidget(
    themed(
      SizedBox(
        width: 480,
        height: 600,
        child: BackgroundCommandPane(
          chat: chat,
          daemon: d,
          id: 'call-1',
          onClose: () => closed.add(1),
        ),
      ),
      banner: false,
    ),
  );
  return (fake, d, chat, closed);
}

void main() {
  setUpAll(loadFonts);

  testWidgets('running: its output so far, its time, Stop stops it; × '
      'closes', (tester) async {
    final (fake, d, chat, closed) = await _pane(tester, [
      _command('running', output: 'ready on :5173'),
    ]);
    expect(find.text('npm run dev', findRichText: true), findsNWidgets(2));
    expect(find.text('Command'), findsOne);
    expect(find.text('running, 12s'), findsOne);
    expect(find.text('Output (1 line)'), findsOne);
    expect(find.text('ready on :5173'), findsOne);
    await tester.tap(find.byTooltip('Stop'));
    await tester.pump();
    final stop = fake.calls.whereType<StopTaskRequest>().single;
    expect((stop.chatId, stop.callId), ('c', 'call-1'));
    // Busy until the agent says it ended (ADR 0153), then gone.
    await tester.pump(Waits.loading);
    expect(
      find.descendant(
        of: find.ancestor(
          of: find.byTooltip('Stop'),
          matching: find.byType(IconTap),
        ),
        matching: find.byType(Spinner),
      ),
      findsOne,
    );
    chat
      ..items.first = _command('done')
      ..notifyListeners();
    await tester.pump();
    expect(find.byTooltip('Stop'), findsNothing);
    await tester.tap(find.byTooltip('Close'));
    expect(closed, [1]);
    await closeView(tester, d);
  });

  for (final width in [280.0, 480.0]) {
    testWidgets('keep folds as background output arrives at $width', (
      tester,
    ) async {
      viewport(tester, Size(width, 440));
      const script =
          'cd client && flutter test --no-pub '
          'test/catalog_filter_test.dart --reporter expanded';
      Item job(String output) => _command('running', output: output)
        ..title = 'cd client …'
        ..commandSummary = 'cd && flutter test'
        ..input = jsonEncode({'command': script});
      final (_, d, chat, _) = await _pane(tester, [job('')]);
      expect(find.text('None yet'), findsOne);
      expect(find.text('flutter test'), findsOne);
      expect(find.text(script, findRichText: true), findsOne);
      const out = 'Loading catalog tests\n00:01 +1: Filters by stock\n';
      chat.items.first = job(out);
      chat.streamed.value++;
      await tester.pump();
      expect(find.text(out), findsOne);
      expect(find.text('Output (2 lines)'), findsOne);
      await render(
        tester,
        find.byType(MaterialApp),
        'background_command_$width',
      );
      await tester.tap(find.text('Command'));
      await frames(tester, 5, const Duration(milliseconds: 100));
      expect(find.text(script, findRichText: true), findsNothing);
      await tester.tap(find.text('Output (2 lines)'));
      await frames(tester, 5, const Duration(milliseconds: 100));
      const next = '${out}00:02 +2: Sorts by price';
      chat.items.first = job(next);
      chat.streamed.value++;
      await tester.pump();
      expect(find.text('Output (3 lines)'), findsOne);
      expect(find.text(next), findsNothing);
      expect(find.text(script, findRichText: true), findsNothing);
      expect(
        tester
            .widgetList<CopyAction>(find.byType(CopyAction))
            .map((c) => c.text),
        [script, next],
      );
      await tester.tap(find.text('Output (3 lines)'));
      await frames(tester, 5, const Duration(milliseconds: 100));
      expect(find.text(next), findsOne);
      await closeView(tester, d);
    });
  }

  testWidgets('ended: no Stop, its output, or that there was none', (
    tester,
  ) async {
    final (_, d, chat, _) = await _pane(tester, [_command('done')]);
    expect(find.byTooltip('Stop'), findsNothing);
    expect(find.text('Output'), findsOne);
    expect(find.text('None'), findsOne);
    // Its agent stopped first: it may still run.
    chat
      ..items.first = _command('started')
      ..notifyListeners();
    await tester.pump();
    expect(find.text('It may still run: its agent stopped first.'), findsOne);
    await closeView(tester, d);
  });

  testWidgets('gone from the chat (rewound, or the chat reloaded): it says '
      'so', (tester) async {
    final (_, d, _, _) = await _pane(tester, [Item(id: 'other')]);
    expect(find.text('This command is no longer in the chat.'), findsOne);
    expect(find.byTooltip('Close'), findsOne);
    await closeView(tester, d);
  });
}
