import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/motion/spinner.dart';

/// Fails when more than one [Spinner] shows on stage inside [within] (a
/// card, a dialog, a toast, a page): one wait has one moving cue, the
/// pressed control's (docs/design.md's Waiting words move). Call it with
/// the view in its running state; [reason] names the state.
void expectOneSpinner(
  WidgetTester tester,
  Finder within, {
  String reason = '',
}) {
  final spinners = find.descendant(of: within, matching: find.byType(Spinner));
  expect(
    spinners.evaluate().length,
    lessThanOrEqualTo(1),
    reason: ['one wait, one spinner', if (reason.isNotEmpty) reason].join(': '),
  );
}
