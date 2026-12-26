import 'package:fixnum/fixnum.dart';
import 'package:flutter/rendering.dart' show RenderParagraph;
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/composer/composer.dart'
    show assistantHint, assistantPhoneHint;
import 'package:nushi/daemon/daemon.dart' show assistantApi;
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/phone/chat_screen.dart';
import 'package:nushi/phone/chat_sheet.dart';
import 'package:nushi/phone/chats_screen.dart';
import 'package:nushi/phone/inbox_rows.dart' show NeedsRow;
import 'package:nushi/phone/phone_app.dart';
import 'package:nushi/phone/phone_title.dart';
import 'package:nushi/phone/ui.dart';
import 'package:nushi/sidebar/assistant_row.dart' show assistantIcon;
import 'package:nushi/transcript/scheduled_label.dart';
import 'package:nushi/transcript/transcript.dart' show Transcript;

import 'fake_daemon.dart';
import 'harness.dart';

// The assistant on the phone (ADR 0168): its chat first in the list
// while it's on and absent while it's off, titled "Assistant", its
// transcript as the Mac draws it, and a ⋯ with nothing that renames,
// forks, pins or archives it. Times are made in the machine's own zone,
// far from midnight, so the clocks read the same wherever the tests run.

/// The other chats (invented): one that waits on the user, one pinned,
/// one in a folder.
List<Chat> _chats() => [
  chat(
    'w',
    'codex',
    'Sort the seed catalogue',
    age: 3,
    status: ChatStatus(busy: true, waiting: true, started: msAgo(_minute)),
  ),
  chat('p', 'claude', 'Shed shelf measurements', age: 40)..pin = 1,
  chat(
    'g',
    'claude',
    'Water the ferns on a timer',
    age: 90,
    status: ChatStatus(canFork: true),
  ),
];

const _minute = Duration(minutes: 1);

/// The iPhones phone tests run on, and the narrowest the phone serves,
/// 375 points wide (an SE's), where the box's hint must still be whole.
const Map<String, ({Size size, EdgeInsets insets})> _screens = {
  ...iPhones,
  '375': (size: Size(375, 667), insets: EdgeInsets.only(top: 20)),
};

/// [fixtureNow]'s day at [hour]:[minute], as the daemon sends a time.
Int64 _today(int hour, int minute) => Int64(
  DateTime(
    fixtureNow.year,
    fixtureNow.month,
    fixtureNow.day,
    hour,
    minute,
  ).millisecondsSinceEpoch,
);

/// The assistant chat's morning (invented): a scheduled run that spoke,
/// a quiet one, and the user's thanks with its reply.
List<Item> _morning() => [
  Item(
    id: 's1',
    kind: ItemKind.ITEM_KIND_USER_MESSAGE,
    text: 'Look over the garden log and say what needs doing.',
    scheduled: 'Morning prep',
    sent: _today(8, 47),
  ),
  Item(
    id: 'm1',
    kind: ItemKind.ITEM_KIND_AGENT_MESSAGE,
    text:
        'Good morning. Three things today:\n\n'
        '- Water the ferns\n'
        '- Order the tomato seeds\n'
        '- Find the shed key\n\n'
        'The rain gauge read 4 mm overnight, so the beds can wait.',
    sent: _today(8, 48),
  ),
  Item(
    id: 'q1',
    kind: ItemKind.ITEM_KIND_USER_MESSAGE,
    text: 'Check the rain gauge log for anything odd.',
    scheduled: 'Rain check',
    quiet: true,
    sent: _today(9, 30),
  ),
  Item(
    id: 'q2',
    kind: ItemKind.ITEM_KIND_AGENT_MESSAGE,
    text: '<nushi-quiet/>',
    quiet: true,
    sent: _today(9, 30),
  ),
  Item(
    id: 'u1',
    kind: ItemKind.ITEM_KIND_USER_MESSAGE,
    text: 'Thanks',
    sent: _today(10, 5),
  ),
  Item(
    id: 'm2',
    kind: ItemKind.ITEM_KIND_AGENT_MESSAGE,
    text: 'Any time.',
    sent: _today(10, 5),
  ),
];

