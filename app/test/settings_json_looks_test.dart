// How Settings' JSON view and the rows' marks look (ADR 0166): goldens
// of the new parts in both themes, and renders of every state at 1700
// and 720 wide (`make renders TEST=test/settings_json_looks_test.dart`).
import 'package:flutter/gestures.dart' show PointerDeviceKind, kSecondaryButton;
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/transcript_find.dart' show FindBar;
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/settings/settings_json_view.dart';
import 'package:nushi/theme/theme.dart';
import 'package:sumi/sumi.dart' show CodeText;

import 'fake_daemon.dart';
import 'harness.dart';
import 'ime_helpers.dart';
import 'settings_harness.dart';
import 'shown_source.dart' show flushWork;

final Finder _toggle = find.byKey(const ValueKey('settings-json-toggle'));

/// The toggle's JSON segment.
final Finder _jsonPick = find.descendant(
  of: _toggle,
  matching: find.text('JSON'),
);

/// A file of a few changed settings, a comment and a key Nushi doesn't
/// know: the terminal's font at [size], out of bounds over 20 and so
/// listed; with [comma] false the comma after it is missing, an error
/// on line 4 as the daemon finds it, the last good values kept.
FakeDaemon _fake({int size = 14, bool comma = true}) {
  final fake = settingsFake()
    ..settingsText =
        '// Mine: a bigger terminal, and Enter for new lines.\n'
        '{\n'
        '  "terminal.fontSize": $size${comma ? ',' : ''}\n'
        '  "chats.enterStartsNewLine": true,\n'
        '  "appearance.theme": "tokyo-night",\n'
        '  "chats.fooBar": 1\n'
        '}\n';
  fake.settingsValues
    ..['chats.enterStartsNewLine'] = 'true'
    ..['appearance.theme'] = '"tokyo-night"';
  if (size <= 20) fake.settingsValues['terminal.fontSize'] = '$size';
  if (!comma) fake.settingsBrokenAt = 4;
  fake.settingsProblems = [
    if (size > 20)
      SettingsProblem(
        line: 3,
        key: 'terminal.fontSize',
        kind: 'invalid',
        reason:
            'terminal.fontSize is a number from 10 to 20; its default is '
            'used',
      ),
    if (comma)
      SettingsProblem(
        line: 6,
        key: 'chats.fooBar',
        kind: 'unknown',
        reason: "Nushi doesn't know chats.fooBar; kept as written",
      ),
  ];
  return fake;
}

/// Opens the JSON view and lets its text and colours in.
Future<void> _json(WidgetTester tester) async {
  await tester.tap(_jsonPick);
  await tester.pumpAndSettle();
  for (var i = 0; i < 3; i++) {
    await flushWork(tester);
  }
}

/// Types [text] at [column] of [line] in the editor.
Future<void> _type(
  WidgetTester tester,
  Daemon d,
  int line,
  int column,
  String text,
) async {
  final editor = find.descendant(
    of: find.byKey(const ValueKey('settings-json-editor')),
    matching: find.byType(CodeText),
  );
  tester.widget<CodeText>(editor).focusNode!.requestFocus();
  await tester.pump();
  await tester.pump();
  d.settingsFile.json.controller!.goTo(line, column: column);
  await tester.pump();
  await typeDeltas(tester, text);
  await tester.pumpAndSettle();
  await flushWork(tester);
}

