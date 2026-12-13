import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/chats/chat_area.dart';
import 'package:nushi/chats/chat_header.dart';
import 'package:nushi/chats/chat_view.dart';
import 'package:nushi/chats/details_panel.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/settings/settings.dart';

import 'fake_daemon.dart';
import 'harness.dart';

// A chat's area with a look (ADR 0168): a chat shown in a place of its
// own gets its header, its page and its column in the details' place;
// without one the area is a chat's own.

/// Chat c's area, [width] wide, with [look].
Future<Daemon> _area(
  WidgetTester tester, {
  required double width,
  AreaLook? look,
}) async {
  viewport(tester, Size(width, 900));
  final d = await FakeDaemon([chat('c', 'claude', 'Prune the roses')])
      .connect(tester);
  d.select('c');
  await tester.pumpWidget(themed(ChatArea(d.chats['c']!, d, look: look)));
  await tester.pumpAndSettle();
  return d;
}

AreaLook _look({bool page = false}) => AreaLook(
  header: const Text('Its header'),
  scene: page,
  page: page ? const Text('Its page') : null,
  column: const Text('Its column'),
);

void main() {
  setUpAll(loadFonts);

  testWidgets('without a look: the chat’s header, transcript and details', (
    tester,
  ) async {
    showDetails.value = true;
    final d = await _area(tester, width: 1400);
    expect(find.byType(ChatHeader), findsOne);
    expect(find.byType(ChatView), findsOne);
    expect(find.byType(DetailsPanel), findsOne);
    await closeView(tester, d);
  });

  testWidgets('with a look: its header, the transcript, and its column in '
      'the details’ place, whether the details are wanted or not', (
    tester,
  ) async {
    showDetails.value = false;
    final d = await _area(tester, width: 1400, look: _look());
    expect(find.text('Its header'), findsOne);
    expect(find.byType(ChatHeader), findsNothing);
    expect(find.byType(ChatView), findsOne);
    expect(find.text('Its column'), findsOne);
    expect(find.byType(DetailsPanel), findsNothing);
    // Right of the transcript.
    expect(
      tester.getRect(find.text('Its column')).left,
      greaterThanOrEqualTo(tester.getRect(find.byType(ChatView)).right),
    );
    await closeView(tester, d);
  });

  testWidgets('with a look: its page in the transcript’s place', (
    tester,
  ) async {
    final d = await _area(tester, width: 1400, look: _look(page: true));
    expect(find.text('Its page'), findsOne);
    expect(find.byType(ChatView), findsNothing);
    await closeView(tester, d);
  });

  testWidgets('with a look: its column goes where the details would, '
      'under 804', (tester) async {
    final d = await _area(tester, width: 800, look: _look());
    expect(find.text('Its column'), findsNothing);
    expect(find.byType(ChatView), findsOne);
    await closeView(tester, d);
  });

  testWidgets('with a look: a file to show stays on its page, never '
      'Changes', (tester) async {
    final d = await _area(tester, width: 1400, look: _look());
    final c = d.chats['c']!..showFile('docs/notes.md');
    await tester.pumpAndSettle();
    expect(c.tab.value, ChatTab.chat);
    expect(find.byType(ChatView), findsOne);
    await closeView(tester, d);
  });
}
