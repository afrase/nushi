import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/changes/changes_view.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/theme/tokens.dart';

import 'fake_daemon.dart';
import 'harness.dart';

// Where the keys are in Changes, as it looks: the file list's picked row
// on the accent's tint while the list has them, grey while the diff has
// them, and then a ring inside the diff's block.

FileChange _file(String path, List<String> old, List<String> neu) => FileChange(
  path: path,
  oldText: old.join('\n'),
  newText: neu.join('\n'),
  added: neu.length,
  removed: old.length,
);

// Plain text, which no highlighter colours: its colours would come from
// another isolate, at no set frame.
final List<FileChange> _files = [
  _file('NOTES.txt', ['Greenhouse'], ['Greenhouse', '', 'Waters at dusk.']),
  _file(
    'garden/beds/raised.txt',
    ['six litres', 'at dawn'],
    ['six litres', 'at dusk'],
  ),
  _file(
    'garden/timer.txt',
    ['start 06:00', 'run 20 minutes', 'skip when it rains'],
    ['start 19:00', 'run 25 minutes', 'skip when it rains', 'log each run'],
  ),
];

void main() {
  setUpAll(loadFonts);

  for (final (theme, tokens) in [
    ('dark', Tokens.dark),
    ('light', Tokens.light),
  ]) {
    testWidgets('the list, then the diff, with the keys, $theme', (
      tester,
    ) async {
      viewport(tester, const Size(820, 260));
      final fake = FakeDaemon([])
        ..answer = (input) => switch (input) {
          GetFolderStatusRequest() => GetFolderStatusResponse(
            git: true,
            branch: 'dusk',
            defaultBase: 'main',
          ),
          GetDiffRequest() => GetDiffResponse(files: _files),
          _ => null,
        };
      final daemon = await fake.connect(tester);
      final chat = ChatState('c', '/greenhouse')..scope = 'branch';
      addTearDown(() => chat.scope = null);
      await tester.pumpWidget(
        themed(
          ChangesView(chat: chat, daemon: daemon),
          tokens: tokens,
        ),
      );
      await tester.pumpAndSettle();
      await tester.sendKeyEvent(LogicalKeyboardKey.arrowDown);
      await tester.pumpAndSettle();
      await expectLater(
        find.byType(ChangesView),
        matchesGoldenFile('goldens/changes_keys_list_$theme.png'),
      );
      await tester.sendKeyEvent(LogicalKeyboardKey.tab);
      await tester.pumpAndSettle();
      await expectLater(
        find.byType(ChangesView),
        matchesGoldenFile('goldens/changes_keys_diff_$theme.png'),
      );
      await tester.pumpWidget(const SizedBox());
      daemon.dispose();
    });
  }
}