/// A daemon with [_chats], and the assistant on with [_morning] unless
/// [on] is false.
FakeDaemon _fake({bool on = true}) {
  final d = FakeDaemon(_chats());
  if (on) {
    d
      ..assistantOn()
      ..chatItems[assistantChatId] = _morning();
  }
  return d;
}

/// The rows' titles, top to bottom.
List<String> _rows(WidgetTester tester) => [
  for (final r in tester.widgetList(
    find.byWidgetPredicate((w) => w is ChatRow || w is NeedsRow),
  ))
    if (r case ChatRow(assistant: true))
      'Assistant'
    else if (r case ChatRow(:final chat) || NeedsRow(:final chat))
      chat.shownTitle,
];

/// The assistant's row in the list.
Finder _assistantRow() =>
    find.byWidgetPredicate((w) => w is ChatRow && w.assistant);

/// Opens the assistant's chat from its row.
Future<void> _open(WidgetTester tester) async {
  await tester.tap(_assistantRow());
  await tester.pumpAndSettle();
  expect(find.byType(ChatScreen), findsOne);
}

void main() {
  setUpAll(loadFonts);

  testWidgets('on, its chat is first, above Needs you and the rest', (
    tester,
  ) async {
    final phone = await startPhone(tester, _fake(), still: true);
    await tester.pumpAndSettle();
    expect(_rows(tester), [
      'Assistant',
      'Sort the seed catalogue',
      'Shed shelf measurements',
      'Water the ferns on a timer',
    ]);
    // Its icon in its agent's mark's place, as its Mac row has it, and
    // no heading that says its name again.
    expect(
      find.descendant(
        of: _assistantRow(),
        matching: find.byIcon(assistantIcon),
      ),
      findsOne,
    );
    expect(find.text('Assistant'), findsOne);
    expect(
      tester.getRect(_assistantRow()).bottom,
      lessThanOrEqualTo(tester.getRect(find.text('Needs you')).top),
    );
    await endPhone(tester, phone);
  });

  testWidgets('off, its chat is not in the list', (tester) async {
    // Never turned on, then on and turned off: the daemon lists it in
    // neither, and the phone shows no row of it.
    for (final turnedOff in [false, true]) {
      final fake = _fake(on: turnedOff);
      if (turnedOff) fake.assistantOff();
      final phone = await startPhone(tester, fake, still: true);
      await tester.pumpAndSettle();
      expect(_assistantRow(), findsNothing);
      expect(find.text('Assistant'), findsNothing);
      expect(_rows(tester), hasLength(3));
      await endPhone(tester, phone);
    }
  });

  testWidgets('turned off while the list shows, its row goes; on again, it '
      'comes back first', (tester) async {
    final fake = _fake();
    final phone = await startPhone(tester, fake, still: true);
    await tester.pumpAndSettle();
    expect(_assistantRow(), findsOne);

    fake
      ..assistantOff()
      ..sendAssistant();
    await tester.pumpAndSettle();
    expect(_assistantRow(), findsNothing);

    fake
      ..assistantOn()
      ..sendAssistant();
    await tester.pumpAndSettle();
    expect(_rows(tester).first, 'Assistant');
    await endPhone(tester, phone);
  });

  testWidgets('a daemon below the assistant has no row, whatever it lists', (
    tester,
  ) async {
    // An assistant chat in the list of a daemon that never said it's on.
    final fake = _fake()..api = assistantApi - 1;
    final phone = await startPhone(tester, fake, still: true);
    await tester.pumpAndSettle();
    expect(_assistantRow(), findsNothing);
    expect(fake.calls.whereType<GetAssistantRequest>(), isEmpty);
    await endPhone(tester, phone);
  });

  testWidgets('its own: the only row, not "No chats"', (tester) async {
    final fake = FakeDaemon([])
      ..assistantOn()
      ..chatItems[assistantChatId] = _morning();
    final phone = await startPhone(tester, fake, still: true);
    await tester.pumpAndSettle();
    expect(_rows(tester), ['Assistant']);
    expect(find.text('No chats'), findsNothing);
    await endPhone(tester, phone);
  });

  testWidgets('its chat: titled Assistant, with its scheduled label and '
      'nothing of a quiet run', (tester) async {
    final fake = _fake();
    fake.chats.firstWhere((c) => c.id == assistantChatId).title =
        'Look over the garden log';
    final phone = await startPhone(tester, fake, still: true);
    await tester.pumpAndSettle();
    await _open(tester);
    expect(
      find.descendant(
        of: find.byType(PhoneTitle),
        matching: find.text('Assistant'),
      ),
      findsOne,
    );
    expect(find.text('Look over the garden log'), findsNothing);
    expect(
      find.widgetWithText(ScheduledLabel, 'Morning prep, 08:47'),
      findsOne,
    );
    expect(find.text('Thursday 29 October'), findsOne);
    expect(find.textContaining('Check the rain gauge'), findsNothing);
    expect(find.textContaining('nushi-quiet'), findsNothing);
    await endPhone(tester, phone);
  });

  testWidgets("its box's hint is the phone's short one, whole on each "
      'iPhone and at 375 points', (tester) async {
    for (final name in _screens.keys) {
      final (:size, :insets) = _screens[name]!;
      final phone = await startPhone(
        tester,
        _fake(),
        size: size,
        insets: insets,
        still: true,
      );
      await tester.pumpAndSettle();
      await _open(tester);
      expect(find.text(assistantHint), findsNothing);
      final hint = tester.renderObject<RenderParagraph>(
        find.text(assistantPhoneHint),
      );
      expect(hint.didExceedMaxLines, isFalse, reason: name);
      await endPhone(tester, phone);
    }
  });

  testWidgets('its session gone, it keeps its box: its next message '
      'rolls it', (tester) async {
    final fake = _fake();
    fake.chats.firstWhere((c) => c.id == assistantChatId).status = ChatStatus(
      sessionGone: true,
    );
    final phone = await startPhone(tester, fake, still: true);
    await tester.pumpAndSettle();
    await _open(tester);
    expect(find.byType(ExpiredBar), findsNothing);
    expect(find.text('New chat here'), findsNothing);
    expect(find.text(assistantPhoneHint), findsOne);
    expect(
      tester.widget<Transcript>(find.byType(Transcript)).onReply,
      isNotNull,
    );
    await endPhone(tester, phone);
  });

  testWidgets('its ⋯ has no Rename, Fork, Pin or Archive; another chat '
      'keeps them', (tester) async {
    // Its agent could fork it: the phone still offers no Fork.
    final fake = _fake();
    fake.chats.firstWhere((c) => c.id == assistantChatId).status.canFork = true;
    final phone = await startPhone(
      tester,
      fake,
      size: const Size(390, 760),
      still: true,
    );
    await tester.pumpAndSettle();
    const mine = ['Rename…', 'Fork', 'Pin', 'Archive'];

    await _open(tester);
    await tester.tap(find.bySemanticsLabel('Chat'));
    await tester.pumpAndSettle();
    expect(find.byType(ChatSheet), findsOne);
    for (final label in mine) {
      expect(find.widgetWithText(PhoneButton, label), findsNothing);
    }
    expect(find.text('Agent'), findsOne);
    await tester.tapAt(const Offset(195, 40)); // above the sheet
    await tester.pumpAndSettle();
    expect(find.byType(ChatSheet), findsNothing);
    await tester.tap(find.bySemanticsLabel('Back'));
    await tester.pumpAndSettle();

    await tester.tap(find.text('Water the ferns on a timer'));
    await tester.pumpAndSettle();
    await tester.tap(find.bySemanticsLabel('Chat'));
    await tester.pumpAndSettle();
    for (final label in mine) {
      expect(find.widgetWithText(PhoneButton, label), findsOne);
    }
    await endPhone(tester, phone);
  });

  for (final name in _screens.keys) {
    for (final b in renderThemes) {
      renderTest('render, the list and its chat on $name, ${b.name}', (
        tester,
      ) async {
        final (:size, :insets) = _screens[name]!;
        final phone = await startPhone(
          tester,
          _fake(),
          size: size,
          insets: insets,
          ratio: 3,
          brightness: b,
          still: true,
        );
        await tester.pumpAndSettle();
        await render(
          tester,
          find.byType(PhoneApp),
          'assistant_phone_list_${name}_${b.name}',
        );
        await _open(tester);
        await render(
          tester,
          find.byType(PhoneApp),
          'assistant_phone_chat_${name}_${b.name}',
        );
        await endPhone(tester, phone);
      });
    }
  }
}
