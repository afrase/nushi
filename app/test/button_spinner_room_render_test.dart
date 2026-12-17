import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/composer/draft.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/keys/keys.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/transcript/cards.dart';
import 'package:nushi/transcript/questions/question_card.dart';

import 'fake_daemon.dart' show loadFonts;
import 'harness.dart';

// To look at (`make renders TEST=test/button_spinner_room_render_test.dart`):
// every Button whose words a spinner joins, at rest and while it runs, in
// each size, dark and light, at real size and at 3x, so the room left of
// the spinner can be judged against the button's right end (ADR 0153's
// 2026-12-17 note); and a permission card's and a question card's
// answers, pressed and past the wait.

/// A button at rest and while it runs, side by side.
typedef _Pair = Widget Function({required bool running});

final Map<String, _Pair> _pairs = {
  "Run now, its own words (a schedule's)": ({required running}) => Button(
    label: 'Run now',
    runningLabel: 'Run now',
    running: running,
    held: true,
    onPressed: running ? null : () {},
  ),
  'Save, then Saving…': ({required running}) => Button(
    label: 'Save',
    runningLabel: 'Saving…',
    running: running,
    held: true,
    onPressed: running ? null : () {},
  ),
  'Reload, an icon': ({required running}) => Button(
    label: 'Reload',
    icon: Icons.sync,
    runningLabel: 'Reloading…',
    running: running,
    held: true,
    onPressed: running ? null : () {},
  ),
  'Turn on, primary, its own words': ({required running}) => Button(
    label: 'Turn on',
    runningLabel: 'Turn on',
    kind: ButtonKind.primary,
    running: running,
    held: true,
    onPressed: running ? null : () {},
  ),
  'Send, an answer with its key': ({required running}) => Button(
    label: 'Send',
    runningLabel: 'Send',
    hint: enterLabel,
    kind: ButtonKind.primary,
    running: running,
    held: true,
    onPressed: running ? null : () {},
  ),
  'Auto (120k), a menu, its own words': ({required running}) => Button(
    label: 'Auto (120k)',
    runningLabel: 'Auto (120k)',
    menu: true,
    roomFor: const ['Auto (999.9k)', 'Off'],
    running: running,
    held: true,
    onPressed: running ? null : () {},
  ),
};

/// The sheet: each pair in each size, its name over it.
Widget _sheet(BuildContext context) {
  final theme = NushiTheme.of(context);
  final t = theme.t;
  return ColoredBox(
    color: t.base,
    child: Padding(
      padding: const EdgeInsets.all(16),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        spacing: 10,
        children: [
          for (final MapEntry(key: name, value: pair) in _pairs.entries)
            Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              spacing: 4,
              children: [
                Text(name, style: theme.ui(t.textSecondary, size: 12)),
                Row(
                  spacing: 24,
                  children: [
                    for (final size in const [
                      ControlSize.compact,
                      ControlSize.regular,
                      ControlSize.large,
                    ])
                      ControlScale(
                        size: size,
                        child: Row(
                          spacing: 8,
                          children: [pair(running: false), pair(running: true)],
                        ),
                      ),
                  ],
                ),
              ],
            ),
        ],
      ),
    ),
  );
}

void main() {
  setUpAll(loadFonts);
  rendersOnly();

  for (final (theme, tokens) in [
    ('dark', Tokens.dark),
    ('light', Tokens.light),
  ]) {
    for (final ratio in const [1.0, 3.0]) {
      final x = ratio.toInt();
      renderTest('the sheet, $theme, ${x}x', (tester) async {
        viewport(tester, const Size(1040, 600), ratio: ratio);
        await tester.pumpWidget(
          themed(
            const Builder(builder: _sheet),
            tokens: tokens,
            still: true,
            banner: false,
          ),
        );
        await tester.pump();
        await render(tester, find.byType(MaterialApp), 'sheet-$theme-${x}x');
      }, variant: onMac);

      for (final (name, card, label)
          in <(String, Widget Function(Future<void> Function()), String)>[
            (
              'permission',
              (held) => PermissionCard(
                Item(
                  id: 'p',
                  kind: ItemKind.ITEM_KIND_PERMISSION,
                  status: 'pending',
                  title: 'npm run bake',
                  options: [
                    Option(id: 'y', name: 'Allow once'),
                    Option(id: 'a', name: 'Always allow'),
                    Option(id: 'n', name: 'Deny'),
                  ],
                ),
                onAnswer: (_) => held(),
              ),
              'Allow once',
            ),
            (
              'question',
              (held) => QuestionCard(
                Item(
                  id: 'q',
                  kind: ItemKind.ITEM_KIND_QUESTION,
                  status: 'pending',
                  fields: [
                    Field(
                      id: 'question_0',
                      title: 'Which loaf goes in first?',
                      type: FieldType.FIELD_TYPE_TEXT,
                    ),
                  ],
                ),
                agent: 'Claude',
                draft: QuestionDraft(),
                onAnswer: (_) => held(),
              ),
              'Send',
            ),
          ]) {
        renderTest('a $name card, $theme, ${x}x', (tester) async {
          final held = Completer<void>();
          viewport(tester, const Size(640, 360), ratio: ratio);
          await tester.pumpWidget(
            themed(
              Builder(
                builder: (context) => ColoredBox(
                  color: NushiTheme.of(context).t.base,
                  child: Align(
                    alignment: Alignment.topCenter,
                    child: Padding(
                      padding: const EdgeInsets.all(24),
                      child: card(() => held.future),
                    ),
                  ),
                ),
              ),
              tokens: tokens,
              still: true,
              banner: false,
            ),
          );
          await tester.pumpAndSettle();
          if (find.byType(TextField).evaluate().isNotEmpty) {
            await tester.enterText(find.byType(TextField), 'The rye');
            await tester.pump();
          }
          await render(
            tester,
            find.byType(MaterialApp),
            '$name-$theme-${x}x-rest',
          );
          await tester.tap(find.text(label).last);
          await tester.pump();
          await tester.pump(Waits.loading + const Duration(milliseconds: 1));
          await render(
            tester,
            find.byType(MaterialApp),
            '$name-$theme-${x}x-running',
          );
          held.complete();
          await tester.pumpAndSettle();
        }, variant: onMac);
      }
    }
  }
}
