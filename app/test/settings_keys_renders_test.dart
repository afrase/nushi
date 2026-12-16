// Renders of the keys in the settings file (ADR 0166's amendment of
// 2026-12-16): Settings › Keyboard shortcuts with both keys settings set
// in settings.json, Changed and the ⋯ on the page's title and on the Vim
// mode group's; and the JSON view's Problems saying what is wrong with a
// binding written by hand.
import 'package:flutter/gestures.dart' show PointerDeviceKind;
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/main.dart';
import 'package:nushi/settings/settings.dart' show settingsMoved;
import 'package:nushi/window/place.dart' show SettingsSection;

import 'fake_daemon.dart' show FakeDaemon, loadFonts;
import 'harness.dart';
import 'settings_harness.dart';
import 'settings_json_harness.dart';

void main() {
  setUpAll(loadFonts);
  rendersOnly();

  for (final (size, w) in [
    (const Size(1700, 1000), 1700),
    (const Size(720, 900), 720),
  ]) {
    for (final b in renderThemes) {
      renderTest('Keyboard shortcuts, its keys set in settings.json, $w, '
          '${b.name}', (tester) async {
        settingsMoved.value = true;
        final fake = settingsFake();
        fake.settingsValues
          ..['vim.enable'] = 'true'
          ..['keyboard.shortcuts'] = '{"pin": "Alt+Cmd+P"}'
          ..['vim.bindings'] = '{"down": ["n"]}';
        final d = await pumpSettingsApp(
          tester,
          fake,
          SettingsSection.shortcuts,
          size: size,
          brightness: b,
        );
        // The pointer on the title: its ⋯ shows.
        final mouse = await tester.createGesture(kind: PointerDeviceKind.mouse);
        await mouse.addPointer(
          location: tester.getCenter(find.text('Keyboard shortcuts').last),
        );
        await tester.pumpAndSettle();
        const more = ValueKey('setting-more keyboard.shortcuts');
        final reset = tester.getRect(
          find.byKey(const ValueKey('shortcuts-reset-all')),
        );
        // The ⋯ before Reset all, or after it where the actions go under
        // the title, which keeps its room.
        final dots = tester.getRect(find.byKey(more));
        expect(
          w == 1700 ? dots.right < reset.left : dots.left > reset.right,
          isTrue,
          reason: '$dots against $reset',
        );
        final title = find.text('Keyboard shortcuts').last;
        expect(tester.getSize(title).width, greaterThan(150), reason: 'whole');
        await render(
          tester,
          find.byType(NushiApp),
          'settings_keys_page_${w}_${b.name}',
        );
        await mouse.removePointer();

        await tester.scrollUntilVisible(
          find.text('Vim mode'),
          400,
          scrollable: find
              .ancestor(
                of: find
                    .byWidgetPredicate(
                      (w) => '${w.key}'.contains('shortcut-row-'),
                    )
                    .first,
                matching: find.byType(Scrollable),
              )
              .first,
        );
        await tester.pumpAndSettle();
        expect(
          find.byKey(const ValueKey('setting-changed vim.bindings')),
          findsOneWidget,
        );
        await render(
          tester,
          find.byType(NushiApp),
          'settings_keys_vim_${w}_${b.name}',
        );
        d.dispose();
      }, variant: onMac);

      renderTest('settings.json, a binding written by hand, $w, ${b.name}', (
        tester,
      ) async {
        final fake = FakeDaemon([])
          ..settingsText =
              '{\n'
              '  "keyboard.shortcuts": {\n'
              '    "sidebar": "Cmd+Nope",\n'
              '    "aLaterOne": "Cmd+K"\n'
              '  },\n'
              '  "vim.bindings": {"down": ["jj"]}\n'
              '}\n'
          ..settingsValues['keyboard.shortcuts'] =
              '{"sidebar":"Cmd+Nope","aLaterOne":"Cmd+K"}'
          ..settingsValues['vim.bindings'] = '{"down":["jj"]}';
        final d = await jsonApp(tester, fake, size: size, b: b);
        await openJson(tester);
        expect(find.textContaining("keyboard.shortcuts' sidebar"), findsOne);
        await render(
          tester,
          find.byType(NushiApp),
          'settings_keys_problems_${w}_${b.name}',
        );
        d.dispose();
      }, variant: onMac);
    }
  }
}
