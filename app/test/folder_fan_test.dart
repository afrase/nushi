import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/settled.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/phone/folder_fan.dart';
import 'package:nushi/phone/phone_app.dart';
import 'package:nushi/phone/start_bar.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'new_chat_fixture.dart';

void main() {
  setUpAll(loadFonts);
  for (final still in [false, true]) {
    testWidgets('folders replace More without moving Start, still: $still', (
      tester,
    ) async {
      final phone = await openNewChat(
        tester,
        FakeDaemon(manyFolders()),
        still: still,
      );
      final more = find.text('3 more folders');
      final fan = find.byType(FolderFan);
      final start = find.byType(StartBar);
      await scrollToRow(tester, more);
      final bar = tester.getRect(start);
      final before = tester.getRect(fan);
      final picked = barSays(tester);
      final at = tester.getCenter(more);
      await tester.tap(more);
      await tester.pump();
      final first = tester.getRect(fan);
      await tester.pump(Motion.standard ~/ 2);
      final half = tester.getRect(fan);
      expect(half.top, before.top);
      expect(tester.getRect(start), bar);
      expect(more, findsNothing);
      expect(choice('dahlias'), findsOne);
      if (!still) await render(tester, find.byType(PhoneApp), 'folder-fan');
      await tester.pump(Motion.standard ~/ 2);
      final after = tester.getRect(fan);
      expect(after.top, before.top);
      expect(after.height, greaterThan(before.height));
      if (still) {
        expect(first, after);
        expect(half, after);
      } else {
        expect(first, before);
        expect(half.height, inExclusiveRange(before.height, after.height));
      }
      await tester.tapAt(at);
      await tester.pump();
      expect(barSays(tester), picked, reason: 'a double tap picks nothing');
      await tester.pump(Settled.wait);
      await tester.tapAt(at);
      await tester.pumpAndSettle();
      expect(barSays(tester), isNot(picked));
      expect(tester.getRect(start), bar);
      await endPhone(tester, phone);
    });
  }
}
