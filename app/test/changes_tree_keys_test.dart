import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/changes/commit_box.dart';
import 'package:nushi/changes/file_tree.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/theme/theme.dart';

import 'changes_keys_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';

// The folder keys of the Changes tab's tree: ← folds (on a file, the folder
// holding it) and goes up, → opens and goes in, ⏎ folds or opens, Space
// ticks a folder's checkbox, ↑ ↓ pass folded rows by; the keys' row is
// never one a fold hid, by a key or a click.

/// The rows, as shown with every folder open:
///
///     bakery
///       breads
///         sourdough
///           levain.go
///           starter.go
///         rye.go
///       oven.go
///     garden
///       timer.go
///     README.md
const _paths = [
  'bakery/breads/sourdough/levain.go',
  'bakery/breads/sourdough/starter.go',
  'bakery/breads/rye.go',
  'bakery/oven.go',
  'garden/timer.go',
  'README.md',
];

/// The app on the tree's Changes, closed as the test ends.
Future<FakeDaemon> _app(
  WidgetTester tester, {
  Size size = const Size(1700, 900),
  Brightness? brightness,
}) async {
  final (d, fake) = await changesApp(
    tester,
    size: size,
    brightness: brightness,
    files: [
      for (final p in [..._paths]..sort()) changedFile(p, lines: 8),
    ],
  );
  addTearDown(() => closeView(tester, d));
  return fake;
}

/// The names of the rows the tree shows, in order.
List<String> _shown(WidgetTester tester) => [
  for (final p in tester.widgetList<RichText>(
    find.descendant(of: find.byType(FileList), matching: find.byType(RichText)),
  ))
    if (p.text.toPlainText().contains('+'))
      p.text.toPlainText().split(' ').first,
];

/// A row of the tree by its name.
Finder _row(String name) => find.descendant(
  of: find.byType(FileList),
  matching: find.textContaining(RegExp('^$name '), findRichText: true),
);

Future<void> _keys(WidgetTester tester, List<LogicalKeyboardKey> keys) async {
  for (final k in keys) {
    await pressKey(tester, k);
  }
}

const LogicalKeyboardKey _left = LogicalKeyboardKey.arrowLeft;
const LogicalKeyboardKey _right = LogicalKeyboardKey.arrowRight;
const LogicalKeyboardKey _up = LogicalKeyboardKey.arrowUp;
const LogicalKeyboardKey _down = LogicalKeyboardKey.arrowDown;

