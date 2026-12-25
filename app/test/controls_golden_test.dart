import 'package:flutter/gestures.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/theme/theme.dart';

import 'controls_test.dart' show sharedControls;
import 'fake_daemon.dart';
import 'harness.dart';

Widget _app(Tokens tokens, Widget child) => themed(child, tokens: tokens);

void main() {
  setUpAll(loadFonts);
  for (final (name, tokens) in [
    ('dark', Tokens.dark),
    ('light', Tokens.light),
  ]) {
    for (final MapEntry(key: control, value: make) in sharedControls.entries) {
      testWidgets('golden, $control at rest, hovered, focused, pressed, '
          'disabled, $name', (tester) async {
        // A card's controls are taller than the rest.
        final tall =
            control.startsWith('pill') ||
            control.startsWith('round') ||
            control == 'menu_pill';
        viewport(tester, Size(760, tall ? 80 : 72), ratio: 2);
        const states = ['rest', 'hover', 'focused', 'pressed', 'disabled'];
        await tester.pumpWidget(
          _app(
            tokens,
            Padding(
              padding: const EdgeInsets.all(10),
              child: Row(
                spacing: 16,
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  for (final s in states)
                    Column(
                      key: ValueKey(s),
                      spacing: 6,
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        make(on: s != 'disabled'),
                        Text(
                          s,
                          style: NushiTheme(tokens)
                              .ui(tokens.textMuted, size: 11),
                        ),
                      ],
                    ),
                ],
              ),
            ),
          ),
        );
        // Tab to the third (rest, hover, then focused), point at the second.
        for (var i = 0; i < 3; i++) {
          await tester.sendKeyEvent(LogicalKeyboardKey.tab);
        }
        await addMouse(
          tester,
          tester.getCenter(
            find
                .descendant(
                  of: find.byKey(const ValueKey('hover')),
                  matching: find.byType(Pressable),
                )
                .first,
          ),
        );
        // A second mouse's button down on the fourth, held (a finger
        // would turn the hover and focus highlights off).
        final pressed = tester.getCenter(
          find
              .descendant(
                of: find.byKey(const ValueKey('pressed')),
                matching: find.byType(Pressable),
              )
              .first,
        );
        final press = TestPointer(9, PointerDeviceKind.mouse, 2);
        tester.binding
          ..handlePointerEvent(press.addPointer(location: pressed))
          ..handlePointerEvent(press.down(pressed));
        await tester.pumpAndSettle();
        await expectLater(
          find.byType(Scaffold),
          matchesGoldenFile('goldens/control_${control}_$name.png'),
        );
        tester.binding
          ..handlePointerEvent(press.up())
          ..handlePointerEvent(press.removePointer());
        await tester.pumpAndSettle();
      });
    }
  }

  for (final (name, tokens) in [
    ('dark', Tokens.dark),
    ('light', Tokens.light),
  ]) {
    testWidgets('golden, a field and a checkbox on a pane and a card, $name', (
      tester,
    ) async {
      viewport(tester, const Size(600, 152), ratio: 2);
      Widget row(Color fill) => Container(
        color: fill,
        padding: const EdgeInsets.all(12),
        child: Row(
          spacing: 12,
          children: [
            const SizedBox(
              width: 150,
              child: TextField(
                decoration: InputDecoration(hintText: 'Empty', isDense: true),
              ),
            ),
            SizedBox(
              width: 150,
              child: TextField(
                controller: TextEditingController(text: 'Written'),
                enabled: false,
                decoration: const InputDecoration(isDense: true),
              ),
            ),
            Checkbox(value: false, onChanged: (_) {}),
            Checkbox(value: true, onChanged: (_) {}),
            Checkbox(value: null, tristate: true, onChanged: (_) {}),
            const Checkbox(value: true, onChanged: null),
          ],
        ),
      );
      await tester.pumpWidget(
        _app(
          tokens,
          Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [row(tokens.base), row(tokens.raised)],
          ),
        ),
      );
      // The first field has the caret, so its edge is the focus color.
      await tester.tap(find.byType(TextField).first);
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 300)); // its edge fades
      await expectLater(
        find.byType(Scaffold),
        matchesGoldenFile('goldens/control_fields_$name.png'),
      );
    });
  }

  for (final (name, tokens) in [
    ('dark', Tokens.dark),
    ('light', Tokens.light),
  ]) {
    testWidgets('golden, a tooltip with its key, ⇧ and ⌘ drawn, $name', (
      tester,
    ) async {
      viewport(tester, const Size(220, 72), ratio: 2);
      await tester.pumpWidget(
        // Without the debug banner, which would lie over it.
        themed(
          Align(
            alignment: Alignment.topLeft,
            child: Padding(
              padding: const EdgeInsets.all(8),
              child: Builder(
                builder: (context) => tooltip(
                  context,
                  withKey('Hide file tree', '⇧⌘Y'),
                  const SizedBox(width: 16, height: 16),
                ),
              ),
            ),
          ),
          tokens: tokens,
          banner: false,
        ),
      );
      tester.state<TooltipState>(find.byType(Tooltip)).ensureTooltipVisible();
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 300)); // its fade in
      // The key's symbols are the code font's: the UI font has no ⇧ or ⌘,
      // and drew them as empty boxes.
      final spans = <TextSpan>[];
      for (final r in tester.widgetList<RichText>(find.byType(RichText))) {
        r.text.visitChildren((s) {
          if (s case TextSpan(:final text?) when text.contains('⌘')) {
            spans.add(s);
          }
          return true;
        });
      }
      final key = spans.single;
      expect(key.style!.fontFamilyFallback, contains(NushiTheme.codeFont));
      // The app, whose overlay holds the tooltip.
      await expectLater(
        find.byType(MaterialApp),
        matchesGoldenFile('goldens/control_tooltip_key_$name.png'),
      );
    });
  }
}
