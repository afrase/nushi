import 'dart:convert';

import 'package:flutter/gestures.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/composer/replies.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/transcript/copy_selection_area.dart';

import 'fake_daemon.dart' show loadFonts;
import 'file_edit_helpers.dart';
import 'harness.dart';

// Quote in a Markdown preview over what a plain paragraph test doesn't
// reach: a selection across a heading, a list, a link, code and a table
// (quoted as Copy as Markdown writes it), a second selection, the pane
// resized, and the keys extending a selection.

const _path = 'beds/plan.md';

/// A bakery's plan: blocks of each kind, then enough rows to scroll.
final String _plan = [
  '# Morning bake',
  'Proof the **rye** overnight.',
  '## Ovens',
  '- Light the stone oven\n- Steam the [deck](https://example.com/deck)',
  '```sh\nbake --rye 40\n```',
  '| Loaf | Minutes |\n| --- | --- |\n| Rye | 40 |\n| Spelt | 35 |',
  'Cool the loaves on the rack.',
  for (var i = 1; i <= 60; i++) 'Tray $i holds rolls and buns, glazed at noon.',
].join('\n\n');

Future<Daemon> _open(
  WidgetTester tester, {
  double width = 1700,
  Brightness brightness = Brightness.light,
}) async {
  final (d, _) = await openEditor(
    tester,
    {_path: utf8.encode(_plan)},
    open: const [_path],
    width: width,
    brightness: brightness,
  );
  return d;
}

/// Where [word] starts and ends in the last paragraph that has [line]
/// (or [word]).
(Offset, Offset) _ends(WidgetTester tester, String word, [String? line]) {
  final text = tester.renderObject<RenderParagraph>(
    find.textContaining(line ?? word, findRichText: true).last,
  );
  final i = text.text.toPlainText().indexOf(word);
  final boxes = text.getBoxesForSelection(
    TextSelection(baseOffset: i, extentOffset: i + word.length),
  );
  return (
    text.localToGlobal(boxes.first.toRect().centerLeft + const Offset(1, 0)),
    text.localToGlobal(boxes.last.toRect().centerRight - const Offset(1, 0)),
  );
}

/// A mouse's drag from [from] to [to], through the middle.
Future<void> _drag(WidgetTester tester, Offset from, Offset to) async {
  final mouse = await tester.createGesture(kind: PointerDeviceKind.mouse);
  await mouse.addPointer(location: from);
  await mouse.down(from);
  await tester.pump();
  await mouse.moveTo(Offset.lerp(from, to, .5)!);
  await tester.pump();
  await mouse.moveTo(to);
  await tester.pump();
  await mouse.up();
  await tester.pump();
  await mouse.removePointer();
  await tester.pumpAndSettle();
}

Finder get _area => find.byType(CopySelectionArea);

Finder get _toolbar => find.byType(SelectionToolbar);

Finder get _quote =>
    find.descendant(of: _toolbar, matching: find.text('Quote'));

Rect _line(WidgetTester tester, String word) =>
    tester.getRect(find.textContaining(word, findRichText: true).last);

List<Reply> _cards(Daemon d) => chatC(d).draft.replies.value;

/// Quote pressed, the box sent empty: the card's quote.
Future<String> _quoted(WidgetTester tester, Daemon d) async {
  await tester.tap(_quote);
  await tester.pumpAndSettle();
  await tester.sendKeyEvent(LogicalKeyboardKey.enter);
  await tester.pumpAndSettle();
  return _cards(d).last.quote;
}

void main() {
  setUpAll(loadFonts);

  testWidgets('a selection across a heading, a list, a link, code and a '
      'table is quoted as Markdown, under the path, with no line numbers', (
    tester,
  ) async {
    final d = await _open(tester);
    await _drag(
      tester,
      _ends(tester, 'Proof').$1,
      _ends(tester, 'loaves', 'Cool the').$2,
    );
    expect(_toolbar, findsOneWidget);
    final quote = await _quoted(tester, d);
    expect(quote, startsWith('`$_path`:\n'));
    final body = quote.substring('`$_path`:\n'.length);
    for (final part in [
      'Proof the **rye** overnight.',
      '## Ovens',
      'Light the stone oven',
      '[deck](https://example.com/deck)',
      'bake --rye 40',
      '```',
      '| Rye',
      'Cool the loaves',
    ]) {
      expect(body, contains(part));
    }
    // What a preview quotes stands for no line of the file.
    expect(quote, isNot(matches(RegExp(r'`:\d|lines? \d'))));
    await endEditor(tester, d);
  }, variant: onMac);

  testWidgets('a second selection moves Quote over it; the keys extending '
      'it keep Quote over it; a resized pane keeps it over the selection', (
    tester,
  ) async {
    final d = await _open(tester);
    await _drag(
      tester,
      _ends(tester, 'Tray 3 holds').$1,
      _ends(tester, 'rolls', 'Tray 3 holds').$2,
    );
    final first = tester.getRect(_toolbar);
    expect(first.bottom, lessThanOrEqualTo(_line(tester, 'Tray 3 ').top));
    await _drag(
      tester,
      _ends(tester, 'Tray 9 holds').$1,
      _ends(tester, 'rolls', 'Tray 9 holds').$2,
    );
    expect(_toolbar, findsOneWidget);
    final second = tester.getRect(_toolbar);
    expect(second.bottom, lessThanOrEqualTo(_line(tester, 'Tray 9 ').top));
    expect(second.top, greaterThan(first.bottom), reason: 'over the new one');
    // Shift and an arrow down extend it a line: Quote stays, and it
    // quotes the longer selection.
    await press(tester, LogicalKeyboardKey.arrowDown, shift: true);
    await tester.pumpAndSettle();
    expect(_toolbar, findsOneWidget);
    // The window narrowed: the text rewraps, Quote is over it still.
    viewport(tester, const Size(900, 900));
    await tester.pumpAndSettle();
    expect(_toolbar, findsOneWidget);
    final narrow = tester.getRect(_toolbar);
    expect(narrow.bottom, lessThanOrEqualTo(_line(tester, 'Tray 9 ').top));
    expect(
      narrow.bottom,
      greaterThan(_line(tester, 'Tray 9 ').top - 40),
      reason: 'just over it, not where it was',
    );
    expect(tester.getRect(_area).contains(narrow.center), isTrue);
    final quote = await _quoted(tester, d);
    expect(quote, contains('Tray 9 holds rolls'));
    expect(quote, contains('Tray 10'));
    await endEditor(tester, d);
  }, variant: onMac);
}
