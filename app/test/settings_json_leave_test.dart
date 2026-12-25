// Settings' JSON view's unsaved edits and the ways out of it (ADR 0166):
// a menu bar action waits on the question, a quit asks too, and edits
// kept past a move the user didn't make are said and come back.
import 'dart:ui' show AppExitResponse;

import 'package:flutter/services.dart' show LogicalKeyboardKey;
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/actions/app_actions.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/settings/settings_json_view.dart';
import 'package:nushi/sidebar/sidebar_button.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'settings_json_harness.dart';

const _question = 'Save your changes to settings.json?';

void main() {
  setUpAll(loadFonts);

  testWidgets('a menu bar action over unsaved edits waits on the question: '
      'none on Cancel, run once answered', (tester) async {
    final fake = fakeWithSize();
    final d = await jsonApp(tester, fake);
    await openJson(tester);
    await typeInJson(tester, d, 2, '"vim.enable": true, ');
    final shut = sidebarShut;
    final nav = tester.state<NavigatorState>(find.byType(Navigator).first);

    runAct(nav.context, d, Act.sidebar);
    await tester.pumpAndSettle();
    expect(find.text(_question), findsOneWidget);
    expect(sidebarShut, shut, reason: 'not run before the answer');
    await tester.tap(find.text('Cancel'));
    await tester.pumpAndSettle();
    expect(sidebarShut, shut, reason: 'not run on Cancel');
    expect(d.settingsOpen?.json, isTrue);

    runAct(nav.context, d, Act.sidebar);
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const ValueKey('settings-json-discard')));
    await tester.pumpAndSettle();
    expect(d.settingsOpen, isNull);
    expect(sidebarShut, !shut, reason: 'run once answered');
    toggleSidebar();
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("edits kept past a move the user didn't make say Unsaved by "
      'the button, and ⌘, opens them again', (tester) async {
    final fake = fakeWithSize();
    final d = await jsonApp(tester, fake);
    await openJson(tester);
    await typeInJson(tester, d, 2, '"vim.enable": true, ');
    final mine = jsonText(d);

    d.openSettings(section: SettingsSection.general);
    await tester.pumpAndSettle();
    expect(find.byType(SettingsJsonView), findsNothing);
    expect(
      find.byKey(const ValueKey('settings-json-kept')),
      findsOneWidget,
      reason: 'said beside the segment that leads to them',
    );
    d.go(d.place); // a chat picked: Settings shuts, nothing asked
    await tester.pumpAndSettle();
    expect(d.settingsOpen, isNull);

    d.toggleSettings();
    await tester.pumpAndSettle();
    expect(find.byType(SettingsJsonView), findsOneWidget);
    expect(jsonText(d), mine);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Save in the question refused by a change the watch has not '
      'said yet says why, and the question stays', (tester) async {
    final fake = fakeWithSize();
    final d = await jsonApp(tester, fake);
    await openJson(tester);
    await typeInJson(tester, d, 2, '"vim.enable": true, ');
    final mine = jsonText(d);
    await tester.tap(rowsPick);
    await tester.pumpAndSettle();
    // Another editor's save, its watch not in yet.
    fake.settingsText = '{\n  "terminal.fontSize": 18\n}\n';
    await tester.tap(find.byKey(const ValueKey('settings-json-leave-save')));
    await tester.pumpAndSettle();
    expect(find.text(_question), findsOneWidget);
    expect(
      find.text(
        'settings.json changed on disk. Choose Compare, Overwrite file or '
        'Discard my edits.',
      ),
      findsOneWidget,
    );
    expect(fake.settingsText, '{\n  "terminal.fontSize": 18\n}\n');
    await tester.tap(find.text('Cancel'));
    await tester.pumpAndSettle();
    expect(jsonText(d), mine);
    expect(jsonChanged, findsOneWidget);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a quit while leaving asks waits on that question, not a '
      'second one over it', (tester) async {
    final fake = fakeWithSize();
    final d = await jsonApp(tester, fake);
    await openJson(tester);
    await typeInJson(tester, d, 2, '"vim.enable": true, ');
    final mine = jsonText(d);

    await press(tester, LogicalKeyboardKey.escape);
    await tester.pumpAndSettle();
    var quit = tester.binding.handleRequestAppExit();
    await tester.pumpAndSettle();
    expect(find.text(_question), findsOneWidget);
    await tester.tap(find.text('Cancel'));
    await tester.pumpAndSettle();
    expect(find.text(_question), findsNothing);
    expect(await quit, AppExitResponse.cancel);
    expect(d.settingsOpen?.json, isTrue);

    await press(tester, LogicalKeyboardKey.escape);
    await tester.pumpAndSettle();
    quit = tester.binding.handleRequestAppExit();
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const ValueKey('settings-json-leave-save')));
    await tester.pumpAndSettle();
    expect(find.text(_question), findsNothing);
    expect(await quit, AppExitResponse.exit);
    expect(fake.settingsText, mine);
    expect(d.settingsOpen, isNull);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('quitting with unsaved edits asks; Cancel stays, Save saves '
      'and quits', (tester) async {
    final fake = fakeWithSize();
    final d = await jsonApp(tester, fake);
    await openJson(tester);
    await typeInJson(tester, d, 2, '"vim.enable": true, ');
    final mine = jsonText(d);

    var quit = tester.binding.handleRequestAppExit();
    await tester.pumpAndSettle();
    expect(find.text(_question), findsOneWidget);
    await tester.tap(find.text('Cancel'));
    await tester.pumpAndSettle();
    expect(await quit, AppExitResponse.cancel);
    expect(fake.settingsSaves, isEmpty);

    quit = tester.binding.handleRequestAppExit();
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const ValueKey('settings-json-leave-save')));
    await tester.pumpAndSettle();
    expect(await quit, AppExitResponse.exit);
    expect(fake.settingsText, mine);
    await closeView(tester, d);
  }, variant: onMac);
}
