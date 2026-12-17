import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/motion/spinner.dart';
import 'package:nushi/theme/theme.dart';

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

  for (final size in ControlSize.values.where((s) => s.minWidth.isFinite)) {
    testWidgets('its own label as its running words, ${size.name}: one '
        'width at rest, running and after, and the spinner past the wait '
        "with the button's whole padding to its left", (tester) async {
      final held = Completer<void>();
      const bake = ValueKey('bake');
      await tester.pumpWidget(
        _foot(
          ControlScale(
            size: size,
            child: Button(
              key: bake,
              label: 'Bake now',
              runningLabel: 'Bake now',
              onPressed: () => held.future,
            ),
          ),
        ),
      );
      final rest = tester.getRect(find.byKey(bake));
      // The label centred in the spinner's room kept at rest.
      final words = tester.getRect(find.text('Bake now'));
      expect(words.left - rest.left, closeTo(rest.right - words.right, 0.5));
      expect(words.left - rest.left, greaterThan(size.pad));

      await tester.tap(find.text('Bake now'));
      await tester.pump();
      expect(find.byType(Spinner), findsNothing, reason: 'not before the wait');
      expect(tester.getRect(find.byKey(bake)), rest);

      await tester.pump(Waits.loading);
      expect(find.byType(Spinner), findsOne);
      expect(tester.getRect(find.byKey(bake)), rest);
      final spinner = tester.getRect(find.byType(Spinner));
      final running = tester.getRect(find.text('Bake now'));
      expect(spinner.left - rest.left, greaterThanOrEqualTo(size.pad));
      // Balanced: as much room before the spinner as after the words.
      expect(spinner.left - rest.left, closeTo(rest.right - running.right, 1));

      held.complete();
      await tester.pumpAndSettle();
      expect(find.byType(Spinner), findsNothing);
      expect(tester.getRect(find.byKey(bake)), rest);
    });
  }

  for (final (name, hint, menu) in [
    ('a key', '⏎', false),
    ('a menu arrow', null, true),
  ]) {
    testWidgets('its own label as its running words, with $name: label and '
        '$name sit as close as without running words, the spinner room at '
        'both ends of them, and the width holds as it spins', (tester) async {
      final held = Completer<void>();
      const bake = ValueKey('bake');
      const plain = ValueKey('plain');
      const size = ControlSize.regular;
      Widget button(Key key, {String? running}) => Button(
        key: key,
        label: 'Bake now',
        runningLabel: running,
        hint: hint,
        menu: menu,
        onPressed: () => held.future,
      );
      await tester.pumpWidget(
        themed(
          Align(
            alignment: Alignment.topLeft,
            child: ControlScale(
              size: size,
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  button(bake, running: 'Bake now'),
                  button(plain),
                ],
              ),
            ),
          ),
        ),
      );
      final spare = (size.text - 1 + 6) / 2;
      final rest = tester.getRect(find.byKey(bake));
      final base = tester.getRect(find.byKey(plain));
      Rect words(Key key) => tester.getRect(
        find.descendant(of: find.byKey(key), matching: find.text('Bake now')),
      );
      // Its key or ▾.
      Rect tail(Key key) => tester.getRect(
        find.descendant(
          of: find.byKey(key),
          matching: menu
              ? find.byIcon(Icons.keyboard_arrow_down)
              : find.text(hint!),
        ),
      );
      final label = words(bake);
      final bare = words(plain);
      final between = tail(plain).left - bare.right;
      expect(rest.width, closeTo(base.width + 2 * spare, 0.01));
      // Half the room before the label, half after its key or ▾, and the
      // two as close together as on a button with no running words.
      expect(
        label.left - rest.left,
        closeTo(bare.left - base.left + spare, 0.01),
      );
      expect(tail(bake).left - label.right, closeTo(between, 0.01));
      expect(
        rest.right - tail(bake).right,
        closeTo(base.right - tail(plain).right + spare, 0.01),
      );

      await tester.tap(find.byKey(bake));
      await tester.pump(Waits.loading);
      expect(find.byType(Spinner), findsOne);
      expect(tester.getRect(find.byKey(bake)), rest);
      final spinner = tester.getRect(find.byType(Spinner));
      expect(spinner.left - rest.left, closeTo(size.pad, 0.01));
      // The key or ▾ as close to the label, the padding past it.
      expect(tail(bake).left - words(bake).right, closeTo(between, 0.01));
      expect(rest.right - tail(bake).right, closeTo(size.pad, 0.01));

      held.complete();
      await tester.pumpAndSettle();
      expect(find.byType(Spinner), findsNothing);
      expect(tester.getRect(find.byKey(bake)), rest);
    });
  }

  /// Whether [of] is drawn faded, as a disabled control is.
  bool faded(WidgetTester tester, Finder of) => find
      .descendant(
        of: of,
        matching: find.byWidgetPredicate((w) => w is Opacity && w.opacity < 1),
      )
      .evaluate()
      .isNotEmpty;

  for (final (name, nulled) in [
    ('', false),
    (', its caller turning it off meanwhile', true),
  ]) {
    testWidgets('its own call shows its running words at once, at full '
        'strength, with one spinner past the wait$name; a second press '
        'does nothing; its width and Cancel stay', (tester) async {
      final held = Completer<void>();
      var calls = 0;
      var busy = false;
      const save = ValueKey('save');
      await tester.pumpWidget(
        StatefulBuilder(
          builder: (context, setState) => _foot(
            Button(
              key: save,
              label: 'Save',
              runningLabel: 'Saving…',
              onPressed: nulled && busy
                  ? null
                  : () async {
                      calls++;
                      setState(() => busy = true);
                      await held.future;
                      setState(() => busy = false);
                    },
            ),
          ),
        ),
      );
      final rest = tester.getRect(find.byKey(save));
      final cancel = tester.getRect(buttonLabeled('Cancel'));
      expect(find.text('Saving…'), findsNothing);

      await tester.tap(find.text('Save'));
      await tester.pump();
      expect(buttonLabeled('Saving…'), findsOne);
      expect(faded(tester, find.byKey(save)), isFalse);
      expect(tester.getRect(find.byKey(save)), rest);
      expect(tester.getRect(buttonLabeled('Cancel')), cancel);
      await tester.pump(Waits.loading);
      expect(find.byType(Spinner), findsOne, reason: 'the words alone');
      expect(tester.getRect(find.byKey(save)), rest);

      await tester.tap(find.text('Saving…'));
      await tester.pump();
      expect(calls, 1);

      held.complete();
      await tester.pumpAndSettle();
      expect(buttonLabeled('Save'), findsOne);
      expect(find.byType(Spinner), findsNothing);
      expect(tester.getRect(find.byKey(save)), rest);
      expect(tester.getRect(buttonLabeled('Cancel')), cancel);
    });
  }

  testWidgets("a caller's running says when its words show: a press of "
      'its own with running false is the busy look, never the words (the '
      "memory menu's Sleep, beside Restart's room)", (tester) async {
    final held = Completer<void>();
    const sleep = ValueKey('sleep');
    await tester.pumpWidget(
      _foot(
        Button(
          key: sleep,
          label: 'Sleep',
          runningLabel: 'Restarting…',
          running: false,
          onPressed: () => held.future,
        ),
      ),
    );
    final rest = tester.getRect(find.byKey(sleep));
    await tester.tap(find.text('Sleep'));
    await tester.pump();
    expect(find.text('Restarting…'), findsNothing);
    await tester.pump(Waits.loading);
    expect(find.text('Restarting…'), findsNothing);
    expect(find.byType(Spinner), findsOne, reason: 'the busy look');
    expect(tester.getRect(find.byKey(sleep)), rest);
    held.complete();
    await tester.pumpAndSettle();
  });

  testWidgets('held, a button running with no press is drawn pressed at '
      'full strength; at rest or not held, off is faded', (tester) async {
    const run = ValueKey('run');
    Widget runNow({required bool running, required bool held}) => Button(
      key: run,
      label: 'Run now',
      runningLabel: 'Run now',
      running: running,
      held: held,
      onPressed: null,
    );
    Finder faded() =>
        find.descendant(of: find.byKey(run), matching: find.byType(Opacity));
    await tester.pumpWidget(_foot(runNow(running: false, held: true)));
    final rest = tester.getRect(find.byKey(run));
    expect(faded(), findsOne, reason: 'off at rest');
    await tester.pumpWidget(_foot(runNow(running: true, held: false)));
    expect(faded(), findsOne, reason: 'a form a key submitted');
    await tester.pumpWidget(_foot(runNow(running: true, held: true)));
    expect(faded(), findsNothing);
    expect(find.byType(Spinner), findsOne);
    expect(find.text('Run now'), findsOne);
    expect(tester.getRect(find.byKey(run)), rest);
    // Still no press: a tap does nothing and no focus is taken.
    await tester.tap(find.byKey(run));
    await tester.pump();
    expect(find.byType(Spinner), findsOne);
  });

  for (final (name, label, running) in [
    (
      'longer than its own keeps the button as wide, so the button beside '
          'it stays put',
      'Reload',
      'Reloading…',
    ),
    (
      'shorter than its own keeps the button as wide while it runs',
      'Remove from queue',
      'Removing…',
    ),
  ]) {
    testWidgets('a running label $name', (tester) async {
      final held = Completer<void>();
      const run = ValueKey('run');
      await tester.pumpWidget(
        themed(
          Row(
            mainAxisAlignment: MainAxisAlignment.end,
            children: [
              Button(label: 'Next', onPressed: () {}),
              Button(
                key: run,
                label: label,
                runningLabel: running,
                onPressed: () => held.future,
              ),
            ],
          ),
        ),
      );
      final next = find.text('Next');
      final idle = tester.getRect(find.byKey(run));
      final beside = tester.getRect(next);
      await tester.tap(find.text(label));
      await tester.pump();
      expect(buttonLabeled(running), findsOne);
      expect(tester.getRect(find.byKey(run)), idle);
      expect(tester.getRect(next), beside);
      held.complete();
      await tester.pumpAndSettle();
      expect(find.text(label), findsOne);
      expect(tester.getRect(find.byKey(run)), idle);
    });
  }

  testWidgets('with a shorter running label it is as wide as its own '
      'label', (tester) async {
    await tester.pumpWidget(
      themed(
        Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Button(label: 'Remove from queue', onPressed: () {}),
            Button(
              label: 'Remove from queue',
              runningLabel: 'Removing…',
              onPressed: () async {},
            ),
          ],
        ),
      ),
    );
    final buttons = find.byType(Button);
    expect(tester.getSize(buttons.at(1)), tester.getSize(buttons.at(0)));
  });
}
