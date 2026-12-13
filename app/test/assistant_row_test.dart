import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/actions/app_actions.dart';
import 'package:nushi/chats/status.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/sidebar/assistant_row.dart';

import 'assistant_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';

// The assistant's way in (ADR 0168): its sidebar row under New chat, the
// palette's and the View menu's "Assistant", each only while it's on.

const _today = AssistantPlace(AssistantPage.today);

/// The window on chat c, with the assistant on or not.
Future<Daemon> _open(WidgetTester tester, FakeDaemon fake) async {
  viewport(tester, const Size(1700, 900));
  final d = await fake.connect(tester);
  d.select('c');
  await tester.pumpWidget(NushiApp(daemon: d));
  await tester.pumpAndSettle();
  return d;
}

FakeDaemon _off() => FakeDaemon([chat('c', 'claude', 'Prune the roses')]);

/// The row's text, in the sidebar.
Finder get _row => find.descendant(
  of: find.byType(AssistantRow),
  matching: find.text('Assistant'),
);

/// The palette's and the menu bar's Assistant, as it is now.
AppAction _action(WidgetTester tester, Daemon d) => appActions(
  tester.element(find.byType(AssistantRow)),
  d,
).firstWhere((a) => a.act == Act.assistant);

/// Whether the menu bar's View menu has Assistant.
bool _inView(WidgetTester tester) =>
    viewItems(tester).any((i) => i.label == 'Assistant');

void main() {
  setUpAll(loadFonts);

  testWidgets('off: no row, and no Assistant in the palette', (tester) async {
    final d = await _open(tester, _off());
    expect(_row, findsNothing);
    expect(_action(tester, d).enabled, isFalse);
    expect(_inView(tester), isFalse);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('turned on, the row and the palette’s Assistant come; off, '
      'they go', (tester) async {
    final fake = _off();
    final d = await _open(tester, fake);
    fake
      ..assistantOn()
      ..sendAssistant();
    await tester.pumpAndSettle();
    expect(_row, findsOne);
    expect(_action(tester, d).enabled, isTrue);
    expect(_inView(tester), isTrue);
    fake
      ..assistantOff()
      ..sendAssistant();
    await tester.pumpAndSettle();
    expect(_row, findsNothing);
    expect(_action(tester, d).enabled, isFalse);
    expect(_inView(tester), isFalse);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('its chat’s record coming after Turn off brings nothing '
      'back', (tester) async {
    final fake = withAssistant(_off());
    final d = await _open(tester, fake);
    expect(_row, findsOne);
    fake
      ..assistantOff()
      ..sendAssistant();
    await tester.pumpAndSettle();
    // A run ending after Turn off saves the chat's record, which the
    // daemon still sends.
    fake.send(
      EventsResponse(
        chatId: assistantChatId,
        chat: fake.chats.firstWhere((c) => c.id == assistantChatId),
      ),
    );
    await tester.pumpAndSettle();
    expect(d.assistantChat, isNull);
    expect(_row, findsNothing);
    expect(_action(tester, d).enabled, isFalse);
    expect(_inView(tester), isFalse);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a press opens its place on Today, the row filled while it '
      'shows', (tester) async {
    final d = await _open(tester, withAssistant(_off()));
    Tap tap() => tester.widget<Tap>(
      find.descendant(
        of: find.byType(AssistantRow),
        matching: find.byType(Tap),
      ),
    );
    expect(tap().selected, isFalse);
    await tester.tap(_row);
    await tester.pumpAndSettle();
    expect(d.place, _today);
    expect(tap().selected, isTrue);
    // Settings over it: no longer the view in sight.
    d.openSettings();
    await tester.pumpAndSettle();
    expect(tap().selected, isFalse);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('the palette’s Assistant opens its place on Today', (
    tester,
  ) async {
    final d = await _open(tester, withAssistant(_off()));
    final a = _action(tester, d);
    expect(a.title, 'Assistant');
    expect(a.act.menu, ActMenu.view);
    expect(a.shortcut, isNull);
    await a.run();
    await tester.pumpAndSettle();
    expect(d.place, _today);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('its dot while a turn runs, none while idle', (tester) async {
    final d = await _open(tester, withAssistant(_off()));
    final dot = find.descendant(
      of: find.byType(AssistantRow),
      matching: find.byType(ChatDot),
    );
    expect(dot, findsNothing);
    var seq = 1000;
    void status(ChatStatus s) => d
        .chatOf(assistantChatId)!
        .apply(
          EventsResponse(seq: Int64(seq++), chatId: assistantChatId, status: s),
        );
    status(ChatStatus(busy: true));
    await tester.pump();
    expect(dot, findsOne);
    status(ChatStatus());
    await tester.pump();
    expect(dot, findsNothing);
    await closeView(tester, d);
  }, variant: onMac);
}
