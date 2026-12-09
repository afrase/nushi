// Settings' JSON view (ADR 0166): the settings file in Nushi's own
// editor, as VS Code's Open Settings (JSON); saved whole with ⌘S, its
// problems under it, a change on disk never dropped, leaving it with
// unsaved edits asked about.
import 'dart:convert';

import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/changes/diff_box.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/settings/settings_json.dart';
import 'package:nushi/settings/settings_json_view.dart';
import 'package:sumi/sumi.dart' show CodeText;

import 'fake_daemon.dart';
import 'fake_desktop.dart';
import 'harness.dart';
import 'ime_helpers.dart';
import 'settings_harness.dart';
import 'shown_source.dart' show flushWork;

/// The Mac app on [fake] with Settings open on General, [size] wide.
Future<Daemon> _app(
  WidgetTester tester,
  FakeDaemon fake, {
  Size size = const Size(1700, 1000),
  Brightness b = Brightness.dark,
}) async {
  settingsMoved.value = true;
  viewport(tester, size, brightness: b);
  final d = await fake.connect(tester)
    ..openSettings(section: SettingsSection.general);
  await tester.pumpWidget(NushiApp(daemon: d));
  await tester.pumpAndSettle();
  return d;
}

final Finder _toggle = find.byKey(const ValueKey('settings-json-toggle'));
final Finder _save = find.byKey(const ValueKey('settings-json-save'));
final Finder _unsaved = find.byKey(const ValueKey('settings-json-unsaved'));
final Finder _changed = find.byKey(const ValueKey('settings-json-changed'));

/// Opens the JSON view by its button, and lets its text in.
Future<void> _openJson(WidgetTester tester) async {
  await tester.tap(_toggle);
  await tester.pumpAndSettle();
  await flushWork(tester);
}

/// The editor's text now.
String _text(Daemon d) => d.settingsFile.json.text;

/// Types [text] at [column] of line [line] (both from 0) of the editor,
/// through its input client, as an input method commits it.
Future<void> _typeAt(
  WidgetTester tester,
  Daemon d,
  int line,
  String text, {
  int column = 2,
}) async {
  final editor = find.byKey(const ValueKey('settings-json-editor'));
  final node = tester.widget<CodeText>(editor).focusNode!;
  if (!node.hasFocus) {
    node.requestFocus();
    await tester.pump();
    await tester.pump();
  }
  d.settingsFile.json.controller!.goTo(line, column: column);
  await tester.pump();
  await typeDeltas(tester, text);
  await tester.pumpAndSettle();
}

/// A fake with the terminal's font size set in its file.
FakeDaemon _withSize() {
  final fake = settingsFake()
    ..settingsText = '// mine\n{\n  "terminal.fontSize": 13\n}\n';
  fake.settingsValues['terminal.fontSize'] = '13';
  return fake;
}

