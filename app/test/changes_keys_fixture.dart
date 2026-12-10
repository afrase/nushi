import 'package:flutter/gestures.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/changes/diff_box.dart';
import 'package:nushi/changes/file_tree.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/settings/settings.dart';

import 'fake_daemon.dart';
import 'harness.dart';

// The app on a chat's Changes tab, for the tests of its keys: where they
// are, the file shown and picked, how far the diff is scrolled.

/// A changed file of [lines] lines a side, every line changed.
FileChange changedFile(String path, {int lines = 120}) => FileChange(
  path: path,
  oldText: [for (var i = 1; i <= lines; i++) 'water bed $i at dawn'].join('\n'),
  newText: [for (var i = 1; i <= lines; i++) 'water bed $i at dusk'].join('\n'),
  added: lines,
  removed: lines,
);

/// The tree's files in the order shown, folders first; the daemon sends
/// them sorted by path, as a flat list shows them.
const treePaths = [
  'garden/beds/raised.go',
  'garden/beds/sunken.go',
  'garden/timer.go',
  'README.md',
];

/// The app on chat c's Changes tab in [scope], its files [files] (else
/// [treePaths]'s), the details hidden.
Future<(Daemon, FakeDaemon)> changesApp(
  WidgetTester tester, {
  String scope = 'uncommitted',
  List<FileChange>? files,
  Size size = const Size(1700, 900),
  Brightness? brightness,
}) async {
  showDetails.value = false;
  final fake = FakeDaemon([chat('c', 'claude', 'Water the beds')])
    ..answer = (input) => switch (input) {
      GetFolderStatusRequest() => GetFolderStatusResponse(
        git: true,
        branch: 'dusk',
        defaultBase: 'main',
      ),
      GetDiffRequest() => GetDiffResponse(
        files:
            files ??
            [
              for (final p in [...treePaths]..sort()) changedFile(p),
            ],
      ),
      StageFilesRequest() => StageFilesResponse(),
      _ => null,
    };
  final d = await openApp(tester, fake, size: size, brightness: brightness);
  d.chats['c']!
    ..scope = scope
    ..tab.value = ChatTab.changes;
  addTearDown(() => d.chats['c']?.scope = null);
  await tester.pumpAndSettle();
  return (d, fake);
}

/// What has the keys.
FocusNode? get keysAt => FocusManager.instance.primaryFocus;

/// Whether the file list has the keys.
bool get listHasKeys => keysAt?.debugLabel == 'changed files';

/// Whether the diff's own stop has them.
bool get diffHasKeys => keysAt?.debugLabel == 'diff';

/// The file the diff shows.
String shownFile(WidgetTester tester) =>
    tester.widget<DiffBox>(find.byType(DiffBox)).change.path;

/// The list's picked row's name.
String pickedRow(WidgetTester tester) {
  final row = find.descendant(
    of: find.byType(FileList),
    matching: find.byWidgetPredicate((w) => w is Tap && w.selected),
  );
  final text = tester.widget<RichText>(
    find.descendant(of: row, matching: find.byType(RichText)).last,
  );
  return text.text.toPlainText().split(' ').first;
}

/// The picked row's fill.
Color? pickedFill(WidgetTester tester) => tester
    .widget<Tap>(
      find.descendant(
        of: find.byType(FileList),
        matching: find.byWidgetPredicate((w) => w is Tap && w.selected),
      ),
    )
    .fill;

/// How far the diff is scrolled: its view's that leads.
double diffScrolled(WidgetTester tester) => tester
    .stateList<ScrollableState>(
      find.descendant(
        of: find.byType(DiffBox),
        matching: find.byType(Scrollable),
      ),
    )
    .map((s) => s.position.pixels)
    .reduce((a, b) => a > b ? a : b);

/// Whether the diff's block wears the focus ring.
bool diffRinged(WidgetTester tester) => tester
    .widgetList<Container>(
      find.ancestor(of: find.byType(DiffBox), matching: find.byType(Container)),
    )
    .map((c) => c.foregroundDecoration)
    .whereType<BoxDecoration>()
    .any((b) => (b.border! as Border).top.color != Colors.transparent);

/// [key] pressed, with Shift if [shift], then settled.
Future<void> pressKey(
  WidgetTester tester,
  LogicalKeyboardKey key, {
  bool shift = false,
}) => press(tester, key, shift: shift);

/// A mouse click at [at].
Future<void> clickAt(WidgetTester tester, Offset at) async {
  final mouse = await tester.createGesture(kind: PointerDeviceKind.mouse);
  await mouse.addPointer(location: at);
  await mouse.down(at);
  await mouse.up();
  await mouse.removePointer();
  await tester.pumpAndSettle();
}

/// A point in the diff's new side, on its code.
Offset inDiffCode(WidgetTester tester) {
  final box = tester.getRect(find.byType(DiffBox));
  return Offset(box.right - 120, box.top + 60);
}
