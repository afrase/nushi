import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/composer/composer.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/main.dart';
import 'package:nushi/settings/settings.dart';

import 'composer_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';

// The prompt box's code boxes (ADR 0169), their fences drawn as nothing:
// a new empty box, one with a language and several lines, one with no
// language, one between two paragraphs, two in a row, the caret where a
// language is typed, and a fence still open (its backticks shown); wide
// and narrow, dark and light. Each as the window and as the box cut out
// of it. Renders, looked at, never compared (NUSHI_RENDERS). `|` marks
// the caret.

const _scenes = [
  ('empty', '```|'),
  (
    'language',
    'Try this for the beds:\n```ruby\ndef water(beds)\n'
        '  beds.each do |bed|\n    bed.soak(minutes: 10)\n'
        '  end\n  beds.size|\nend\n```',
  ),
  ('nolang', '```\ncompost.turn(days: 3)\nseeds.sow(rows: 4)|\n```'),
  (
    'prose',
    'Before sowing, rake the beds level:\n```sh\n'
        'rake --beds 3 --depth 2cm\n```\n'
        'Then leave it a day before sowing the carrots.|',
  ),
  ('two', '```\ncompost.turn()\n```\n```py\nseeds.sow(rows=4)|\n```'),
  ('slot', '```|\nharvest(rows: 4)\n```'),
  ('unclosed', 'Here is the loaf timer:\n```ruby\nputs "bake 40 min"|'),
];

void main() {
  setUpAll(loadFonts);
  setUp(() => EditableText.debugDeterministicCursor = true);
  tearDown(() => EditableText.debugDeterministicCursor = false);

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
          final caret = marked.lastIndexOf('|');
          text.value = TextEditingValue(
            text: marked.replaceRange(caret, caret + 1, ''),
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
