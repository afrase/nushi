import 'dart:convert';

import 'package:flutter/gestures.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/composer/replies.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/main.dart' show NushiApp;
import 'package:nushi/transcript/copy_selection_area.dart';

import 'fake_daemon.dart' show loadFonts;
import 'file_edit_helpers.dart';
import 'harness.dart';

// Quote in a Markdown preview in the Files pane, as in its source: text
// selected has Quote over it, and the card quotes it as Markdown with the
// file's path (no line numbers: the preview's text maps to the file's
// lines only loosely). Quote follows the selection as the preview
// scrolls, stays at the edge it went past, and goes with the selection.

const _path = 'notes/garden.md';

/// A garden's notes: a heading, a paragraph with bold and code, and
/// enough beds after them to scroll past.
final _notes = [
  '# Spring beds',
  '**Sweet peas** climb the north fence; water them with `drip.slow` '
      'every morning.',
  for (var i = 1; i <= 60; i++)
    'Bed $i holds ferns and marigolds, mulched in the autumn.',
].join('\n\n');

Future<Daemon> _open(
  WidgetTester tester, {
  double width = 1700,
  Brightness brightness = Brightness.dark,
}) async {
  final (d, _) = await openEditor(
    tester,
    {_path: utf8.encode(_notes)},
    open: [_path],
    width: width,
    brightness: brightness,
  );
  return d;
}

/// Where [word] starts and ends in the last paragraph that has it, or
/// that has [line].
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

/// A mouse's drag from [from]'s start to [to]'s end, both in the
/// paragraph that has [from] when [one].
Future<void> _select(
  WidgetTester tester,
  String from,
  String to, {
  bool one = false,
}) async {
  final start = _ends(tester, from).$1;
  final end = _ends(tester, to, one ? from : null).$2;
  final mouse = await tester.createGesture(kind: PointerDeviceKind.mouse);
  await mouse.addPointer(location: start);
  await mouse.down(start);
  await tester.pump();
  await mouse.moveTo(Offset.lerp(start, end, .5)!);
  await tester.pump();
  await mouse.moveTo(end);
  await tester.pump();
  await mouse.up();
  await tester.pump();
  await mouse.removePointer();
  await tester.pumpAndSettle();
}

/// A mouse wheel's scroll of [dy] over the preview, and one frame.
Future<void> _wheel(WidgetTester tester, double dy) async {
  tester.binding.handlePointerEvent(
    PointerScrollEvent(
      position: tester.getCenter(_area),
      scrollDelta: Offset(0, dy),
      kind: PointerDeviceKind.mouse,
    ),
  );
  await tester.pump();
}

Finder get _area => find.byType(CopySelectionArea);

Finder get _toolbar => find.byType(SelectionToolbar);

Finder get _quote =>
    find.descendant(of: _toolbar, matching: find.text('Quote'));

Finder get _field => find.descendant(
  of: find.byType(ReplyBox),
  matching: find.byType(TextField),
);

/// Where the paragraph holding [word] is.
Rect _line(WidgetTester tester, String word) =>
    tester.getRect(find.textContaining(word, findRichText: true).last);

List<Reply> _cards(Daemon d) => chatC(d).draft.replies.value;

