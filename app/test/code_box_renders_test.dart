import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/composer/composer.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/main.dart';
import 'package:nushi/settings/settings.dart';

import 'composer_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';

// The prompt box's code boxes (ADR 0169): a new empty box, one with a
// language and several lines, one followed by prose, and two in a row;
// wide and narrow, dark and light. Each as the window and as the box
// cut out of it. Renders, looked at, never compared (NUSHI_RENDERS).

const _scenes = [
  ('empty', '```|'),
  (
    'language',
    'Try this for the beds:\n```python\ndef water(beds):\n'
        '    for bed in beds:\n        bed.soak(minutes=10)\n'
        '    return len(beds)|\n```',
  ),
  (
    'prose',
    '```sh\nrake --beds 3 --depth 2cm\n```\n'
        'Then leave it a day before sowing the carrots.|',
  ),
  ('two', '```\ncompost.turn()\n```\n```\nseeds.sow(rows=4)|\n```'),
];

void main() {
  setUpAll(loadFonts);

  for (final (size, sizeName) in [
    (const Size(1700, 1000), 'wide'),
    (const Size(720, 900), 'narrow'),
  ]) {
    for (final brightness in renderThemes) {
      renderTest('code boxes, $sizeName, ${brightness.name}', (tester) async {
        showDetails.value = false;
        final fake = FakeDaemon([chat('c', 'claude', 'Garden beds')]);
        final d = await openApp(
          tester,
          fake,
          size: size,
          brightness: brightness,
        );
        final field = find.descendant(
          of: find.byType(Composer),
          matching: find.byType(TextField),
        );
        await tester.tap(field);
        await tester.pump();
        final text = tester.widget<TextField>(field).controller!;
        for (final (scene, marked) in _scenes) {
          final caret = marked.indexOf('|');
          text.value = TextEditingValue(
            text: marked.replaceFirst('|', ''),
            selection: TextSelection.collapsed(offset: caret),
          );
          await tester.pump();
          if (scene == 'empty') {
            await press(tester, LogicalKeyboardKey.enter, shift: true);
          }
          await tester.pumpAndSettle();
          expect(tester.takeException(), isNull);
          final name = 'codebox_${sizeName}_${brightness.name}_$scene';
          await render(tester, find.byType(NushiApp), name);
          await render(
            tester,
            find.byType(NushiApp),
            '${name}_box',
            crop: tester.getRect(composerBox).inflate(16),
          );
        }
        await closeView(tester, d);
      }, variant: onMac);
    }
  }
  rendersOnly();
}
