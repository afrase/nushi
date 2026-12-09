import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/toast.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/settings/account_rows.dart';

import 'harness.dart';

void main() {
  testWidgets('a token adds once: Add pressed twice, or Add after Return; '
      'a refusal shows under the fields, no toast, Add '
      'and Cancel where they were', (tester) async {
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
    await tester.enterText(find.byType(TextField), 'tok_made_up_1');
    final add = tester.getRect(buttonLabeled('Add'));
    final cancel = tester.getRect(buttonLabeled('Cancel'));

    await tester.tap(buttonLabeled('Add'));
    await tester.pump();
    await tester.tap(buttonLabeled('Add'));
    await tester.pump();
    expect(adds, hasLength(1));
    expect(tester.getRect(buttonLabeled('Add')), add);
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
    // Add after Return, while Return's add runs: Add is no press of its
    // own then, so the form's guard holds.
    await tester.tap(buttonLabeled('Add'));
    await tester.pump();
    expect(adds, hasLength(2));
    held.complete();
    await tester.pumpAndSettle();
  });
}
