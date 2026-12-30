import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/settled.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/phone/groups.dart';
import 'package:nushi/phone/keyboard.dart';
import 'package:nushi/phone/new_chat_screen.dart';
import 'package:nushi/phone/phone.dart';
import 'package:nushi/phone/start_bar.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'inbox_fixture.dart';

// The phone's New chat screen for its tests and renders, on invented chats.

/// [inboxChats], and one newer than them all: Claude's, in [shed].
List<Chat> usualChats() => [
  touched(
    chat('newest', 'claude', 'Repair the shed door', folder: shed, age: 10),
    const Duration(minutes: 3),
  ),
  ...inboxChats(),
];

/// [usualChats] and older ones in more folders than show at first, each
/// `/Users/me/plots/<name>`.
List<Chat> manyFolders() => [
  ...usualChats(),
  for (final (i, name) in const [
    'allotment',
    'beehives',
    'compost',
    'dahlias',
    'greenhouse-heating-and-ventilation',
  ].indexed)
    touched(
      chat(
        'plot$i',
        'codex',
        'Plan the $name',
        folder: '/Users/me/plots/$name',
        age: 2000 + i,
      ),
      Duration(days: 3 + i),
    ),
];

/// Two things a folder runs, the second's command longer than a screen.
final folderRuns = [
  FolderRun(
    file: '$shed/.mcp.json',
    what: 'MCP server garden',
    command: 'garden-mcp --plots',
  ),
  FolderRun(
    file: '$shed/.claude/settings.json',
    what: 'Hook on SessionStart',
    command: [for (var i = 1; i <= 40; i++) 'echo row $i'].join('\n'),
  ),
];

/// The phone on [fake] at its New chat screen.
Future<Phone> openNewChat(
  WidgetTester tester,
  FakeDaemon fake, {
  Size size = const Size(390, 844),
  EdgeInsets insets = EdgeInsets.zero,
  double scale = 1,
  Brightness brightness = Brightness.dark,
  bool still = true,
}) async {
  tester.platformDispatcher.textScaleFactorTestValue = scale;
  addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
  final phone = await startPhone(
    tester,
    fake,
    size: size,
    insets: insets,
    brightness: brightness,
    still: still,
  );
  await tester.pumpAndSettle();
  await tester.tap(find.bySemanticsLabel('New chat'));
  await tester.pumpAndSettle();
  // The agents it hears of as it opens may change what it starts.
  await tester.pump(Settled.wait);
  return phone;
}

/// The keyboard up over [part] of the screen, or away for 0.
Future<void> keyboardUp(WidgetTester tester, Phone phone, double part) async {
  final height = tester.view.physicalSize.height / tester.view.devicePixelRatio;
  phone.platform.keyboard.value = part == 0
      ? 0
      : keyboardInset(
          appBottom: height,
          viewportTop: 0,
          viewportHeight: height * (1 - part),
        );
  await tester.pumpAndSettle();
}

/// The labels picked: the agent's, then the folder's, if it's a row.
List<String> pickedRows(WidgetTester tester) => [
  for (final c in tester.widgetList<PhoneChoice>(find.byType(PhoneChoice)))
    if (c.picked) c.label,
];

/// The row [label], or the one of that name in [parent].
Finder choice(String label, [String? parent]) => find.byWidgetPredicate(
  (w) =>
      w is PhoneChoice &&
      w.label == label &&
      (parent == null || w.detail == parent),
);

/// A test's programmatic scroll, unlike a finger's, moves the rows under
/// a stationary pointer. Wait for the same guard as a layout change.
Future<void> scrollToRow(WidgetTester tester, Finder row) async {
  await tester.ensureVisible(row);
  await tester.pumpAndSettle();
  await tester.pump(Settled.wait);
}

Future<void> revealFolders(WidgetTester tester) async {
  final more = find.text('3 more folders');
  await scrollToRow(tester, more);
  await tester.tap(more);
  await tester.pumpAndSettle();
}

/// Taps the row [label] (in [parent]), scrolled to if it must be.
Future<void> pickRow(
  WidgetTester tester,
  String label, [
  String? parent,
]) async {
  await scrollToRow(tester, choice(label, parent));
  await tester.tap(choice(label, parent));
  await tester.pumpAndSettle();
}

/// What the bar at the bottom says it would start.
String barSays(WidgetTester tester) => tester
    .widgetList<Text>(
      find.descendant(of: find.byType(StartBar), matching: find.byType(Text)),
    )
    .first
    .data!;

/// The New chat screen shows.
Finder get newChatShown => find.byType(NewChatScreen);
