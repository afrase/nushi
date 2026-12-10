// What the JSON view's tests share (ADR 0166): the Mac app on a fake
// with Settings open, the view opened by its segment, typing into it.
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/main.dart';
import 'package:nushi/settings/settings.dart';
import 'package:sumi/sumi.dart' show CodeText;

import 'fake_daemon.dart';
import 'harness.dart';
import 'ime_helpers.dart';
import 'settings_harness.dart';
import 'shown_source.dart' show flushWork;

/// The Mac app on [fake] with Settings open on General, [size] wide.
Future<Daemon> jsonApp(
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

/// Settings' Settings and JSON segments, beside Close.
final Finder jsonToggle = find.byKey(const ValueKey('settings-json-toggle'));

/// Its JSON segment, which shows the file.
final Finder jsonPick = find.descendant(
  of: jsonToggle,
  matching: find.text('JSON'),
);

/// Its Settings segment, which shows the rows.
final Finder rowsPick = find.descendant(
  of: jsonToggle,
  matching: find.text('Settings'),
);
final Finder jsonSave = find.byKey(const ValueKey('settings-json-save'));
final Finder jsonUnsaved = find.byKey(const ValueKey('settings-json-unsaved'));
final Finder jsonChanged = find.byKey(const ValueKey('settings-json-changed'));

/// Opens the JSON view by its segment, and lets its text in.
Future<void> openJson(WidgetTester tester) async {
  await tester.tap(jsonPick);
  await tester.pumpAndSettle();
  await flushWork(tester);
}

/// The editor's text now.
String jsonText(Daemon d) => d.settingsFile.json.text;

/// Types [text] at [column] of line [line] (both from 0) of the editor,
/// through its input client, as an input method commits it.
Future<void> typeInJson(
  WidgetTester tester,
  Daemon d,
  int line,
  String text, {
  int column = 2,
}) async {
  final editor = find.descendant(
    of: find.byKey(const ValueKey('settings-json-editor')),
    matching: find.byType(CodeText),
  );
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
FakeDaemon fakeWithSize() {
  final fake = settingsFake()
    ..settingsText = '// mine\n{\n  "terminal.fontSize": 13\n}\n';
  fake.settingsValues['terminal.fontSize'] = '13';
  return fake;
}
