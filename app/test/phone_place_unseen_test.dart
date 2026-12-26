// A chat put back at its kept place on the phone while it can't be seen yet
// (ADR 0154): what it hides takes no finger, key or focus, and a prompt
// that comes meanwhile shows it at once.

import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/settled.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'long_chat.dart';
import 'phone_chat_fixture.dart';
import 'phone_place_fixture.dart';
import 'transcript_scroll_fixture.dart';

final Finder _yes = find.widgetWithText(Button, 'Yes');

List<AnswerPermissionRequest> _answers(Reading r) => [
  ...r.fake.calls.whereType<AnswerPermissionRequest>(),
];

void main() {
  setUpAll(loadFonts);

  testWidgets('what the list holds takes no tap, long press, focus or key '
      'until it is seen, then a tap once', (tester) async {
    final semantics = tester.ensureSemantics();
    final r = await readChat(tester);
    r.fake.on(
      (i) => i is AnswerPermissionRequest ? AnswerPermissionResponse() : null,
    );
    await r.letGo();
    r.paged.reach = 24; // its page won't bring the place: at its latest
    final page = await r.opensHeld(last: [fernPermission()]);

    // Over the prompt's button, where the hidden list has it: at once, and
    // under the skeleton once that shows.
    for (var i = 0; i < 2; i++) {
      final p = transcriptScroll(tester);
      p.jumpTo(p.maxScrollExtent);
      await r.runs();
      expect(r.seen, isFalse);
      expect(_yes, findsOne);
      expect(_yes.hitTestable(), findsNothing);
      final at = tester.getCenter(_yes);
      await tester.tapAt(at);
      await tester.longPressAt(at - const Offset(0, 120));
      await r.runs(4);
      expect(find.text('Copy'), findsNothing);
      final focus = Focus.of(tester.element(find.text('Yes')))..requestFocus();
      await r.runs(2);
      expect(focus.hasFocus, isFalse);
      await tester.sendKeyEvent(LogicalKeyboardKey.enter);
      expect(find.semantics.byLabel('Yes'), findsNothing);
      await r.runs();
    }
    expect(_answers(r), isEmpty);
    // The box under it takes words all the while.
    await tester.enterText(find.byType(TextField).last, 'And the hedge?');
    expect(find.text('And the hedge?'), findsOne);

    page.complete();
    await r.showsLatest();
    expect(_answers(r), isEmpty, reason: 'nothing pressed comes later');
    await tester.pump(Settled.wait);
    await tester.tap(_yes);
    await tester.pumpAndSettle();
    expect(_answers(r).single.optionId, 'y');
    semantics.dispose();
    await endPhone(tester, r.phone);
  });

  testWidgets('pressed the moment it opens, before the skeleton shows, it '
      'takes nothing', (tester) async {
    final r = await readChat(tester);
    await r.letGo();
    r.paged
      ..reach = 24
      ..items.addAll([...longChat('n', turns: 12), fernPermission()]);
    r.heldPage();
    await tester.tap(find.text(chatTitle));
    var tried = 0;
    for (var i = 0; i < 12; i++) {
      await tester.pump(const Duration(milliseconds: 16));
      if (_yes.evaluate().isEmpty || r.seen) continue;
      final p = transcriptScroll(tester);
      p.jumpTo(p.maxScrollExtent);
      await tester.tapAt(tester.getCenter(_yes));
      tried++;
    }
    expect(tried, greaterThan(3));
    await tester.pump(Settled.most);
    await tester.tapAt(tester.getCenter(_yes));
    await tester.pump();
    expect(_answers(r), isEmpty);
    await endPhone(tester, r.phone);
  });
}
