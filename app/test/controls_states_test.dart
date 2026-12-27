import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/theme/contrast.dart';
import 'package:nushi/theme/theme.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'theme_sets.dart';

void main() {
  setUpAll(loadFonts);
  // Check the actual label and fill, including tints applied after the
  // underlying palette was checked. A press also sets hover.
  for (final (name, t) in everySet) {
    testWidgets('buttons keep contrast through hover and press, $name', (
      tester,
    ) async {
      const states = ['rest', 'hover', 'press'];
      final controls = <String, Widget Function(String)>{
        for (final k in ButtonKind.values)
          k.name: (label) => Button(label: label, kind: k, onPressed: () {}),
        'pill': (label) => PillButton(label: label, onPressed: () {}),
        'active': (label) =>
            PillButton(label: label, on: true, onPressed: () {}),
        'link': (label) => PillLink(label, onTap: () {}),
        for (final tone in NoteTone.values)
          'note ${tone.name}': (label) =>
              NotePill(label, tone: tone, onTap: () {}),
      };
      await tester.pumpWidget(
        themed(
          Column(
            children: [
              for (final state in states)
                ShowLook(
                  look: (
                    hover: state == 'hover',
                    pressed: state == 'press',
                    focus: false,
                  ),
                  child: Wrap(
                    children: [
                      for (final MapEntry(:key, :value) in controls.entries)
                        value('$key $state'),
                    ],
                  ),
                ),
            ],
          ),
          tokens: t,
        ),
      );
      for (final key in controls.keys) {
        final fills = <Color>{};
        for (final state in states) {
          final label = '$key $state';
          final f = find.text(label);
          final ink = tester.widget<Text>(f).style!.color!;
          final box = tester.widget<Container>(
            find.ancestor(of: f, matching: find.byType(Container)).first,
          );
          final fill = (box.decoration! as BoxDecoration).color;
          final shown = fill == null ? t.base : Color.alphaBlend(fill, t.base);
          fills.add(shown);
          expect(
            contrast(ink, shown),
            greaterThanOrEqualTo(4.5),
            reason: label,
          );
          expect(
            contrast(ink, Color(shown.toARGB32())),
            greaterThanOrEqualTo(4.5),
            reason: '$label rounded',
          );
        }
        expect(fills, hasLength(states.length), reason: key);
      }
    });
  }

  for (final t in [Tokens.light, Tokens.dark]) {
    testWidgets('Tab marks the selected row without shifting it, '
        '${t.brightness.name}', (tester) async {
      const selected = Text('General');
      await tester.pumpWidget(
        themed(
          Column(
            children: [
              Tap(
                onTap: () {},
                selected: true,
                fill: t.accentSoft,
                padding: const EdgeInsets.all(8),
                child: selected,
              ),
              Tap(onTap: () {}, child: const Text('Appearance')),
            ],
          ),
          tokens: t,
        ),
      );
      final label = find.byWidget(selected);
      final at = tester.getRect(label);
      final content = tester.element(label);
      BoxDecoration layer(DecorationPosition position) =>
          tester
                  .widgetList<DecoratedBox>(
                    find.ancestor(
                      of: label,
                      matching: find.byType(DecoratedBox),
                    ),
                  )
                  .firstWhere((box) => box.position == position)
                  .decoration
              as BoxDecoration;
      BoxBorder? ring() => layer(DecorationPosition.foreground).border;
      expect(ring(), isNull);
      await tester.sendKeyEvent(LogicalKeyboardKey.tab);
      await tester.pumpAndSettle();
      expect(
        tester.element(label),
        same(content),
        reason: 'keep menu anchors mounted',
      );
      expect(ring(), Border.all(color: t.focus, width: 2));
      expect(layer(DecorationPosition.background).color, t.accentSoft);
      expect(tester.getRect(label), at);
      await tester.sendKeyEvent(LogicalKeyboardKey.tab);
      await tester.pumpAndSettle();
      expect(tester.element(label), same(content));
      expect(ring(), isNull);
      expect(layer(DecorationPosition.background).color, t.accentSoft);
    });
  }
}
