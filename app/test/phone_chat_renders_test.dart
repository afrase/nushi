// The phone's chat screen whole, on an ordinary conversation and on what
// asks more of it: small and large phones, one on its side, large text,
// the keyboard up, a turn with every kind of row, and the cards that wait.
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/phone/phone_app.dart';

import 'fake_daemon.dart' show loadFonts;
import 'harness.dart';
import 'phone_chat_fixture.dart';

const Map<String, ({Size size, EdgeInsets insets})> _screens = {
  ...iPhones,
  '320': (size: Size(320, 568), insets: EdgeInsets.only(top: 20)),
};

Future<void> _draw(WidgetTester tester, String name) async {
  await render(tester, find.byType(PhoneApp), 'chat_$name');
}

void main() {
  setUpAll(loadFonts);

  for (final b in renderThemes) {
    for (final (name, items) in [
      ('daily', fernItems()),
      ('tools', fernToolItems()),
      ('question', [...fernItems().take(6), fernQuestion()]),
      ('permission', [...fernItems().take(6), fernPermission()]),
      ('questions', [...fernItems().take(6), fernQuestions()]),
    ]) {
      testWidgets('$name at 390, ${b.name}', (tester) async {
        final (:size, :insets) = _screens['390']!;
        final waits = name != 'daily' && name != 'tools';
        final (phone, _) = await openFern(
          tester,
          c: fernChat(status: waits ? fernWaits() : null),
          items: items,
          size: size,
          insets: insets,
          brightness: b,
        );
        // Its code scrolls sideways.
        if (name != 'tools') expectTextInside(tester, size.width);
        await _draw(tester, '${name}_390_${b.name}');
        if (name == 'question') {
          await tester.tap(find.text('Wait for the next run'));
          await tester.pumpAndSettle();
          await _draw(tester, 'question_picked_390_${b.name}');
        }
        await endPhone(tester, phone);
      });
    }
  }

  for (final (name, scale) in const [
    ('320', 1.0),
    ('320', 2.0),
    ('390', 1.6),
    ('430', 1.0),
    ('landscape', 1.0),
    ('landscape', 1.6),
  ]) {
    for (final (kind, items) in [
      ('daily', fernItems()),
      ('question', [...fernItems().take(6), fernQuestion()]),
      ('permission', [...fernItems().take(6), fernPermission()]),
    ]) {
      final at = scale == 1 ? name : '${name}_x$scale';
      testWidgets('$kind at $at', (tester) async {
        final (:size, :insets) = _screens[name]!;
        final (phone, _) = await openFern(
          tester,
          c: fernChat(status: kind == 'daily' ? null : fernWaits()),
          items: items,
          size: size,
          insets: insets,
          scale: scale,
        );
        expectTextInside(tester, size.width);
        await _draw(tester, '${kind}_$at');
        if (kind == 'daily') {
          // The keyboard takes a bit over half of a phone on its side.
          phone.platform.keyboard.value =
              (size.height * (size.width > size.height ? 0.52 : 0.4))
                  .roundToDouble();
          await tester.pumpAndSettle();
          expectTextInside(tester, size.width);
          await _draw(tester, 'daily_keyboard_$at');
          phone.platform.keyboard.value = 0;
          await tester.pumpAndSettle();
        }
        await endPhone(tester, phone);
      });
    }
  }
}
