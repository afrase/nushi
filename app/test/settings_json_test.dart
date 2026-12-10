// Settings' JSON view (ADR 0166): the settings file in Nushi's own
// editor, as VS Code's Open Settings (JSON); saved whole with ⌘S, its
// problems under it, a change on disk never dropped, leaving it with
// unsaved edits asked about.
import 'dart:convert';

import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/changes/diff_box.dart';
import 'package:nushi/controls/controls.dart' show Button, Segmented;
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/settings/settings_json.dart';
import 'package:nushi/settings/settings_json_view.dart';
import 'package:sumi/sumi.dart' show CodeText;

import 'fake_daemon.dart';
import 'fake_desktop.dart';
import 'harness.dart';
import 'settings_harness.dart';
import 'settings_json_harness.dart';
import 'shown_source.dart' show flushWork;

void main() {
  setUpAll(loadFonts);

  testWidgets('JSON opens the file in Settings, Settings and JSON staying '
      'put, JSON picked; ⌘S saves it whole and it applies at once', (
    tester,
  ) async {
    final fake = fakeWithSize();
    final d = await jsonApp(tester, fake);
    final at = tester.getRect(jsonToggle);
    await openJson(tester);
    expect(find.text('settings.json'), findsWidgets);
    expect(tester.widget<Segmented<bool>>(jsonToggle).value, isTrue);
    expect(tester.getRect(jsonToggle), at, reason: "a toggle doesn't move");
    expect(jsonText(d), '// mine\n{\n  "terminal.fontSize": 13\n}\n');
    expect(jsonUnsaved, findsNothing);

    await typeInJson(tester, d, 2, '"chats.enterStartsNewLine": true, ');
    expect(jsonUnsaved, findsOneWidget);
    await press(tester, LogicalKeyboardKey.keyS, cmd: true);
    await tester.pumpAndSettle();
    expect(
      utf8.decode(fake.settingsSaves.single.text),
      '// mine\n{\n  "chats.enterStartsNewLine": true, '
      '"terminal.fontSize": 13\n}\n',
    );
    expect(jsonUnsaved, findsNothing);
    expect(enterStartsLine.value, isTrue, reason: 'applied at once');

    await tester.tap(rowsPick);
    await tester.pumpAndSettle();
    expect(tester.widget<Segmented<bool>>(jsonToggle).value, isFalse);
    expect(find.byType(SettingsJsonView), findsNothing);
    expect(tester.getRect(jsonToggle), at);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("a text that doesn't read is saved as written; its problem "
      'is listed by line, and a click goes there', (tester) async {
    final fake = fakeWithSize()..settingsBrokenLine = 3;
    final d = await jsonApp(tester, fake);
    await openJson(tester);
    await typeInJson(tester, d, 2, '"vim.enable": true ');
    await tester.tap(jsonSave);
    await tester.pumpAndSettle();
    expect(fake.settingsSaves, hasLength(1), reason: 'saved as written');
    expect(fake.settingsText, contains('"vim.enable": true "terminal'));
    expect(find.text('Error'), findsOneWidget);
    expect(find.text('Line 3'), findsOneWidget);
    expect(find.text('A comma is missing'), findsOneWidget);
    expect(vimKeys.value, isFalse, reason: 'the last good values stay');
    expect(
      find.textContaining('the last good settings'),
      findsNothing,
      reason: 'no toast over the list that says it',
    );
    d.settingsFile.json.controller!.goTo(0);
    await tester.tap(find.text('A comma is missing'));
    await tester.pumpAndSettle();
    expect(d.settingsFile.json.controller!.place.line, 2);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('warnings and hints are told from errors by icon and word', (
    tester,
  ) async {
    final fake = fakeWithSize()
      ..settingsProblems = [
        SettingsProblem(
          line: 2,
          kind: 'warning',
          reason: "A comma after the last item, which JSON doesn't allow",
        ),
        SettingsProblem(
          line: 3,
          key: 'chats.fooBar',
          kind: 'unknown',
          reason: "Nushi doesn't know chats.fooBar; kept as written",
        ),
        SettingsProblem(
          line: 4,
          key: 'terminal.fontSize',
          kind: 'invalid',
          reason:
              'terminal.fontSize is a number from 10 to 20; its default '
              'is used',
        ),
      ];
    final d = await jsonApp(tester, fake);
    await openJson(tester);
    expect(find.text('Warning'), findsNWidgets(2));
    expect(find.text('Hint'), findsOneWidget);
    expect(find.byIcon(Icons.warning_amber_rounded), findsNWidgets(2));
    expect(find.byIcon(Icons.info_outline), findsOneWidget);
    expect(find.text('Error'), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a change on disk is taken in while nothing is unsaved; with '
      'unsaved edits a bar offers Compare, Overwrite with mine and Use '
      'theirs', (tester) async {
    final fake = fakeWithSize();
    final d = await jsonApp(tester, fake);
    await openJson(tester);
    fake
      ..settingsText = '{\n  "terminal.fontSize": 14\n}\n'
      ..settingsChanged();
    await tester.pumpAndSettle();
    expect(jsonText(d), '{\n  "terminal.fontSize": 14\n}\n');
    expect(jsonChanged, findsNothing);

    await typeInJson(tester, d, 1, '"vim.enable": true, ');
    final mine = jsonText(d);
    fake
      ..settingsText = '{\n  "terminal.fontSize": 15\n}\n'
      ..settingsChanged();
    await tester.pumpAndSettle();
    expect(jsonChanged, findsOneWidget);
    expect(jsonText(d), mine, reason: 'nothing dropped unasked');

    expect(find.text('Changed on disk'), findsOneWidget);
    await tester.tap(find.text('Compare'));
    await tester.pumpAndSettle();
    expect(find.byType(DiffBox), findsOneWidget);
    await tester.tap(find.byTooltip('Close'));
    await tester.pumpAndSettle();

    await tester.tap(find.text('Overwrite with mine'));
    await tester.pumpAndSettle();
    expect(fake.settingsText, mine, reason: 'saved over the change');
    expect(jsonChanged, findsNothing);

    await typeInJson(tester, d, 1, '"chats.checkSpelling": false, ');
    fake
      ..settingsText = '{\n  "terminal.fontSize": 16\n}\n'
      ..settingsChanged();
    await tester.pumpAndSettle();
    await tester.tap(find.text('Use theirs'));
    await tester.pumpAndSettle();
    expect(jsonText(d), '{\n  "terminal.fontSize": 16\n}\n');
    expect(jsonUnsaved, findsNothing);
    expect(jsonChanged, findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a row changed while the JSON has unsaved edits is written, '
      'and the view says the file changed: neither is lost', (tester) async {
    final fake = fakeWithSize();
    final d = await jsonApp(tester, fake);
    await openJson(tester);
    await typeInJson(tester, d, 2, '"vim.enable": true, ');
    final mine = jsonText(d);
    // A move the user didn't make keeps the edits (a chat opened from a
    // notification), and a row changes the file meanwhile.
    d.openSettings(section: SettingsSection.general);
    await tester.pumpAndSettle();
    enterStartsLine.value = true;
    await tester.pump(const Duration(milliseconds: 250));
    await tester.pumpAndSettle();
    expect(fake.settingsValues['chats.enterStartsNewLine'], 'true');
    await openJson(tester);
    expect(jsonText(d), mine);
    expect(jsonUnsaved, findsOneWidget);
    expect(jsonChanged, findsOneWidget);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('leaving with unsaved edits asks: Cancel stays, Save saves '
      'and goes, Discard takes the file back and goes', (tester) async {
    final fake = fakeWithSize();
    final d = await jsonApp(tester, fake);
    await openJson(tester);
    await typeInJson(tester, d, 2, '"vim.enable": true, ');

    await press(tester, LogicalKeyboardKey.escape);
    await tester.pumpAndSettle();
    expect(find.text('Save your changes to settings.json?'), findsOneWidget);
    await tester.tap(find.text('Cancel'));
    await tester.pumpAndSettle();
    expect(d.settingsOpen?.json, isTrue);

    await tester.tap(find.text('Appearance'));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const ValueKey('settings-json-leave-save')));
    await tester.pumpAndSettle();
    expect(fake.settingsSaves, hasLength(1));
    expect(d.settingsOpen?.section, SettingsSection.appearance);
    expect(d.settingsOpen?.json, isFalse);

    await openJson(tester);
    await typeInJson(tester, d, 2, '"chats.checkSpelling": false, ');
    await tester.tap(rowsPick);
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const ValueKey('settings-json-discard')));
    await tester.pumpAndSettle();
    expect(d.settingsOpen?.json, isFalse);
    expect(fake.settingsSaves, hasLength(1));
    expect(d.settingsFile.json.unsaved, isFalse, reason: 'edits dropped');

    await openJson(tester);
    expect(jsonText(d), fake.settingsText, reason: 'the file taken back');
    await tester.tap(find.byIcon(Icons.close).last);
    await tester.pumpAndSettle();
    expect(d.settingsOpen, isNull, reason: 'nothing unsaved: no question');
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('no file yet: the view makes it as it opens, as VS Code does; '
      'one deleted while it shows is made again by Save', (tester) async {
    final fake = settingsFake();
    final d = await jsonApp(tester, fake);
    await openJson(tester);
    expect(fake.settingsEdits.single.edits, isEmpty, reason: 'made empty');
    expect(jsonText(d), fake.settingsText);
    expect(find.text('Not made yet'), findsNothing);
    expect(
      tester.widget<Button>(jsonSave).onPressed,
      isNull,
      reason: 'nothing to save yet',
    );

    fake.settingsDeleted();
    await tester.pumpAndSettle();
    expect(jsonText(d), settingsJsonStart);
    expect(jsonUnsaved, findsNothing);
    expect(find.text('Not made yet'), findsOneWidget);
    await tester.tap(jsonSave);
    await tester.pumpAndSettle();
    expect(fake.settingsSaves.single.baseSha256, '');
    expect(fake.settingsText, settingsJsonStart);
    expect(d.settingsFile.value!.missing, isFalse);
    expect(find.text('Not made yet'), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("a file that can't be read says why, with Show in Finder", (
    tester,
  ) async {
    final fake = fakeWithSize()..settingsUnreadable = "it isn't a plain file";
    final d = await jsonApp(tester, fake);
    await openJson(tester);
    expect(
      find.text("settings.json can't be read: it isn't a plain file."),
      findsOneWidget,
    );
    await tester.tap(find.byKey(const ValueKey('settings-json-reveal')));
    await tester.pumpAndSettle();
    expect(fakeDesktop(), [
      ['-R', '/data/User/settings.json'],
    ]);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("a broken file: the rows say they can't change until it's "
      'fixed, and Edit as JSON opens it to fix it there', (tester) async {
    final fake = fakeWithSize()..settingsBrokenAt = 4;
    final d = await jsonApp(tester, fake);
    const notice = ValueKey('settings-broken-notice');
    expect(
      find.text(
        "settings.json has an error on line 4. These settings can't change "
        "until it's fixed.",
      ),
      findsOneWidget,
    );
    await tester.tap(
      find.descendant(
        of: find.byKey(notice),
        matching: find.text('Edit as JSON'),
      ),
    );
    await tester.pumpAndSettle();
    await flushWork(tester);
    expect(find.byType(SettingsJsonView), findsOneWidget);
    expect(find.text('Line 4'), findsOneWidget);
    // Fixed here: the rows can change again.
    await typeInJson(tester, d, 1, ' ', column: 0);
    await tester.tap(jsonSave);
    await tester.pumpAndSettle();
    await tester.tap(rowsPick);
    await tester.pumpAndSettle();
    expect(find.byKey(notice), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("a file that can't be read: the rows say so, with Show in "
      'Finder', (tester) async {
    final fake = fakeWithSize()..settingsUnreadable = "it isn't a plain file";
    final d = await jsonApp(tester, fake);
    expect(
      find.text(
        "settings.json can't be read (it isn't a plain file). These "
        "settings can't change until it can.",
      ),
      findsOneWidget,
    );
    await tester.tap(find.text('Show in Finder'));
    await tester.pumpAndSettle();
    expect(fakeDesktop(), [
      ['-R', '/data/User/settings.json'],
    ]);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Default settings lists every setting read-only', (tester) async {
    final d = await jsonApp(tester, fakeWithSize());
    await openJson(tester);
    await tester.tap(find.text('Default settings'));
    await tester.pumpAndSettle();
    await flushWork(tester);
    final view = tester.widget<CodeText>(
      find.descendant(
        of: find.byKey(const ValueKey('settings-json-defaults')),
        matching: find.byType(CodeText),
      ),
    );
    expect(view.controller.readOnly, isTrue);
    expect(
      view.controller.document.text,
      contains('"terminal.fontSize": 12.5'),
    );
    expect(find.byKey(const ValueKey('settings-json-problems')), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("a daemon before the text calls: JSON doesn't open the "
      'view', (tester) async {
    settingsMoved.value = true;
    final fake = settingsFake()
      ..on(
        (input) => input is PingRequest
            ? PingResponse(apiVersion: settingsJsonApi - 1)
            : null,
      );
    final d = await fake.connect(tester);
    await pumpSettings(tester, d, SettingsSection.general);
    expect(jsonToggle, findsOneWidget, reason: 'faded, saying why');
    d.openSettings(json: true);
    await tester.pumpAndSettle();
    expect(find.byType(SettingsJsonView), findsNothing);
    expect(find.text('General'), findsWidgets, reason: 'the rows instead');
    await closeView(tester, d);
  }, variant: onMac);

  test('a key is found on its own line, at its quote', () {
    const text = '// "vim.enable": no\n{\n    "vim.enable": true\n}\n';
    expect(keyPlace(text, 'vim.enable'), (line: 2, column: 4));
    expect(keyPlace(text, 'vim'), isNull);
  });
}