void main() {
  setUpAll(loadFonts);

  for (final b in Brightness.values) {
    testWidgets('golden: the JSON view, unsaved, changed on disk, its '
        'problems listed, ${b.name}', (tester) async {
      settingsMoved.value = true;
      final fake = _fake(size: 40);
      final d = await fake.connect(tester);
      await pumpSettings(
        tester,
        d,
        SettingsSection.general,
        tokens: b == Brightness.dark ? Tokens.dark : Tokens.light,
      );
      await _json(tester);
      await _type(tester, d, 3, 2, '"vim.enable": true, ');
      fake
        ..settingsText = '{\n  "terminal.fontSize": 15\n}\n'
        ..settingsChanged();
      await tester.pumpAndSettle();
      expect(find.byKey(const ValueKey('settings-json-changed')), findsOne);
      await expectLater(
        find.byType(MaterialApp),
        matchesGoldenFile('goldens/settings_json_${b.name}.png'),
      );
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('golden: a changed row with its ⋯, a page of a broken file, '
        '${b.name}', (tester) async {
      settingsMoved.value = true;
      final fake = _fake(comma: false);
      final d = await fake.connect(tester);
      await pumpSettings(
        tester,
        d,
        SettingsSection.general,
        tokens: b == Brightness.dark ? Tokens.dark : Tokens.light,
      );
      final mouse = await addMouse(tester);
      await mouse.moveTo(
        tester.getCenter(find.text('Enter starts a new line')),
      );
      await tester.pumpAndSettle();
      await expectLater(
        find.byType(MaterialApp),
        matchesGoldenFile('goldens/settings_json_rows_${b.name}.png'),
      );
      await closeView(tester, d);
    }, variant: onMac);
  }

  for (final (size, w) in [
    (const Size(1700, 1000), 1700),
    (const Size(720, 900), 720),
  ]) {
    Future<Daemon> app(WidgetTester tester, FakeDaemon fake) async {
      settingsMoved.value = true;
      viewport(tester, size);
      final d = await fake.connect(tester)
        ..openSettings(section: SettingsSection.general);
      await tester.pumpWidget(NushiApp(daemon: d));
      await tester.pumpAndSettle();
      return d;
    }

    Future<void> shot(WidgetTester tester, String name) async {
      expect(tester.takeException(), isNull);
      expectTextInside(tester, size.width);
      await render(tester, find.byType(NushiApp), 'settings_json_${name}_$w');
    }

    testWidgets('renders the rows and the JSON view, $w', (tester) async {
      final fake = _fake();
      final d = await app(tester, fake);
      final at = tester.getRect(_toggle);
      // A changed row under the pointer: Changed, and its ⋯ shown.
      final mouse = await addMouse(tester);
      await mouse.moveTo(
        tester.getCenter(find.text('Enter starts a new line')),
      );
      await tester.pumpAndSettle();
      await shot(tester, 'rows_changed');
      await tester.tap(
        find.byKey(const ValueKey('setting-more chats.enterStartsNewLine')),
      );
      await tester.pumpAndSettle();
      await shot(tester, 'row_menu');
      // Shut by a click on the page, Settings left open.
      await tester.tapAt(tester.getCenter(find.text('Notifications')));
      await tester.pumpAndSettle();
      await mouse.moveTo(Offset.zero);

      await _json(tester);
      expect(tester.getRect(_toggle), at, reason: "the toggle doesn't move");
      await shot(tester, 'clean');
      await _type(tester, d, 3, 2, '"vim.enable": true, ');
      await shot(tester, 'unsaved');

      // The Files pane editor's right-click menu, then its find.
      final editor = find.byKey(const ValueKey('settings-json-editor'));
      await tester.tapAt(
        tester.getTopLeft(editor) + const Offset(120, 50),
        buttons: kSecondaryButton,
        kind: PointerDeviceKind.mouse,
      );
      await tester.pumpAndSettle();
      await shot(tester, 'editor_menu');
      await press(tester, LogicalKeyboardKey.escape);
      await tester.pumpAndSettle();
      await press(tester, LogicalKeyboardKey.keyF, cmd: true);
      await tester.pumpAndSettle();
      await tester.enterText(
        find.descendant(
          of: find.byType(FindBar),
          matching: find.byType(EditableText),
        ),
        'chats',
      );
      await tester.pumpAndSettle();
      await flushWork(tester);
      await shot(tester, 'find');
      await press(tester, LogicalKeyboardKey.escape);
      await tester.pumpAndSettle();

      // A save that doesn't read: its error listed, as the daemon finds
      // it (a key with no colon after it, on line 4).
      fake
        ..settingsBrokenLine = 4
        ..settingsBrokenWhy = 'A colon is missing after the key';
      await _type(tester, d, 3, 2, '"x" ');
      await press(tester, LogicalKeyboardKey.keyS, cmd: true);
      await tester.pumpAndSettle();
      await shot(tester, 'problems');

      await _type(tester, d, 3, 2, ' ');
      fake
        ..settingsText = '{\n  "terminal.fontSize": 15\n}\n'
        ..settingsChanged();
      await tester.pumpAndSettle();
      await shot(tester, 'changed_on_disk');
      // Save then says what to pick instead.
      await press(tester, LogicalKeyboardKey.keyS, cmd: true);
      await tester.pumpAndSettle();
      await shot(tester, 'save_refused');
      // The toast closed, then Settings.
      await tester.tap(find.byIcon(Icons.close).last);
      await tester.pumpAndSettle();
      expect(
        find.textContaining('changed on disk. Choose Compare'),
        findsNothing,
      );

      await tester.tap(find.byIcon(Icons.close).last);
      await tester.pumpAndSettle();
      expect(find.text('Save your changes to settings.json?'), findsOne);
      await shot(tester, 'leave');
      await tester.tap(find.text('Cancel'));
      await tester.pumpAndSettle();

      // A move the user didn't make keeps the edits: said by the button.
      d.openSettings(section: SettingsSection.general);
      await tester.pumpAndSettle();
      await shot(tester, 'kept_unsaved');
      d.openSettings(json: true);
      await tester.pumpAndSettle();
      await flushWork(tester);

      await tester.tap(find.text('Default settings'));
      await tester.pumpAndSettle();
      await flushWork(tester);
      await shot(tester, 'defaults');
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('renders no file, a broken file and one unread, $w', (
      tester,
    ) async {
      var d = await app(tester, settingsFake());
      await _json(tester);
      await shot(tester, 'no_file');
      await closeView(tester, d);

      d = await app(tester, _fake(comma: false));
      await shot(tester, 'broken_rows');
      await tester.tap(
        find.descendant(
          of: find.byKey(const ValueKey('settings-broken-notice')),
          matching: find.text('Edit as JSON'),
        ),
      );
      await tester.pumpAndSettle();
      await flushWork(tester);
      expect(find.byType(SettingsJsonView), findsOne);
      await shot(tester, 'broken');
      await closeView(tester, d);

      d = await app(
        tester,
        _fake()..settingsUnreadable = "Nushi isn't allowed to read it",
      );
      await shot(tester, 'unreadable_rows');
      await _json(tester);
      await shot(tester, 'unreadable');
      await closeView(tester, d);
    }, variant: onMac);
  }
}
