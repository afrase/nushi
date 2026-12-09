import 'dart:async';

import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/ask_text.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';

import 'harness.dart';

/// A dialog asking a name, its check held on [checks]' last completer.
Future<void> _open(
  WidgetTester tester,
  List<Completer<String?>> checks,
  List<String?> answers,
) async {
  await tester.pumpWidget(
    themed(
      Builder(
        builder: (context) => Button(
          label: 'Open',
          onPressed: () async => answers.add(
            await askText(
              context,
              title: 'Rename the pot',
              action: 'Rename',
              running: 'Renaming…',
              initial: 'fern-pot',
              check: (_) {
                checks.add(Completer());
                return checks.last.future;
              },
            ),
          ),
        ),
      ),
    ),
  );
  await tester.tap(find.text('Open'));
  await tester.pumpAndSettle();
  await tester.enterText(find.byType(TextField), 'blue-pot');
  await tester.pump();
}

void main() {
  testWidgets('its action says its running words while the check runs, at '
      'full strength and its width kept; a second click and Enter check '
      'once; a refusal stays in the dialog, no toast, and it can go again', (
    tester,
  ) async {
    final checks = <Completer<String?>>[];
    final answers = <String?>[];
    await _open(tester, checks, answers);
    final rename = tester.getRect(buttonLabeled('Rename'));
    final cancel = tester.getRect(buttonLabeled('Cancel'));

    await tester.tap(find.text('Rename'));
    await tester.pump();
    expect(buttonLabeled('Renaming…'), findsOne);
    expect(tester.getRect(buttonLabeled('Renaming…')), rename);
    expect(tester.getRect(buttonLabeled('Cancel')), cancel);
    await tester.tap(find.text('Renaming…'));
    await tester.showKeyboard(find.byType(TextField));
    await tester.testTextInput.receiveAction(TextInputAction.done);
    await tester.pump();
    expect(checks, hasLength(1), reason: 'one check');

    checks.last.complete('That name is taken.');
    await tester.pumpAndSettle();
    expect(find.text('That name is taken.'), findsOne, reason: 'no toast');
    // The dialog grows by the error's line; the buttons keep their sizes
    // and places in its foot.
    final after = tester.getRect(buttonLabeled('Rename'));
    final shift = after.topLeft - rename.topLeft;
    expect(after, rename.shift(shift));
    expect(tester.getRect(buttonLabeled('Cancel')), cancel.shift(shift));

    // Enter starts it too, and says so.
    await tester.showKeyboard(find.byType(TextField));
    await tester.testTextInput.receiveAction(TextInputAction.done);
    await tester.pump();
    expect(checks, hasLength(2));
    expect(buttonLabeled('Renaming…'), findsOne);
    expect(tester.getRect(buttonLabeled('Renaming…')), after);
    checks.last.complete(null);
    await tester.pumpAndSettle();
    expect(answers, ['blue-pot']);
  });

  testWidgets('a check that throws leaves the dialog to try again, its '
      'error under the field', (tester) async {
    final checks = <Completer<String?>>[];
    await _open(tester, checks, []);
    await tester.tap(find.text('Rename'));
    await tester.pump();
    checks.last.completeError(StateError('the pot cracked'));
    await tester.pumpAndSettle();
    expect(find.textContaining('the pot cracked'), findsOne);
    await tester.tap(find.text('Rename'));
    await tester.pump();
    expect(checks, hasLength(2));
    checks.last.complete(null);
    await tester.pumpAndSettle();
  });

  testWidgets('while the check runs, Cancel is off and neither Esc nor a '
      'click outside closes the dialog; it closes with the text once the '
      'check says yes', (tester) async {
    final checks = <Completer<String?>>[];
    final answers = <String?>[];
    await _open(tester, checks, answers);
    await tester.tap(find.text('Rename'));
    await tester.pump();
    expect(tester.widget<Button>(buttonLabeled('Cancel')).onPressed, isNull);
    await tester.tap(buttonLabeled('Cancel'));
    await tester.sendKeyEvent(LogicalKeyboardKey.escape);
    await tester.tapAt(const Offset(4, 4));
    await tester.pumpAndSettle();
    expect(find.text('Rename the pot'), findsOne, reason: 'still open');
    expect(answers, isEmpty);

    checks.last.complete(null);
    await tester.pumpAndSettle();
    expect(find.text('Rename the pot'), findsNothing);
    expect(answers, ['blue-pot']);
  });

  testWidgets('Cancel and Esc close it with null when no check runs', (
    tester,
  ) async {
    final answers = <String?>[];
    await _open(tester, [], answers);
    await tester.sendKeyEvent(LogicalKeyboardKey.escape);
    await tester.pumpAndSettle();
    expect(answers, [null]);
    await tester.tap(find.text('Open'));
    await tester.pumpAndSettle();
    await tester.tap(buttonLabeled('Cancel'));
    await tester.pumpAndSettle();
    expect(answers, [null, null]);
  });
}
