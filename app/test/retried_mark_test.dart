import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/phone/phone_app.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/transcript/copy_selection.dart';
import 'package:nushi/transcript/items.dart';
import 'package:nushi/transcript/retried_mark.dart';
import 'package:nushi/transcript/transcript_entries.dart';

import 'fake_daemon.dart';
import 'harness.dart';

/// A Freehand chat whose model requests were sent again, as the daemon
/// keeps it: what streamed of a cut response, the one mark for the
/// reply's retries, what streamed of the next try, the answer.
final _items = [
  Item(
    id: 'u1',
    kind: ItemKind.ITEM_KIND_USER_MESSAGE,
    text: 'When should the sourdough go in?',
  ),
  Item(
    id: 'item-2',
    kind: ItemKind.ITEM_KIND_AGENT_MESSAGE,
    text: 'The sourdough goes in once the oven',
  ),
  Item(
    id: 'item-3',
    kind: ItemKind.ITEM_KIND_NOTICE,
    status: 'retried',
    text: 'Retried 2 times',
  ),
  Item(
    id: 'item-4',
    kind: ItemKind.ITEM_KIND_AGENT_MESSAGE,
    text: 'The sourdough goes in once the oven reaches 250 °C. Bake',
  ),
  Item(
    id: 'item-5',
    kind: ItemKind.ITEM_KIND_AGENT_MESSAGE,
    text:
        'The sourdough goes in once the oven reaches 250 °C. Bake it '
        'covered for 20 minutes, then uncovered for 25.',
  ),
  Item(
    id: 'u5',
    kind: ItemKind.ITEM_KIND_USER_MESSAGE,
    text: 'How long is left on the proofing timer?',
  ),
  Item(
    id: 'c6',
    kind: ItemKind.ITEM_KIND_TOOL_CALL,
    toolKind: 'execute',
    title: 'cat timers/proof.txt',
    status: 'completed',
    text: '```\n40 min\n```',
  ),
  Item(
    id: 'item-7',
    kind: ItemKind.ITEM_KIND_AGENT_MESSAGE,
    text: 'The dough has',
  ),
  Item(
    id: 'item-8',
    kind: ItemKind.ITEM_KIND_NOTICE,
    status: 'retried',
    text: 'Retried',
  ),
  Item(
    id: 'item-9',
    kind: ItemKind.ITEM_KIND_AGENT_MESSAGE,
    text: 'The dough has 40 minutes of proofing left.',
  ),
];

/// The mark and the messages around it, in a selectable column.
Future<void> _column(WidgetTester tester, {Tokens tokens = Tokens.dark}) async {
  final d = await FakeDaemon([]).connect(tester);
  addTearDown(d.dispose);
  final chat = ChatState('c', '/Users/me/bakery')
    ..agent = 'freehand'
    ..loaded = true
    ..items.addAll(_items.sublist(1, 5));
  await tester.pumpWidget(
    themed(
      Padding(
        padding: const EdgeInsets.all(16),
        child: SelectionArea(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              for (final (i, it) in chat.items.indexed)
                Padding(
                  padding: EdgeInsets.only(
                    top: entryGap(chat.items, i, header: true, phone: false),
                  ),
                  child: ItemView(it, chat, d, live: false, still: false),
                ),
            ],
          ),
        ),
      ),
      tokens: tokens,
      banner: false,
    ),
  );
  await tester.pumpAndSettle();
}

final Chat _openChat = chat('c', 'freehand', 'Sourdough timing');

FakeDaemon _fake() => FakeDaemon([_openChat])
  ..answer = (input) => input is GetChatRequest
      ? GetChatResponse(chat: _openChat, items: _items)
      : null;

