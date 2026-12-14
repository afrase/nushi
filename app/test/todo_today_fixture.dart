import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/assistant/today_column.dart';
import 'package:nushi/assistant/todo_today_card.dart';
import 'package:nushi/chats/panel_widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/main.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'todo_fixture_app.dart' show todoFake;

export 'todo_fixture_app.dart' show todoFake;

// The window on the assistant's Today, its column's To do today card on
// the list in every state (todo_fixture.dart), for its tests and renders.

/// The window at [size] on Today.
Future<Daemon> openToday(
  WidgetTester tester, {
  FakeDaemon? fake,
  Size size = const Size(1700, 1000),
  Brightness? brightness,
  bool settle = true,
}) async {
  viewport(tester, size, brightness: brightness);
  final d = await (fake ?? todoFake()).connect(tester);
  d
    ..bundled = '7-2000'
    ..select('c')
    ..go(const AssistantPlace(AssistantPage.today));
  await tester.pumpWidget(NushiApp(daemon: d));
  if (settle) await tester.pumpAndSettle();
  return d;
}

/// The To do today card.
Finder get todayCard => find.descendant(
  of: find.byType(TodayColumn),
  matching: find.byWidgetPredicate(
    (w) => w is PanelWidget && w.title == todoTodayTitle,
  ),
);

/// [f] in the To do today card.
Finder inTodayCard(Finder f) => find.descendant(of: todayCard, matching: f);
