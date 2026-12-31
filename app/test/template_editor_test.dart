import 'dart:async';

import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/motion/motion.dart';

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
      await tester.tap(find.byKey(const ValueKey('edit-system-prompt')));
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

  testWidgets('only a preview executes the draft and samples stay in sync', (
    tester,
  ) async {
    final (fake, d) = await _open(tester);
    fake.on(
      (input) => switch (input) {
        PreviewDeshiPromptRequest(render: true, :final plain) =>
          PreviewDeshiPromptResponse(result: plain ? '' : 'Work in atlas.'),
        _ => null,
      },
    );
    const draft = '{{if .InGit}}Work in {{.ProjectName}}.{{end}}';
    await tester.enterText(_own, draft);
    await tester.pump(Waits.typing);
    await tester.pumpAndSettle();
    final calls = fake.calls.whereType<PreviewDeshiPromptRequest>();
    expect(calls.single.render, isFalse);
    await tester.tap(buttonLabeled('Preview'));
    await tester.pumpAndSettle();
    expect(calls.last.text, draft);
    expect(calls.last.render, isTrue);
    expect(calls.last.system, isFalse);
    expect(find.text('Work in atlas.'), findsOne);
    expect(buttonLabeled('Save'), findsNothing);
    await tester.tap(buttonLabeled('macOS, Git repository'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Linux, plain folder'));
    await tester.pumpAndSettle();
    expect(calls.last.plain, isTrue);
    expect(find.text('No text for this example.'), findsOne);
    await tester.tap(buttonLabeled('Back to template'));
    await tester.pumpAndSettle();
    expect(tester.widget<TextField>(_own).controller!.text, draft);
    await tester.tap(find.byKey(const ValueKey('edit-system-prompt')));
    await tester.pumpAndSettle();
    await tester.enterText(_system, '{{.Proj');
    await tester.pumpAndSettle();
    expect(find.text('/work/notes'), findsOne);
    await _key(tester, LogicalKeyboardKey.escape);
    await tester.enterText(_system, 'Work in {folder}.');
    await tester.pumpAndSettle();
    await tester.tap(buttonLabeled('Preview').first);
    await tester.pumpAndSettle();
    expect(calls.last.system, isTrue);
    expect(calls.last.plain, isTrue);
    expect(calls.last.text, 'Work in {folder}.');
    expect(fake.settingsEdits, isEmpty);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Show example combines folded drafts with the selected sample', (
    tester,
  ) async {
    final (fake, d) = await _open(tester);
    const draft = 'Work in {folder}.';
    const own = '{{if .InGit}}Check the branch.{{end}}';
    fake.on(
      (input) => switch (input) {
        PreviewDeshiPromptRequest(render: false) => null,
        PreviewDeshiPromptRequest(system: true, text: draft, :final plain) =>
          PreviewDeshiPromptResponse(
            result: plain ? 'Work in /work/notes.' : 'Work in /work/atlas/web.',
          ),
        PreviewDeshiPromptRequest(system: false, text: own, :final plain) =>
          PreviewDeshiPromptResponse(result: plain ? '' : 'Check the branch.'),
        _ => null,
      },
    );
    await tester.enterText(_own, own);
    await tapInSight(tester, find.byKey(const ValueKey('edit-system-prompt')));
    await tester.enterText(_system, draft);
    await tapInSight(tester, find.byKey(const ValueKey('deshi-prompt-fold')));
    await tapInSight(tester, buttonLabeled('Show example'));
    expect(find.text('Unsaved edits'), findsOne);
    final blocks = find.byType(SelectableText);
    String text(Finder block) =>
        tester.widget<SelectableText>(block).textSpan!.toPlainText();
    final fixed = FakeConnections().prompt;
    expect(
      text(blocks.first),
      'Work in /work/atlas/web.\n\n$fixed\n\nFrom the user, for every chat:\nCheck the branch.',
    );
    expect(text(blocks.last), contains('file="/work/atlas/AGENTS.md"'));
    await tapInSight(tester, buttonLabeled('macOS, Git repository'));
    await tapInSight(tester, find.text('Linux, plain folder'));
    expect(text(blocks.first), 'Work in /work/notes.\n\n$fixed');
    expect(
      text(blocks.last),
      contains('cwd: /work/notes\nsystem: Linux (amd64)'),
    );
    expect(text(blocks.last), isNot(contains('/work/atlas')));
    await tapInSight(tester, buttonLabeled('Done'));
    expect(tester.widget<TextField>(_own).controller!.text, own);
    await tapInSight(tester, buttonLabeled('Preview'));
    expect(buttonLabeled('Linux, plain folder'), findsOne);
    expect(fake.settingsEdits, isEmpty);
    await closeView(tester, d);
  }, variant: macAndLinux);

  testWidgets(
    'sample variables override both templates until removed or closed',
    (tester) async {
      final (fake, d) = await _open(tester);
      fake.on(
        (input) => switch (input) {
          PreviewDeshiPromptRequest(
            render: true,
            system: false,
            :final overrides,
          ) =>
            PreviewDeshiPromptResponse(
              result: overrides['InGit'] == 'false' ? 'Plain.' : 'Git.',
            ),
          _ => null,
        },
      );
      await tester.enterText(_own, '{{if .InGit}}Git.{{else}}Plain.{{end}}');
      await tapInSight(tester, buttonLabeled('Show example'));
      Future<void> add(String name) async {
        await tapInSight(tester, buttonLabeled('Add variable'));
        await tester.enterText(fieldHinted('Filter'), name);
        await tester.pumpAndSettle();
        await _key(tester, LogicalKeyboardKey.enter);
      }

      Finder field(String name, Type type) => find.descendant(
        of: find.byKey(ValueKey('sample $name')),
        matching: find.byType(type),
      );
      await add('InGit');
      await tapInSight(tester, field('InGit', Toggle));
      expect(find.textContaining('\nPlain.'), findsOne);
      await add('ContextWindow');
      await tester.enterText(field('ContextWindow', TextField), '98765');
      await tester.pump(Waits.typing);
      await add('Folder');
      await tester.enterText(field('Folder', TextField), '/demo/pond');
      await tester.pump(Waits.typing);
      await tester.pumpAndSettle();
      expect(find.textContaining('cwd: /demo/pond'), findsOne);
      final calls = fake.calls.whereType<PreviewDeshiPromptRequest>().where(
        (r) => r.render,
      );
      for (final system in [true, false]) {
        expect(calls.lastWhere((r) => r.system == system).overrides, {
          'InGit': 'false',
          'ContextWindow': '98765',
          'Folder': '/demo/pond',
        });
      }
      await tapInSight(tester, field('InGit', IconTap));
      expect(find.textContaining('\nGit.'), findsOne);
      expect(calls.last.overrides.containsKey('InGit'), isFalse);
      expect(calls.last.overrides['Folder'], '/demo/pond');
      await tapInSight(tester, buttonLabeled('Done'));
      await tapInSight(tester, buttonLabeled('Show example'));
      expect(calls.last.overrides, isEmpty);
      expect(find.textContaining('cwd: /work/atlas/web'), findsOne);
      await tapInSight(tester, buttonLabeled('Done'));
      expect(fake.settingsEdits, isEmpty);
      await closeView(tester, d);
    },
    variant: macAndLinux,
  );

  testWidgets(
    'Show example identifies a template error without hiding context',
    (tester) async {
      final (fake, d) = await _open(tester);
      fake.on(
        (input) => switch (input) {
          PreviewDeshiPromptRequest(render: true, system: false) =>
            PreviewDeshiPromptResponse(
              problem: 'Cannot evaluate the expression.',
            ),
          _ => null,
        },
      );
      await tester.enterText(_own, '{{index .Folder 999}}');
      await tapInSight(tester, buttonLabeled('Show example'));
      expect(
        find.text('Your instructions: Cannot evaluate the expression.'),
        findsOne,
      );
      expect(find.textContaining('<environment>'), findsOne);
      await tapInSight(tester, buttonLabeled('Done'));
      expect(fake.settingsEdits, isEmpty);
      await closeView(tester, d);
    },
    variant: onMac,
  );

  testWidgets(
    'the daemon checks after a pause, a late error cannot block Save',
    (tester) async {
      final (fake, d) = await _open(tester);
      final slow = Completer<PreviewDeshiPromptResponse>();
      const why = 'Go template, line 1: unknown field';
      fake.on(
        (input) => switch (input) {
          PreviewDeshiPromptRequest(text: '{{.Env}}') =>
            PreviewDeshiPromptResponse(problem: why),
          PreviewDeshiPromptRequest(text: '{{.Other}}') => slow.future,
          _ => null,
        },
      );
      bool canSave() =>
          tester.widget<Button>(buttonLabeled('Save')).onPressed != null;
      await tester.enterText(_own, '{{.Bad}}');
      await tester.enterText(_own, '{{.Env}}');
      await tester.pump(Waits.typing);
      await tester.pumpAndSettle();
      expect(
        fake.calls.whereType<PreviewDeshiPromptRequest>().single.text,
        '{{.Env}}',
      );
      expect(find.text(why), findsOne);
      expect(canSave(), isFalse);
      await tester.enterText(_own, '{{.Other}}');
      await tester.pump(Waits.typing);
      await tester.enterText(_own, '{{.Folder}}');
      await tester.pump(Waits.typing);
      slow.complete(PreviewDeshiPromptResponse(problem: why));
      await tester.pumpAndSettle();
      expect(canSave(), isTrue);
      expect(find.text(why), findsNothing);
      expect(fake.settingsEdits, isEmpty);
      await closeView(tester, d);
    },
    variant: onMac,
  );

  testWidgets(
    'Command I replaces the rest of a token and keeps its closing pair',
    (tester) async {
      final (_, d) = await _open(tester);
      await tester.enterText(_own, 'Use {{.ProjectName}}.');
      final controller = tester.widget<TextField>(_own).controller!
        ..selection = const TextSelection.collapsed(offset: 9);
      await tester.pumpAndSettle();
      await tester.sendKeyDownEvent(LogicalKeyboardKey.metaLeft);
      await _key(tester, LogicalKeyboardKey.keyI);
      await tester.sendKeyUpEvent(LogicalKeyboardKey.metaLeft);
      expect(_menu, findsOne);
      await _key(tester, LogicalKeyboardKey.enter);
      expect(controller.text, 'Use {{.ProjectRoot}}.');
      expect(controller.selection.extentOffset, controller.text.length - 1);
      await closeView(tester, d);
    },
    variant: onMac,
  );
}
