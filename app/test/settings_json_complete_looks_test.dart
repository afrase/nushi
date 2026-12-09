// How settings.json's completion list looks (ADR 0166): a golden of the
// list in both themes, and renders at 1700 and 720 wide of it at a key,
// filtered, at an enum's value, over the line near the window's bottom
// (and kept there as it narrows) and at its right edge
// (`make renders TEST=test/settings_json_complete_looks_test.dart`).
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/main.dart';
import 'package:sumi/sumi.dart' show CodeRange, CodeSelection;

import 'fake_daemon.dart';
import 'harness.dart';
import 'ime_helpers.dart';
import 'settings_harness.dart' show settingsFake;
import 'settings_json_harness.dart';
import 'shown_source.dart' show flushWork;

final Finder _list = find.byKey(
  const ValueKey('settings-json-completions'),
  skipOffstage: false,
);

/// An invented file: two settings set, a comment, a blank line to type
/// on.
FakeDaemon _fake() => settingsFake()
  ..settingsText =
      '// Mine: a bigger terminal.\n'
      '{\n'
      '  "terminal.fontSize": 14,\n'
      '  "chats.enterStartsNewLine": true,\n'
      '  \n'
      '}\n';

/// Where the first row's name starts in the window.
double _namesLeft(WidgetTester tester) => tester
    .getRect(
      find
          .descendant(
            of: _list,
            matching: find.byWidgetPredicate(
              (w) => w is RichText && w.text.toPlainText().isNotEmpty,
              skipOffstage: false,
            ),
          )
          .first,
    )
    .left;

/// The list opened at the caret: its names' text starts at the caret,
/// unless the window's right edge pushed it in.
void _expectAtCaret(WidgetTester tester, Daemon d, double width, String name) {
  final caret = d.settingsFile.json.controller!.globalRectOfCaret()!;
  if (tester.getRect(_list).right >= width - 8 - 0.5) return;
  expect(_namesLeft(tester), closeTo(caret.left, 2), reason: name);
}

Future<Daemon> _open(
  WidgetTester tester,
  FakeDaemon fake, {
  required int line,
  required int column,
  Size size = const Size(1700, 1000),
  Brightness b = Brightness.dark,
}) async {
  final d = await jsonApp(tester, fake, size: size, b: b);
  await openJson(tester);
  for (var i = 0; i < 3; i++) {
    await flushWork(tester);
  }
  await typeInJson(tester, d, line, '', column: column);
  return d;
}

Future<void> _type(WidgetTester tester, String text) async {
  for (final ch in text.characters) {
    await typeDeltas(tester, ch);
  }
  await tester.pump();
  await tester.pump();
  await flushWork(tester);
}

void main() {
  setUpAll(loadFonts);

  for (final b in Brightness.values) {
    testWidgets('golden: the list at a key, filtered, ${b.name}', (
      tester,
    ) async {
      final d = await _open(tester, _fake(), line: 4, column: 2, b: b);
      await _type(tester, '"no');
      await press(tester, LogicalKeyboardKey.arrowDown, settle: false);
      await tester.pump();
      expect(_list, findsOne);
      await expectLater(
        _list,
        matchesGoldenFile('goldens/settings_json_completions_${b.name}.png'),
      );
      await closeView(tester, d);
    }, variant: onMac);
  }

  for (final (size, w) in [
    (const Size(1700, 1000), 1700),
    (const Size(720, 900), 720),
  ]) {
    Future<void> shot(WidgetTester tester, String name) async {
      expect(tester.takeException(), isNull);
      expect(_list, findsOne, reason: name);
      final box = tester.getRect(_list);
      expect(box.left, greaterThanOrEqualTo(8), reason: name);
      expect(box.right, lessThanOrEqualTo(size.width - 8), reason: name);
      expect(box.top, greaterThanOrEqualTo(8), reason: name);
      expect(box.bottom, lessThanOrEqualTo(size.height - 8), reason: name);
      expectTextInside(tester, size.width);
      await render(
        tester,
        find.byType(NushiApp),
        'settings_json_complete_${name}_$w',
      );
    }

    renderTest('renders the list at a key, filtered and at a value, $w', (
      tester,
    ) async {
      for (final b in renderThemes) {
        var d = await _open(
          tester,
          _fake(),
          line: 4,
          column: 2,
          size: size,
          b: b,
        );
        await _type(tester, '"');
        _expectAtCaret(tester, d, size.width, 'key');
        await shot(tester, 'key_${b.name}');
        await _type(tester, 'nots');
        await shot(tester, 'filtered_${b.name}');
        await closeView(tester, d);

        d = await _open(tester, _fake(), line: 4, column: 2, size: size, b: b);
        await _type(tester, '"amo');
        await press(tester, LogicalKeyboardKey.enter, settle: false);
        await tester.pump();
        await tester.pump();
        _expectAtCaret(
          tester,
          d,
          size.width,
          'value: at the caret after the pick',
        );
        await shot(tester, 'value_${b.name}');
        await closeView(tester, d);
      }
    }, variant: onMac);

    renderTest('renders the list over the line near the bottom and at the '
        'right edge, $w', (tester) async {
      final lines = [
        for (var i = 0; i < 60; i++) '  // A note to myself, line $i.',
      ].join('\n');
      // A line that reaches near the text's right edge at this width,
      // a new key started at its end.
      final keys = [for (var i = 0; i < (w > 1000 ? 4 : 0); i++) '"k$i": 1, '];
      final long = '  "chats.sleepAfterMinutes": 30, ${keys.join()}';
      final fake = settingsFake()
        ..settingsText = '{\n$lines\n$long\n  "terminal.fontSize": 14\n}\n';
      final d = await _open(
        tester,
        fake,
        line: 61,
        column: long.length,
        size: size,
      );
      // The caret's line scrolled to the view's foot.
      final c = d.settingsFile.json.controller!;
      final at = c.selection.primary.head;
      c.goTo(0);
      await tester.pump();
      c.reveal(CodeRange.collapsed(at), at: 0.93);
      await tester.pump();
      c.selection = CodeSelection.caret(at);
      await tester.pump();
      await _type(tester, '"');
      final caret = c.globalRectOfCaret()!;
      final box = tester.getRect(_list);
      expect(box.bottom, lessThanOrEqualTo(caret.top), reason: 'over it');
      await shot(tester, 'above_right');
      // Filtered to a few rows: still over the line.
      await _type(tester, 'turnF');
      final now = c.globalRectOfCaret()!;
      expect(tester.getRect(_list).bottom, lessThanOrEqualTo(now.top));
      await shot(tester, 'above_narrowed');
      await closeView(tester, d);
    }, variant: onMac);
  }
}