void main() {
  setUpAll(loadFonts);

  testWidgets('text selected in a Markdown preview has Quote over it; the '
      'card quotes it as Markdown with the path, the note its text', (
    tester,
  ) async {
    final d = await _open(tester);
    expect(_toolbar, findsNothing);
    await _select(tester, 'Sweet', 'fence');
    expect(_toolbar, findsOneWidget);
    expect(
      find.descendant(of: _toolbar, matching: find.text('Side chat')),
      findsNothing,
    );
    expect(
      tester.getRect(_toolbar).bottom,
      lessThanOrEqualTo(_line(tester, 'Sweet').top),
    );
    await tester.tap(_quote);
    await tester.pumpAndSettle();
    expect(find.byType(ReplyBox), findsOneWidget);
    expect(_toolbar, findsNothing);
    expect(tester.widget<TextField>(_field).focusNode!.hasFocus, isTrue);
    await tester.enterText(_field, 'Do they need a trellis?');
    await tester.sendKeyEvent(LogicalKeyboardKey.enter);
    await tester.pumpAndSettle();
    expect(find.byType(ReplyBox), findsNothing);
    expect(_cards(d), [
      (
        quote: '`$_path`:\n**Sweet peas** climb the north fence',
        text: 'Do they need a trellis?',
        from: '',
      ),
    ]);
    // Closed on that selection, it doesn't come back over it.
    expect(_toolbar, findsNothing);
    await endEditor(tester, d);
  }, variant: onMac);

  testWidgets('Q on a selection opens the box; Escape closes it, nothing '
      'added; in an archived chat neither shows', (tester) async {
    final d = await _open(tester);
    await _select(tester, 'water', 'morning.');
    await tester.sendKeyEvent(LogicalKeyboardKey.keyQ);
    await tester.pumpAndSettle();
    expect(find.byType(ReplyBox), findsOneWidget);
    await tester.sendKeyEvent(LogicalKeyboardKey.enter);
    await tester.pumpAndSettle();
    expect(
      _cards(d).single.quote,
      '`$_path`:\nwater them with `drip.slow` every morning.',
    );
    await _select(tester, 'Bed 2 holds', 'ferns', one: true);
    await tester.sendKeyEvent(LogicalKeyboardKey.keyQ);
    await tester.pumpAndSettle();
    await tester.sendKeyEvent(LogicalKeyboardKey.escape);
    await tester.pumpAndSettle();
    expect(find.byType(ReplyBox), findsNothing);
    expect(_cards(d), hasLength(1));
    chatC(d).archived = true;
    await _select(tester, 'Bed 3 holds', 'ferns', one: true);
    expect(_toolbar, findsNothing);
    await tester.sendKeyEvent(LogicalKeyboardKey.keyQ);
    await tester.pumpAndSettle();
    expect(find.byType(ReplyBox), findsNothing);
    await endEditor(tester, d);
  }, variant: onMac);

  testWidgets('a scroll less than the view: Quote follows the selection in '
      'the same frame; more, it stays at the edge and still quotes; a '
      'click that clears the selection takes it away', (tester) async {
    final d = await _open(tester);
    await _select(tester, 'Bed 4 holds', 'marigolds', one: true);
    final gap =
        _line(tester, 'Bed 4 holds').top - tester.getRect(_toolbar).bottom;
    expect(gap, greaterThan(0));
    for (final dy in const [30.0, 55.0, -20.0]) {
      await _wheel(tester, dy);
      expect(
        _line(tester, 'Bed 4 holds').top - tester.getRect(_toolbar).bottom,
        moreOrLessEquals(gap),
      );
    }
    final view = tester.getRect(_area);
    final across = tester.getRect(_toolbar).center.dx;
    await _wheel(tester, view.height * 2);
    expect(_toolbar, findsOneWidget);
    expect(tester.getRect(_toolbar).top, view.top + 4);
    expect(tester.getRect(_toolbar).center.dx, across);
    await tester.tap(_quote);
    await tester.pumpAndSettle();
    await tester.sendKeyEvent(LogicalKeyboardKey.enter);
    await tester.pumpAndSettle();
    expect(
      _cards(d).single.quote,
      '`$_path`:\nBed 4 holds ferns and marigolds',
    );
    // A new selection, scrolled under the view: at its bottom edge.
    await _select(tester, 'Bed 40 holds', 'ferns', one: true);
    await _wheel(tester, -view.height * 2);
    expect(_toolbar, findsOneWidget);
    expect(tester.getRect(_toolbar).bottom, view.bottom - 4);
    await _wheel(tester, view.height * 2);
    await tester.pumpAndSettle();
    // A click on the text clears the selection, and Quote goes.
    await tester.tapAt(
      _ends(tester, 'Bed 44 holds').$1,
      kind: PointerDeviceKind.mouse,
    );
    await tester.pumpAndSettle();
    expect(_toolbar, findsNothing);
    await endEditor(tester, d);
  }, variant: onMac);

  for (final brightness in renderThemes) {
    for (final width in [1700.0, 720.0]) {
      final name = '${width.toInt()}_${brightness.name}';
      renderTest('renders: Quote over a selection in a Markdown preview, '
          'scrolled a little, then out of view, $name', (tester) async {
        final d = await _open(tester, width: width, brightness: brightness);
        final app = find.byType(NushiApp);
        await _select(tester, 'Sweet', 'fence');
        await render(tester, app, 'markdown_quote_${name}_1_selected');
        await _wheel(tester, 60);
        await render(tester, app, 'markdown_quote_${name}_2_scrolled');
        await _wheel(tester, tester.getRect(_area).height * 2);
        await render(tester, app, 'markdown_quote_${name}_3_out_of_view');
        await tester.tap(_quote);
        await tester.pumpAndSettle();
        await render(tester, app, 'markdown_quote_${name}_4_box');
        await endEditor(tester, d);
      }, variant: onMac);
    }
  }
}
