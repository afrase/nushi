import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/loading.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/motion/spinner.dart';
import 'package:nushi/theme/theme.dart';

import 'harness.dart';

/// [busy] while the words wait, else the words alone, as a view swaps them.
Widget _line({required bool busy}) => themed(
  Align(
    alignment: Alignment.topLeft,
    child: busy
        ? const BusyWords('Checking…', key: ValueKey('line'))
        : Builder(
            builder: (context) {
              final theme = NushiTheme.of(context);
              return Text(
                'Signed in',
                key: const ValueKey('line'),
                style: theme.ui(theme.t.textMuted, size: 12),
              );
            },
          ),
  ),
);

void main() {
  testWidgets('waiting words have a spinner before them, gone with the '
      'words, and the line keeps its height', (tester) async {
    await tester.pumpWidget(_line(busy: true));
    expect(find.byType(Spinner), findsOneWidget);
    expect(
      tester.getCenter(find.byType(Spinner)).dy,
      moreOrLessEquals(tester.getCenter(find.text('Checking…')).dy, epsilon: 1),
    );
    final waiting = tester.getSize(find.byKey(const ValueKey('line'))).height;
    expect(waiting, tester.getSize(find.text('Checking…')).height);
    await tester.pumpWidget(_line(busy: false));
    expect(find.byType(Spinner), findsNothing);
    expect(tester.getSize(find.byKey(const ValueKey('line'))).height, waiting);
  });

  testWidgets('later keeps its room blank until the wait has gone on', (
    tester,
  ) async {
    await tester.pumpWidget(
      themed(
        const Align(
          alignment: Alignment.topLeft,
          child: BusyWords.later('Checking…', key: ValueKey('later')),
        ),
      ),
    );
    final room = tester.getSize(find.byKey(const ValueKey('later')));
    expect(find.byType(Spinner).hitTestable(), findsNothing);
    expect(room.height, greaterThan(0), reason: 'its room is kept');
    await tester.pump(Waits.loading);
    expect(find.byType(Spinner).hitTestable(), findsOneWidget);
    expect(tester.getSize(find.byKey(const ValueKey('later'))), room);
  });

  loadingTextTests();

  testWidgets("an updated line spins while it's asked, not after", (
    tester,
  ) async {
    Widget line(String words) => themed(
      Builder(builder: (context) => updatedText(context, words, failed: false)),
    );
    for (final words in [loadingWords, 'Updated 3m ago$refreshingWords']) {
      await tester.pumpWidget(line(words));
      expect(find.byType(Spinner), findsOneWidget, reason: words);
    }
    await tester.pumpWidget(line('Updated 3m ago'));
    expect(find.byType(Spinner), findsNothing);
  });
}

void loadingTextTests() {
  testWidgets('LoadingText spins while it waits and not once it failed', (
    tester,
  ) async {
    await tester.pumpWidget(themed(const LoadingText('Loading the files…')));
    expect(find.byType(Spinner), findsOneWidget);
    await tester.pumpWidget(
      themed(const LoadingText('Loading the files…', error: 'Not found')),
    );
    expect(find.byType(Spinner), findsNothing);
    expect(find.text('Not found'), findsOneWidget);
  });
}
