import 'package:flutter/gestures.dart' show PointerDeviceKind;
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/assistant/today_column.dart';
import 'package:nushi/chats/chat_area.dart';
import 'package:nushi/chats/chat_panes.dart';
import 'package:nushi/chats/chat_view.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/files/files_open.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/main.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/window/resizable.dart';

import 'assistant_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';
import 'window_fixture.dart' show doubleClickAt;

// Only the assistant's Today column is resizable. Its preferred width
// survives a narrower window or another pane taking some of its room.

const _today = AssistantPlace(AssistantPage.today);

/// The window [width] wide on Today.
Future<Daemon> _open(WidgetTester tester, {double width = 1700}) async {
  viewport(tester, Size(width, 900));
  final d = await withAssistant(
    FakeDaemon([chat('c', 'claude', 'Prune the roses')]),
  ).connect(tester);
  d
    ..select('c')
    ..go(_today);
  await tester.pumpWidget(NushiApp(daemon: d));
  await tester.pumpAndSettle();
  return d;
}

final Finder _edge = find.byWidgetPredicate(
  (w) => w is Resizable && w.name == todayColumn.name,
);

/// The column's width as drawn.
double _width(WidgetTester tester) =>
    tester.getRect(find.byType(TodayColumn)).width;

/// The middle of the column's left edge.
Offset _edgeAt(WidgetTester tester) {
  final r = tester.getRect(_edge);
  return Offset(r.left + Resizable.edgeWidth / 2, r.center.dy);
}

/// Drags the column's edge [dx] to the right (a negative one widens it),
/// with a mouse: past the drag's slop first, then by [dx] from where the
/// edge is then.
Future<void> _drag(WidgetTester tester, double dx) async {
  final from = _width(tester);
  final slop = dx < 0 ? -10.0 : 10.0;
  final g = await tester.startGesture(
    _edgeAt(tester),
    kind: PointerDeviceKind.mouse,
  );
  await g.moveBy(Offset(slop, 0));
  await tester.pump();
  final started = _width(tester);
  await g.moveBy(Offset(dx + started - from, 0));
  await tester.pump();
  await g.up();
  await tester.pumpAndSettle();
}

/// The assistant's chat area's width.
double _room(WidgetTester tester) =>
    tester.getRect(find.byType(ChatArea)).width;

void main() {
  setUpAll(loadFonts);

  testWidgets('it opens at 480, drags between 320 and 560, and keeps it', (
    tester,
  ) async {
    final d = await _open(tester);
    expect(_width(tester), 480);
    final room = _room(tester);
    // Wider: the transcript gives the room, the column's left edge moves.
    await _drag(tester, -40);
    expect(_width(tester), 520);
    expect(paneWidths.value[todayColumn.name], 520);
    expect(tester.getRect(find.byType(ChatView)).width, closeTo(room - 520, 1));
    // Never past its most, nor under its least.
    await _drag(tester, -400);
    expect(_width(tester), todayColumn.cap);
    await _drag(tester, 600);
    expect(_width(tester), todayColumn.min);
    expect(paneWidths.value[todayColumn.name], todayColumn.min);
    // Another page and back: the width it was given.
    await _drag(tester, -90);
    d.go(const AssistantPlace(AssistantPage.schedules));
    await tester.pumpAndSettle();
    expect(find.byType(TodayColumn), findsNothing);
    d.go(_today);
    await tester.pumpAndSettle();
    expect(_width(tester), 410);
    // A double click on its edge puts it back at 480.
    await doubleClickAt(tester, _edgeAt(tester));
    expect(_width(tester), todayColumn.initial);
    expect(paneWidths.value.containsKey(todayColumn.name), isFalse);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('dragged wide, it stops where the transcript keeps 484', (
    tester,
  ) async {
    final d = await _open(tester, width: 1300);
    final room = _room(tester);
    expect(room - ChatView.leastBesideDetails, lessThan(todayColumn.cap));
    await _drag(tester, -400);
    expect(_width(tester), (room - ChatView.leastBesideDetails).floor());
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('it narrows to 320 before hiding, then recovers its width', (
    tester,
  ) async {
    final d = await _open(tester);
    final around = 1700 - _room(tester); // sidebar and window margins
    Future<void> resize(double room) async {
      tester.view.physicalSize = Size(around + room, 900);
      await tester.pumpAndSettle();
      expect(_room(tester), room);
    }

    for (final room in [964.0, 864.0, 804.0]) {
      await resize(room);
      expect(_width(tester), room - ChatView.leastBesideDetails);
      expect(tester.getSize(find.byType(ChatView)).width, 484);
      expect(paneWidths.value.containsKey(todayColumn.name), isFalse);
    }
    await resize(803);
    expect(find.byType(TodayColumn), findsNothing);
    expect(tester.getSize(find.byType(ChatView)).width, 803);
    await resize(1100);
    expect(_width(tester), 480);

    await _drag(tester, -40);
    await resize(884);
    expect(_width(tester), 400);
    expect(paneWidths.value[todayColumn.name], 520);
    await resize(1100);
    expect(_width(tester), 520);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('it yields space as Files is dragged and takes it back', (
    tester,
  ) async {
    final name = ChatPanes.files.name;
    paneWidths.value = {name: 560};
    final d = await _open(tester);
    toggleFiles(d.assistantChat!);
    await tester.pumpAndSettle();
    expect(_width(tester), 480);
    final files = find.byWidgetPredicate(
      (w) => w is Resizable && w.name == name,
    );
    final drag = await tester.startGesture(
      tester.getTopLeft(files) + const Offset(2, 100),
    );
    await drag.moveBy(const Offset(-20, 0)); // past the slop
    await tester.pump();
    await drag.moveBy(const Offset(-100, 0));
    await tester.pump();
    // Even during the drag the transcript keeps 360 points beside Files.
    expect(
      tester.getSize(find.byType(ChatView)).width,
      ChatView.leastBesideWide,
    );
    expect(
      _width(tester),
      _room(tester) - tester.getSize(files).width - ChatView.leastBesideWide,
    );
    await drag.moveBy(const Offset(120, 0));
    await tester.pump();
    expect(_width(tester), 480);
    await drag.up();
    await tester.pumpAndSettle();
    expect(paneWidths.value.containsKey(todayColumn.name), isFalse);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a pane that needs its room tucks it away, and it comes back', (
    tester,
  ) async {
    final d = await _open(tester);
    await tester.tap(find.byTooltip('Assistant menu'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Open home in Files'));
    await tester.pumpAndSettle();
    expect(find.byType(TodayColumn).hitTestable(), findsNothing);
    // The transcript keeps the room the column had.
    expect(
      tester.getRect(find.byType(ChatView)).width,
      greaterThanOrEqualTo(ChatView.leastBesideWide),
    );
    toggleFiles(d.assistantChat!);
    await tester.pumpAndSettle();
    expect(_width(tester), todayColumn.initial);
    await closeView(tester, d);
  }, variant: onMac);
}
