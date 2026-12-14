import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/main.dart';
import 'package:nushi/window/place.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'settings_harness.dart';

// Settings › Assistant's instructions drawn whole, to look at (make
// renders): Nushi's part, then the rules files it points at, each under
// its name, as the daemon's Instructions answers them; wide and narrow,
// dark and light.

/// Nushi's part and its rules files as GetAssistant answers them, cut
/// short and invented in their shape.
const _instructions = '''
<!-- Made by Nushi at each new session. Edits here are lost. Edit SOUL.md. -->
# Assistant

You look after one person: their people, priorities, mail, calendar and
follow-ups. Prefer leaving code to the project chats.

## To do
- TODO.md is the user's list, which you keep for them; its open items
  are below. Before you add, tick, change or pick items, read
  rules/todo.md, then TODO.md (the user may have edited it).
- A message that starts with <nushi-todo .../> or <nushi-todo-do .../>
  starts a focus chat on one item: read rules/focus.md first.

rules/todo.md, read when the agent needs it:

<!-- Made by Nushi at each new session. Edits here are lost. Edit SOUL.md. -->
# Keeping TODO.md

## Adding
- Add without asking when the user said they will do something, asked
  you to remember it, or a date was named. Say so in one line: "Added to
  your list: Ask Theo about the oven (due Wed)."

rules/focus.md, read when the agent needs it:

<!-- Made by Nushi at each new session. Edits here are lost. Edit SOUL.md. -->
# Focus chats

- Work only on that item. When it is done, tick it and add one
  "Result YYYY-MM-DD: ..." line under "## Results" in its note.
''';

void main() {
  setUpAll(loadFonts);

  for (final (size, sizeName) in [
    (const Size(1700, 1000), '1700'),
    (const Size(720, 900), '720'),
  ]) {
    for (final brightness in Brightness.values) {
      final theme = brightness.name;
      renderTest('rules $sizeName $theme', (tester) async {
        final fake = settingsFake()
          ..instructions = _instructions
          ..assistantOn();
        final d = await pumpSettingsApp(
          tester,
          fake,
          SettingsSection.assistant,
          size: size,
          brightness: brightness,
        );
        await tester.tap(
          find.byKey(const ValueKey('assistant-instructions-fold')),
        );
        await tester.pumpAndSettle();
        final text = find.byKey(const ValueKey('assistant-instructions-text'));
        await Scrollable.ensureVisible(tester.element(text), alignment: 1);
        await tester.pumpAndSettle();
        expect(find.textContaining('rules/focus.md, read when'), findsOne);
        expectTextInside(tester, size.width);
        await render(
          tester,
          find.byType(NushiApp),
          'assistant_rules_${sizeName}_$theme',
        );
        await closeView(tester, d);
      }, variant: onMac);
    }
  }
}