void main() {
  setUpAll(loadFonts);

  testWidgets('Edit as JSON opens the file in Settings, the button staying '
      'put as Show rows; ⌘S saves it whole and it applies at once', (
    tester,
  ) async {
    final fake = _withSize();
    final d = await _app(tester, fake);
    final at = tester.getRect(_toggle);
    await _openJson(tester);
    expect(find.text('settings.json'), findsWidgets);
    expect(find.text('Show rows'), findsOneWidget);
    expect(tester.getRect(_toggle), at, reason: "a toggle doesn't move");
    expect(_text(d), '// mine\n{\n  "terminal.fontSize": 13\n}\n');
    expect(_unsaved, findsNothing);

    await _typeAt(tester, d, 2, '"chats.enterStartsNewLine": true, ');
    expect(_unsaved, findsOneWidget);
    await press(tester, LogicalKeyboardKey.keyS, cmd: true);
    await tester.pumpAndSettle();
    expect(
      utf8.decode(fake.settingsSaves.single.text),
      '// mine\n{\n  "chats.enterStartsNewLine": true, '
      '"terminal.fontSize": 13\n}\n',
    );
    expect(_unsaved, findsNothing);
    expect(enterStartsLine.value, isTrue, reason: 'applied at once');

    await tester.tap(_toggle);
    await tester.pumpAndSettle();
    expect(find.text('Edit as JSON'), findsOneWidget);
    expect(tester.getRect(_toggle), at);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("a text that doesn't read is saved as written; its problem "
      'is listed by line, and a click goes there', (tester) async {
    final fake = _withSize()..settingsBrokenLine = 3;
    final d = await _app(tester, fake);
    await _openJson(tester);
    await _typeAt(tester, d, 2, '"vim.enable": true ');
    await tester.tap(_save);
    await tester.pumpAndSettle();
    expect(fake.settingsSaves, hasLength(1), reason: 'saved as written');
    expect(fake.settingsText, contains('"vim.enable": true "terminal'));
    expect(find.text('Error'), findsOneWidget);
    expect(find.text('Line 3'), findsOneWidget);
    expect(find.text('a comma is missing'), findsOneWidget);
    expect(vimKeys.value, isFalse, reason: 'the last good values stay');
    expect(
      find.textContaining('the last good settings'),
      findsNothing,
      reason: 'no toast over the list that says it',
    );
    d.settingsFile.json.controller!.goTo(0);
    await tester.tap(find.text('a comma is missing'));
    await tester.pumpAndSettle();
    expect(d.settingsFile.json.controller!.place.line, 2);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('warnings and hints are told from errors by icon and word', (
    tester,
  ) async {
    final fake = _withSize()
      ..settingsProblems = [
        SettingsProblem(
          line: 2,
          kind: 'warning',
          reason: "a comma after the last item, which JSON doesn't allow",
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
          reason: 'from 10 to 20; its default is used',
        ),
      ];
    final d = await _app(tester, fake);
    await _openJson(tester);
    expect(find.text('Warning'), findsNWidgets(2));
    expect(find.text('Hint'), findsOneWidget);
    expect(find.byIcon(Icons.warning_amber_rounded), findsNWidgets(2));
    expect(find.byIcon(Icons.info_outline), findsOneWidget);
    expect(find.text('Error'), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a change on disk is taken in while nothing is unsaved; with '
      'unsaved edits a bar offers Compare, Take theirs and Keep mine', (
    tester,
  ) async {
    final fake = _withSize();
    final d = await _app(tester, fake);
    await _openJson(tester);
    fake
      ..settingsText = '{\n  "terminal.fontSize": 14\n}\n'
      ..settingsChanged();
    await tester.pumpAndSettle();
    expect(_text(d), '{\n  "terminal.fontSize": 14\n}\n');
    expect(_changed, findsNothing);

    await _typeAt(tester, d, 1, '"vim.enable": true, ');
    final mine = _text(d);
    fake
      ..settingsText = '{\n  "terminal.fontSize": 15\n}\n'
      ..settingsChanged();
    await tester.pumpAndSettle();
    expect(_changed, findsOneWidget);
    expect(_text(d), mine, reason: 'nothing dropped unasked');

    await tester.tap(find.byKey(const ValueKey('settings-json-compare')));
    await tester.pumpAndSettle();
    expect(find.byType(DiffBox), findsOneWidget);
    await tester.tap(find.text('Close'));
    await tester.pumpAndSettle();

    await tester.tap(find.byKey(const ValueKey('settings-json-mine')));
    await tester.pumpAndSettle();
    expect(fake.settingsText, mine, reason: 'saved over the change');
    expect(_changed, findsNothing);

    await _typeAt(tester, d, 1, '"chats.checkSpelling": false, ');
    fake
      ..settingsText = '{\n  "terminal.fontSize": 16\n}\n'
      ..settingsChanged();
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const ValueKey('settings-json-theirs')));
    await tester.pumpAndSettle();
    expect(_text(d), '{\n  "terminal.fontSize": 16\n}\n');
    expect(_unsaved, findsNothing);
    expect(_changed, findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a row changed while the JSON has unsaved edits is written, '
      'and the view says the file changed: neither is lost', (tester) async {
    final fake = _withSize();
    final d = await _app(tester, fake);
    await _openJson(tester);
    await _typeAt(tester, d, 2, '"vim.enable": true, ');
    final mine = _text(d);
    // A move the user didn't make keeps the edits (a chat opened from a
    // notification), and a row changes the file meanwhile.
    d.openSettings(section: SettingsSection.general);
    await tester.pumpAndSettle();
    enterStartsLine.value = true;
    await tester.pump(const Duration(milliseconds: 250));
    await tester.pumpAndSettle();
    expect(fake.settingsValues['chats.enterStartsNewLine'], 'true');
    await _openJson(tester);
    expect(_text(d), mine);
    expect(_unsaved, findsOneWidget);
    expect(_changed, findsOneWidget);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('leaving with unsaved edits asks: Cancel stays, Save saves '
      'and goes, Discard takes the file back and goes', (tester) async {
    final fake = _withSize();
    final d = await _app(tester, fake);
    await _openJson(tester);
    await _typeAt(tester, d, 2, '"vim.enable": true, ');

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

    await _openJson(tester);
    await _typeAt(tester, d, 2, '"chats.checkSpelling": false, ');
    await tester.tap(_toggle);
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const ValueKey('settings-json-discard')));
    await tester.pumpAndSettle();
    expect(d.settingsOpen?.json, isFalse);
    expect(fake.settingsSaves, hasLength(1));
    expect(_text(d), fake.settingsText, reason: 'the file taken back');

    await _openJson(tester);
    await tester.tap(find.byIcon(Icons.close).last);
    await tester.pumpAndSettle();
    expect(d.settingsOpen, isNull, reason: 'nothing unsaved: no question');
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('no file yet: an empty object under a line, made on the '
      'first save', (tester) async {
    final fake = settingsFake();
    final d = await _app(tester, fake);
    await _openJson(tester);
    expect(_text(d), settingsJsonStart);
    expect(_unsaved, findsNothing);
    expect(find.text('Not made yet'), findsOneWidget);
    await tester.tap(_save);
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
    final fake = _withSize()..settingsUnreadable = "it isn't a plain file";
    final d = await _app(tester, fake);
    await _openJson(tester);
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
    final fake = _withSize()..settingsBrokenAt = 4;
    final d = await _app(tester, fake);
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
    await _typeAt(tester, d, 1, ' ', column: 0);
    await tester.tap(_save);
    await tester.pumpAndSettle();
    await tester.tap(_toggle);
    await tester.pumpAndSettle();
    expect(find.byKey(notice), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("a file that can't be read: the rows say so, with Show in "
      'Finder', (tester) async {
    final fake = _withSize()..settingsUnreadable = "it isn't a plain file";
    final d = await _app(tester, fake);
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
    final d = await _app(tester, _withSize());
    await _openJson(tester);
    await tester.tap(find.text('Default settings'));
    await tester.pumpAndSettle();
    await flushWork(tester);
    final view = tester.widget<CodeText>(
      find.byKey(const ValueKey('settings-json-defaults')),
    );
    expect(view.controller.readOnly, isTrue);
    expect(
      view.controller.document.text,
      contains('"terminal.fontSize": 12.5'),
    );
    expect(find.byKey(const ValueKey('settings-json-problems')), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a daemon before the text calls has no Edit as JSON', (
    tester,
  ) async {
    settingsMoved.value = true;
    final fake = settingsFake()
      ..on(
        (input) => input is PingRequest
            ? PingResponse(apiVersion: settingsJsonApi - 1)
            : null,
      );
    final d = await fake.connect(tester);
    await pumpSettings(tester, d, SettingsSection.general);
    expect(find.byKey(const ValueKey('settings-file-open-in')), findsOneWidget);
    expect(_toggle, findsNothing);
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
