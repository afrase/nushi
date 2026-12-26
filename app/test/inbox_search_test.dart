// The phone's search of its chats: what finds one, what a tab without a
// match says, Esc beside an input method's, and what is kept as a chat
// opens over it.
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/phone/chat_screen.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'inbox_fixture.dart';

void main() {
  setUpAll(loadFonts);

  testWidgets('the search matches titles, projects and agents, each word of '
      'it, and says when nothing does', (tester) async {
    final fake = FakeDaemon(inboxChats())..assistantOn();
    final phone = await startInbox(tester, fake);
    for (final (query, needs, rest) in [
      ('FERNS', <String>[], ['run']),
      ('play', <String>[], ['idle']),
      ('shed claude', <String>[], ['run', 'asleep']),
      ('no folder', <String>[], ['loose']),
      ('spring', ['ask'], <String>[]),
      ('assist', <String>[], ['assistant']),
      // Two projects are called seeds: as their rows tell them apart, and
      // by path.
      ('work/seeds', ['ask'], ['done']),
      ('play/seeds', <String>[], ['idle']),
      ('/Users/me/play', <String>[], ['idle']),
      ('work/seeds spring', ['ask'], <String>[]),
      ('opencode', <String>[], ['done']),
    ]) {
      await searchFor(tester, query);
      expect(needsShown(tester), needs, reason: query);
      expect(restShown(tester), rest, reason: query);
    }
    await searchFor(tester, 'spring');
    expect(find.text('No other matches'), findsOne);
    await searchFor(tester, 'zebra');
    expect(find.text('No matching chats'), findsOne);

    await tester.tap(find.bySemanticsLabel('Close search'));
    await tester.pumpAndSettle();
    expect(find.byType(TextField), findsNothing);
    expect(needsShown(tester), ['ask', 'allow']);
    await endPhone(tester, phone);
  });

  testWidgets('the search, the tab and the place read to are there on Back, '
      'with no field focused', (tester) async {
    final fake = FakeDaemon([
      for (var i = 0; i < 40; i++)
        chat('c$i', 'claude', 'Row $i', age: i)..pin = i + 1,
    ]);
    final phone = await startInbox(tester, fake);
    await pickTab(tester, 'Pinned');
    await tester.drag(find.byType(CustomScrollView), const Offset(0, -900));
    await tester.pumpAndSettle();
    final list = inboxScroll(tester);
    final read = list.position.pixels;
    expect(read, greaterThan(500));

    await searchFor(tester, 'row 3');
    expect(list.position.pixels, 0);
    await tester.tap(find.text('Row 3'));
    await tester.pumpAndSettle();
    expect(find.byType(ChatScreen), findsOne);
    await tester.tap(find.bySemanticsLabel('Back').first);
    await tester.pumpAndSettle();
    final field = tester.widget<TextField>(find.byType(TextField));
    expect(field.controller!.text, 'row 3');
    expect(field.focusNode!.hasFocus, isFalse);

    await tester.tap(find.bySemanticsLabel('Close search'));
    await tester.pumpAndSettle();
    expect(list.position.pixels, read);
    // The Pinned tab still: no row says it's pinned.
    expect(find.byIcon(Icons.push_pin), findsNothing);
    await endPhone(tester, phone);
  });

  testWidgets('a match only Recent has, searched on Pinned: Pinned stays '
      'picked, says so and leads there', (tester) async {
    final phone = await startInbox(tester, FakeDaemon(inboxChats()));
    await pickTab(tester, 'Pinned');
    await searchFor(tester, 'ferns');
    expect(restShown(tester), isEmpty);
    expect(find.text('No matching pinned chats'), findsOne);
    bool picked(String tab) => tester
        .getSemantics(find.bySemanticsLabel(RegExp('^$tab')))
        .flagsCollection
        .isSelected
        .toBoolOrNull()!;
    expect((picked('Recent'), picked('Pinned')), (false, true));
    expect(find.bySemanticsLabel(RegExp(r'Recent\s+1 match')), findsOne);
    expect(find.bySemanticsLabel(RegExp(r'Pinned\s+0 matches')), findsOne);

    await tester.tap(find.text('Show 1 match in Recent'));
    await tester.pumpAndSettle();
    expect(restShown(tester), ['run']);
    expect((picked('Recent'), picked('Pinned')), (true, false));
    // Its own matches again on Pinned, with no way out offered.
    await pickTab(tester, 'Pinned');
    await searchFor(tester, 'seed');
    expect(restShown(tester), ['idle', 'done']);
    expect(find.textContaining('in Recent'), findsNothing);
    await endPhone(tester, phone);
  });

  testWidgets('Esc closes the search, but not while an input method '
      'composes', (tester) async {
    final phone = await startInbox(tester, FakeDaemon(inboxChats()));
    await searchFor(tester, 'ferns');
    final text = tester.widget<TextField>(find.byType(TextField)).controller!
      ..value = const TextEditingValue(
        text: 'しだ',
        selection: TextSelection.collapsed(offset: 2),
        composing: TextRange(start: 0, end: 2),
      );
    await tester.pumpAndSettle();
    await tester.sendKeyEvent(LogicalKeyboardKey.escape);
    await tester.pumpAndSettle();
    expect(find.byType(TextField), findsOne);
    expect(text.text, 'しだ');

    text.value = text.value.copyWith(composing: TextRange.empty);
    await tester.sendKeyEvent(LogicalKeyboardKey.escape);
    await tester.pumpAndSettle();
    expect(find.byType(TextField), findsNothing);
    expect(needsShown(tester), ['ask', 'allow']);
    await endPhone(tester, phone);
  });
}
