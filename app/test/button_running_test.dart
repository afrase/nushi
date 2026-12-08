import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/motion/spinner.dart';

import 'harness.dart';

/// [button] with Cancel after it, as a form's foot has them.
Widget _foot(Widget button) => themed(
  Align(
    alignment: Alignment.topLeft,
    child: Row(
      mainAxisSize: MainAxisSize.min,
      spacing: 6,
      children: [
        button,
        const Button(label: 'Cancel', onPressed: null),
      ],
    ),
  ),
);

void main() {
  for (final (name, icon) in [('words', null), ('an icon', Icons.sync)]) {
    testWidgets('a running label, with $name, shows a spinner before its '
        'words, and the button keeps its width, Cancel staying put', (
      tester,
    ) async {
      Widget save({required bool running}) => Button(
        key: const ValueKey('save'),
        label: 'Save',
        icon: icon,
        runningLabel: 'Saving…',
        running: running,
        onPressed: running ? null : () {},
      );
      await tester.pumpWidget(_foot(save(running: false)));
      final rest = tester.getRect(find.byKey(const ValueKey('save')));
      final cancel = tester.getRect(buttonLabeled('Cancel'));
      expect(find.byType(Spinner), findsNothing);
      expect(find.text('Saving…'), findsNothing);

      await tester.pumpWidget(_foot(save(running: true)));
      expect(find.byType(Spinner), findsOneWidget);
      expect(find.text('Saving…'), findsOneWidget);
      expect(buttonLabeled('Saving…'), findsOneWidget);
      expect(tester.getRect(find.byKey(const ValueKey('save'))), rest);
      expect(tester.getRect(buttonLabeled('Cancel')), cancel);
      if (icon != null) {
        expect(find.byIcon(icon), findsNothing, reason: 'in its place');
      }

      await tester.pumpWidget(_foot(save(running: false)));
      expect(find.byType(Spinner), findsNothing);
      expect(tester.getRect(find.byKey(const ValueKey('save'))), rest);
    });
  }

  testWidgets('a RunButton spins before its running words while its call '
      'runs, at the same width', (tester) async {
    final done = Completer<void>();
    await tester.pumpWidget(
      _foot(
        RunButton(
          key: const ValueKey('run'),
          label: 'Restart',
          running: 'Restarting…',
          run: () => done.future,
        ),
      ),
    );
    final rest = tester.getRect(find.byKey(const ValueKey('run')));
    await tester.tap(find.text('Restart'));
    await tester.pump();
    expect(find.text('Restarting…'), findsOneWidget);
    expect(find.byType(Spinner), findsOneWidget);
    expect(tester.getRect(find.byKey(const ValueKey('run'))), rest);
    done.complete();
    await tester.pumpAndSettle();
    expect(find.byType(Spinner), findsNothing);
    expect(tester.getRect(find.byKey(const ValueKey('run'))), rest);
  });
}
