import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.connect.client.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart' as pb;
import 'package:nushi/motion/motion.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/terminals/terminals.dart';
import 'package:xterm2/xterm.dart';

import 'fake_daemon.dart' show FakeDaemon, loadFonts;
import 'fake_shells.dart';
import 'harness.dart';
import 'terminal_select_fixture.dart';

void main() {
  setUpAll(loadFonts);

  testWidgets(
    'Find brings a distant match into the viewport at every font size',
    (tester) async {
      viewport(tester, const Size(720, 260));
      final (_, s) = await openTerminal(tester, replay: numberedRows(3000));
      s.find.open();
      final old = terminalFontSize.value;
      addTearDown(() => terminalFontSize.value = old);
      for (final size in [
        10.0,
        11.0,
        12.0,
        12.5,
        13.0,
        14.0,
        15.0,
        16.0,
        18.0,
        20.0,
      ]) {
        terminalFontSize.value = size;
        await tester.pumpAndSettle();
        s.find.query = 'row 2400';
        await tester.pump();
        expect(s.find.count, '1 of 1');
        final hit = cellCenter(tester, const CellOffset(0, 2400));
        expect(
          viewBounds(tester).contains(hit),
          isTrue,
          reason: 'at size $size',
        );
        s.find.query = '';
      }
      await tester.pumpAndSettle();
    },
  );

  testWidgets(
    'Find counts new output without moving the current hit or the reader',
    (tester) async {
      final (shells, s) = await openTerminal(
        tester,
        replay:
            'hit one\r\n${numberedRows(100)}\r\n'
            'hit two\r\n${numberedRows(100)}',
      );
      s.find
        ..open()
        ..query = 'hit';
      await tester.pump();
      final top = topRow(tester, s);
      expect(find.text('1 of 2'), findsOne);
      shells.write('a', '\r\nhit three');
      await tester.pump();
      await tester.pump(Waits.typing);
      expect(find.text('2 of 3'), findsOne);
      expect(s.controller.currentSearchHighlight, 1);
      expect(topRow(tester, s), top);
      s.find.step(-1);
      await tester.pump();
      expect(topRow(tester, s), 0);
      shells.write('a', '\r\nhit four');
      await tester.pump();
      s.find.step(-1); // before the scheduled update
      await tester.pump();
      expect(find.text('1 of 4'), findsOne);
      expect(s.scroll.position.extentAfter, 0);
      s.terminal.write('\r\nlast');
      s.clear();
      await tester.pump(Waits.typing);
      expect(s.find.hits, isEmpty);
      expect(s.controller.searchHighlights, isEmpty);
      s.terminal.write('hit');
      s.find.close();
      await tester.pump(Waits.typing);
      expect(s.controller.searchHighlights, isEmpty);
    },
  );

  testWidgets('replacing the emulator forgets old rows and refreshes Find', (
    tester,
  ) async {
    final (shells, s) = await openTerminal(tester);
    s.find
      ..open()
      ..query = 'row 100';
    await tester.pumpAndSettle();
    expect(s.find.count, '1 of 1');
    expect(s.scroll.position.extentAfter, greaterThan(0));
    shells.replay['a'] = 'new output\r\n' * 500;
    s.attach();
    await tester.pumpAndSettle();
    await tester.pump(Waits.typing);
    expect(s.find.hits, isEmpty);
    expect(s.scroll.position.extentAfter, 0);
    shells.write('a', 'row 100');
    await tester.pump();
    await tester.pump(Waits.typing);
    expect(s.find.count, '1 of 1');
    expect(
      s.controller.searchHighlights.single.rangeFor(s.terminal.buffer),
      isNotNull,
    );
  });

  testWidgets('switching tabs keeps a reading position or follows the end', (
    tester,
  ) async {
    final fake = FakeDaemon([]);
    final tabs = [
      for (final id in ['one', 'two'])
        pb.Terminal(id: id, chatId: 'c', shell: 'zsh', folder: '/tmp/veg'),
    ];
    final shells = FakeShells(fake, terminals: tabs)
      ..replay['one'] = numberedRows(500)
      ..replay['two'] = numberedRows(10000);
    final terms = Terminals(NushiServiceClient(fake));
    await showPanel(tester, terms, 'c');
    final two = terms.session(tabs.last);
    two.find
      ..open()
      ..query = 'row 1000';
    await tester.pumpAndSettle();
    final line = viewOf(tester).renderTerminal.lineHeight;
    two.scroll.jumpTo(1000 * line + 3);
    await tester.pump();
    Future<void> show(String id) async {
      terms.show('c', id);
      await tester.pumpAndSettle();
    }

    await show('one');
    shells.write('two', '\r\nrow 10000\r\nrow 10001');
    await tester.pump();
    await show('two');
    await tester.pump(Waits.typing);
    expect(two.scroll.offset, 998 * line + 3);
    expect(two.find.count, '3 of 3');
    expect(
      two.terminal.buffer.lines[topRow(tester, two)].getText(),
      'row 1000',
    );
    shells.write('one', '\r\nnew');
    await tester.pump();
    await show('one');
    expect(terms.session(tabs.first).scroll.position.extentAfter, 0);
    await show('two');
    expect(two.scroll.offset, 998 * line + 3);
    await tester.pumpWidget(const SizedBox.shrink());
    terms.dispose();
    await shells.close();
  });
}
