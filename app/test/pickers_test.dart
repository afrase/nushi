import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/composer/config_picks.dart';
import 'package:nushi/composer/pickers.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/settings/settings.dart';

import 'harness.dart';

void main() {
  testWidgets('short labels keep providers and account paths distinct, '
      'and a pick keeps Ante’s exact value', (tester) async {
    ConfigValue grain(String group, String path) =>
        ConfigValue(group: group, name: path, value: '$group\u001f$path');
    const rye = 'accounts/mill/models/rye';
    const other = 'accounts/farm/models/rye';
    const route = 'accounts/mill/routers/oat';
    final model = ConfigOption(
      id: 'model',
      category: 'model',
      current: 'openai\u001f$rye',
      values: [
        grain('openai', rye),
        grain('openai', other),
        grain('openai', route),
        grain('OpenAI', rye),
      ],
    );
    final picks = ConfigPicks(() => [model]);
    addTearDown(picks.dispose);
    addTearDown(() => recentModels.value = []);
    final chosen = <String>[];
    await tester.pumpWidget(
      themed(
        Center(
          child: Pickers(
            options: [model],
            picks: picks,
            onPick: (id, value) async => chosen.add(value),
          ),
        ),
      ),
    );
    await tester.tap(find.byType(MenuField));
    await tester.pumpAndSettle();
    expect(find.text('openai'), findsWidgets);
    expect(find.text('OpenAI'), findsWidgets);
    expect(find.text(rye), findsOne);
    expect(find.text(other), findsOne);
    expect(find.text('rye'), findsOne);
    expect(find.text('oat (Router)'), findsOne);
    expect(find.byTooltip('openai/$route'), findsOne);
    await tester.enterText(find.byType(TextField), 'oat (Router)');
    await tester.pumpAndSettle();
    expect(find.text('oat (Router)').hitTestable(), findsWidgets);
    expect(find.byTooltip('openai/$route'), findsOne);
    await tester.enterText(find.byType(TextField), 'openai/$route');
    await tester.pumpAndSettle();
    expect(find.text('rye'), findsNothing);
    await tester.tap(find.text('oat (Router)'));
    await tester.pumpAndSettle();
    expect(chosen, ['openai\u001f$route']);
    expect(recentModels.value.first, chosen.single);
    await tester.pump(const Duration(seconds: 1));
  });

  testWidgets('Ultracode shows beside the pickers while on, and is in ⋯', (
    tester,
  ) async {
    Future<void> pick(String current) async {
      await tester.pumpWidget(
        themed(
          Pickers(
            options: [
              ConfigOption(
                id: 'model',
                category: 'model',
                current: 'opus',
                values: [ConfigValue(value: 'opus', name: 'Opus 5.5')],
              ),
              ConfigOption(
                id: 'nushi:ultracode',
                name: 'Ultracode',
                category: 'ultracode',
                type: 'boolean',
                current: current,
                description: 'Standing multi-agent workflows',
              ),
            ],
            onPick: (id, value) async {},
            picks: ConfigPicks(() => const []),
          ),
        ),
      );
    }

    await pick('false');
    expect(find.text('Ultracode'), findsNothing);
    await pick('true');
    expect(find.text('Ultracode'), findsOneWidget);
    await tester.tap(find.byType(MenuIcon));
    await tester.pumpAndSettle();
    // Its row: the option, and its value dimmed at its end.
    final row = find.ancestor(
      of: find.text('On'),
      matching: find.byType(SubmenuButton),
    );
    expect(
      find.descendant(of: row, matching: find.text('Ultracode')),
      findsOneWidget,
    );
  });

  testWidgets('the model menu puts the models picked last first', (
    tester,
  ) async {
    var current = 'a';
    final names = {
      for (final v in 'abcdef'.split('')) v: 'Model ${v.toUpperCase()}',
    };
    Future<void> show() => tester.pumpWidget(
      themed(
        Pickers(
          options: [
            ConfigOption(
              id: 'model',
              category: 'model',
              current: current,
              values: [
                for (final MapEntry(:key, :value) in names.entries)
                  ConfigValue(value: key, name: value),
              ],
            ),
          ],
          onPick: (id, value) async => current = value,
          picks: ConfigPicks(() => const []),
        ),
      ),
    );
    Future<List<String>> top() async {
      await tester.tap(find.text(names[current]!).first);
      await tester.pumpAndSettle();
      // The menu's rows, top to bottom (the field's own label aside).
      double y(String n) => tester.getTopLeft(find.text(n).last).dy;
      return [
        for (final n in names.values)
          if (find.text(n).evaluate().length > (n == names[current] ? 1 : 0)) n,
      ]..sort((a, b) => y(a).compareTo(y(b)));
    }

    await show();
    expect(await top(), ['Model A', 'Model B', 'Model C', 'Model D']);
    // Model F, from More models, then back to A: both lead.
    await tester.tap(find.text('More models'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Model F'));
    await tester.pumpAndSettle();
    await show();
    expect(recentModels.value, ['f']);
    await tester.tap(find.text('Model F').first);
    await tester.pumpAndSettle();
    await tester.tap(find.text('Model A').last);
    await tester.pumpAndSettle();
    await show();
    expect(recentModels.value, ['a', 'f']);
    expect(await top(), ['Model A', 'Model F', 'Model B', 'Model C']);
  });
}