void main() {
  setUpAll(loadFonts);

  testWidgets('← on a file folds its folder and goes to its row, as '
      "clearly picked as a file's, the diff staying", (tester) async {
    await _app(tester);
    final t = NushiTheme.of(tester.element(find.byType(FileList))).t;
    expect(pickedRow(tester), 'levain.go');
    expect(shownFile(tester), _paths[0]);
    await _keys(tester, [_left]);
    expect(pickedRow(tester), 'sourdough');
    expect(pickedFill(tester), t.accentSoft);
    expect(_shown(tester), isNot(contains('levain.go')));
    expect(_shown(tester), contains('rye.go'));
    expect(shownFile(tester), _paths[0], reason: 'the diff stays');
    expect(listHasKeys, isTrue);
  }, variant: onMac);

  testWidgets('← in nested folders: a folded one goes up, an open one '
      'folds, the top does nothing; → walks back down', (tester) async {
    await _app(tester);
    await _keys(tester, [_left]); // sourdough folded, on it
    await _keys(tester, [_left]); // up to breads, still open
    expect(pickedRow(tester), 'breads');
    expect(_shown(tester), contains('rye.go'));
    await _keys(tester, [_left]); // breads folds
    expect(_shown(tester), isNot(contains('rye.go')));
    expect(pickedRow(tester), 'breads');
    await _keys(tester, [_left, _left]); // up to bakery, which folds
    expect(pickedRow(tester), 'bakery');
    expect(_shown(tester), ['bakery', 'garden', 'timer.go', 'README.md']);
    await _keys(tester, [_left]); // the top: nothing
    expect(pickedRow(tester), 'bakery');
    expect(_shown(tester), ['bakery', 'garden', 'timer.go', 'README.md']);
    // → opens and stays, then goes to the first row inside.
    await _keys(tester, [_right]);
    expect(pickedRow(tester), 'bakery');
    expect(_shown(tester), [
      'bakery',
      'breads',
      'oven.go',
      'garden',
      'timer.go',
      'README.md',
    ]);
    await _keys(tester, [_right]);
    expect(pickedRow(tester), 'breads');
    await _keys(tester, [_right]); // opens breads: sourdough still folded
    expect(pickedRow(tester), 'breads');
    expect(_shown(tester).take(4), ['bakery', 'breads', 'sourdough', 'rye.go']);
    await _keys(tester, [_right, _right]);
    expect(pickedRow(tester), 'sourdough');
    expect(_shown(tester), contains('levain.go'));
    expect(shownFile(tester), _paths[0], reason: 'no file picked yet');
    await _keys(tester, [_right]); // into it: its first file, shown
    expect(pickedRow(tester), 'levain.go');
    await _keys(tester, [_down]);
    expect(shownFile(tester), _paths[1]);
    await _keys(tester, [_right]); // a file: nothing
    expect(pickedRow(tester), 'starter.go');
    expect(shownFile(tester), _paths[1]);
  }, variant: onMac);

  testWidgets('← on a file at the top does nothing', (tester) async {
    await _app(tester);
    await _keys(tester, [LogicalKeyboardKey.end]);
    expect(pickedRow(tester), 'README.md');
    final rows = _shown(tester);
    await _keys(tester, [_left]);
    expect(pickedRow(tester), 'README.md');
    expect(shownFile(tester), 'README.md');
    expect(_shown(tester), rows);
    expect(listHasKeys, isTrue);
  }, variant: onMac);

  testWidgets('↑ ↓ pass a folded folder by, its rows hidden', (tester) async {
    await _app(tester);
    await _keys(tester, [_left, _left, _left]); // breads folded, on it
    expect(_shown(tester), [
      'bakery', 'breads', 'oven.go', 'garden', 'timer.go', 'README.md', //
    ]);
    for (final (key, row, shown) in [
      (_down, 'oven.go', 'bakery/oven.go'),
      (_up, 'breads', 'bakery/oven.go'),
      (_up, 'bakery', 'bakery/oven.go'),
      (_down, 'breads', 'bakery/oven.go'),
      (_down, 'oven.go', 'bakery/oven.go'),
      (_down, 'garden', 'bakery/oven.go'),
      (_down, 'timer.go', 'garden/timer.go'),
    ]) {
      await _keys(tester, [key]);
      expect(pickedRow(tester), row, reason: '$key');
      expect(shownFile(tester), shown, reason: '$key');
    }
  }, variant: onMac);

  testWidgets("⏎ folds and opens the keys' folder; Space ticks a folder's "
      'checkbox', (tester) async {
    final fake = await _app(tester);
    await _keys(tester, [_left]); // on sourdough, folded
    await _keys(tester, [LogicalKeyboardKey.enter]);
    expect(_shown(tester), contains('levain.go'));
    expect(pickedRow(tester), 'sourdough');
    await _keys(tester, [LogicalKeyboardKey.enter]);
    expect(_shown(tester), isNot(contains('levain.go')));
    expect(pickedRow(tester), 'sourdough');
    await _keys(tester, [LogicalKeyboardKey.space]);
    final staged = fake.calls.whereType<StageFilesRequest>().single;
    expect(staged.paths, unorderedEquals(_paths.take(2)));
    expect(staged.staged, isTrue);
    // ⏎ on a file: nothing.
    await _keys(tester, [_down, LogicalKeyboardKey.enter]);
    expect(pickedRow(tester), 'rye.go');
    expect(shownFile(tester), _paths[2]);
  }, variant: onMac);

  testWidgets('a click folding the folder that holds the picked file puts '
      "the keys on the folder's row; a click on the file brings them "
      'back', (tester) async {
    await _app(tester);
    expect(pickedRow(tester), 'levain.go');
    await tester.tap(_row('sourdough'));
    await tester.pumpAndSettle();
    expect(_shown(tester), isNot(contains('levain.go')));
    expect(pickedRow(tester), 'sourdough');
    expect(shownFile(tester), _paths[0]);
    await _keys(tester, [_down]);
    expect(pickedRow(tester), 'rye.go', reason: 'on from the folder');
    // Open again by a click: the keys stay on the folder, as with →.
    await tester.tap(_row('sourdough'));
    await tester.pumpAndSettle();
    expect(pickedRow(tester), 'sourdough');
    expect(_shown(tester), contains('levain.go'));
    await tester.tap(_row('rye.go'));
    await tester.pumpAndSettle();
    expect(pickedRow(tester), 'rye.go');
    await tester.tap(_row('breads'));
    await tester.pumpAndSettle();
    expect(pickedRow(tester), 'breads');
    await tester.tap(_row('breads'));
    await tester.pumpAndSettle();
    await tester.tap(_row('rye.go')); // the file shown: the keys come back
    await tester.pumpAndSettle();
    expect(pickedRow(tester), 'rye.go');
    expect(listHasKeys, isTrue);
  }, variant: onMac);

  testWidgets('← and → in the commit box move its caret, not the tree', (
    tester,
  ) async {
    await _app(tester);
    final field = find.descendant(
      of: find.byType(CommitBox),
      matching: find.byType(EditableText),
    );
    await tester.tap(field);
    await tester.pumpAndSettle();
    await tester.enterText(field, 'Proof the rye');
    final rows = _shown(tester);
    await _keys(tester, [_left, _left, _right]);
    expect(_shown(tester), rows);
    expect(pickedRow(tester), 'levain.go');
    expect(listHasKeys, isFalse);
    final edit = tester.widget<EditableText>(field).controller;
    expect(edit.selection.baseOffset, 'Proof the rye'.length - 1);
  }, variant: onMac);

  testWidgets('← and → with the diff holding the keys leave the tree', (
    tester,
  ) async {
    await _app(tester);
    await clickAt(tester, inDiffCode(tester));
    expect(diffRinged(tester), isTrue);
    final rows = _shown(tester);
    for (final k in [_left, _right]) {
      await _keys(tester, [k]);
      expect(_shown(tester), rows, reason: '$k');
      expect(pickedRow(tester), 'levain.go', reason: '$k');
      expect(listHasKeys, isFalse, reason: '$k');
    }
  }, variant: onMac);

  testWidgets('a flat list has no folders: ← and → do nothing', (tester) async {
    changesFlat.value = true;
    addTearDown(() => changesFlat.value = false);
    await _app(tester);
    await pressKey(tester, LogicalKeyboardKey.arrowDown);
    final (rows, picked) = (_shown(tester), pickedRow(tester));
    expect(picked, 'bakery/breads/rye.go');
    await _keys(tester, [_left, _right]);
    expect(_shown(tester), rows);
    expect(pickedRow(tester), picked);
    expect(shownFile(tester), picked);
  }, variant: onMac);

  testWidgets('two ↓ before a frame, to a file then a folder, leave the '
      "keys on the folder's row", (tester) async {
    await _app(tester);
    await _keys(tester, [_down, _down]);
    expect(pickedRow(tester), 'rye.go');
    // The first shows oven.go at once; the view takes it at the next
    // frame, after the second has gone on to garden.
    for (var i = 0; i < 2; i++) {
      await tester.sendKeyDownEvent(_down);
      await tester.sendKeyUpEvent(_down);
    }
    await tester.pumpAndSettle();
    expect(shownFile(tester), 'bakery/oven.go');
    expect(pickedRow(tester), 'garden');
    await _keys(tester, [_down]);
    expect(pickedRow(tester), 'timer.go');
  }, variant: onMac);

  testWidgets('a folder gone from the list lets the keys go: back, it '
      "doesn't take them again", (tester) async {
    final fake = await _app(tester);
    var paths = _paths;
    fake.on(
      (input) => input is GetDiffRequest
          ? GetDiffResponse(
              files: [
                for (final p in [...paths]..sort()) changedFile(p, lines: 8),
              ],
            )
          : null,
    );
    Future<void> reload(List<String> to) async {
      paths = to;
      await tester.tap(find.byTooltip('Reload'));
      await tester.pumpAndSettle();
    }

    await _keys(tester, [_down, _down, _down, _down]);
    expect(pickedRow(tester), 'garden');
    expect(shownFile(tester), 'bakery/oven.go');
    await reload([
      for (final p in _paths)
        if (!p.startsWith('garden/')) p,
    ]);
    expect(pickedRow(tester), 'oven.go');
    await reload(_paths);
    expect(pickedRow(tester), 'oven.go', reason: 'no key moved them');
    await _keys(tester, [_down]);
    expect(pickedRow(tester), 'garden');
  }, variant: onMac);

  for (final (name, size) in [
    ('wide', const Size(1700, 760)),
    ('narrow', const Size(720, 760)),
  ]) {
    renderTest('Changes tree: a file picked, ← folds, nested ($name)', (
      tester,
    ) async {
      await _app(tester, size: size, brightness: Brightness.dark);
      await _keys(tester, [_down]); // starter.go
      await render(
        tester,
        find.byType(NushiApp),
        'changes_tree_${name}_1_file',
      );
      await _keys(tester, [_left]); // sourdough folded, on it
      await render(
        tester,
        find.byType(NushiApp),
        'changes_tree_${name}_2_folded',
      );
      await _keys(tester, [_left, _left]); // breads, nested, folded
      await render(
        tester,
        find.byType(NushiApp),
        'changes_tree_${name}_3_nested',
      );
    }, variant: onMac);
  }
}
