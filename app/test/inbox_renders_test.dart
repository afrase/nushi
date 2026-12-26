// The phone's inbox drawn at iPhone sizes, a small phone's and on its side
// over the keyboard, with larger text, in light and dark: nothing runs off
// an edge or sits under the home indicator.
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/phone/inbox_parts.dart';
import 'package:nushi/phone/keyboard.dart';
import 'package:nushi/phone/phone_app.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'inbox_fixture.dart';

const Map<String, ({Size size, EdgeInsets insets})> _screens = {
  ...iPhones,
  '375': (size: Size(375, 667), insets: EdgeInsets.only(top: 20)),
  '320': (size: Size(320, 568), insets: EdgeInsets.only(top: 20)),
};

void main() {
  setUpAll(loadFonts);

  for (final MapEntry(key: screen, value: (:size, :insets))
      in _screens.entries) {
    for (final b in renderThemes) {
      final name = '${screen}_${b.name}';

      testWidgets('the inbox, Pinned and a search ($name)', (tester) async {
        final fake = FakeDaemon(inboxChats())..assistantOn();
        final phone = await startPhone(
          tester,
          fake,
          size: size,
          insets: insets,
          brightness: b,
          still: true,
        );
        await tester.pumpAndSettle();
        final app = find.byType(PhoneApp);
        expectTextInside(tester, size.width);
        expect(
          tester.getRect(find.text('New chat')).bottom,
          lessThan(size.height - insets.bottom),
        );
        await render(tester, app, 'inbox_$name');

        await tester.ensureVisible(find.text('Pinned'));
        await tester.pumpAndSettle();
        await tester.tap(find.text('Pinned'));
        await tester.pumpAndSettle();
        expectTextInside(tester, size.width);
        await render(tester, app, 'inbox_pinned_$name');

        await searchFor(tester, 'seed');
        // The keyboard takes a bit over half of a phone on its side.
        final up = size.height * (size.width > size.height ? 0.52 : 0.4);
        phone.platform.keyboard.value = keyboardInset(
          appBottom: size.height,
          viewportTop: 0,
          viewportHeight: size.height - up,
        );
        await tester.pumpAndSettle();
        expect(find.byType(InboxBar), findsNothing);
        expect(
          tester.getRect(find.byType(TextField)).bottom,
          lessThan(size.height - up),
          reason: 'the field clears the keyboard',
        );
        expectTextInside(tester, size.width);
        await render(tester, app, 'inbox_search_$name');
        phone.platform.keyboard.value = 0;
        await endPhone(tester, phone);
      });
    }
  }

  for (final (width, scale) in const [(390.0, 1.6), (320.0, 2.0)]) {
    testWidgets('the inbox at $width points with text $scale times as large', (
      tester,
    ) async {
      tester.platformDispatcher.textScaleFactorTestValue = scale;
      addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
      final phone = await startPhone(
        tester,
        FakeDaemon(inboxChats())..assistantOn(),
        size: Size(width, 844),
        brightness: Brightness.light,
        still: true,
      );
      await tester.pumpAndSettle();
      expectTextInside(tester, width);
      await render(
        tester,
        find.byType(PhoneApp),
        'inbox_text_${width.toInt()}_x$scale',
      );
      await endPhone(tester, phone);
    });
  }
}
