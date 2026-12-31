// Settings › Model providers › Instructions: Nushi's part to read, the
// user's own text to edit, kept as the setting deshi.instructions.
import 'dart:async';
import 'dart:convert';

import 'package:connectrpc/connect.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/connections/deshi_instructions.dart';
import 'package:nushi/connections/prompt_box.dart';
import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/motion/disclosure.dart';
import 'package:nushi/settings/settings_file.dart';

import 'connections_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';
import 'settings_harness.dart';

const _id = 'deshi.instructions';
const _promptId = 'deshi.prompt';
const ValueKey<String> _own = ValueKey('box deshi.instructions');
const ValueKey<String> _fold = ValueKey('deshi-instructions-fold');
const ValueKey<String> _prompt = ValueKey('box deshi.prompt');
const ValueKey<String> _promptFold = ValueKey('deshi-prompt-fold');
const ValueKey<String> _changed = ValueKey(
  'setting-changed deshi.instructions',
);

/// The page with the user's text [own] in the settings file.
Future<(FakeDaemon, Daemon)> _page(
  WidgetTester tester, {
  String own = '',
}) async {
  final fake = settingsFake();
  fake.answer = FakeConnections(bakeryAndGarden()).over(fake.answer);
  if (own.isNotEmpty) fake.settingsValues[_id] = jsonEncode(own);
  final d = await fake.connect(tester);
  await _show(tester, d);
  return (fake, d);
}

Future<void> _show(WidgetTester tester, Daemon d) => pumpSettings(
  tester,
  d,
  SettingsSection.connections,
  size: const Size(1000, 1400),
);

String _text(WidgetTester tester) =>
    tester.widget<TextField>(find.byKey(_own)).controller!.text;

/// The button under the system prompt's box.
Finder _inPrompt(String label) => find.descendant(
  of: find.ancestor(of: find.byKey(_prompt), matching: find.byType(PromptBox)),
  matching: buttonLabeled(label),
);

bool _canSave(WidgetTester tester) =>
    tester.widget<Button>(buttonLabeled('Save')).onPressed != null;

