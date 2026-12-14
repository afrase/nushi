import 'package:flutter/gestures.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/composer/replies.dart';
import 'package:nushi/controls/transcript_find.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/transcript/jump_chip.dart';
import 'package:nushi/transcript/transcript_selection.dart';

import 'fake_daemon.dart';
import 'harness.dart';

// The transcript's selection toolbar stays through a scroll: it follows
// the selection while any of it is in view, waits at the edge it went
// past (clear of Jump to latest at the foot), and goes with the
// selection.

Future<Daemon> _app(
  WidgetTester tester, {
  double width = 1400,
  Brightness brightness = Brightness.dark,
}) async {
  viewport(tester, Size(width, 900), brightness: brightness);
  showDetails.value = false;
  final c = chat('c', 'claude', 'Garden plan');
  final items = [
    for (var i = 1; i <= 40; i++)
      agentSays('a$i', 'Bed $i holds ferns and marigolds, mulched in autumn.'),
  ];
  final fake = FakeDaemon([c])
    ..answer = (input) => switch (input) {
      GetChatRequest() => GetChatResponse(chat: c, items: items),
      _ => null,
    };
  final d = await fake.connect(tester);
  d.select('c');
  await tester.pumpWidget(NushiApp(daemon: d));
  await tester.pumpAndSettle();
  return d;
}

/// Where [word] starts and ends in the last paragraph that has it.
(Offset, Offset) _ends(WidgetTester tester, String word) {
  final text = tester.renderObject<RenderParagraph>(
    find.textContaining(word, findRichText: true).last,
  );
  final i = text.text.toPlainText().indexOf(word);
  final box = text
      .getBoxesForSelection(
        TextSelection(baseOffset: i, extentOffset: i + word.length),
      )
      .first
      .toRect();
  return (
    text.localToGlobal(box.centerLeft + const Offset(1, 0)),
    text.localToGlobal(box.centerRight - const Offset(1, 0)),
  );
}

/// Selects [word] with the mouse.
Future<void> _select(WidgetTester tester, String word) async {
  final (from, to) = _ends(tester, word);
  final mouse = await tester.createGesture(kind: PointerDeviceKind.mouse);
  await mouse.addPointer(location: from);
  await mouse.down(from);
  await tester.pump();
  await mouse.moveTo(to);
  await tester.pump();
  await mouse.up();
  await tester.pump();
  await mouse.removePointer();
  await tester.pumpAndSettle();
}

/// A mouse wheel's scroll of [dy] over the transcript, and one frame.
Future<void> _wheel(WidgetTester tester, double dy) async {
  tester.binding.handlePointerEvent(
    PointerScrollEvent(
      position: tester.getCenter(_transcript),
      scrollDelta: Offset(0, dy),
    ),
  );
  await tester.pump();
}

Finder get _transcript => find.byType(TranscriptSelection);

Finder get _toolbar => find.byType(SelectionToolbar);

Rect _line(WidgetTester tester, String word) =>
    tester.getRect(find.textContaining(word, findRichText: true).last);

void main() {
  setUpAll(loadFonts);

  testWidgets('the toolbar follows a selection through a scroll in the '
      'same frame, waits at the edge past it, clear of Jump to latest, '
      'still replies, and goes with the selection', (tester) async {
    final d = await _app(tester);
    await _select(tester, 'Bed 36 holds');
    expect(_toolbar, findsOneWidget);
    final gap =
        _line(tester, 'Bed 36 holds').top - tester.getRect(_toolbar).bottom;
    expect(gap, greaterThan(0), reason: 'over the selection');
    for (final dy in const [-40.0, -75.0, 25.0]) {
      await _wheel(tester, dy);
      expect(
        _line(tester, 'Bed 36 holds').top - tester.getRect(_toolbar).bottom,
        moreOrLessEquals(gap),
      );
    }
    // Under the view: at its foot, over Jump to latest.
    final view = tester.getRect(_transcript);
    await _wheel(tester, -view.height * 2);
    await tester.pump();
    expect(_toolbar, findsOneWidget);
    expect(
      tester.getRect(_toolbar).bottom,
      view.bottom - 12 - JumpChip.face - 4,
    );
    expect(find.byType(JumpChip), findsOneWidget);
    expect(
      tester.getRect(_toolbar).overlaps(tester.getRect(find.byType(JumpChip))),
      isFalse,
    );
    // Pressed there, it replies to the selection.
    await tester.tap(
      find.descendant(of: _toolbar, matching: find.text('Reply')),
    );
    await tester.pumpAndSettle();
    expect(
      tester.widget<ReplyBox>(find.byType(ReplyBox)).quote,
      'Bed 36 holds',
    );
    await tester.sendKeyEvent(LogicalKeyboardKey.escape);
    await tester.pumpAndSettle();
    // A new selection, scrolled over the view: at its top.
    await _select(tester, 'Bed 5 holds');
    await _wheel(tester, view.height * 2);
    expect(tester.getRect(_toolbar).top, view.top + 4);
    // A click on the text clears the selection, and the toolbar goes.
    await tester.tapAt(
      _ends(tester, 'Bed 39 holds').$1,
      kind: PointerDeviceKind.mouse,
    );
    await tester.pumpAndSettle();
    expect(_toolbar, findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('with the find bar open, the toolbar waiting at the top '
      'stays clear of the bar and still replies', (tester) async {
    final d = await _app(tester, width: 900);
    d.chats['c']!.find.open();
    await tester.pumpAndSettle();
    expect(find.byType(FindBar), findsOneWidget);
    final view = tester.getRect(_transcript);
    await _wheel(tester, -view.height * 4);
    await tester.pumpAndSettle();
    await _select(tester, 'Bed 5 holds');
    await _wheel(tester, view.height * 2);
    expect(_toolbar, findsOneWidget);
    final bar = tester.getRect(find.byType(FindBar));
    final reply = find.descendant(of: _toolbar, matching: find.text('Reply'));
    expect(tester.getRect(_toolbar).top, greaterThanOrEqualTo(bar.bottom));
    await tester.tap(reply);
    await tester.pumpAndSettle();
    expect(tester.widget<ReplyBox>(find.byType(ReplyBox)).quote, 'Bed 5 holds');
    await closeView(tester, d);
  }, variant: onMac);

  for (final brightness in renderThemes) {
    for (final width in [1700.0, 720.0]) {
      final name = '${width.toInt()}_${brightness.name}';
      renderTest('renders: the toolbar over a selection in the transcript, '
          'scrolled a little, then past the foot, $name', (tester) async {
        final d = await _app(tester, width: width, brightness: brightness);
        final app = find.byType(NushiApp);
        await _select(tester, 'Bed 36 holds');
        await render(
          tester,
          app,
          'transcript_toolbar_scroll_${name}_1_selected',
        );
        await _wheel(tester, -60);
        await render(
          tester,
          app,
          'transcript_toolbar_scroll_${name}_2_scrolled',
        );
        await _wheel(tester, -tester.getRect(_transcript).height * 2);
        await tester.pumpAndSettle();
        await render(
          tester,
          app,
          'transcript_toolbar_scroll_${name}_3_past_foot',
        );
        await closeView(tester, d);
      }, variant: onMac);
    }
  }
}
