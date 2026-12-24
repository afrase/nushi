// An agent that goes back within its session (deshi, Agent.rewinds_in_place):
// Rewind to here on its own steps, the line of a rewind with its Undo, the
// line of a compaction, and Compact without the model after a failure.
import 'package:fixnum/fixnum.dart';
import 'package:flutter/gestures.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/chats/rewind.dart';
import 'package:nushi/composer/attached_files.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/transcript/tool_calls.dart';

import 'fake_daemon.dart';
import 'harness.dart';

Item _you(String id, String text) => userSays(id, text)..rewindable = true;

Item _says(String id, String text) => agentSays(id, text)
  ..rewindable = true
  ..forkable = true;

Item _ran(String id, String command) => Item(
  id: id,
  kind: ItemKind.ITEM_KIND_TOOL_CALL,
  toolKind: 'execute',
  title: command,
  status: 'completed',
  text: 'ok',
  rewindable: true,
  forkable: true,
);

Item _notice(String id, String status, String text) => Item(
  id: id,
  kind: ItemKind.ITEM_KIND_NOTICE,
  status: status,
  text: text,
  rewindable: status == 'rewound',
);

/// Two turns about a bakery's price list.
final List<Item> _talk = [
  _you('u1', 'Add the seed rolls to the price list.'),
  _says('a1', 'I look at the list first.'),
  _ran('t1', 'cat prices.csv'),
  _ran('t2', 'echo "seed roll,1.40" >> prices.csv'),
  _says('a2', 'The seed rolls are in, at 1.40.'),
  _you('u2', 'Now sort it by price.'),
  _ran('t3', 'sort -t, -k2 -n -o prices.csv prices.csv'),
  _says('a3', 'The list is sorted, the cheapest first.'),
];

final Item _rewound = _notice(
  'w1',
  'rewound',
  'Rewound. Files are not changed back',
);

/// The line after a rewind to a step.
final Item _rewoundToStep = _rewound.deepCopy()..unfinished = true;

final _tooLong = Item(
  id: 'n1',
  kind: ItemKind.ITEM_KIND_NOTICE,
  status: 'turn_failed',
  text:
      'The turn failed: the server refused the request. '
      'The chat may be too long for the model.',
  tooLong: true,
);

final _summary = Item(
  id: 's1',
  kind: ItemKind.ITEM_KIND_NOTICE,
  status: 'summary',
  title: 'Compacted here',
  text: 'The price list has the seed rolls at 1.40 and is sorted by price.',
);

/// The window on a deshi chat with [items].
Future<(FakeDaemon, Daemon)> _window(
  WidgetTester tester,
  List<Item> items, {
  Size size = const Size(1700, 900),
  Brightness brightness = Brightness.dark,
  bool busy = false,
  QueuedMessage? back,
}) async {
  final status = ChatStatus(canRewind: true, canFork: true, busy: busy);
  final c = chat('c', 'deshi', 'The price list', status: status);
  final fake = FakeDaemon([c])
    ..answer = (input) => switch (input) {
      GetChatRequest() => GetChatResponse(
        chat: c,
        items: items,
        status: status,
        commands: [Command(name: 'compact')],
        usage: Usage(contextUsed: Int64(150000), contextSize: Int64(200000)),
      ),
      RewindChatRequest() => RewindChatResponse(message: back),
      ContinueTurnRequest() => ContinueTurnResponse(),
      CompactWithoutModelRequest() => CompactWithoutModelResponse(),
      _ => null,
    };
  final d = await openApp(tester, fake, size: size, brightness: brightness);
  return (fake, d);
}

ChatState _state(List<Item> items) => ChatState('c', '/Users/me/bakery')
  ..agent = 'deshi'
  ..canRewind = true
  ..items.addAll(items);

