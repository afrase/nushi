import 'package:diff_view/diff_view.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/changes/diff_box.dart';
import 'package:nushi/changes/review.dart';
import 'package:nushi/changes/review_cards.dart';
import 'package:nushi/changes/review_elsewhere.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/theme/theme.dart';

import 'fake_daemon.dart';
import 'harness.dart';

// The box a review comment is written in, while the agent goes on
// changing the file under it.

final List<String> _beds = [for (var i = 1; i <= 12; i++) 'bed $i'];

FileChange _change(List<String> lines, {String path = 'garden.txt'}) =>
    FileChange(path: path, oldText: 'gate\n', newText: '${lines.join('\n')}\n');

Widget _view(FileChange change, {Tokens tokens = Tokens.dark}) => themed(
  DiffBox(
    change,
    key: ValueKey(change.path),
    fit: false,
    review: (chat: 'c', where: 'uncommitted', agent: 'Claude'),
  ),
  tokens: tokens,
);

/// Shows [change], as a reload of Changes does.
Future<void> _show(
  WidgetTester tester,
  FileChange change, {
  Tokens tokens = Tokens.dark,
}) async {
  await tester.pumpWidget(_view(change, tokens: tokens));
  await tester.pumpAndSettle();
}

/// A drag over the line numbers of new lines [from] to [to] (from 1).
Future<void> _pick(
  TestGesture mouse,
  WidgetTester tester,
  int from, [
  int? to,
]) async {
  final diff = find.byType(UnifiedDiff);
  Offset at(int line) {
    final c = tester.widget<UnifiedDiff>(diff).controller;
    final row = c.unifiedRows.rowOf(PaneSide.neu, line - 1);
    return tester.getTopLeft(diff) +
        Offset(
          c.resources.unifiedGutter.numberRight - 4,
          c.unifiedGeometry.topOfRow(row) -
              c.unifiedScroll.position.pixels +
              c.resources.lineHeight / 2,
        );
  }

  await mouse.moveTo(at(from));
  await mouse.down(at(from));
  await tester.pump();
  if (to != null) {
    await mouse.moveTo(at(to));
    await tester.pump();
  }
  await mouse.up();
  await tester.pumpAndSettle();
}

final Finder _field = find.descendant(
  of: find.byType(ReviewCommentBox),
  matching: find.byType(EditableText),
);

String _typed(WidgetTester tester) =>
    tester.widget<EditableText>(_field).controller.text;

Future<void> _press(WidgetTester tester, String label) async {
  await tester.tap(find.text(label));
  await tester.pumpAndSettle();
}

ReviewComment _saved(String id, int line, String text) => ReviewComment(
  id: id,
  where: 'uncommitted',
  path: 'garden.txt',
  old: false,
  start: line,
  end: line,
  quote: _beds[line - 1],
  text: text,
);

