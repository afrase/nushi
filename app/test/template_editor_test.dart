import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';

import 'connections_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';
import 'settings_harness.dart';

final Finder _own = find.byKey(const ValueKey('box deshi.instructions'));
final Finder _system = find.byKey(const ValueKey('box deshi.prompt'));
final Finder _menu = find.byKey(
  const ValueKey('editor-completions'),
  skipOffstage: false,
);

Future<(FakeDaemon, Daemon)> _open(WidgetTester tester) async {
  final fake = settingsFake();
  fake.answer = FakeConnections(bakeryAndGarden()).over(fake.answer);
  final d = await fake.connect(tester);
  await pumpSettings(
    tester,
    d,
    SettingsSection.connections,
    size: const Size(1000, 1400),
  );
  return (fake, d);
}

Future<void> _key(WidgetTester tester, LogicalKeyboardKey key) async {
  await tester.sendKeyEvent(key);
  await tester.pumpAndSettle();
}

Future<void> _manual(WidgetTester tester) async {
  await tester.sendKeyDownEvent(LogicalKeyboardKey.controlLeft);
  await _key(tester, LogicalKeyboardKey.space);
  await tester.sendKeyUpEvent(LogicalKeyboardKey.controlLeft);
}

void main() {
  setUpAll(loadFonts);

  testWidgets('fields filter at the caret and Tab inserts the chosen one', (
    tester,
  ) async {
    final (fake, d) = await _open(tester);
    await tester.enterText(_own, 'Use {{');
    await tester.pumpAndSettle();
    expect(_menu, findsOne);
    expect(find.text('/work/atlas/web'), findsOne);
    tester.testTextInput.enterText('Use {{.Pr');
    await tester.pumpAndSettle();
    expect(find.text('/work/atlas/web'), findsNothing);
    expect(find.text('/work/atlas'), findsOne);
    expect(
      find.text('Path to the Git root, or the chat folder outside Git.'),
      findsOne,
    );
    await _key(tester, LogicalKeyboardKey.arrowDown);
    expect(find.text('Name of the project root folder.'), findsOne);
    await _key(tester, LogicalKeyboardKey.tab);
    expect(_menu, findsNothing);
    expect(
      tester.widget<TextField>(_own).controller!.text,
      'Use {{.ProjectName}}',
    );
    expect(tester.widget<TextField>(_own).focusNode!.hasFocus, isTrue);
    expect(fake.settingsEdits, isEmpty);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets(
    'manual suggestions in prose wrap the field and keep focus on a click',
    (tester) async {
      final (_, d) = await _open(tester);
      await tester.enterText(_own, 'Work in ');
      await tester.pumpAndSettle();
      expect(_menu, findsNothing);
      await _manual(tester);
      expect(_menu, findsOne);
      await tester.tap(find.text('/work/atlas/web'));
      await tester.pumpAndSettle();
      final box = tester.widget<TextField>(_own);
      expect(box.controller!.text, 'Work in {{.Folder}}');
      expect(box.focusNode!.hasFocus, isTrue);
      await tester.tap(buttonLabeled('Template fields'));
      await tester.pumpAndSettle();
      expect(_menu, findsOne);
      await _key(tester, LogicalKeyboardKey.escape);
      expect(_menu, findsNothing);
      await closeView(tester, d);
    },
    variant: onLinux,
  );

  testWidgets(
    'snippet selects a condition; strings and composition stay quiet',
    (tester) async {
      final (_, d) = await _open(tester);
      await tester.tap(buttonLabeled('Edit'));
      await tester.pumpAndSettle();
      await tester.enterText(_system, '{{if');
      await tester.pumpAndSettle();
      expect(find.text('Snippet'), findsNWidgets(3));
      await _key(tester, LogicalKeyboardKey.enter);
      final c = tester.widget<TextField>(_system).controller!;
      expect(c.text, '{{if .InGit}}\nCheck for changes.\n{{end}}');
      expect(c.selection.textInside(c.text), '.InGit');
      await tester.enterText(_system, '{{printf ".Pr');
      await _manual(tester);
      expect(_menu, findsNothing);
      await tester.enterText(_system, '{{.Pr');
      await tester.pumpAndSettle();
      expect(_menu, findsOne);
      tester.testTextInput.updateEditingValue(
        c.value.copyWith(composing: const TextRange(start: 3, end: 5)),
      );
      await tester.pumpAndSettle();
      expect(_menu, findsNothing);
      await _key(tester, LogicalKeyboardKey.enter);
      expect(c.text, '{{.Pr');
      await closeView(tester, d);
    },
    variant: onMac,
  );
}
