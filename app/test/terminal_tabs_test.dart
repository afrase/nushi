import 'package:flutter/gestures.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/inline_edit.dart';
import 'package:nushi/controls/transcript_find.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.connect.client.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/terminals/terminal_panel.dart';
import 'package:nushi/terminals/terminal_tabs.dart';
import 'package:nushi/terminals/terminals.dart';
import 'package:nushi/theme/tokens.dart';

import 'fake_daemon.dart' show FakeDaemon, loadFonts;
import 'fake_shells.dart';
import 'harness.dart';

Terminal _tab(int n, {String? name, String? program}) => Terminal(
  id: 't$n',
  chatId: 'c',
  folder: '/tmp/garden',
  shell: 'zsh',
  name: name,
  program: program,
);

Future<Terminals> _panel(
  WidgetTester tester,
  List<Terminal> tabs, {
  Tokens tokens = Tokens.dark,
}) async {
  final fake = FakeDaemon([])
    ..on(
      (input) =>
          input is ArrangeTerminalsRequest ? ArrangeTerminalsResponse() : null,
    );
  final shells = FakeShells(fake, terminals: tabs)
    ..replay[tabs.last.id] =
        '\x1b[34m~/garden\x1b[0m \$ go test ./...\r\n'
        'ok   garden/seeds  0.33s\r\n\$ ';
  final terms = Terminals(NushiServiceClient(fake));
  await tester.pumpWidget(
    themed(
      TerminalPanel(
        chatId: 'c',
        terms: terms,
        onHide: () {},
        showChange: (_) async => false,
      ),
      tokens: tokens,
      banner: false,
    ),
  );
  await tester.pumpAndSettle();
  addTearDown(() async {
    terms.dispose();
    await shells.close();
  });
  return terms;
}

Finder _button(IconData icon) =>
    find.descendant(of: find.byType(TerminalTabs), matching: find.byIcon(icon));

Finder _tabById(String id) => find.descendant(
  of: find.byType(TerminalTabs),
  matching: find.byKey(ValueKey(id)),
);

void _visible(WidgetTester tester, String id) {
  final strip = tester.getRect(find.byType(ReorderableListView));
  final tab = tester.getRect(_tabById(id));
  expect(tab.left, greaterThanOrEqualTo(strip.left - 0.1));
  expect(tab.right, lessThanOrEqualTo(strip.right + 0.1));
  expect(_tabById(id).hitTestable(), findsOne);
}

void main() {
  setUpAll(loadFonts);
  testWidgets('shortcuts, new tabs and resizes reveal even a distant tab', (
    tester,
  ) async {
    viewport(tester, const Size(720, 260));
    final terms = await _panel(tester, [
      for (var i = 1; i <= 14; i++) _tab(i, name: 'garden tests $i'),
    ]);
    final buttons = [
      for (final icon in [Icons.add, Icons.search, Icons.keyboard_arrow_down])
        _button(icon),
    ];
    final fixed = buttons.map(tester.getCenter).toList();
    _visible(tester, 't14');
    expect(find.text('garden tests 1').hitTestable(), findsNothing);
    await press(tester, LogicalKeyboardKey.digit1, cmd: true, alt: true);
    _visible(tester, 't1');
    await press(tester, LogicalKeyboardKey.digit9, cmd: true, alt: true);
    _visible(tester, 't9');
    expect(buttons.map(tester.getCenter), fixed);
    for (final button in buttons) {
      expect(button.hitTestable(), findsOne);
    }
    await tester.tap(_button(Icons.search));
    await tester.pumpAndSettle();
    expect(find.byType(FindBar), findsOne);
    await tester.sendKeyEvent(LogicalKeyboardKey.escape);
    await tester.pumpAndSettle();
    await tester.tap(_button(Icons.add));
    await tester.pumpAndSettle();
    expect(terms.active['c'], 'new0');
    _visible(tester, 'new0');
    viewport(tester, const Size(410, 260));
    await tester.pumpAndSettle();
    _visible(tester, 'new0');
    expect(_button(Icons.add).hitTestable(), findsOne);
  });

  testWidgets('a wheel can browse tabs without a rebuild undoing the scroll', (
    tester,
  ) async {
    viewport(tester, const Size(720, 260));
    final terms = await _panel(tester, [for (var i = 1; i <= 9; i++) _tab(i)]);
    final tab = _tabById('t9');
    final end = tester.getRect(tab).right;
    tester.binding.handlePointerEvent(
      PointerScrollEvent(
        position: tester.getCenter(tab),
        scrollDelta: const Offset(0, -120),
      ),
    );
    await tester.pumpAndSettle();
    expect(tester.getRect(tab).right, closeTo(end + 120, 0.1));
    terms.apply('other', []);
    await tester.pumpAndSettle();
    expect(tester.getRect(tab).right, closeTo(end + 120, 0.1));
    await press(tester, LogicalKeyboardKey.digit9, cmd: true, alt: true);
    _visible(tester, 't9');
    terms.show('c', 't1');
    await tester.pumpAndSettle();
    _visible(tester, 't1');
    await terms.move('c', 0, 8);
    await tester.pumpAndSettle();
    _visible(tester, 't1');
  });

  for (final brightness in renderThemes) {
    testWidgets(
      'duplicate labels show their tab number outside the name ($brightness)',
      (tester) async {
        viewport(tester, const Size(1700, 260));
        final tabs = [
          _tab(1),
          _tab(2, program: 'watch'),
          _tab(3, name: 'Seed data'),
          _tab(4, name: 'Type check')
            ..exited = true
            ..exitCode = 1,
          _tab(5, program: 'watch'),
          _tab(6, name: 'Run migrations'),
          _tab(7, name: 'Test suite'),
          _tab(8, name: 'Docs'),
          _tab(9),
        ];
        final terms = await _panel(
          tester,
          tabs,
          tokens: brightness == Brightness.dark ? Tokens.dark : Tokens.light,
        );
        for (final n in [1, 2, 5, 9]) {
          expect(
            find.descendant(of: _tabById('t$n'), matching: find.text('$n')),
            findsOne,
          );
        }
        expect(find.text('3'), findsNothing);
        for (final width in [1700, 720]) {
          viewport(tester, Size(width.toDouble(), 260));
          await tester.pumpAndSettle();
          _visible(tester, 't9');
          await render(
            tester,
            find.byType(TerminalPanel),
            'terminal_tabs_${width}_${brightness.name}',
          );
        }
        final ninth = find.text('zsh in garden').last;
        await tester.tap(ninth);
        await tester.pump();
        await tester.tap(ninth);
        await tester.pumpAndSettle();
        _visible(tester, 't9');
        expect(
          tester.widget<InlineEdit>(find.byType(InlineEdit)).text,
          'zsh in garden',
        );
        await tester.sendKeyEvent(LogicalKeyboardKey.escape);
        await tester.pumpAndSettle();
        terms.apply('c', [tabs.last]);
        await tester.pumpAndSettle();
        expect(find.text('9'), findsNothing);
        _visible(tester, 't9');
      },
    );
  }
}
