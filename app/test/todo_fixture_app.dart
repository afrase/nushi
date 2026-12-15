import 'package:flutter/gestures.dart' show PointerDeviceKind;
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/assistant/todo_page.dart';
import 'package:nushi/assistant/todo_row.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/main.dart';

import 'assistant_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';
import 'todo_fixture.dart';

// The window on the assistant's To do page, for its tests and renders.

/// The To do page's place.
const todoPlace = AssistantPlace(AssistantPage.todo);

/// Chat c and the assistant on, its list in every state ([withTodo]).
FakeDaemon todoFake() => withTodo(
  withAssistant(FakeDaemon([chat('c', 'claude', 'Prune the roses')])),
);

/// The window at [size] on the To do page.
Future<Daemon> openTodo(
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
    ..go(todoPlace);
  await tester.pumpWidget(NushiApp(daemon: d));
  if (settle) await tester.pumpAndSettle();
  return d;
}

/// The row whose text is [text] (shown twice while it's edited).
Finder todoRow(String text) => find
    .ancestor(of: find.text(text), matching: find.byType(TodoRowView))
    .first;

/// [f] in the row whose text is [text].
Finder inTodoRow(String text, Finder f) =>
    find.descendant(of: todoRow(text), matching: f);

/// [f] on the To do page.
Finder onTodoPage(Finder f) =>
    find.descendant(of: find.byType(TodoPage), matching: f);

/// The tick box of the row whose text is [text].
Finder todoTick(String text) => inTodoRow(
  text,
  find.byWidgetPredicate(
    (w) =>
        w is Tap &&
        (w.tooltip.startsWith('Done') || w.tooltip.startsWith('Not done')),
  ),
);

/// Opens the focus chat of the row whose text is [text], as the user
/// does: Open under the pointer. Settles after, unless not [settle].
Future<void> todoChatAbout(
  WidgetTester tester,
  String text, {
  bool settle = true,
}) async {
  final mouse = await tester.createGesture(kind: PointerDeviceKind.mouse);
  await mouse.addPointer(location: tester.getCenter(todoRow(text)));
  await tester.pump();
  await tester.tap(inTodoRow(text, find.widgetWithText(Button, 'Open')));
  await mouse.removePointer();
  if (settle) await tester.pumpAndSettle();
}
