import 'package:flutter/gestures.dart' show PointerDeviceKind;
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/assistant/today_column.dart';
import 'package:nushi/chats/chat_area.dart';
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

// Today's column's width: it opens at 380, its left edge drags it between
// 320 and 560 (and never past where the transcript keeps 484), the width
// is kept in paneWidths under `today`, a double click puts it back, and it
// shows only from 864 of room at that width, tucking away for a pane.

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

  testWidgets('it opens at 380, drags between 320 and 560, and keeps it', (
    tester,
  ) async {
    final d = await _open(tester);
    expect(_width(tester), todayColumn.initial);
    final room = _room(tester);
    // Wider: the transcript gives the room, the column's left edge moves.
    await _drag(tester, -100);
    expect(_width(tester), 480);
    expect(paneWidths.value[todayColumn.name], 480);
    expect(tester.getRect(find.byType(ChatView)).width, closeTo(room - 480, 1));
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
    // A double click on its edge puts it back at 380.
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

  testWidgets('it shows from 864 of room at 380, and from 804 at 320', (
    tester,
  ) async {
    var d = await _open(tester);
    // The window's own margins and the sidebar, around the area.
    final around = 1700 - _room(tester);
    const at380 = 380 + ChatView.leastBesideDetails; // 864
    await closeView(tester, d);
    d = await _open(tester, width: at380 + around);
    expect(_room(tester), at380);
    expect(_width(tester), 380);
    await closeView(tester, d);
    d = await _open(tester, width: at380 + around - 1);
    expect(find.byType(TodayColumn), findsNothing);
    expect(find.byType(ChatView), findsOne);
    await closeView(tester, d);
    // Narrowed to 320, it shows in less room.
    paneWidths.value = {todayColumn.name: 320};
    d = await _open(tester, width: at380 + around - 1);
    expect(_width(tester), 320);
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
