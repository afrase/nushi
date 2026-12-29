import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/composer/config_picks.dart';
import 'package:nushi/composer/pickers.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/theme/theme.dart';

import 'fake_daemon.dart' show loadFonts;
import 'harness.dart';

// A change the chat can't take while its agent works waits in the daemon
// (ConfigOption.pending, ADR 0060): the pill shows the waiting value in
// the accent's ink with a clock in its ▾'s place, its size kept; a press
// again replaces it, the value in force cancels it; once the daemon drops
// it (set, or failed with its notice), the pill shows the daemon's value.

ConfigOption _model() => ConfigOption(
  id: 'model',
  category: 'model',
  name: 'Model',
  current: 'opus',
  values: [ConfigValue(value: 'opus', name: 'Opus 5.5')],
);

ConfigOption _effort(String current, [String pending = '']) => ConfigOption(
  id: 'effort',
  category: 'thought_level',
  name: 'Effort',
  current: current,
  pending: pending,
  values: [
    for (final (v, n) in [
      ('low', 'Low'),
      ('medium', 'Medium'),
      ('high', 'High'),
    ])
      ConfigValue(value: v, name: n),
  ],
);

ConfigOption _ultracode(String current, [String pending = '']) => ConfigOption(
  id: 'nushi:ultracode',
  name: 'Ultracode',
  category: 'ultracode',
  type: 'boolean',
  current: current,
  pending: pending,
  description: 'Standing multi-agent workflows',
);

/// The pickers over [daemon]'s options, each pick's call recorded and
/// answered at once, as the daemon answers a change it makes wait.
class _Box {
  new(this.daemon);

  List<ConfigOption> daemon;
  final calls = <String>[];
  late final picks = ConfigPicks(() => daemon);

  Widget get view => themed(
    Center(
      child: Pickers(
        options: daemon,
        picks: picks,
        onPick: (id, value) async => calls.add('$id=$value'),
      ),
    ),
  );
}

/// The model and effort pill.
Finder get _pill => find.byType(MenuField);

/// Whether the pill draws the clock (its value waits) rather than its ▾.
bool _clock(WidgetTester tester) =>
    find
        .descendant(of: _pill, matching: find.byIcon(Icons.schedule))
        .evaluate()
        .isNotEmpty &&
    find
        .descendant(of: _pill, matching: find.byIcon(Icons.keyboard_arrow_down))
        .evaluate()
        .isEmpty;

/// The colour the effort's words are drawn in.
Color? _effortInk(WidgetTester tester, String name) {
  final rich = tester.widget<RichText>(
    find.descendant(of: _pill, matching: find.byType(RichText)).first,
  );
  Color? ink;
  rich.text.visitChildren((span) {
    if (span is TextSpan && (span.text?.trim() ?? '') == name) {
      ink = span.style?.color;
    }
    return true;
  });
  return ink;
}

Future<void> _pickEffort(WidgetTester tester, String name) async {
  await tester.tap(_pill);
  await tester.pumpAndSettle();
  await tester.tap(find.text('Effort'));
  await tester.pumpAndSettle();
  await tester.tap(find.text(name).last);
  await tester.pumpAndSettle();
}