void main() {
  setUpAll(loadFonts);
  setUp(() => diffUnified.value = true);

  testWidgets('the box follows its lines as the file changes, and quotes '
      'them', (tester) async {
    viewport(tester, const Size(1000, 700));
    final mouse = await addMouse(tester);
    await _show(tester, _change(_beds));
    await _pick(mouse, tester, 10);
    await tester.enterText(_field, 'Water this one less');
    final grown = [for (var i = 1; i <= 5; i++) 'path $i', ..._beds];
    await _show(tester, _change(grown));
    expect(find.text('Line 15'), findsOne);
    expect(_typed(tester), 'Water this one less');
    await _press(tester, 'Comment');
    final c = commentsOf('c').single;
    expect(
      (c.start, c.end, c.quote, c.before, c.after, c.text, c.outdated),
      (
        15,
        15,
        'bed 10',
        'bed 8\nbed 9',
        'bed 11\nbed 12',
        'Water this one less',
        false,
      ),
    );
  });

  testWidgets('its lines gone, the box stays where they were, and follows '
      'them back', (tester) async {
    viewport(tester, const Size(1000, 700));
    final mouse = await addMouse(tester);
    await _show(tester, _change(_beds));
    await _pick(mouse, tester, 9, 10);
    await tester.enterText(_field, 'Swap these two');
    await _show(tester, _change(_beds.sublist(0, 7)));
    expect(find.text('Lines 9–10, outdated'), findsOne);
    expect(
      tester.getTopLeft(_field).dy,
      greaterThan(tester.getTopLeft(find.byType(UnifiedDiff)).dy + 100),
    );
    // The whole file emptied too.
    await _show(tester, _change(const []));
    expect(_typed(tester), 'Swap these two');
    await _show(tester, _change(['path', ..._beds]));
    expect(find.text('Lines 10–11'), findsOne);
    await _show(tester, _change(_beds.sublist(0, 7)));
    await _press(tester, 'Comment');
    final c = commentsOf('c').single;
    expect((c.quote, c.outdated), ('bed 9\nbed 10', true));
  });

  testWidgets('saved before a long diff is in, it is on its lines as they '
      'are now', (tester) async {
    viewport(tester, const Size(1000, 700));
    final mouse = await addMouse(tester);
    final beds = [for (var i = 1; i <= 2000; i++) 'a longer bed $i'];
    await tester.pumpWidget(_view(_change(beds)));
    await untilReal(
      tester,
      () => find.byType(UnifiedDiff).evaluate().isNotEmpty,
    );
    await tester.pumpAndSettle();
    await _pick(mouse, tester, 10);
    await tester.enterText(_field, 'Water this one less');
    await _show(tester, _change(['path', ...beds]));
    expect(find.text('Line 10'), findsOne); // the last diff, still shown
    await _press(tester, 'Comment');
    final c = commentsOf('c').single;
    expect((c.start, c.end, c.quote), (11, 11, 'a longer bed 10'));
    await untilReal(tester, () => find.text('Line 11').evaluate().isNotEmpty);
  });

  testWidgets('a box left for another file is on its lines when it shows '
      'again', (tester) async {
    viewport(tester, const Size(1000, 700));
    final mouse = await addMouse(tester);
    await _show(tester, _change(_beds));
    await _pick(mouse, tester, 4);
    await tester.enterText(_field, 'Too close to the wall');
    await _show(tester, _change(const ['flour'], path: 'bakery.txt'));
    expect(_field, findsNothing);
    await _show(tester, _change(['path', ..._beds]));
    expect(find.text('Line 5'), findsOne);
    await _press(tester, 'Comment');
    final c = commentsOf('c').single;
    expect((c.start, c.quote), (5, 'bed 4'));
  });

  testWidgets('a comment being changed that goes meanwhile is saved as a '
      'new, unsent one', (tester) async {
    viewport(tester, const Size(1000, 700));
    final mouse = await addMouse(tester);
    final made = _saved('1', 3, 'Prune');
    setComments('c', [made]);
    await _show(tester, _change(_beds));
    await _edit(mouse, tester);
    await tester.enterText(_field, 'Prune in March');
    await _show(tester, _change(const ['flour'], path: 'bakery.txt'));
    made.sent = true;
    setComments('c', []);
    await _show(tester, _change(_beds));
    await _press(tester, 'Comment');
    final c = commentsOf('c').single;
    expect((c.text, c.quote, c.sent), ('Prune in March', 'bed 3', false));
  });

  testWidgets('a click on other lines moves a box with text in it, and only '
      'an empty one starts anew', (tester) async {
    viewport(tester, const Size(1000, 700));
    final mouse = await addMouse(tester);
    await _show(tester, _change(_beds));
    await _pick(mouse, tester, 3);
    await tester.enterText(_field, 'Shade in the afternoon');
    await _pick(mouse, tester, 5, 7);
    expect(find.text('Lines 5–7'), findsOne);
    expect(_typed(tester), 'Shade in the afternoon');
    // The box has the keys again, as after any click on line numbers.
    expect(tester.widget<EditableText>(_field).focusNode.hasFocus, isTrue);
    await _press(tester, 'Comment');
    final c = commentsOf('c').single;
    expect((c.start, c.end, c.quote), (5, 7, 'bed 5\nbed 6\nbed 7'));
    await _pick(mouse, tester, 1);
    expect(_typed(tester), isEmpty);
  });

  testWidgets('a comment being changed moves with its new text; Cancel '
      'leaves it as it was', (tester) async {
    viewport(tester, const Size(1000, 700));
    final mouse = await addMouse(tester);
    setComments('c', [_saved('1', 3, 'Prune')]);
    await _show(tester, _change(_beds));
    await _edit(mouse, tester);
    await tester.enterText(_field, 'Prune in March');
    await _pick(mouse, tester, 6);
    expect(_typed(tester), 'Prune in March');
    await _press(tester, 'Cancel');
    var c = commentsOf('c').single;
    expect((c.start, c.quote, c.text), (3, 'bed 3', 'Prune'));
    await _edit(mouse, tester);
    await tester.enterText(_field, 'Prune in March');
    await _pick(mouse, tester, 6);
    await _press(tester, 'Save');
    c = commentsOf('c').single;
    expect((c.start, c.quote, c.text), (6, 'bed 6', 'Prune in March'));
  });

  const finish = 'Finish or cancel the comment you’re writing first';

  testWidgets("Edit on another comment leaves a box's unsaved text alone, "
      'and says so', (tester) async {
    viewport(tester, const Size(1000, 700));
    final mouse = await addMouse(tester);
    setComments('c', [_saved('1', 6, 'Prune'), _saved('2', 11, 'Weed')]);
    await _show(tester, _change(_beds));
    await _pick(mouse, tester, 9);
    await tester.enterText(_field, 'Half a thought');
    await _edit(mouse, tester);
    expect(find.text('Line 9'), findsOne);
    expect(_typed(tester), 'Half a thought');
    expect(find.text(finish), findsOne);
    await _press(tester, 'Cancel');
    // With nothing changed in it, the box goes to the next one.
    await _edit(mouse, tester);
    expect(_typed(tester), 'Prune');
    await _edit(mouse, tester);
    expect(_typed(tester), 'Weed');
  });

  testWidgets("the comments above the files keep a box's unsaved text the "
      'same way', (tester) async {
    viewport(tester, const Size(1000, 700));
    final mouse = await addMouse(tester);
    setComments('c', [_saved('1', 3, 'Prune'), _saved('2', 8, 'Weed')]);
    await tester.pumpWidget(
      themed(
        // Clear of the toast.
        const Padding(
          padding: EdgeInsets.only(top: 200),
          child: CommentsElsewhere(
            chat: 'c',
            where: 'branch',
            paths: {},
            maxHeight: 400,
          ),
        ),
      ),
    );
    await _edit(mouse, tester);
    await tester.enterText(_field, 'Prune in March');
    await _edit(mouse, tester);
    expect(_typed(tester), 'Prune in March');
    expect(find.text(finish), findsOne);
    // The one being changed goes (sent, then dropped): no box to finish.
    setComments('c', [commentsOf('c').last]);
    await tester.pumpAndSettle();
    expect(_field, findsNothing);
    await _edit(mouse, tester);
    expect(_typed(tester), 'Weed');
  });
}

/// Presses the first comment card's Edit, which shows under the pointer.
Future<void> _edit(TestGesture mouse, WidgetTester tester) async {
  await mouse.moveTo(tester.getCenter(find.byType(CommentCard).first));
  await tester.pumpAndSettle();
  await tester.tap(find.byTooltip('Edit').first);
  await tester.pumpAndSettle();
}
