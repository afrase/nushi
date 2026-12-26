// The phone's inbox drawn at iPhone sizes, a small phone's and on its side
// over the keyboard, with larger text, in light and dark: nothing runs off
// an edge or sits under the home indicator. An ordinary day, with nothing
// waiting, is what's drawn (`inbox_daily_*`), with the assistant and
// without it; the rarer day with chats that need the user is on its own
// (`inbox_waiting_*`).
import 'package:flutter/rendering.dart' show RenderParagraph;
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/phone/inbox.dart';
import 'package:nushi/phone/inbox_parts.dart';
import 'package:nushi/phone/inbox_rows.dart';
import 'package:nushi/phone/keyboard.dart';
import 'package:nushi/phone/phone.dart';
import 'package:nushi/phone/phone_app.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'inbox_fixture.dart';

typedef _Screen = ({Size size, EdgeInsets insets});

final _Screen _usual = iPhones['390']!;

/// The sizes at the edges, each drawn on the ordinary day.
final Map<String, _Screen> _edges = {
  for (final MapEntry(:key, :value) in iPhones.entries)
    if (key != '390') key: value,
  '320': (size: const Size(320, 568), insets: const EdgeInsets.only(top: 20)),
};

/// The inbox of [fake] on [screen], checked to fit it.
Future<Phone> _open(
  WidgetTester tester,
  FakeDaemon fake,
  _Screen screen,
  Brightness b,
) async {
  final (:size, :insets) = screen;
  final phone = await startPhone(
    tester,
    fake,
    size: size,
    insets: insets,
    brightness: b,
    still: true,
  );
  await tester.pumpAndSettle();
  expectTextInside(tester, size.width);
  expect(
    tester.getRect(find.text('New chat')).bottom,
    lessThan(size.height - insets.bottom),
  );
  return phone;
}

Future<void> _draw(WidgetTester tester, String name) =>
    render(tester, find.byType(PhoneApp), 'inbox_$name');

/// Nothing on the screen says a chat needs the user.
void _expectCalm() {
  expect(find.byType(NeedsCard), findsNothing);
  expect(find.byType(NeedsRow), findsNothing);
  expect(find.textContaining('needs you'), findsNothing);
  expect(find.textContaining('Needs you'), findsNothing);
}

/// Pinned, then a search with the keyboard up, drawn as [name].
Future<void> _pinnedAndSearch(
  WidgetTester tester,
  Phone phone,
  Size size,
  String name,
) async {
  await tester.ensureVisible(find.text('Pinned'));
  await tester.pumpAndSettle();
  await pickTab(tester, 'Pinned');
  _expectCalm();
  expectTextInside(tester, size.width);
  await _draw(tester, 'daily_pinned_$name');

  await pickTab(tester, 'Recent');
  await searchFor(tester, 'seed');
  // The keyboard takes a bit over half of a phone on its side.
  final up = size.height * (size.width > size.height ? 0.52 : 0.4);
  phone.platform.keyboard.value = keyboardInset(
    appBottom: size.height,
    viewportTop: 0,
    viewportHeight: size.height - up,
  );
  await tester.pumpAndSettle();
  _expectCalm();
  expect(find.byType(InboxBar), findsNothing);
  expect(
    tester.getRect(find.byType(TextField)).bottom,
    lessThan(size.height - up),
    reason: 'the field clears the keyboard',
  );
  expectTextInside(tester, size.width);
  await _draw(tester, 'daily_search_$name');
  phone.platform.keyboard.value = 0;
}

void main() {
  setUpAll(loadFonts);

  for (final b in renderThemes) {
    testWidgets('an ordinary day (${b.name})', (tester) async {
      final fake = FakeDaemon(dailyChats())..assistantOn();
      final phone = await _open(tester, fake, _usual, b);
      _expectCalm();
      expect(restShown(tester), contains('assistant'));
      await _draw(tester, 'daily_390_${b.name}');
      await _pinnedAndSearch(tester, phone, _usual.size, '390_${b.name}');
      await endPhone(tester, phone);
    });

    testWidgets('an ordinary day without the assistant (${b.name})', (
      tester,
    ) async {
      final phone = await _open(tester, FakeDaemon(dailyChats()), _usual, b);
      _expectCalm();
      expect(restShown(tester), isNot(contains('assistant')));
      expect(find.text('Assistant'), findsNothing);
      await _draw(tester, 'daily_no_assistant_390_${b.name}');
      await endPhone(tester, phone);
    });

    testWidgets('a day with chats that need the user (${b.name})', (
      tester,
    ) async {
      final fake = FakeDaemon(inboxChats())..assistantOn();
      final phone = await _open(tester, fake, _usual, b);
      expect(needsShown(tester), unorderedEquals(['ask', 'allow']));
      await _draw(tester, 'waiting_390_${b.name}');
      await endPhone(tester, phone);
    });
  }

  for (final MapEntry(key: name, value: screen) in _edges.entries) {
    testWidgets('an ordinary day at $name', (tester) async {
      final fake = FakeDaemon(dailyChats())..assistantOn();
      final phone = await _open(tester, fake, screen, .light);
      _expectCalm();
      await _draw(tester, 'daily_${name}_light');
      await _pinnedAndSearch(tester, phone, screen.size, '${name}_light');
      await endPhone(tester, phone);
    });
  }

  for (final (width, scale) in const [(390.0, 1.6), (320.0, 2.0)]) {
    for (final waiting in [false, true]) {
      final day = waiting ? 'waiting' : 'daily';
      testWidgets('the inbox at $width points with text $scale times as '
          'large ($day)', (tester) async {
        tester.platformDispatcher.textScaleFactorTestValue = scale;
        addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
        final chats = waiting ? inboxChats() : dailyChats();
        final phone = await _open(tester, FakeDaemon(chats)..assistantOn(), (
          size: Size(width, 844),
          insets: EdgeInsets.zero,
        ), .light);
        if (waiting) {
          final why = find.text(NeedsWhy.answer.words);
          expect(why, findsNWidgets(2));
          for (final e in why.evaluate()) {
            final p = tester.renderObject<RenderParagraph>(
              find.descendant(
                of: find.byWidget(e.widget),
                matching: find.byType(RichText),
              ),
            );
            expect(p.maxLines, isNull, reason: 'said in full');
          }
        } else {
          _expectCalm();
        }
        await _draw(tester, '${day}_${width.toInt()}_x${scale}_light');
        await endPhone(tester, phone);
      });
    }
  }
}