void main() {
  setUpAll(loadFonts);

  test('a step is offered once something came after it', () {
    final chat = _state(_talk);
    expect(
      [
        for (final it in _talk)
          if (canRewindTo(chat, it)) it.id,
      ],
      ['u1', 'a1', 't1', 't2', 'a2', 'u2', 't3'],
    );
    // A message is of one step with the calls after it: nothing to forget.
    final open = _state(_talk.sublist(0, 4));
    expect(canRewindTo(open, _talk[1]), isFalse);
  });

  test('a rewind can be undone until the chat goes on', () {
    final chat = _state([..._talk.sublist(0, 5), _rewound]);
    expect(canRewindTo(chat, _rewound), isTrue);
    chat.items.add(_notice('x', 'model_changed', 'Another model'));
    expect(canRewindTo(chat, _rewound), isTrue);
    chat.items.add(_you('u3', 'And the garden plan?'));
    expect(canRewindTo(chat, _rewound), isFalse);
  });

  testWidgets('a rewind to a message asks nothing, and its Undo takes the '
      'message out of the box again', (tester) async {
    final (fake, d) = await _window(tester, [
      ..._talk.sublist(0, 5),
      _rewound,
    ], back: QueuedMessage(text: 'Now sort it by price.'));
    final chat = d.chats['c']!;
    final context = tester.element(find.text(_rewound.text));
    await rewind(context, d, chat, _talk.first);
    await tester.pumpAndSettle();
    expect(find.text('Rewind to here?'), findsNothing);
    expect(chat.draft.text.text, 'Now sort it by price.');

    fake.answer = (input) =>
        input is RewindChatRequest ? RewindChatResponse() : null;
    await tester.tap(find.widgetWithText(Button, 'Undo'));
    await tester.pumpAndSettle();
    expect(fake.calls.whereType<RewindChatRequest>().map((r) => r.itemId), [
      'u1',
      'w1',
    ]);
    expect(chat.draft.isEmpty, isTrue);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Undo leaves what was written in the box since', (tester) async {
    final (_, d) = await _window(tester, [..._talk.sublist(0, 5), _rewound]);
    final chat = d.chats['c']!
      ..takeBack.value = QueuedMessage(text: 'Now sort it by price.');
    await tester.pump();
    chat.draft.text.text = 'Now sort it by name.';
    await tester.tap(find.widgetWithText(Button, 'Undo'));
    await tester.pumpAndSettle();
    expect(chat.draft.text.text, 'Now sort it by name.');
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Undo leaves a file attached since', (tester) async {
    final (_, d) = await _window(tester, [..._talk.sublist(0, 5), _rewound]);
    final chat = d.chats['c']!
      ..takeBack.value = QueuedMessage(text: 'Now sort it by price.');
    await tester.pump();
    chat.draft.files.value = [AttachedFile.at('/Users/me/bakery/notes.md')];
    await tester.pump();
    await tester.tap(find.widgetWithText(Button, 'Undo'));
    await tester.pumpAndSettle();
    expect(chat.draft.text.text, 'Now sort it by price.');
    expect(chat.draft.files.value, hasLength(1));
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Undo leaves words typed after the message was sent', (
    tester,
  ) async {
    final (fake, d) = await _window(tester, [
      ..._talk.sublist(0, 5),
      _rewound,
    ]);
    final chat = d.chats['c']!..takeBack.value = QueuedMessage(text: 'Go on');
    await tester.pump();
    await tester.tap(find.byType(EditableText).last);
    await pressEnter(tester);
    await tester.pumpAndSettle();
    expect(fake.calls.whereType<SendPromptRequest>().single.text, 'Go on');
    expect(chat.draft.isEmpty, isTrue);
    chat.draft.text.text = 'Go on';
    await tester.pump();
    await tester.tap(find.widgetWithText(Button, 'Undo'));
    await tester.pumpAndSettle();
    expect(chat.draft.text.text, 'Go on');
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('undoing a rewind to a step leaves the message of the one '
      'before', (tester) async {
    final (_, d) = await _window(tester, [
      ..._talk.sublist(0, 4),
      _rewoundToStep,
    ]);
    final chat = d.chats['c']!..takeBack.value = QueuedMessage(text: 'Go on');
    await tester.pump();
    final context = tester.element(find.text(_rewound.text));
    await rewind(context, d, chat, _talk[2]);
    await tester.tap(find.widgetWithText(Button, 'Undo'));
    await tester.pumpAndSettle();
    expect(chat.draft.text.text, 'Go on');
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Continue stands beside Undo after a rewind to a step', (
    tester,
  ) async {
    final (fake, d) = await _window(tester, [
      ..._talk.sublist(0, 4),
      _rewoundToStep,
    ]);
    expect(find.widgetWithText(Button, 'Undo'), findsOne);
    await tester.tap(find.widgetWithText(Button, 'Continue'));
    await tester.pumpAndSettle();
    expect(fake.calls.whereType<ContinueTurnRequest>().single.chatId, 'c');
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('after a rewind to a message there is only Undo', (tester) async {
    final (_, d) = await _window(tester, [..._talk.sublist(0, 5), _rewound]);
    expect(find.widgetWithText(Button, 'Undo'), findsOne);
    expect(find.widgetWithText(Button, 'Continue'), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a tool call has Rewind to here and Fork from here in its '
      'context menu', (tester) async {
    final (fake, d) = await _window(tester, _talk);
    final row = find.byWidgetPredicate(
      (w) => w is ToolCallView && w.item.id == 't3',
    );
    await tester.tap(row, buttons: kSecondaryButton);
    await tester.pumpAndSettle();
    expect(find.text('Fork from here'), findsOne);
    await tester.tap(find.text('Rewind to here'));
    await tester.pumpAndSettle();
    expect(fake.calls.whereType<RewindChatRequest>().single.itemId, 't3');
    expect(d.chats['c']!.draft.isEmpty, isTrue);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('after a failure that may be the length, Compact without the '
      'model stands beside Continue', (tester) async {
    final (fake, d) = await _window(tester, [..._talk, _tooLong]);
    expect(find.widgetWithText(Button, 'Continue'), findsOne);
    await tester.tap(find.widgetWithText(Button, 'Compact without the model'));
    await tester.pumpAndSettle();
    expect(
      fake.calls.whereType<CompactWithoutModelRequest>().single.chatId,
      'c',
    );
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a compaction is a line that opens its summary', (tester) async {
    final (_, d) = await _window(tester, [..._talk, _summary]);
    expect(find.text(_summary.text), findsNothing);
    await tester.tap(find.text('Compacted here'));
    await tester.pumpAndSettle();
    expect(find.text(_summary.text), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  final looks = <String, (List<Item>, Future<void> Function(WidgetTester))>{
    'rewound': ([..._talk.sublist(0, 5), _rewound], (_) async {}),
    'rewound_step': ([..._talk.sublist(0, 4), _rewoundToStep], (_) async {}),
    'step_menu': (
      _talk,
      (tester) async {
        await tester.tap(
          find.byWidgetPredicate((w) => w is ToolCallView && w.item.id == 't3'),
          buttons: kSecondaryButton,
        );
        await tester.pumpAndSettle();
      },
    ),
    'step_actions': (
      _talk,
      (tester) async {
        final mouse = await addMouse(tester);
        await mouse.moveTo(
          tester.getCenter(find.text('The seed rolls are in, at 1.40.')),
        );
        await tester.pumpAndSettle();
      },
    ),
    'too_long': ([..._talk, _tooLong], (_) async {}),
    'compacting': (
      [..._talk, _notice('c1', 'compacting', 'Summing up the chat')],
      (_) async {},
    ),
    'compacted': (
      [..._talk, _summary],
      (tester) async {
        await tester.tap(find.text('Compacted here'));
        await tester.pumpAndSettle();
      },
    ),
  };
  for (final MapEntry(key: name, value: (items, act)) in looks.entries) {
    for (final width in [1700.0, 720.0]) {
      for (final b in renderThemes) {
        renderTest('render: $name, ${width.toInt()} wide, ${b.name}', (
          tester,
        ) async {
          showDetails.value = true;
          final busy = name == 'compacting';
          final (_, d) = await _window(
            tester,
            items,
            size: Size(width, 900),
            brightness: b,
          );
          if (busy) await tester.pump(const Duration(milliseconds: 300));
          await act(tester);
          await render(
            tester,
            find.byType(NushiApp),
            'deshi_${name}_${width.toInt()}_${b.name}',
          );
          await closeView(tester, d);
        }, variant: onMac);
      }
    }
  }
}
