import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/settings/account_rows.dart';

import 'fake_daemon.dart' show loadFonts;
import 'harness.dart';

void main() {
  setUpAll(loadFonts);

  testWidgets('a token adds once: Add pressed twice, or Add after Return, '
      'which shows Add off and Adding…; a refusal shows under the fields, '
      'no toast, Add and Cancel where they were', (tester) async {
    final adds = <List<String>>[];
    var held = Completer<void>();
    await tester.pumpWidget(
      themed(
        Align(
          alignment: Alignment.topLeft,
          child: SizedBox(
            width: 520,
            child: TokenForm(
              title: 'Add a token',
              fields: const [TokenField('Token', 'tok_…', secret: true)],
              tokensPage: Uri.parse('https://example.com/tokens'),
              onCancel: () {},
              onAdd: (text) {
                adds.add(text);
                return held.future;
              },
            ),
          ),
        ),
      ),
    );
    expect(
      find.text(
        'Kept in your keychain. Your other programs, agents included, can '
        'read it there.',
      ),
      findsOne,
    );
    await tester.enterText(find.byType(TextField), 'tok_made_up_1');
    await render(tester, find.byType(TokenForm), 'token_form');
    final add = tester.getRect(buttonLabeled('Add'));
    final cancel = tester.getRect(buttonLabeled('Cancel'));

    await tester.tap(buttonLabeled('Add'));
    await tester.pump();
    await tester.tap(buttonLabeled('Adding…'));
    await tester.pump();
    expect(adds, hasLength(1));
    expect(tester.getRect(buttonLabeled('Adding…')), add);
    expect(tester.getRect(buttonLabeled('Cancel')), cancel);
    held.completeError(StateError('that token was refused'));
    await tester.pumpAndSettle();
    expect(find.textContaining('that token was refused'), findsOne);
    expect(find.byType(ToastLine), findsNothing);
    final shift = tester.getRect(buttonLabeled('Add')).topLeft - add.topLeft;
    expect(tester.getRect(buttonLabeled('Add')), add.shift(shift));
    expect(tester.getRect(buttonLabeled('Cancel')), cancel.shift(shift));

    held = Completer<void>();
    await tester.showKeyboard(find.byType(TextField));
    await tester.testTextInput.receiveAction(TextInputAction.done);
    await tester.pump();
    // While Return's add runs, Add says so and is off, in its place (the
    // error gone, the foot back where it was).
    final adding = buttonLabeled('Adding…');
    expect(adding, findsOne);
    expect(tester.widget<Button>(adding).onPressed, isNull);
    expect(tester.getRect(adding), add);
    expect(tester.getRect(buttonLabeled('Cancel')), cancel);
    await tester.tap(adding);
    await tester.pump();
    expect(adds, hasLength(2));
    held.complete();
    await tester.pumpAndSettle();
  });
}
