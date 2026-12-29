@TestOn('browser')
library;

import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/composer/config_picks.dart';
import 'package:nushi/composer/pickers.dart';
import 'package:nushi/controls/browser_line_web.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/phone/inbox_parts.dart';
import 'package:nushi/phone/new_chat_screen.dart';
import 'package:nushi/phone/pair_screen.dart';
import 'package:nushi/phone/phone.dart';
import 'package:nushi/phone/platform.dart';
import 'package:nushi/phone/start_bar.dart';
import 'package:nushi/phone/ui.dart';
import 'package:nushi/settings/settings.dart' show recentModels;
import 'package:web/web.dart' as web;

import '../fake_daemon.dart';
import 'phone_editing.dart';

void main() {
  setUpAll(loadPhoneStyles);

  testWidgets(
    'search keeps a backwards selection, Search dismisses just the keyboard',
    (tester) async {
      final query = TextEditingController();
      final focus = FocusNode();
      addTearDown(query.dispose);
      addTearDown(focus.dispose);
      var closed = false;
      await showPhonePage(
        tester,
        Scaffold(
          body: InboxSearch(
            controller: query,
            focusNode: focus,
            onClose: () => closed = true,
          ),
        ),
      );
      final input = mountLine(tester);
      expect(input.enterKeyHint, 'search');
      expect(input.getAttribute('autocorrect'), 'off');
      expect(focus.hasFocus, isTrue);
      await focusEditor(tester, input);
      input
        ..value = '🌿 water'
        ..dispatchEvent(web.Event('input'))
        ..setSelectionRange(3, 8, 'backward');
      tester.view.viewInsets = const FakeViewPadding(bottom: 300);
      await tester.pumpAndSettle();
      expect(
        (input.selectionStart, input.selectionEnd, input.selectionDirection),
        (3, 8, 'backward'),
      );
      enterIn(input);
      await tester.pump();
      expect(focus.hasFocus, isFalse);
      expect(query.text, '🌿 water');
      expect(closed, isFalse);
      await focusEditor(tester, input);
      await tester.sendKeyEvent(LogicalKeyboardKey.escape);
      expect(closed, isTrue);
      await tester.pumpWidget(const SizedBox());
    },
  );

  testWidgets(
    'the menu filter stays touchable and picks only after composition',
    (tester) async {
      final picks = <int>[];
      await showPhonePage(
        tester,
        Scaffold(
          body: Center(
            child: MenuField(
              label: const Text('Models'),
              entries: [
                for (var i = 0; i < 24; i++)
                  MenuEntry('Sprout $i', onPick: () => picks.add(i)),
              ],
            ),
          ),
        ),
      );
      await tester.tap(find.text('Models'));
      await tester.pumpAndSettle();
      expect(openMenus.value, greaterThan(0));
      final input = mountLine(tester);
      expect(input.style.pointerEvents, 'auto');
      expect(input.getAttribute('autocorrect'), 'off');
      expect(web.document.activeElement, isNot(input));
      await focusEditor(tester, input);
      input
        ..value = 'sprout 23'
        ..dispatchEvent(web.Event('input'));
      tester.view.viewInsets = const FakeViewPadding(bottom: 320);
      await tester.pumpAndSettle();
      expect(find.text('Sprout 23'), findsOneWidget);
      expect(find.text('Sprout 10'), findsNothing);
      await tester.sendKeyEvent(LogicalKeyboardKey.escape);
      await tester.pumpAndSettle();
      expect(input.value, isEmpty);
      input
        ..dispatchEvent(web.Event('compositionstart'))
        ..value = 'sprout 1'
        ..dispatchEvent(web.Event('input'));
      enterIn(input);
      await tester.sendKeyEvent(LogicalKeyboardKey.enter);
      input.dispatchEvent(web.Event('compositionend'));
      enterIn(input, code: 229);
      await tester.pumpAndSettle();
      expect(picks, isEmpty);
      await tester.sendKeyEvent(LogicalKeyboardKey.arrowDown);
      enterIn(input);
      await tester.pumpAndSettle();
      expect(picks, [10]);
      expect(find.byType(BrowserLine), findsNothing);
    },
  );

  testWidgets('provider search takes digits and picks only a matching model', (
    tester,
  ) async {
    final model = ConfigOption(
      id: 'model',
      category: 'model',
      current: 'garden/sprout',
      values: [
        ConfigValue(group: 'garden', name: 'Sprout', value: 'garden/sprout'),
        ConfigValue(group: 'grove', name: 'Sprout 2', value: 'grove/sprout-2'),
      ],
    );
    final picks = ConfigPicks(() => [model]);
    addTearDown(picks.dispose);
    addTearDown(() => recentModels.value = []);
    final chosen = <String>[];
    await showPhonePage(
      tester,
      Scaffold(
        body: Center(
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
    final input = mountLine(tester);
    expect(input.placeholder, 'Search models or providers');
    expect(input.style.pointerEvents, 'auto');
    expect(input.getAttribute('autocorrect'), 'off');
    await focusEditor(tester, input);
    await tester.sendKeyEvent(LogicalKeyboardKey.digit1, character: '1');
    input
      ..value = '1'
      ..dispatchEvent(web.Event('input'));
    await tester.pumpAndSettle();
    expect(find.text('No match'), findsOneWidget);
    enterIn(input);
    await tester.pumpAndSettle();
    expect(chosen, isEmpty);
    await tester.sendKeyEvent(LogicalKeyboardKey.escape);
    await tester.pumpAndSettle();
    expect(input.value, isEmpty);
    input
      ..value = 'grove 2'
      ..dispatchEvent(web.Event('input'));
    tester.view.viewInsets = const FakeViewPadding(bottom: 302);
    await tester.pumpAndSettle();
    expect(
      tester.getRect(find.text('Sprout 2')).bottom,
      lessThanOrEqualTo(844 - 302),
    );
    enterIn(input, code: 229);
    expect(chosen, isEmpty);
    enterIn(input);
    await tester.pumpAndSettle();
    expect(chosen, ['grove/sprout-2']);
    expect(find.byType(BrowserLine), findsNothing);
    await tester.pump(const Duration(seconds: 1));
  });

  testWidgets('a folder picked instead of the typed path clears the input', (
    tester,
  ) async {
    final daemon = Daemon(transport: FakeDaemon([]), remote: true);
    addTearDown(daemon.dispose);
    final phone = Phone(PhonePlatform())..daemon = daemon;
    await showPhonePage(tester, NewChatScreen(phone, folder: '/garden/roses'));
    final input = mountLine(tester);
    expect(input.getAttribute('autocorrect'), 'off');
    String folder() => tester.widget<StartBar>(find.byType(StartBar)).folder;
    input
      ..value = ' /garden/lilies '
      ..dispatchEvent(web.Event('input'));
    await tester.pumpAndSettle();
    expect(folder(), '/garden/lilies');
    await tester.tap(find.text('roses'));
    await tester.pumpAndSettle();
    expect(folder(), '/garden/roses');
    expect(input.value, isEmpty);
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets(
    'pairing uses the edited name and keeps the link out of spelling',
    (tester) async {
      final phone = Phone(PhonePlatform());
      final keyboard = ValueNotifier(0.0);
      addTearDown(keyboard.dispose);
      await showPhonePage(tester, PairScreen(phone), keyboard: keyboard);
      final name = mountLine(tester);
      final link = mountArea(tester);
      expect(name.value, 'Web browser');
      name
        ..value = 'Potting shed'
        ..dispatchEvent(web.Event('input'));
      expect(link.getAttribute('aria-label'), 'Pairing link');
      expect(link.placeholder, 'Paste pairing link');
      expect(link.autocomplete, 'off');
      expect(link.getAttribute('autocorrect'), 'off');
      expect(link.getAttribute('autocapitalize'), 'off');
      final pair = find.widgetWithText(PhoneButton, 'Pair');
      expect(tester.widget<PhoneButton>(pair).onTap, isNull);
      await focusEditor(tester, link);
      expect(link.spellcheck, isFalse);
      link
        ..value = 'a pasted link'
        ..dispatchEvent(web.Event('input'));
      await tester.pumpAndSettle();
      expect(tester.widget<PhoneButton>(pair).onTap, isNotNull);
      expect(name.value, 'Potting shed');
      keyboard.value = 475;
      await tester.pumpAndSettle();
      final height = tester.getSize(find.byType(HtmlElementView).last).height;
      // From the QR link handler, not an edit in the field.
      phone.platform.onPairLink!('a\nb\nc\nd');
      await tester.pumpAndSettle();
      expect(link.value, 'a\nb\nc\nd');
      expect(
        tester.getSize(find.byType(HtmlElementView).last).height,
        closeTo(height + 2 * 16.1 * 1.4, .01),
      );
      expect(
        tester.getRect(find.byType(HtmlElementView).last).bottom,
        lessThanOrEqualTo(844 - keyboard.value),
      );
      link
        ..value = ''
        ..dispatchEvent(web.Event('input'));
      await tester.pumpAndSettle();
      expect(tester.widget<PhoneButton>(pair).onTap, isNull);
      await tester.pumpWidget(const SizedBox());
    },
  );
}
