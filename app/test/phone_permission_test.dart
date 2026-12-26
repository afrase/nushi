import 'dart:async';

import 'package:flutter/rendering.dart' show RenderParagraph;
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/motion/spinner.dart';
import 'package:nushi/phone/phone_app.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'phone_chat_fixture.dart';

// What a permission's options say on the phone: all of it, however long
// and however large the text, before one is pressed and while it sends.
// What it allows is at the end of its label (a folder, a path), so a cut
// one asks for a yes to words not shown.

const _path =
    '/Users/me/play/fernery/.worktrees/quiet-moss/build/reports/'
    'a_folder_with_quite_a_long_name_and_no_spaces/october';

Item _asks() => fernPermission()
  ..options.insert(
    2,
    Option(id: 'p', name: 'Yes, and always allow writing to $_path'),
  );

/// Every paragraph in [of] is whole: no line left out, none past its box.
void _whole(WidgetTester tester, Finder of) {
  final texts = find.descendant(of: of, matching: find.byType(RichText));
  for (final e in texts.evaluate()) {
    final p = e.renderObject! as RenderParagraph;
    expect(p.didExceedMaxLines, isFalse, reason: p.text.toPlainText());
    expect(p.maxLines, isNull);
    expect(
      p.size.height,
      greaterThanOrEqualTo(p.getMaxIntrinsicHeight(p.size.width) - 0.5),
    );
  }
}

void main() {
  setUpAll(loadFonts);

  for (final (size, scale) in const [
    (Size(320, 568), 1.0),
    (Size(320, 568), 2.0),
    (Size(390, 844), 1.6),
    (Size(812, 375), 2.0),
  ]) {
    testWidgets('its options are whole, at rest and as one sends, once, '
        '${size.width.round()} wide at $scale', (tester) async {
      final (phone, fake) = await openFern(
        tester,
        c: fernChat(status: fernWaits()),
        items: [_asks()],
        size: size,
        scale: scale,
        still: false,
      );
      final held = Completer<Object?>();
      // The fake lists a call once it's answered: this, as it's asked.
      final sent = <AnswerPermissionRequest>[];
      fake.answer = (input) {
        if (input is! AnswerPermissionRequest) return null;
        sent.add(input);
        return held.future;
      };
      final card = find.ancestor(
        of: find.text('Permission'),
        matching: find.byType(SingleChildScrollView),
      );
      expect(card, findsOne);
      final names = [for (final o in _asks().options) o.name];
      Finder button(String name) => find.widgetWithText(Button, name);
      expect(
        [
          for (final b in tester.widgetList<Button>(find.byType(Button)))
            b.label,
        ],
        names,
        reason: "the agent's order",
      );
      // Each is reached by a scroll up, with room to press it.
      Future<void> reach(String name) async {
        for (var i = 0; i < 80; i++) {
          if (button(name).hitTestable().evaluate().isNotEmpty) return;
          await tester.drag(card, const Offset(0, 90));
          await tester.pump();
        }
        fail('never reached: $name');
      }

      for (final n in names.reversed) {
        _whole(tester, button(n));
        await reach(n);
      }
      expect(find.textContaining('--litres 2.5 --dry-run'), findsOne);
      final rest = [for (final n in names) tester.getSize(button(n))];

      final long = names[2];
      await tester.fling(card, const Offset(0, -2000), 4000);
      await tester.pumpAndSettle();
      await reach(long);
      await tester.pumpAndSettle();
      if (size.width == 320 && scale == 2) {
        await render(tester, find.byType(PhoneApp), 'chat_permission_path');
      }
      await tester.tap(find.text(long));
      await tester.pump();
      await tester.pump(Waits.loading + const Duration(milliseconds: 1));
      expect(
        find.descendant(of: button(long), matching: find.byType(Spinner)),
        findsOne,
      );
      for (final (i, n) in names.indexed) {
        _whole(tester, button(n));
        expect(tester.getSize(button(n)), rest[i], reason: 'as it sends');
      }
      if (size.width == 320 && scale == 2) {
        await render(
          tester,
          find.byType(PhoneApp),
          'chat_permission_path_sending',
        );
      }
      for (final n in names) {
        await tester.tap(find.text(n), warnIfMissed: false);
      }
      await tester.pump();
      expect(sent.single.optionId, 'p');
      held.complete(AnswerPermissionResponse());
      await tester.pump();
      await endPhone(tester, phone);
    });
  }
}