void main() {
  setUpAll(loadFonts);

  testWidgets('a retried notice is a small grey chip with its count', (
    tester,
  ) async {
    viewport(tester, const Size(720, 300));
    await _column(tester);
    final mark = find.byType(RetriedMark);
    expect(mark, findsOneWidget);
    final pill = tester.widget<NotePill>(
      find.descendant(of: mark, matching: find.byType(NotePill)),
    );
    expect(pill.label, 'Retried 2 times');
    expect(pill.tone, NoteTone.muted);
    expect(pill.small, isTrue);
    expect(pill.icon, Icons.replay);
    expect(find.byTooltip(RetriedMark.tip), findsOneWidget);
    // A chip at the start of the line, not a row across it.
    expect(tester.getSize(find.byType(NotePill)).height, NotePill.smallHeight);
    expect(tester.getSize(find.byType(NotePill)).width, lessThan(160));
  });

  testWidgets('a copied selection holds the messages and not the mark', (
    tester,
  ) async {
    viewport(tester, const Size(720, 300));
    await _column(tester);
    tester
        .state<SelectableRegionState>(find.byType(SelectableRegion))
        .selectAll(SelectionChangedCause.keyboard);
    await tester.pump();
    final root = tester.renderObject(find.byType(SelectableRegion));
    for (final form in CopyForm.values) {
      final copied = selectionText(root, form);
      expect(copied, contains('The sourdough goes in once the oven'));
      expect(copied, contains('uncovered for 25.'));
      expect(copied, isNot(contains('Retried')), reason: form.name);
    }
  }, variant: onMac);

  /// A mark whose agent sends its request again [left] from now.
  Future<void> waiting(
    WidgetTester tester,
    Duration left, {
    Tokens tokens = Tokens.dark,
  }) => tester.pumpWidget(
    themed(
      Padding(
        padding: const EdgeInsets.all(16),
        child: RetriedMark(
          'Overloaded, trying again',
          again: DateTime.now().add(left),
        ),
      ),
      tokens: tokens,
      banner: false,
    ),
  );

  testWidgets('while the agent waits, the mark counts down', (tester) async {
    await waiting(tester, const Duration(milliseconds: 7900));
    expect(find.text('Overloaded, trying again in 8 s'), findsOneWidget);
    expect(find.byTooltip(RetriedMark.waitTip), findsOneWidget);
    // Over: the words alone, and nothing ticks on.
    await waiting(tester, const Duration(seconds: -1));
    expect(find.text('Overloaded, trying again'), findsOneWidget);
    // Sent: the count, as ever.
    await tester.pumpWidget(themed(const RetriedMark('Retried')));
    expect(find.text('Retried'), findsOneWidget);
    expect(find.byTooltip(RetriedMark.tip), findsOneWidget);
  });

  testWidgets('a mark that knows why the try failed says so', (tester) async {
    await tester.pumpWidget(
      themed(const RetriedMark('Retried', why: 'Overloaded')),
    );
    expect(find.text('Retried'), findsOneWidget);
    expect(
      find.byTooltip('Overloaded. The agent sent its model request again.'),
      findsOneWidget,
    );
  });

  test('a notice says when its wait ends', () {
    expect(RetriedMark.againOf(Item()), isNull);
    expect(
      RetriedMark.againOf(Item(again: Int64(8000))),
      DateTime.fromMillisecondsSinceEpoch(8000),
    );
  });

  for (final (name, tokens) in [
    ('dark', Tokens.dark),
    ('light', Tokens.light),
  ]) {
    testWidgets('the mark while the agent waits, $name', (tester) async {
      viewport(tester, const Size(360, 56));
      await waiting(tester, const Duration(milliseconds: 7900), tokens: tokens);
      await checkView(
        tester,
        find.byType(Scaffold),
        'retried_mark_waiting_$name',
      );
      await tester.pumpWidget(const SizedBox()); // its timer ends
    });
  }

  for (final (name, tokens) in [
    ('dark', Tokens.dark),
    ('light', Tokens.light),
  ]) {
    testWidgets('the retried mark between messages, $name', (tester) async {
      viewport(tester, const Size(720, 320));
      await _column(tester, tokens: tokens);
      await checkView(tester, find.byType(Scaffold), 'retried_mark_$name');
    });
  }

  for (final brightness in renderThemes) {
    for (final width in [1700.0, 720.0]) {
      testWidgets('a Freehand chat with retried marks, ${width.toInt()} '
          'wide, ${brightness.name}', (tester) async {
        final d = await openApp(
          tester,
          _fake(),
          size: Size(width, 900),
          brightness: brightness,
        );
        expect(find.byType(RetriedMark), findsNWidgets(2));
        expect(find.text('Retried 2 times'), findsOneWidget);
        expect(find.text('Retried'), findsOneWidget);
        await render(
          tester,
          find.byType(NushiApp),
          'retried_mark_${width.toInt()}_${brightness.name}',
        );
        await closeView(tester, d);
      }, variant: onMac);
    }

    testWidgets('the phone draws the marks, ${brightness.name}', (
      tester,
    ) async {
      final phone = await startPhone(
        tester,
        _fake(),
        ratio: 3,
        brightness: brightness,
      );
      await tester.tap(find.text('Sourdough timing'));
      await tester.pumpAndSettle();
      expect(find.byType(RetriedMark), findsNWidgets(2));
      await render(
        tester,
        find.byType(PhoneApp),
        'retried_mark_phone_${brightness.name}',
      );
      await endPhone(tester, phone);
    });
  }
}
