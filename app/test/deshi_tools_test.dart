// Nushi's tools in a Deshi chat (docs/facts/deshi.md): their rows, and one
// thing in the transcript for each question.
import 'package:flutter/gestures.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/composer/composer.dart';
import 'package:nushi/composer/composer_parts.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/phone/phone_app.dart';
import 'package:nushi/transcript/questions/question_card.dart';
import 'package:nushi/transcript/tool_calls.dart';
import 'package:nushi/transcript/transcript_entries.dart';

import 'deshi_tools_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';

const _bakery = '/Users/me/bakery-site';

/// The window on a Deshi chat with [items], beside the chat it started.
Future<(FakeDaemon, Daemon)> _window(
  WidgetTester tester,
  List<Item> items, {
  Size size = const Size(1700, 900),
  Brightness brightness = Brightness.dark,
  bool waits = false,
}) async {
  final status = ChatStatus(
    canRewind: true,
    canFork: true,
    busy: waits,
    waiting: waits,
  );
  final fake =
      FakeDaemon([
          chat('c', 'deshi', 'The front page', folder: _bakery, status: status),
          chat('p', 'deshi', 'Price labels', folder: _bakery, age: 5),
        ])
        ..chatItems['c'] = items
        ..answer = (input) =>
            input is RewindChatRequest ? RewindChatResponse() : null;
  final d = await openApp(tester, fake, size: size, brightness: brightness);
  return (fake, d);
}

final List<Field> _loaves = question(0, [option('Rye'), option('Spelt')]);

void main() {
  setUpAll(loadFonts);

  test('a call goes from the transcript once its question shows', () {
    final call = asks('t1', status: 'in_progress');
    final said = [agentSays('m', 'One thing first:'), call];
    List<String> ids(List<Item> items) => [
      for (final e in transcriptEntries(items)) entryKey(e),
    ];
    expect(ids(said), ['m', 't1']);
    expect(ids([...said, asked('q', 'Which loaf?', _loaves, call: 't1')]), [
      'm',
      'q',
    ]);
    // A form that names no call hides none.
    expect(ids([...said, asked('q', 'Which loaf?', _loaves)]), [
      'm',
      't1',
      'q',
    ]);
    // Nor does it stand in the way of a run.
    expect(
      ids([
        lookedUp('l1', 'ask', 'Asks the user.'),
        call,
        asked('q', 'Which loaf?', _loaves, call: 't1'),
      ]),
      ['l1', 'q'],
    );
  });

  test('rows of a lookup and of a question without a card', () {
    final look = lookedUp('l', 'show', 'Shows a file.');
    expect(callTitle(look), 'Looked up show in nushi');
    expect(groupLabel([look, look]), 'Looked up 2 tools');
    expect(kindOf(look).icon, isNot(kindOf(Item(toolKind: 'other')).icon));
    // Another agent's search is still one.
    expect(
      groupLabel([Item(tool: 'Grep', toolKind: 'search')]),
      'Ran 1 search',
    );

    expect(callTitle(asks('a')), 'Asked a question');
    expect(callTitle(asks('a', status: 'in_progress')), 'Asking a question');
    expect(callTitle(asks('a', status: 'failed')), 'Ask a question');
    expect(groupLabel([asks('a')]), 'Asked 1 question');
  });

  testWidgets('a question offers what its call would, to go back to it', (
    tester,
  ) async {
    final (fake, d) = await _window(tester, [
      userSays('u1', 'Set up the front page.'),
      asks('t1', answers: 'The user picked: Rye'),
      asked(
        'q',
        'Which loaf goes on the front page?',
        question(0, [option('Rye'), option('Spelt')], values: ['Rye']),
        call: 't1',
        status: 'answered',
      ),
      agentSays('m1', 'Rye it is.'),
    ]);
    expect(find.byType(ToolCallView), findsNothing);
    await tester.tap(find.byType(QuestionCard), buttons: kSecondaryButton);
    await tester.pumpAndSettle();
    expect(find.text('Fork from here'), findsOne);
    await tester.tap(find.text('Rewind to here'));
    await tester.pumpAndSettle();
    expect(fake.calls.whereType<RewindChatRequest>().single.itemId, 't1');
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("a message beside Deshi's question says it takes it back", (
    tester,
  ) async {
    final call = asks('t1', status: 'in_progress');
    final question = asked('q', 'Which loaf?', _loaves, call: 't1');
    final (fake, d) = await _window(tester, [
      userSays('u1', 'Set up the front page.'),
      call,
      question,
    ], waits: true);
    final box = find.descendant(
      of: find.byType(Composer),
      matching: find.byType(TextField),
    );
    String? hint() => tester.widget<TextField>(box).decoration!.hintText;
    expect(hint(), '⏎ takes the question back and sends');
    await tester.enterText(box, 'Spelt after all');
    await tester.pumpAndSettle();
    expect(find.text('Queue'), findsNothing);
    await tester.tap(find.text('Send instead'));
    await tester.pumpAndSettle();
    expect(fake.calls.whereType<SendPromptRequest>().single.queue, isTrue);

    // Behind another chat's message it is queued, as beside any other work.
    final chat = d.selected!;
    expect(takesQuestionBack(chat), isTrue);
    chat.queue = [QueuedMessage(id: 'p')];
    expect(takesQuestionBack(chat), isFalse);
    chat
      ..queue = []
      ..items[2].questionCall = ''; // another agent's stays
    expect(takesQuestionBack(chat), isFalse);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("the rows of Nushi's tools, and the chat it started a link", (
    tester,
  ) async {
    final (_, d) = await _window(tester, toolRows());
    expect(find.text('Looked up 1 tool, showed 1 file'), findsOne);
    expect(find.textContaining('(nushi)', findRichText: true), findsNothing);
    expect(find.textContaining('Started site', findRichText: true), findsOne);
    await tester.tap(
      find.descendant(
        of: find.byType(ToolCallView),
        matching: find.text('Price labels'),
      ),
    );
    await tester.pumpAndSettle();
    expect(d.selected?.id, 'p');
    await closeView(tester, d);
  }, variant: onMac);

  for (final b in Brightness.values) {
    for (final width in [1700.0, 720.0]) {
      renderTest('the rows, ${width.toInt()} (${b.name})', (tester) async {
        final (_, d) = await _window(
          tester,
          toolRows(),
          size: Size(width, 900),
          brightness: b,
        );
        await tester.tap(find.text('Looked up 1 tool, showed 1 file'));
        await tester.pumpAndSettle();
        expectTextInside(tester, width);
        await render(
          tester,
          find.byType(NushiApp),
          'deshi_rows_${width.toInt()}_${b.name}',
        );
        await closeView(tester, d);
      }, variant: onMac);
    }

    renderTest('the rows on the phone (${b.name})', (tester) async {
      final fake = FakeDaemon([
        chat('c', 'deshi', 'The front page', folder: _bakery),
        chat('p', 'deshi', 'Price labels', folder: _bakery, age: 5),
      ])..chatItems['c'] = toolRows();
      final phone = await startPhone(tester, fake, brightness: b, still: true);
      await tester.tap(find.text('The front page'));
      await tester.pumpAndSettle();
      await render(tester, find.byType(PhoneApp), 'deshi_rows_phone_${b.name}');
      await endPhone(tester, phone);
    });
  }
}
