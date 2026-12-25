// A row that is a setting of the file (ADR 0166): Changed while the file
// sets it away from its default, and a ⋯ of its own (Reset setting,
// Show in settings.json, Copy setting ID, Copy setting as JSON), the
// same on every row that is one.
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/actions/acts.dart' show pinKey;
import 'package:nushi/controls/controls.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart'
    show PingRequest, PingResponse;
import 'package:nushi/gen/settings_list.dart';
import 'package:nushi/keys/keys.dart' show keyLabel;
import 'package:nushi/settings/setting_mark.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/settings/settings_file.dart' show settingsMoreApi;
import 'package:nushi/settings/settings_rows.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'settings_harness.dart';
import 'settings_json_harness.dart';
import 'shown_source.dart' show flushWork;

/// The pages whose rows the file keeps.
const List<SettingsSection> _pages = [
  SettingsSection.general,
  SettingsSection.appearance,
  SettingsSection.shortcuts,
  SettingsSection.terminal,
  SettingsSection.connections,
  SettingsSection.history,
  SettingsSection.assistant,
  SettingsSection.github,
  SettingsSection.remote,
  SettingsSection.logs,
];

void main() {
  setUpAll(loadFonts);

  testWidgets('every setting of the list with a row has it marked, on the '
      'page its row names, and nothing else is marked', (tester) async {
    settingsMoved.value = true;
    final fake = settingsFake();
    // The bots' rows show only while findings are on.
    fake.settingsValues['github.reviewBots.showFindings'] = 'true';
    // The assistant's Offers row shows only while it is on.
    fake.assistantOn();
    // Agents messaging chats shows once the daemon says it (API 180).
    fake.settings.agentsMessageChats = true;
    // The Vim keys' group shows only while Vim mode is on.
    fake.settingsValues['vim.enable'] = 'true';
    final d = await fake.connect(tester);
    final found = <String, Set<String>>{};
    for (final s in _pages) {
      await pumpSettings(tester, d, s, size: const Size(1000, 4000));
      for (final m in tester.widgetList<SettingMarks>(
        find.byType(SettingMarks),
      )) {
        (found[m.id] ??= {}).add(s.title);
      }
    }
    for (final s in settingsList) {
      // Spelling has a row only where the system has a checker.
      if (s.id == 'chats.checkSpelling' && found[s.id] == null) continue;
      // Start at login has a row only in the installed app, whose login
      // item answers (login_item_sync_test.dart marks it).
      if (s.id == 'startup.startAtLogin' && found[s.id] == null) continue;
      // A menu's or a pane's option has no row to mark.
      if (s.noRow) {
        expect(found[s.id], isNull, reason: s.id);
        continue;
      }
      expect(found[s.id], contains(s.page), reason: '${s.id} $found');
    }
    expect(
      found.keys.toSet().difference({for (final s in settingsList) s.id}),
      isEmpty,
    );
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a changed row says Changed; its ⋯ resets it, shows it in '
      'settings.json and copies its id and its JSON', (tester) async {
    settingsMoved.value = true;
    final copied = clipboardCopies(tester);
    final fake = settingsFake();
    fake.settingsValues['chats.enterStartsNewLine'] = 'true';
    final d = await fake.connect(tester);
    await pumpSettings(tester, d, SettingsSection.general);
    const changed = ValueKey('setting-changed chats.enterStartsNewLine');
    expect(find.byKey(changed), findsOneWidget);
    expect(
      find.byKey(const ValueKey('setting-changed vim.enable')),
      findsNothing,
    );
    expect(enterStartsLine.value, isTrue);

    final more = find.byKey(
      const ValueKey('setting-more chats.enterStartsNewLine'),
    );
    final at = tester.getRect(more);
    await tester.tap(more);
    await tester.pumpAndSettle();
    await tester.tap(find.text('Copy setting ID'));
    await tester.pumpAndSettle();
    await tester.tap(more);
    await tester.pumpAndSettle();
    await tester.tap(find.text('Copy setting as JSON'));
    await tester.pumpAndSettle();
    expect(copied, [
      'chats.enterStartsNewLine',
      '"chats.enterStartsNewLine": true',
    ]);

    await tester.tap(more);
    await tester.pumpAndSettle();
    await tester.tap(find.text('Show in settings.json'));
    await tester.pumpAndSettle();
    expect(d.settingsOpen?.json, isTrue);
    expect(d.settingsOpen?.key, 'chats.enterStartsNewLine');
    await flushWork(tester);
    // The caret on the setting's line, at its quote.
    final c = d.settingsFile.json.controller!;
    expect(c.document.text, contains('"chats.enterStartsNewLine": true'));
    expect((c.place.line, c.place.column), (1, 2));
    d.openSettings(section: SettingsSection.general);
    await tester.pumpAndSettle();

    await tester.tap(more);
    await tester.pumpAndSettle();
    await tester.tap(find.text('Reset setting'));
    await tester.pumpAndSettle();
    expect(
      fake.settingsEdits.last.edits.single.key,
      'chats.enterStartsNewLine',
    );
    expect(fake.settingsEdits.last.edits.single.value, isEmpty);
    expect(enterStartsLine.value, isFalse);
    expect(find.byKey(changed), findsNothing);
    expect(tester.getRect(more), at, reason: 'the ⋯ stays put');
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("a daemon's setting and a group that is one setting are "
      'marked the same way', (tester) async {
    settingsMoved.value = true;
    final fake = settingsFake();
    fake.settingsValues
      ..['chats.sleepAfterMinutes'] = '60'
      ..['appearance.theme'] = '"tokyo-night"';
    final d = await fake.connect(tester);
    await pumpSettings(tester, d, SettingsSection.general);
    expect(
      find.byKey(const ValueKey('setting-changed chats.sleepAfterMinutes')),
      findsOneWidget,
    );
    await pumpSettings(tester, d, SettingsSection.appearance);
    expect(
      find.byKey(const ValueKey('setting-changed appearance.theme')),
      findsOneWidget,
    );
    // On a group's title the pill is the title's size: it keeps clear of
    // the card under it.
    final pill = tester.getRect(
      find.byKey(const ValueKey('setting-changed appearance.theme')),
    );
    expect(pill.height, NotePill.smallHeight);
    expect(
      tester.getRect(find.text('Mode')).top - pill.bottom,
      greaterThan(15),
    );
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a daemon before the later settings: their rows have no '
      'marks, the others keep theirs', (tester) async {
    settingsMoved.value = true;
    final fake = settingsFake()
      ..on(
        (input) => input is PingRequest
            ? PingResponse(apiVersion: settingsMoreApi - 1)
            : null,
      );
    fake.settingsValues['appearance.chatFullWidth'] = 'true';
    final d = await fake.connect(tester);
    expect(d.daemonApi, settingsMoreApi - 1);
    await pumpSettings(
      tester,
      d,
      SettingsSection.appearance,
      size: const Size(1000, 4000),
    );
    expect(find.text('Tab size'), findsOneWidget);
    expect(find.text('Changed files'), findsOneWidget);
    expect(
      find.byKey(const ValueKey('setting-more files.tabSize')),
      findsNothing,
    );
    expect(
      find.byKey(const ValueKey('setting-more changes.flatList')),
      findsNothing,
    );
    expect(
      find.byKey(const ValueKey('setting-more appearance.chatFullWidth')),
      findsOneWidget,
    );
    expect(
      find.byKey(const ValueKey('setting-changed appearance.chatFullWidth')),
      findsOneWidget,
    );
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a long label at 720: its row keeps its height and its '
      'switch its place as Changed comes and goes', (tester) async {
    final fake = settingsFake();
    final d = await jsonApp(tester, fake, size: const Size(720, 1000));
    final row = find.ancestor(
      of: find.text('Open local links in built-in browser'),
      matching: find.byType(SettingsRow),
    );
    final control = find.descendant(
      of: row,
      matching: find.byType(SettingsSwitch),
    );
    await tester.ensureVisible(control);
    await tester.pumpAndSettle();
    final (rowAt, at) = (tester.getRect(row), tester.getRect(control));
    await tester.tap(control);
    await tester.pump(const Duration(milliseconds: 250));
    await tester.pumpAndSettle();
    expect(fake.settingsValues['chats.openLocalLinksInBrowser'], 'false');
    expect(
      find.byKey(
        const ValueKey('setting-changed chats.openLocalLinksInBrowser'),
      ),
      findsOneWidget,
    );
    expect(tester.getRect(control), at, reason: "a control doesn't move");
    expect(tester.getRect(row), rowAt);
    linksInBrowserTab.value = true;
    await tester.pump(const Duration(milliseconds: 250));
    await tester.pumpAndSettle();
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a value written equal to its default is no change', (
    tester,
  ) async {
    settingsMoved.value = true;
    final fake = settingsFake();
    fake.settingsValues['vim.enable'] = 'false';
    final d = await fake.connect(tester);
    await pumpSettings(tester, d, SettingsSection.general);
    expect(
      find.byKey(const ValueKey('setting-changed vim.enable')),
      findsNothing,
    );
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Reset setting is off for a row at its default and for a '
      "file that doesn't read", (tester) async {
    settingsMoved.value = true;
    final fake = settingsFake();
    final d = await fake.connect(tester);
    Future<void> tryReset(String id) async {
      await tester.tap(find.byKey(ValueKey('setting-more $id')));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Reset setting'));
      await tester.pumpAndSettle();
      await press(tester, LogicalKeyboardKey.escape);
      await tester.pumpAndSettle();
    }

    await pumpSettings(tester, d, SettingsSection.general);
    await tryReset('vim.enable');
    expect(fake.settingsEdits, isEmpty, reason: 'at its default');

    fake
      ..settingsValues['chats.enterStartsNewLine'] = 'true'
      ..settingsBrokenAt = 4
      ..settingsChanged();
    await tester.pumpAndSettle();
    expect(
      find.byKey(const ValueKey('setting-changed chats.enterStartsNewLine')),
      findsOneWidget,
    );
    await tryReset('chats.enterStartsNewLine');
    expect(fake.settingsEdits, isEmpty, reason: "the file doesn't read");
    await closeView(tester, d);
  }, variant: onMac);
  testWidgets('the page is one setting and the Vim group another: Changed '
      "on each, and the title's ⋯ resets the page's", (tester) async {
    settingsMoved.value = true;
    final fake = settingsFake();
    fake.settingsValues
      ..['vim.enable'] = 'true'
      ..['keyboard.shortcuts'] = '{"pin": "Alt+Cmd+P"}'
      ..['vim.bindings'] = '{"down": ["n"]}';
    final d = await fake.connect(tester);
    await pumpSettings(
      tester,
      d,
      SettingsSection.shortcuts,
      size: const Size(1000, 2600),
    );
    const page = ValueKey('setting-changed keyboard.shortcuts');
    const vim = ValueKey('setting-changed vim.bindings');
    expect(find.byKey(page), findsOneWidget);
    expect(find.byKey(vim), findsOneWidget);
    // Changed sits after the page's title, on its line.
    final title = tester.getRect(find.text('Keyboard shortcuts').last);
    final pill = tester.getRect(find.byKey(page));
    expect(pill.left, greaterThan(title.right));
    expect(pill.center.dy, closeTo(title.center.dy, 2));

    final reset = tester.getRect(
      find.byKey(const ValueKey('shortcuts-reset-all')),
    );
    await tester.tap(
      find.byKey(const ValueKey('setting-more keyboard.shortcuts')),
    );
    await tester.pumpAndSettle();
    await tester.tap(find.text('Reset setting'));
    await tester.pumpAndSettle();
    expect(fake.settingsValues.containsKey('keyboard.shortcuts'), isFalse);
    expect(keyLabel(pinKey), '⌘D');
    expect(find.byKey(page), findsNothing);
    expect(find.byKey(vim), findsOneWidget, reason: 'its own setting');
    expect(
      tester.getRect(find.byKey(const ValueKey('shortcuts-reset-all'))),
      reset,
      reason: "the title's actions don't move",
    );
    await closeView(tester, d);
  }, variant: onMac);
}
