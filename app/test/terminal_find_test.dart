import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart' as pb;
import 'package:nushi/settings/settings.dart';
import 'package:nushi/terminals/terminal_find.dart';
import 'package:nushi/terminals/terminal_panel.dart';
import 'package:xterm2/xterm.dart';

import 'fake_daemon.dart';
import 'fake_shells.dart';
import 'harness.dart';

void main() {
  test('the word under a click, and what it opens', () {
    final dir = tempDir('links');
    final folder = dir.resolveSymbolicLinksSync();
    File('$folder/lib.dart').writeAsStringSync('x');

    final terminal = Terminal()
      ..resize(80, 5)
      ..write('see (lib.dart:12:5), https://example.com/a?b=1. and gone.txt');
    final word = wordAt(terminal, const CellOffset(8, 0));
    expect(word, 'lib.dart:12:5');
    final file = linkOf(word, folder);
    expect((file.path, file.line), ('$folder/lib.dart', 12));

    final url = linkOf(wordAt(terminal, const CellOffset(30, 0)), folder);
    expect(url.url, Uri.parse('https://example.com/a?b=1'));

    // A file that isn't there opens nothing.
    final gone = linkOf(wordAt(terminal, const CellOffset(55, 0)), folder);
    expect((gone.url, gone.path), (null, null));
  });

  test('a path or URL wraps across rows but not hard line breaks', () {
    final terminal = Terminal()
      ..resize(10, 10)
      ..write(
        'before\r\nsee lib/util/parse.dart:12:5\r\nhttps://example.com/a\r\nafter',
      );
    for (final cell in [
      const CellOffset(6, 1),
      const CellOffset(0, 2),
      const CellOffset(4, 3),
    ]) {
      expect(clickTarget(terminal, cell), 'lib/util/parse.dart:12:5');
    }
    expect(
      clickTarget(terminal, const CellOffset(1, 5)),
      'https://example.com/a',
    );
    expect(clickTarget(terminal, const CellOffset(0, 7)), 'after');
  });

  testWidgets(
    'Changes gets the line for unchanged files inside the chat only',
    (tester) async {
      const folder = '/tmp/radishes';
      final fake = FakeDaemon([
        chat('c', 'claude', 'Plant seeds', folder: folder),
      ]);
      FakeShells(
        fake,
        terminals: [
          pb.Terminal(id: 't', chatId: 'c', folder: folder, shell: 'fish'),
        ],
      );
      terminalChats.value = {'c'};
      final daemon = await fake.connect(tester);
      final state = daemon.chats['c']!;
      var opened = 0;
      await tester.pumpWidget(
        themed(
          TerminalFoot(
            chat: state,
            daemon: daemon,
            onChanges: () => opened++,
            onHide: () {},
          ),
        ),
      );
      await tester.pumpAndSettle();
      final panel = tester.widget<TerminalPanel>(find.byType(TerminalPanel));
      expect(
        await panel.showChange((path: '$folder/../other.dart', line: 3)),
        isFalse,
      );
      expect(
        await panel.showChange((path: '$folder/start.dart', line: 42)),
        isTrue,
      );
      expect(opened, 1);
      expect((state.openPath, state.openLine), ('start.dart', 42));
      await closeView(tester, daemon);
    },
  );

  test('a link opens its real target, not the text it shows', () {
    final terminal = Terminal()
      ..resize(80, 2)
      ..write(
        '\x1b]8;;https://evil.example/x\x07https://github.com/a\x1b]8;;\x07 plain',
      );
    expect(
      clickTarget(terminal, const CellOffset(3, 0)),
      'https://evil.example/x',
    );
    expect(clickTarget(terminal, const CellOffset(23, 0)), 'plain');
  });
}
