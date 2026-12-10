import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/sidebar/arrangement.dart';
import 'package:nushi/sidebar/sidebar_loading.dart';
import 'package:nushi/sidebar/sidebar_row.dart';
import 'package:nushi/window/nothing_open.dart';

import 'fake_daemon.dart';
import 'harness.dart';

// Each launch, before the daemon has listed the chats: the sidebar shows
// chat rows to come, not an empty list, and the main view doesn't say
// nothing is open (the chat last open may be among them).

const _repo = '/Users/me/acme';

void main() {
  setUpAll(loadFonts);

  for (final group in GroupBy.values) {
    testWidgets('before the chats are listed, the sidebar shows rows to '
        'come and the main view nothing; the rows take their place, '
        'grouped by ${group.name}', (tester) async {
      sidebarGroupBy.value = group;
      addTearDown(() => sidebarGroupBy.value = GroupBy.project);
      // A header's tile and name, where the chats are grouped.
      final header = group == GroupBy.none ? 0 : 2;
      final listed = Completer<Object>();
      final fake = FakeDaemon([
        for (final (i, title) in [
          'Speed up the parser',
          'Fix the login form',
          'Write the cache docs',
        ].indexed)
          chat('c$i', 'claude', title, folder: _repo),
      ])..answer = (input) => input is ListChatsRequest ? listed.future : null;
      viewport(tester, const Size(1700, 900));
      final d = await fake.connect(tester);
      await tester.pumpWidget(NushiApp(daemon: d));
      await tester.pump();
      expect(find.byType(SidebarLoading), findsOneWidget);
      // A blink: nothing yet, its room kept.
      expect(
        tester
            .widget<Visibility>(
              find.descendant(
                of: find.byType(SidebarLoading),
                matching: find.byType(Visibility),
              ),
            )
            .visible,
        isFalse,
      );
      await tester.pump(Waits.loading);
      final bones = find.descendant(
        of: find.byType(SidebarLoading),
        matching: find.byType(Skeleton),
      );
      // Each row's dot, mark and title, after the header if any.
      expect(bones, findsNWidgets(header + 3 * SidebarLoading.rows));
      expect(find.byType(NothingOpen), findsNothing);
      final firstTitle = tester.getRect(bones.at(header + 2));
      listed.complete(
        ListChatsResponse(chats: [for (final c in fake.chats) sentChat(c)]),
      );
      await tester.pumpAndSettle();
      expect(find.byType(SidebarLoading), findsNothing);
      final rows = find.byType(SidebarRow);
      expect(rows, findsNWidgets(3));
      // The first row's title where the first title's skeleton was.
      final title = tester.getRect(
        find.descendant(of: rows.first, matching: find.byType(Text)).first,
      );
      expect(
        (title.left, title.center.dy),
        (firstTitle.left, firstTitle.center.dy),
      );
      await closeView(tester, d);
    }, variant: onMac);
  }
}
