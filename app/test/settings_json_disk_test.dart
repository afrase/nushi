// Settings' JSON view and the file on disk (ADR 0166): what the editor
// holds is what its next save is checked against, whatever the daemon
// or another editor did to the file meanwhile.
import 'dart:async';
import 'dart:convert';

import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'settings_harness.dart';
import 'settings_json_harness.dart';

void main() {
  setUpAll(loadFonts);

  testWidgets('a save the daemon adds to (its one-time move) is read '
      'again, so the next save keeps what was added', (tester) async {
    final fake = fakeWithSize();
    fake.on((input) {
      if (input is! SaveSettingsTextRequest || fake.settingsSaves.length > 1) {
        return null;
      }
      // The daemon's move adds the old settings to the first good save,
      // the watch telling first, as it usually does.
      fake
        ..settingsText =
            '{\n  "terminal.fontSize": 14,\n  "logs.debugLines": true\n}\n'
        ..settingsValues['logs.debugLines'] = 'true'
        ..settingsChanged();
      return SaveSettingsTextResponse(file: fake.settingsFile());
    });
    final d = await jsonApp(tester, fake);
    await openJson(tester);
    await typeInJson(tester, d, 2, ' ', column: 22);
    await press(tester, LogicalKeyboardKey.keyS, cmd: true);
    await tester.pumpAndSettle();
    expect(jsonText(d), contains('"logs.debugLines": true'));
    expect(jsonUnsaved, findsNothing);

    await typeInJson(tester, d, 1, '"vim.enable": true, ');
    await press(tester, LogicalKeyboardKey.keyS, cmd: true);
    await tester.pumpAndSettle();
    expect(fake.settingsSaves, hasLength(2));
    expect(fake.settingsText, contains('"logs.debugLines": true'));
    expect(jsonChanged, findsNothing, reason: 'saved on the text it held');
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a byte order mark and CRLF line ends are kept through a '
      'save, out of the editor', (tester) async {
    final fake = settingsFake()
      ..settingsText = '﻿// mine\r\n{\r\n  "terminal.fontSize": 13\r\n}\r\n';
    fake.settingsValues['terminal.fontSize'] = '13';
    final d = await jsonApp(tester, fake);
    await openJson(tester);
    expect(jsonText(d), startsWith('// mine\r\n'));
    await typeInJson(tester, d, 2, ' ', column: 22);
    await press(tester, LogicalKeyboardKey.keyS, cmd: true);
    await tester.pumpAndSettle();
    expect(fake.settingsSaves.single.text.take(3), [0xEF, 0xBB, 0xBF]);
    expect(fake.settingsText, startsWith('﻿// mine\r\n{\r\n'));

    await typeInJson(tester, d, 2, ' ', column: 22);
    await press(tester, LogicalKeyboardKey.keyS, cmd: true);
    await tester.pumpAndSettle();
    expect(fake.settingsSaves, hasLength(2));
    expect(jsonChanged, findsNothing, reason: 'saved on the text it held');
    expect(jsonUnsaved, findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("a file that couldn't be read is read again once it can be, "
      'the same text back too', (tester) async {
    final fake = fakeWithSize();
    final d = await jsonApp(tester, fake);
    await openJson(tester);
    final text = jsonText(d);
    fake
      ..settingsUnreadable = 'Nushi has no permission to read it'
      ..settingsChanged();
    await tester.pumpAndSettle();
    expect(find.textContaining("settings.json can't be read"), findsOneWidget);

    fake
      ..settingsUnreadable = null
      ..settingsChanged();
    await tester.pumpAndSettle();
    expect(find.textContaining("can't be read"), findsNothing);
    expect(jsonText(d), text);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("unsaved edits kept while the file couldn't be read show "
      'again once it can be', (tester) async {
    final fake = fakeWithSize();
    final d = await jsonApp(tester, fake);
    await openJson(tester);
    await typeInJson(tester, d, 2, '"vim.enable": true, ');
    final mine = jsonText(d);
    fake
      ..settingsUnreadable = 'Nushi has no permission to read it'
      ..settingsChanged();
    await tester.pumpAndSettle();
    // Use theirs can't read it: the edits stay, the view says why.
    await tester.tap(find.text('Use theirs'));
    await tester.pumpAndSettle();
    expect(find.textContaining("can't be read"), findsOneWidget);

    fake
      ..settingsUnreadable = null
      ..settingsChanged();
    await tester.pumpAndSettle();
    expect(find.textContaining("can't be read"), findsNothing);
    expect(jsonText(d), mine);
    expect(jsonUnsaved, findsOneWidget);
    expect(jsonChanged, findsNothing, reason: 'the same text back');
    expect(fake.settingsSaves, isEmpty);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("a view opened on a file that can't be read reads it once it "
      'can, or at Try again', (tester) async {
    final fake = fakeWithSize()..settingsUnreadable = "it isn't a plain file";
    final d = await jsonApp(tester, fake);
    await openJson(tester);
    expect(find.textContaining("can't be read"), findsOneWidget);
    fake
      ..settingsUnreadable = null
      ..settingsChanged();
    await tester.pumpAndSettle();
    expect(jsonText(d), fake.settingsText);

    // Unreadable again, then fixed with no word from the watch.
    fake
      ..settingsUnreadable = "it isn't a plain file"
      ..settingsChanged();
    await tester.pumpAndSettle();
    expect(find.textContaining("can't be read"), findsOneWidget);
    fake.settingsUnreadable = null;
    await tester.tap(find.byKey(const ValueKey('settings-json-retry')));
    await tester.pumpAndSettle();
    expect(find.textContaining("can't be read"), findsNothing);
    expect(jsonText(d), fake.settingsText);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a change that comes while the file is read is read too', (
    tester,
  ) async {
    final fake = fakeWithSize();
    final d = await jsonApp(tester, fake);
    await openJson(tester);
    final gate = Completer<void>();
    var holding = false;
    fake.on((input) {
      if (input is! ReadSettingsTextRequest || !holding) return null;
      // Answered with the text as the call found it, once let go.
      final answer = fake.answerReadSettingsText();
      return gate.future.then((_) => answer);
    });
    holding = true;
    fake
      ..settingsText = '{\n  "terminal.fontSize": 14\n}\n'
      ..settingsChanged();
    await tester.pump();
    fake
      ..settingsText = '{\n  "terminal.fontSize": 15\n}\n'
      ..settingsChanged();
    await tester.pump();
    holding = false;
    gate.complete();
    await tester.pumpAndSettle();
    expect(jsonText(d), '{\n  "terminal.fontSize": 15\n}\n');
    expect(utf8.decode(fake.answerReadSettingsText().text), jsonText(d));
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a change the watch says while a save is answered is taken '
      'in after it', (tester) async {
    final fake = fakeWithSize();
    final gate = Completer<void>();
    fake.on((input) {
      if (input is! SaveSettingsTextRequest) return null;
      final answer = fake.answerSaveSettingsText(input);
      fake.settingsChanged(); // the save's own
      return gate.future.then((_) => answer);
    });
    final d = await jsonApp(tester, fake);
    await openJson(tester);
    await typeInJson(tester, d, 2, ' ', column: 22);
    await press(tester, LogicalKeyboardKey.keyS, cmd: true);
    await tester.pump();
    // Another editor's save just after, said before the save's answer.
    fake
      ..settingsText = '{\n  "terminal.fontSize": 18\n}\n'
      ..settingsChanged();
    await tester.pump();
    gate.complete();
    await tester.pumpAndSettle();
    expect(jsonUnsaved, findsNothing);
    expect(jsonText(d), '{\n  "terminal.fontSize": 18\n}\n');
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('the file is read only while the view shows, unless it has '
      'unsaved edits to keep', (tester) async {
    final fake = fakeWithSize();
    var reads = 0;
    fake.on((input) {
      if (input is ReadSettingsTextRequest) reads++;
      return null;
    });
    final d = await jsonApp(tester, fake);
    await openJson(tester);
    expect(reads, 1);
    await tester.tap(jsonToggle);
    await tester.pumpAndSettle();
    expect(d.settingsFile.json.controller, isNull, reason: 'let go');
    fake
      ..settingsText = '{\n  "terminal.fontSize": 14\n}\n'
      ..settingsChanged();
    await tester.pumpAndSettle();
    expect(reads, 1, reason: 'no read for a view no one sees');

    await openJson(tester);
    expect(reads, 2);
    expect(jsonText(d), '{\n  "terminal.fontSize": 14\n}\n');
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Overwrite with mine writes over what Compare showed, never '
      'over a later change unseen', (tester) async {
    final fake = fakeWithSize();
    final d = await jsonApp(tester, fake);
    await openJson(tester);
    await typeInJson(tester, d, 1, '"vim.enable": true, ');
    final mine = jsonText(d);
    fake
      ..settingsText = '{\n  "terminal.fontSize": 15\n}\n'
      ..settingsChanged();
    await tester.pumpAndSettle();
    await tester.tap(find.text('Compare'));
    await tester.pumpAndSettle();
    await tester.tap(find.byTooltip('Close'));
    await tester.pumpAndSettle();
    // Changed again once compared.
    fake
      ..settingsText = '{\n  "terminal.fontSize": 16\n}\n'
      ..settingsChanged();
    await tester.pumpAndSettle();

    await tester.tap(find.text('Overwrite with mine'));
    await tester.pumpAndSettle();
    expect(fake.settingsText, '{\n  "terminal.fontSize": 16\n}\n');
    expect(find.textContaining('changed on disk again'), findsOneWidget);
    expect(jsonChanged, findsOneWidget, reason: 'the bar stays');

    await tester.tap(find.text('Compare'));
    await tester.pumpAndSettle();
    await tester.tap(find.byTooltip('Close'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Overwrite with mine'));
    await tester.pumpAndSettle();
    expect(fake.settingsText, mine);
    expect(jsonChanged, findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Save with the file changed on disk says what to do; leaving '
      'offers Overwrite with mine, saving in the dialog', (tester) async {
    final fake = fakeWithSize();
    final d = await jsonApp(tester, fake);
    await openJson(tester);
    await typeInJson(tester, d, 1, '"vim.enable": true, ');
    final mine = jsonText(d);
    fake
      ..settingsText = '{\n  "terminal.fontSize": 15\n}\n'
      ..settingsChanged();
    await tester.pumpAndSettle();

    await tester.tap(jsonSave);
    await tester.pumpAndSettle();
    expect(
      find.text(
        'settings.json changed on disk: Compare, Use theirs or Overwrite '
        'with mine',
      ),
      findsOneWidget,
    );
    expect(fake.settingsSaves, isEmpty);

    await tester.tap(jsonToggle);
    await tester.pumpAndSettle();
    final save = find.byKey(const ValueKey('settings-json-leave-save'));
    expect(
      find.descendant(of: save, matching: find.text('Overwrite with mine')),
      findsOneWidget,
    );
    await tester.tap(save);
    await tester.pumpAndSettle();
    expect(fake.settingsText, mine);
    expect(d.settingsOpen?.json, isFalse, reason: 'saved, then left');
    await closeView(tester, d);
  }, variant: onMac);
}