void main() {
  setUpAll(loadFonts);

  testWidgets('a waiting effort shows as the value it will be, in the '
      "accent's ink, a clock in the ▾'s place, the pill no wider", (
    tester,
  ) async {
    final box = _Box([_model(), _effort('high')]);
    await tester.pumpWidget(box.view);
    final inForce = tester.getSize(_pill);
    expect(_clock(tester), isFalse);

    box.daemon = [_model(), _effort('low', 'high')];
    await tester.pumpWidget(box.view);
    await tester.pump();
    final t = NushiTheme.of(tester.element(_pill)).t;
    expect(_clock(tester), isTrue);
    expect(_effortInk(tester, 'High'), t.accentInk);
    expect(find.textContaining('Low'), findsNothing);
    expect(
      tester.getSize(_pill),
      inForce,
      reason: 'the clock takes the ▾ room',
    );
    expect(
      find.byTooltip('Effort changes to High once the agent is done'),
      findsOne,
    );

    // The menu: Low checked (in force), High with its Queued pill.
    await tester.tap(_pill);
    await tester.pumpAndSettle();
    await tester.tap(find.text('Effort'));
    await tester.pumpAndSettle();
    expect(find.text(waitingPill), findsNWidgets(2)); // Effort's row, High's
    await tester.tapAt(Offset.zero);
    await tester.pumpAndSettle();
  });

  testWidgets('a queued model outside quick picks marks its provider, '
      'then its own row without moving the check', (tester) async {
    final option = _model()
      ..current = 'mill/one'
      ..pending = 'bakery/seven'
      ..values.clear();
    option.values.addAll([
      for (final name in ['one', 'two', 'three', 'four'])
        ConfigValue(name: name, value: 'mill/$name', group: 'mill'),
      ConfigValue(name: 'seven', value: 'bakery/seven', group: 'bakery'),
    ]);
    final box = _Box([option]);
    await tester.pumpWidget(box.view);
    await tester.tap(_pill);
    await tester.pumpAndSettle();
    expect(find.text(waitingPill), findsOne);
    expect(find.byIcon(Icons.check), findsOne);
    await tester.tap(find.text('bakery'));
    await tester.pumpAndSettle();
    expect(find.text('seven'), findsOne);
    expect(find.text(waitingPill), findsOne);
    expect(find.byIcon(Icons.check), findsNothing);
    expect(box.calls, isEmpty);
  });

  testWidgets('a waiting model under More models marks that row, and only '
      'that one', (tester) async {
    ConfigOption grains(String pending) => ConfigOption(
      id: 'model',
      category: 'model',
      name: 'Model',
      current: 'rye',
      pending: pending,
      values: [
        for (final n in ['Rye', 'Spelt', 'Wheat', 'Barley', 'Emmer'])
          ConfigValue(value: n.toLowerCase(), name: n),
      ],
    );
    Future<void> open(String pending) async {
      await tester.pumpWidget(_Box([grains(pending), _effort('low')]).view);
      await tester.tap(_pill);
      await tester.pumpAndSettle();
    }

    Future<void> close() async {
      await tester.tapAt(Offset.zero);
      await tester.pumpAndSettle();
    }

    await open('emmer'); // under More models
    expect(find.text(waitingPill), findsOne); // More models' row
    await tester.tap(find.text('More models'));
    await tester.pumpAndSettle();
    expect(find.text(waitingPill), findsNWidgets(2)); // and Emmer's
    await close();

    await open('spelt'); // one of the four: its own row, not More models'
    expect(find.text(waitingPill), findsOne);
    await tester.tap(find.text('More models'));
    await tester.pumpAndSettle();
    expect(find.text(waitingPill), findsOne);
    await close();
  });

  testWidgets('a press while a change waits replaces it at once', (
    tester,
  ) async {
    final box = _Box([_model(), _effort('low', 'high')]);
    await tester.pumpWidget(box.view);
    await _pickEffort(tester, 'Medium');
    expect(box.calls, ['effort=medium']);
    expect(_clock(tester), isTrue);
    expect(find.textContaining('Medium'), findsOne);
    // The daemon says the new value waits: the same look.
    box.daemon = [_model(), _effort('low', 'medium')];
    await tester.pumpWidget(box.view);
    await tester.pump();
    expect(_clock(tester), isTrue);
    expect(find.textContaining('Medium'), findsOne);
    await tester.pumpAndSettle(const Duration(seconds: 5));
  });

  testWidgets('the value in force cancels the wait at once', (tester) async {
    final box = _Box([_model(), _effort('low', 'high')]);
    await tester.pumpWidget(box.view);
    await _pickEffort(tester, 'Low');
    expect(box.calls, ['effort=low']);
    expect(_clock(tester), isFalse);
    expect(find.textContaining('Low'), findsOne);
    box.daemon = [_model(), _effort('low')];
    await tester.pumpWidget(box.view);
    await tester.pumpAndSettle(const Duration(seconds: 5));
    expect(_clock(tester), isFalse);
    expect(find.textContaining('High'), findsNothing);
  });

  testWidgets('a waiting change that failed: the daemon drops it and the '
      'pill shows the value in force', (tester) async {
    final box = _Box([_model(), _effort('low', 'high')]);
    await tester.pumpWidget(box.view);
    expect(_clock(tester), isTrue);
    box.daemon = [_model(), _effort('low')]; // its notice says why
    await tester.pumpWidget(box.view);
    await tester.pump();
    expect(_clock(tester), isFalse);
    expect(find.textContaining('Low'), findsOne);
    expect(find.textContaining('High'), findsNothing);
  });

  testWidgets('Ultracode waiting: a clock and its name after ⋯, struck '
      'through when it waits to turn off', (tester) async {
    Future<void> show(String current, String pending) =>
        tester.pumpWidget(_Box([_model(), _ultracode(current, pending)]).view);
    await show('false', 'true');
    expect(find.byIcon(Icons.schedule), findsOne);
    expect(
      find.byTooltip(
        'Ultracode turns on once the agent is done: no turn, background '
        'task or side chat running',
      ),
      findsOne,
    );
    expect(
      tester.widget<Text>(find.text('Ultracode')).style?.decoration,
      isNot(TextDecoration.lineThrough),
    );
    await show('true', 'false');
    expect(
      tester.widget<Text>(find.text('Ultracode')).style?.decoration,
      TextDecoration.lineThrough,
    );
    await show('true', '');
    expect(find.byIcon(Icons.schedule), findsNothing);
    expect(find.text('Ultracode'), findsOne);
  });
}