void main() {
  setUpAll(loadFonts);

  testWidgets('input token estimate follows both drafts, including a folded '
      'prompt, without saving', (tester) async {
    final (fake, d) = await _page(tester);
    final fixture = FakeConnections();
    final fixed = (fixture.prompt.length / 4).ceil();
    final standard = (fixture.deshisPrompt.length / 4).ceil();
    Finder total(int editable) =>
        find.text('≈ ${editable + fixed} input tokens');
    expect(total(standard), findsOne);
    await tester.enterText(find.byKey(_own), '  Bake bread.  ');
    await tester.pump();
    expect(total(standard + 3), findsOne);
    await tester.tap(find.byKey(const ValueKey('edit-system-prompt')));
    await tester.pumpAndSettle();
    await tester.enterText(find.byKey(_prompt), 'Bake');
    await tester.pump();
    expect(total(4), findsOne);
    await tester.tap(find.byKey(_promptFold));
    await tester.pumpAndSettle();
    await tester.tap(total(4));
    await tester.pumpAndSettle();
    final heading = find.text('Estimated input tokens');
    expect(heading, findsOne);
    final diagram = find
        .ancestor(of: heading, matching: find.byType(Column))
        .first;
    expect(
      tester.getCenter(diagram).dx,
      closeTo(tester.getCenter(total(4)).dx, 2),
    );
    expect(find.text('1'), findsOne);
    expect(find.text('3'), findsOne);
    expect(find.text('$fixed'), findsOne);
    await tester.tap(find.byKey(_promptFold));
    await tester.pumpAndSettle();
    await tester.tap(_inPrompt('Cancel'));
    await tester.pumpAndSettle();
    expect(total(standard + 3), findsOne);
    expect(fake.settingsEdits, isEmpty);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets(
    'the template reference gives a condition to copy into either box',
    (tester) async {
      final (fake, d) = await _page(tester);
      await tester.tap(buttonLabeled('Template fields'));
      await tester.pumpAndSettle();
      expect(find.text('Go template fields'), findsOne);
      final copied = clipboardCopies(tester);
      expect(find.text('{{.ModelID}}'), findsOne);
      expect(find.text('{{.ModelName}}'), findsOne);
      expect(find.text('{{.ContextWindow}}'), findsOne);
      expect(find.text('{{.PruneContext}}'), findsOne);
      expect(find.textContaining('{{if and .PruneContext'), findsOne);
      await tester.tap(find.text('{{.ContextWindow}}'));
      await tester.pumpAndSettle();
      expect(copied.single, '{{.ContextWindow}}');
      await tester.tap(buttonLabeled('Copy').last);
      await tester.pumpAndSettle();
      final example = tester
          .widget<EditableText>(find.textContaining('{{if .InGit}}'))
          .controller
          .text;
      expect(example, contains('{{.ProjectRoot}}'));
      expect(copied.last, example);
      await tester.tap(buttonLabeled('Done'));
      await tester.pumpAndSettle();
      await tester.enterText(find.byKey(_own), example);
      await tester.pump();
      await tester.tap(buttonLabeled('Save'));
      await tester.pumpAndSettle();
      expect(fake.settingsValues[_id], jsonEncode(example));
      await closeView(tester, d);
    },
    variant: onMac,
  );

  testWidgets('a daemon before Go templates keeps the three old fields', (
    tester,
  ) async {
    final fake = settingsFake();
    final c = FakeConnections()..deshisPrompt = 'You bake in {folder}.';
    final rest = fake.answer;
    fake.answer = (input) => input is PingRequest
        ? PingResponse(apiVersion: deshiTemplatesApi - 1)
        : c.answer(input) ?? rest?.call(input);
    final d = await fake.connect(tester);
    await _show(tester, d);
    expect(buttonLabeled('Template fields'), findsNothing);
    expect(buttonLabeled('Preview'), findsNothing);
    expect(find.textContaining('{folder}, {system} and {date}'), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("Nushi's part is folded and only to read", (tester) async {
    final (_, d) = await _page(tester);
    bool open() => tester
        .widget<Disclosure>(
          find
              .descendant(
                of: find.byType(DeshiInstructions),
                matching: find.byType(Disclosure),
              )
              .last,
        )
        .open;
    expect(open(), isFalse);
    expect(find.text('New chats only'), findsOne);
    final button = find.byKey(_fold);
    final at = tester.getRect(button);
    await tester.tap(button);
    await tester.pumpAndSettle();
    expect(open(), isTrue);
    expect(find.textContaining('Show images with'), findsOne);
    expect(tester.getRect(button), at);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('The default prompt is there to read, and Edit makes it editable '
      'where it is', (tester) async {
    final (_, d) = await _page(tester);
    expect(find.byKey(_prompt), findsNothing);
    await tester.tap(find.byKey(_promptFold));
    await tester.pumpAndSettle();
    TextField box() => tester.widget<TextField>(find.byKey(_prompt));
    expect(box().readOnly, isTrue);
    expect(box().controller!.text, FakeConnections().deshisPrompt);
    Rect words() => tester.getRect(
      find.descendant(
        of: find.byKey(_prompt),
        matching: find.byType(EditableText),
      ),
    );
    final (at, edit) = (
      words(),
      tester.getRect(find.byKey(const ValueKey('edit-system-prompt'))),
    );
    await tester.tap(find.byKey(const ValueKey('edit-system-prompt')));
    await tester.pumpAndSettle();
    expect(box().readOnly, isFalse);
    expect(words(), at);
    expect(
      tester.getRect(find.byKey(const ValueKey('edit-system-prompt'))),
      edit,
    );
    expect(
      find.textContaining('Your text replaces the entire default prompt.'),
      findsOne,
    );
    // The caret is at its start.
    expect(box().focusNode!.hasFocus, isTrue);
    expect(box().controller!.selection.baseOffset, 0);
    // Cancel gives up what was typed.
    await tester.enterText(find.byKey(_prompt), 'You bake.');
    await tester.pump();
    await tester.tap(_inPrompt('Cancel'));
    await tester.pumpAndSettle();
    expect(box().readOnly, isTrue);
    expect(box().controller!.text, contains('You are a coding agent'));
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a text in its place is marked, survives another prompt of '
      "Deshi's, and Reset asks and takes it away", (tester) async {
    final (fake, d) = await _page(tester);
    await tester.tap(find.byKey(const ValueKey('edit-system-prompt')));
    await tester.pumpAndSettle();
    await tester.enterText(find.byKey(_prompt), 'You bake in {{.Folder}}.');
    await tester.pump();
    await tester.tap(_inPrompt('Save'));
    await tester.pumpAndSettle();
    expect(fake.settingsValues[_promptId], '"You bake in {{.Folder}}."');
    expect(tester.widget<TextField>(find.byKey(_prompt)).readOnly, isTrue);
    const mark = ValueKey('setting-changed $_promptId');
    expect(find.byKey(mark), findsOne);
    // Edited again, the advice is there and nothing is said to be saved.
    await tester.tap(find.byKey(const ValueKey('edit-system-prompt')));
    await tester.pumpAndSettle();
    expect(find.text('Saved'), findsNothing);
    expect(
      find.textContaining('Your text replaces the entire default prompt.'),
      findsOne,
    );
    await tester.tap(_inPrompt('Cancel'));
    await tester.pumpAndSettle();
    expect(find.text('Default'), findsNothing);
    expect(find.byKey(mark), findsOne);

    await tester.tap(buttonLabeled('Reset'));
    await tester.pumpAndSettle();
    expect(find.text('Use the default system prompt?'), findsOne);
    await tester.tap(buttonLabeled('Reset').last);
    await tester.pumpAndSettle();
    expect(fake.settingsValues, isNot(contains(_promptId)));
    expect(find.byKey(mark), findsNothing);
    expect(buttonLabeled('Reset'), findsNothing);
    expect(
      tester.widget<TextField>(find.byKey(_prompt)).controller!.text,
      contains('You are a coding agent'),
    );
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('an empty text or the default prompt is a reset', (tester) async {
    final (fake, d) = await _page(tester);
    final own = FakeConnections().deshisPrompt;
    for (final text in ['  ', '$own\n']) {
      fake.settingsValues[_promptId] = '"You bake."';
      fake.settingsChanged();
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const ValueKey('edit-system-prompt')));
      await tester.pumpAndSettle();
      await tester.enterText(find.byKey(_prompt), text);
      await tester.pump();
      await tester.tap(_inPrompt('Save'));
      await tester.pumpAndSettle();
      expect(fake.settingsValues, isNot(contains(_promptId)));
      expect(
        tester.widget<TextField>(find.byKey(_prompt)).controller!.text.trim(),
        own,
      );
    }
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('what was typed is there again after Hide, and after the page '
      'was left', (tester) async {
    final (_, d) = await _page(tester);
    await tester.tap(find.byKey(const ValueKey('edit-system-prompt')));
    await tester.pumpAndSettle();
    await tester.enterText(find.byKey(_prompt), 'You bake');
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(_promptFold));
    await tester.pumpAndSettle();
    expect(find.byKey(_prompt), findsNothing);
    await tester.tap(find.byKey(const ValueKey('edit-system-prompt')));
    await tester.pumpAndSettle();
    expect(find.text('You bake'), findsOne);
    await pumpSettings(tester, d, SettingsSection.logs);
    await _show(tester, d);
    expect(find.text('You bake'), findsOne);
    await tester.tap(_inPrompt('Cancel'));
    await tester.pumpAndSettle();
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('the own text is saved by a press, lines and all, and taken '
      'out of the file once it is empty', (tester) async {
    final (fake, d) = await _page(tester);
    expect(_canSave(tester), isFalse);
    await tester.enterText(find.byKey(_own), 'Weigh the flour.\nTwice.');
    await tester.pump(settingsWriteAfterTyping * 2);
    expect(fake.settingsEdits, isEmpty, reason: 'only typed yet');
    expect(find.byKey(_changed), findsNothing);
    await tester.tap(buttonLabeled('Save'));
    await tester.pumpAndSettle();
    expect(fake.settingsValues[_id], r'"Weigh the flour.\nTwice."');
    expect(find.text('Saved'), findsOne);
    expect(find.byKey(_changed), findsOne);
    expect(_canSave(tester), isFalse);

    await tester.enterText(find.byKey(_own), ' ');
    await tester.pump();
    expect(find.text('Saved'), findsNothing);
    await tester.tap(buttonLabeled('Save'));
    await tester.pumpAndSettle();
    expect(fake.settingsValues, isNot(contains(_id)));
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('it follows the file, but never over what is being typed, '
      'which is there again with the page', (tester) async {
    final (fake, d) = await _page(tester, own: 'Weigh the flour.');
    expect(_text(tester), 'Weigh the flour.');
    fake.settingsValues[_id] = '"Sift it."';
    fake.settingsChanged();
    await tester.pumpAndSettle();
    expect(_text(tester), 'Sift it.');

    await tester.enterText(find.byKey(_own), 'Sift it twice');
    fake.settingsValues[_id] = '"Bake at noon."';
    fake.settingsChanged();
    await tester.pumpAndSettle();
    expect(_text(tester), 'Sift it twice');

    await pumpSettings(tester, d, SettingsSection.logs);
    await _show(tester, d);
    expect(_text(tester), 'Sift it twice');
    await tester.tap(buttonLabeled('Cancel'));
    await tester.pumpAndSettle();
    expect(_text(tester), 'Bake at noon.');
    expect(_canSave(tester), isFalse);
    expect(buttonLabeled('Cancel'), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('one too long says so and is not sent', (tester) async {
    final (fake, d) = await _page(tester);
    // Counted as the daemon counts, a pretzel once.
    await tester.enterText(find.byKey(_own), '🥨' * 8000);
    await tester.pump();
    expect(_canSave(tester), isTrue);
    await tester.enterText(find.byKey(_own), '🥨' * 8001);
    await tester.pump();
    expect(find.text('Too long: 8001 of 8000 characters.'), findsOne);
    expect(_canSave(tester), isFalse);
    expect(fake.settingsEdits, isEmpty);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a file that refuses it leaves the text in the box', (
    tester,
  ) async {
    final (fake, d) = await _page(tester);
    await tester.enterText(find.byKey(_own), 'Weigh the flour.');
    await tester.pump();
    final rest = fake.answer;
    fake.answer = (input) => input is EditSettingsRequest
        ? throw ConnectException(
            Code.failedPrecondition,
            "settings.json has an error on line 4, so it wasn't changed",
          )
        : rest?.call(input);
    await tester.tap(buttonLabeled('Save'));
    await tester.pumpAndSettle();
    expect(_text(tester), 'Weigh the flour.');
    expect(find.text('Saved'), findsNothing);
    expect(_canSave(tester), isTrue);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a daemon from before it says to restart, and the providers '
      'are there', (tester) async {
    final fake = settingsFake();
    final c = FakeConnections(bakeryAndGarden());
    final rest = fake.answer;
    fake.answer = (input) => input is PingRequest
        ? PingResponse(apiVersion: deshiPromptApi - 1)
        : c.answer(input) ?? rest?.call(input);
    final d = await fake.connect(tester);
    await _show(tester, d);
    expect(
      find.text(
        "Restart Nushi's daemon to give Deshi instructions of your own.",
      ),
      findsOne,
    );
    expect(find.byKey(_own), findsNothing);
    expect(saying('bakery', .connected), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  for (final (sizeName, size) in const [
    ('1700', Size(1700, 1100)),
    ('720', Size(720, 1100)),
  ]) {
    for (final b in Brightness.values) {
      renderTest('looks: $sizeName, ${b.name}', (tester) async {
        final fake = settingsFake()
          ..settingsValues['appearance.theme'] = '"tokyo-night"';
        final c = FakeConnections(bakeryAndGarden());
        final list = Completer<Object?>();
        final rest = fake.answer;
        fake.answer = (input) => input is ListConnectionsRequest
            ? list.future
            : c.answer(input) ?? rest?.call(input);
        final d = await pumpSettingsApp(
          tester,
          fake,
          SettingsSection.connections,
          size: size,
          brightness: b,
        );
        Future<void> look(String state) => render(
          tester,
          find.byType(NushiApp),
          'instructions_${state}_${sizeName}_${b.name}',
        );
        await tester.pump(const Duration(seconds: 1));
        expect(find.byType(Shimmer), findsWidgets);
        await look('loading');
        list.complete(c.answer(ListConnectionsRequest()));
        await tester.pumpAndSettle();
        await look('none');
        await tapInSight(tester, find.textContaining('input tokens'));
        await look('tokens');
        await tester.enterText(find.byKey(_own), 'Use metric units.');
        await tapInSight(tester, buttonLabeled('Show example'));
        await look('context');
        await tapInSight(tester, buttonLabeled('Add variable'));
        await look('variables');
        await tapInSight(tester, find.textContaining('.InGit '));
        await tapInSight(tester, find.byKey(const ValueKey('preview-globals')));
        await look('globals');
        await tapInSight(tester, buttonLabeled('Add variable'));
        await tapInSight(tester, find.textContaining('.ContextWindow '));
        await look('overrides');
        await tapInSight(tester, buttonLabeled('Done'));
        await tapInSight(tester, buttonLabeled('Template fields'));
        await look('fields');
        await tapInSight(tester, buttonLabeled('Done'));
        await tapInSight(tester, find.byKey(_fold));
        await tester.enterText(
          find.byKey(_own),
          'Answer in British English.\n\nThe bakery opens at six: never '
          'restart its site between six and noon.',
        );
        await tester.pumpAndSettle();
        await look('typed');
        await tapInSight(tester, buttonLabeled('Save'));
        await look('saved');
        await tester.enterText(find.byKey(_own), 'Weigh it. ' * 801);
        await tester.pumpAndSettle();
        await look('long');
        await tester.enterText(find.byKey(_own), 'Answer in British English.');
        await tapInSight(tester, buttonLabeled('Save'));
        await tapInSight(tester, find.byKey(_fold));
        await tapInSight(tester, find.byKey(_promptFold));
        await look('prompt_shown');
        await tapInSight(
          tester,
          find.byKey(const ValueKey('edit-system-prompt')),
        );
        await look('prompt_edited');
        const intro =
            'You are a coding agent working in {{.Folder}} on {{.System}}.\n'
            'Today is {{.Weekday}}, {{.Date}}.\n\n'
            '{{if eq .OS "darwin"}}Prefer native macOS tools.{{end}}\n'
            '{{if .InGit}}\nProject root: ';
        final box = find.byKey(_prompt);
        const start = '$intro{{.Pr';
        const notes =
            '# While you work\nKeep the user informed. '
            'Run focused tests before you finish.';
        const after =
            '\nCheck for uncommitted changes before editing.\n'
            '{{end}}\n\n$notes';
        tester.testTextInput.updateEditingValue(
          const TextEditingValue(
            text: '$start}}$after',
            selection: TextSelection.collapsed(offset: start.length),
          ),
        );
        await tester.pumpAndSettle();
        final menu = find.byKey(
          const ValueKey('editor-completions'),
          skipOffstage: false,
        );
        expect(tester.getRect(menu).right, lessThan(size.width));
        expect(tester.getRect(menu).left, greaterThan(0));
        await look('suggestions');
        fake.on(
          (input) => switch (input) {
            PreviewDeshiPromptRequest(render: true) =>
              PreviewDeshiPromptResponse(
                result:
                    'You are a coding agent working in /work/atlas/web on macOS (arm64).\n'
                    'Today is Tuesday, 2026-12-29.\n\n'
                    'Prefer native macOS tools.\n\nProject root: /work/atlas\n'
                    'Check for uncommitted changes before editing.\n\n\n'
                    '$notes',
              ),
            PreviewDeshiPromptRequest(text: 'Use {{.Env}}.') =>
              PreviewDeshiPromptResponse(
                problem: 'Go template, line 1: unknown field',
              ),
            _ => null,
          },
        );
        await tester.enterText(box, '$intro{{.ProjectRoot}}$after');
        await tester.pumpAndSettle();
        await tapInSight(tester, buttonLabeled('Preview').first);
        await look('preview');
        await tapInSight(tester, buttonLabeled('Back to template'));
        await tester.enterText(box, 'Use {{.Env}}.');
        await tester.pump(const Duration(seconds: 1));
        await tester.pumpAndSettle();
        await look('error');
        await tester.enterText(
          find.byKey(_prompt),
          'You bake in {{.Folder}}. Today is {{.Date}}.\n\n'
          'Check the timers before you start.',
        );
        await tester.pumpAndSettle();
        await tapInSight(tester, _inPrompt('Save'));
        await look('prompt_changed');
        await tapInSight(
          tester,
          find.byKey(const ValueKey('edit-system-prompt')),
        );
        await look('prompt_edited_again');
        await tapInSight(tester, _inPrompt('Cancel'));
        await tapInSight(tester, find.byKey(_promptFold));
        await look('prompt_changed_folded');
        await closeView(tester, d);
      }, variant: onMac);

      renderTest('looks, an older daemon: $sizeName, ${b.name}', (
        tester,
      ) async {
        final fake = settingsFake();
        final c = FakeConnections(bakeryAndGarden());
        fake.answer = c.over(fake.answer);
        final d = await pumpSettingsApp(
          tester,
          fake,
          SettingsSection.connections,
          size: size,
          brightness: b,
        );
        // The app bundles a newer one, whose turn comes when all is idle.
        d.bundled = '7-2000';
        final rest = fake.answer;
        fake.answer = (input) => switch (input) {
          PingRequest() => PingResponse(
            apiVersion: deshiPromptApi - 1,
            build: '7-1000',
          ),
          RestartWhenIdleRequest() => RestartWhenIdleResponse(),
          _ => rest?.call(input),
        };
        await d.ping();
        await tester.pumpAndSettle();
        await render(
          tester,
          find.byType(NushiApp),
          'instructions_older_${sizeName}_${b.name}',
        );
        await tapInSight(tester, buttonLabeled('Add'));
        await render(
          tester,
          find.byType(NushiApp),
          'instructions_older_choice_${sizeName}_${b.name}',
        );
        await closeView(tester, d);
      }, variant: onMac);
    }
  }
}
