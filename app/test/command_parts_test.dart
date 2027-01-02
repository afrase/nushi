import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/phone/phone_app.dart';
import 'package:nushi/transcript/command_parts.dart';
import 'package:nushi/transcript/message_actions.dart';
import 'package:nushi/transcript/tool_calls.dart';

import 'fake_daemon.dart';
import 'harness.dart';

const _script =
    'cd project\n'
    'git diff --stat origin/main...HEAD && '
    'go test ./internal/catalog -run TestEmptyBasket -count=1';

Item _call(String id, String summary, String script, {bool failed = false}) =>
    Item(
      id: id,
      kind: ItemKind.ITEM_KIND_TOOL_CALL,
      toolKind: 'execute',
      title: 'cd project …',
      commandSummary: summary,
      input: jsonEncode({'command': script}),
      status: failed ? 'failed' : 'completed',
      text: failed
          ? 'Exit code 8\n\n```\nCheck failed\nMissing fixture\n```'
          : '```\nPassed\n```',
    );

void main() {
  setUpAll(loadFonts);
  test('running commands use the same targets as their rows', () {
    for (final e in {
      'Read seeds.dart': 'Reading seeds.dart',
      'Search for mint in lib/': 'Searching for mint in lib/',
      'List files in lib/': 'Listing files in lib/',
      'Python: Check seedlings, 5 lines':
          'Running Python: Check seedlings, 5 lines',
      'git status': 'Running git status',
      '': 'Running cd project …',
    }.entries) {
      expect(doingOf(_call('plot', e.key, _script)), e.value);
    }
  });
  for (final width in [348.0, 720.0]) {
    testWidgets('shell activity at $width preserves the plain label', (
      tester,
    ) async {
      final calls = [
        _call(
          'read',
          'Read palette.dart and colors.dart, 3 searches',
          'cat palette.dart colors.dart && rg blue && rg green && rg red',
        ),
        _call(
          'search',
          'Search for resetColor in lib/panels/',
          'rg -n resetColor lib/panels/',
          failed: true,
        ),
        _call(
          'script',
          'Python mentions data/colors.json, 2 lines',
          "python3 - <<'PY'\nimport json\n"
              "print(json.load(open('data/colors.json')))\nPY",
        ),
        _call(
          'purpose',
          'Python: Check for duplicate colors, 4 lines',
          "python3 - <<'PY'\ncolors = ['red', 'blue', 'red']\n"
              'unique = set(colors)\n'
              'extra = len(colors) - len(unique)\nprint(extra)\nPY',
        ),
        _call(
          'test',
          'flutter test test/color_picker_test.dart',
          'flutter test test/color_picker_test.dart',
        ),
      ];
      const key = ValueKey('shell-activity');
      await tester.pumpWidget(
        themed(
          RepaintBoundary(
            key: key,
            child: SizedBox(
              width: width,
              child: Padding(
                padding: const EdgeInsets.all(12),
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  spacing: 14,
                  children: [for (final call in calls) ToolCallView(call)],
                ),
              ),
            ),
          ),
          banner: false,
        ),
      );
      await tester.pumpAndSettle();
      for (final call in calls) {
        final label = call.commandSummary
            .replaceAll(' searches', '\u00a0searches')
            .replaceAll(' lines', '\u00a0lines');
        expect(find.text(label), findsOne);
        expect(callTitle(call), call.commandSummary);
      }
      expect(find.text('failed'), findsOne);
      await render(tester, find.byKey(key), 'shell-activity-${width.toInt()}');
    });
  }
  test('use the script, not a description, and fall back on a cut input', () {
    for (final key in ['command', 'cmd', 'CommandLine']) {
      expect(commandTextOf(Item(input: jsonEncode({key: _script}))), _script);
    }
    expect(commandTextOf(Item(input: '{"command":"…', title: 'date')), 'date');
  });
  testWidgets('command and output open independently and copy without markup', (
    tester,
  ) async {
    final it = _call('basket', 'cd; git diff && go test', _script);
    expect(runFolded([it]), '$_script\n${it.text}');
    await tester.pumpWidget(themed(ToolCallView(it)));
    await tester.tap(find.text(it.commandSummary));
    await tester.pumpAndSettle();
    expect(find.text(_script, findRichText: true), findsOne);
    expect(find.text('Passed'), findsNothing);
    expect(
      tester.widgetList<CopyAction>(find.byType(CopyAction)).map((c) => c.text),
      [_script, 'Passed'],
    );
    await tester.tap(find.text('Output (1 line)'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Command'));
    await tester.pumpAndSettle();
    expect(find.text(_script, findRichText: true), findsNothing);
    expect(find.text('Passed'), findsOne);
  });
  testWidgets('a long command wraps past the shortened title', (tester) async {
    final script = 'echo ${'x' * 300}\necho last';
    final it = _call('long', 'echo; echo', script);
    Collapsible.opened.add('long');
    await tester.pumpWidget(themed(ToolCallView(it)));
    final full = find.text(script, findRichText: true);
    expect(full, findsOne);
    expect(tester.getSize(full).height, greaterThan(40));
    expect(find.text(it.title), findsNothing);
  });
  for (final MapEntry(key: name, value: screen) in iPhones.entries) {
    testWidgets('a one-line summary opens to the script on $name', (
      tester,
    ) async {
      const summary =
          'Shell script: Check the catalog for duplicate entries '
          'and refresh the basket fixtures';
      final call = _call('catalog', summary, _script)
        ..started = msAgo(const Duration(seconds: 2))
        ..ended = msAgo(const Duration(seconds: 1))
        ..backgroundCommand = BackgroundCommand(id: 'job', state: 'done');
      final c = chat('basket', 'deshi', 'Update the catalog');
      final fake = FakeDaemon([c])..chatItems[c.id] = [call];
      final phone = await startPhone(
        tester,
        fake,
        size: screen.size,
        insets: screen.insets,
        brightness: Brightness.light,
      );
      await tester.tap(find.text(c.title));
      await tester.pumpAndSettle();
      await render(tester, find.byType(PhoneApp), 'background-script-$name');
      final row = find.byType(ToolCallView);
      expect(find.text('1s'), findsOne);
      const note = 'in the background: done';
      expect(find.text(name == 'landscape' ? note : 'done'), findsOne);
      expect(find.bySemanticsLabel(RegExp(note)), findsOne);
      final title = find.text(summary);
      final text = tester.widget<Text>(title);
      expect(text.maxLines, 1);
      expect(text.overflow, TextOverflow.ellipsis);
      expect(
        tester.getSize(title).width,
        greaterThan(tester.getSize(row).width / 2),
      );
      await tester.tap(title);
      await tester.pumpAndSettle();
      expect(find.text(_script, findRichText: true), findsOne);
      await endPhone(tester, phone);
    }, variant: onPhone);
  }
  testWidgets('background failure counts once and opens its output', (
    tester,
  ) async {
    final it = _call('bg', 'go test', 'go test ./...')
      ..backgroundCommand = BackgroundCommand(state: 'failed')
      ..text = 'Exit code 3';
    Collapsible.opened.addAll(['group bg', 'bg']);
    await tester.pumpWidget(themed(RunView([it])));
    expect(find.text('1 failed'), findsOne);
    expect(find.text('in the background: failed'), findsOne);
    expect(find.text('Exit code 3'), findsOne);
  });
  for (final width in [350.0, 820.0]) {
    testWidgets('failure shows the exit and output at $width', (tester) async {
      viewport(tester, Size(width, 390));
      final calls = [
        _call(
          'a',
          'cd; git switch; for { gh pr checks }; tail',
          'cd project; git switch test; for n in 1 2; '
              r'do gh pr checks "$n"; done; tail report',
        ),
        _call('b', 'cd; git diff && go test', _script, failed: true),
        _call('c', 'gh run view', 'gh run view 123 --json jobs'),
      ];
      Collapsible.opened.addAll(['group a', 'b']);
      await tester.pumpWidget(
        themed(
          Padding(padding: const EdgeInsets.all(12), child: RunView(calls)),
          banner: false,
        ),
      );
      final title = tester.widget<Text>(find.text(calls.first.commandSummary));
      expect(title.maxLines, 1);
      expect(title.overflow, TextOverflow.ellipsis);
      expect(
        tester.getSize(find.byType(ToolCallView).first).height,
        Collapsible.nestedHeight,
      );
      expect(find.text('Exit code 8'), findsOne);
      expect(find.text('Check failed\nMissing fixture'), findsOne);
      expect(find.text('Output (2 lines)'), findsOne);
      await render(tester, find.byType(MaterialApp), 'commands_$width');
    });
  }
}
