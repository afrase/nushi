import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/actions/palette.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/motion/spinner.dart';

import 'harness.dart';

Widget _box({required bool busy}) => themed(
  PickBox<String>(
    rows: const [],
    rank: (rows, _) => rows,
    row: (_, r) => Text(r),
    hint: 'Open file…',
    busy: busy,
    empty: busy ? 'Listing…' : 'No file to preview matches',
  ),
);

void main() {
  testWidgets("a picker's note waiting for its rows has a spinner, gone "
      'once they are known', (tester) async {
    await tester.pumpWidget(_box(busy: true));
    expect(find.byType(Spinner), findsOneWidget);
    final height = tester.getSize(find.byType(PickBox<String>)).height;
    await tester.pumpWidget(_box(busy: false));
    expect(find.byType(Spinner), findsNothing);
    expect(tester.getSize(find.byType(PickBox<String>)).height, height);
  });
}
