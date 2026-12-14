import 'dart:convert';

import 'package:flutter/gestures.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/composer/replies.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/editor/source_reply.dart';
import 'package:nushi/main.dart' show NushiApp;

import 'fake_daemon.dart' show loadFonts;
import 'file_edit_helpers.dart';
import 'harness.dart';
import 'shown_source.dart';

// Quote over a file's source stays through a scroll: it follows the
// selection while any of it is in view, stays at the edge it went past
// once it's out of view, and goes only with the selection.

/// A long file of garden beds, a line each.
final String _source = [
  for (var i = 1; i <= 160; i++) "bed_$i = plant('fern', row=$i)\n",
].join();

Future<Daemon> _open(
  WidgetTester tester, {
  double width = 1700,
  Brightness brightness = Brightness.light,
}) async {
  final (d, _) = await openEditor(
    tester,
    {'beds.py': utf8.encode(_source)},
    open: ['beds.py'],
    readOnly: {'beds.py'},
    width: width,
    brightness: brightness,
  );
  await settleSpans(tester);
  return d;
}

/// Selects [part] with the mouse.
Future<void> _select(WidgetTester tester, String part) async {
  final at = pointAt(tester, part);
  final drag = await tester.startGesture(
    at + const Offset(1, 0),
    kind: PointerDeviceKind.mouse,
  );
  await tester.pump();
  await drag.moveTo(at + Offset(part.length * codeColumn(tester) - 1, 0));
  await tester.pump();
  await drag.up();
  await tester.pumpAndSettle();
}

/// A mouse wheel's scroll of [dy] over the source, and one frame.
Future<void> _wheel(WidgetTester tester, double dy) async {
  tester.binding.handlePointerEvent(
    PointerScrollEvent(
      position: tester.getCenter(find.byType(SourceReply)),
      scrollDelta: Offset(0, dy),
    ),
  );
  await tester.pump();
}

Finder get _toolbar => find.byType(SelectionToolbar);

Rect _view(WidgetTester tester) => tester.getRect(find.byType(SourceReply));

void main() {
  setUpAll(loadFonts);

  testWidgets('a scroll less than the view: Quote follows the selection in '
      'the same frame, over it', (tester) async {
    final d = await _open(tester);
    await _select(tester, 'bed_20 = ');
    expect(_toolbar, findsOneWidget);
    final line = lineOf(tester, 'bed_20 = ');
    final gap = line.top - tester.getRect(_toolbar).bottom;
    expect(gap, greaterThan(0), reason: 'over the selection');
    for (final dy in const [30.0, 47.0, -12.0, 90.0]) {
      await _wheel(tester, dy);
      expect(_toolbar, findsOneWidget);
      // No frame behind: where the line is now, the toolbar is too.
      expect(
        lineOf(tester, 'bed_20 = ').top - tester.getRect(_toolbar).bottom,
        moreOrLessEquals(gap),
      );
    }
    await endEditor(tester, d);
  }, variant: onMac);

  testWidgets('scrolled out of view, Quote stays at the edge the selection '
      'went past and still quotes it; it goes with the selection', (
    tester,
  ) async {
    final d = await _open(tester);
    await _select(tester, 'bed_20 = ');
    final view = _view(tester);
    // Past the top: at the view's top edge, where it was across.
    final across = tester.getRect(_toolbar).center.dx;
    await _wheel(tester, view.height * 2);
    expect(shownScroll(tester).pixels, greaterThan(view.height));
    expect(_toolbar, findsOneWidget);
    expect(tester.getRect(_toolbar).top, view.top + 4);
    expect(tester.getRect(_toolbar).center.dx, across);
    // Pressed there, it quotes the selection, lines and all.
    await tester.tap(
      find.descendant(of: _toolbar, matching: find.text('Quote')),
    );
    await tester.pumpAndSettle();
    expect(find.byType(ReplyBox), findsOneWidget);
    expect(tester.getRect(find.byType(ReplyBox)).top, view.top + 4);
    await tester.sendKeyEvent(LogicalKeyboardKey.enter);
    await tester.pumpAndSettle();
    expect(
      chatC(d).draft.replies.value.single.quote,
      '`beds.py`, line 20:\n```py\nbed_20 = \n```',
    );
    await endEditor(tester, d);
  }, variant: onMac);

  testWidgets('a selection under the view keeps Quote at its bottom edge; '
      'scrolled back, it is over the selection again; a click clears both', (
    tester,
  ) async {
    final d = await _open(tester);
    await _wheel(tester, 2000);
    await tester.pumpAndSettle();
    await _select(tester, 'bed_140 = ');
    final view = _view(tester);
    final gap =
        lineOf(tester, 'bed_140 = ').top - tester.getRect(_toolbar).bottom;
    await _wheel(tester, -view.height * 2);
    expect(_toolbar, findsOneWidget);
    expect(tester.getRect(_toolbar).bottom, view.bottom - 4);
    await _wheel(tester, view.height * 2);
    expect(
      lineOf(tester, 'bed_140 = ').top - tester.getRect(_toolbar).bottom,
      moreOrLessEquals(gap),
    );
    // A press on the scrollbar, at the view's right edge, pages the
    // view and keeps it.
    final paged = shownScroll(tester).pixels;
    await tester.tapAt(
      Offset(view.right - 4, view.center.dy),
      kind: PointerDeviceKind.mouse,
    );
    await tester.pumpAndSettle();
    expect(shownScroll(tester).pixels, isNot(paged));
    expect(shownController(tester).selectedText, 'bed_140 = ');
    expect(_toolbar, findsOneWidget);
    final scroll = shownScroll(tester);
    scroll.jumpTo(scroll.maxScrollExtent);
    await tester.pumpAndSettle();
    // A press on the text that clears the selection takes it away.
    await tapSource(tester, 'bed_150 = ');
    await tester.pumpAndSettle();
    expect(shownController(tester).selectedText, isEmpty);
    expect(_toolbar, findsNothing);
    await endEditor(tester, d);
  }, variant: onMac);

  testWidgets('a selection the keys change keeps Quote, over it now', (
    tester,
  ) async {
    final d = await _open(tester);
    await _select(tester, 'bed_20 = ');
    await tester.sendKeyDownEvent(LogicalKeyboardKey.shiftLeft);
    await tester.sendKeyEvent(LogicalKeyboardKey.arrowDown);
    await tester.sendKeyUpEvent(LogicalKeyboardKey.shiftLeft);
    await tester.pumpAndSettle();
    expect(shownController(tester).selectedText, contains('bed_21'));
    expect(_toolbar, findsOneWidget);
    expect(
      tester.getRect(_toolbar).bottom,
      lessThan(lineOf(tester, 'bed_20 = ').top),
    );
    await endEditor(tester, d);
  }, variant: onMac);

  for (final brightness in renderThemes) {
    for (final width in [1700.0, 720.0]) {
      final name = '${width.toInt()}_${brightness.name}';
      renderTest('renders: Quote over a selection in a file, scrolled a '
          'little, then past the top, $name', (tester) async {
        final d = await _open(tester, width: width, brightness: brightness);
        final app = find.byType(NushiApp);
        await _select(tester, 'bed_20 = ');
        await flushWork(tester);
        await render(tester, app, 'source_quote_scroll_${name}_1_selected');
        await _wheel(tester, 60);
        await flushWork(tester);
        await render(tester, app, 'source_quote_scroll_${name}_2_scrolled');
        await _wheel(tester, _view(tester).height * 2);
        await flushWork(tester);
        await render(tester, app, 'source_quote_scroll_${name}_3_past_top');
        await endEditor(tester, d);
      }, variant: onMac);
    }
  }
}
