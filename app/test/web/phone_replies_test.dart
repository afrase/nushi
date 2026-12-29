@TestOn('browser')
library;

import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/composer/replies.dart';
import 'package:nushi/composer/reply_cards.dart';
import 'package:nushi/controls/browser_field_web.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:web/web.dart' as web;

import 'phone_editing.dart';

void main() {
  setUpAll(loadPhoneStyles);

  testWidgets(
    'adding a reply keeps its quote, line breaks and literal Markdown',
    (tester) async {
      final replies = <Reply>[];
      var closed = false;
      await showPhonePage(
        tester,
        Scaffold(
          body: Center(
            child: ReplyBox(
              quote: 'Window box',
              onReply: replies.add,
              onClose: () => closed = true,
            ),
          ),
        ),
      );
      final area = mountArea(tester);
      await focusEditor(tester, area);
      expect(area.placeholder, 'Your reply');
      expect(area.spellcheck, isTrue);
      const reply = '**Mint**\n`Basil`';
      area
        ..dispatchEvent(web.Event('compositionstart'))
        ..value = reply
        ..dispatchEvent(web.Event('input'));
      expect(enterIn(area), isFalse);
      await tester.sendKeyEvent(LogicalKeyboardKey.escape);
      area.dispatchEvent(web.Event('compositionend'));
      expect(enterIn(area, code: 229), isFalse);
      expect(enterIn(area, shift: true), isFalse);
      await tester.pumpAndSettle();
      expect(closed, isFalse);
      expect(replies, isEmpty);
      expect(
        tester.getSize(find.byType(HtmlElementView)).height,
        greaterThan(44),
      );
      expect(enterIn(area), isTrue);
      expect(replies.single, (quote: 'Window box', text: reply, from: ''));
      expect(closed, isTrue);
      await tester.pumpWidget(const SizedBox());
    },
  );

  testWidgets(
    'editing a reply card keeps its selection through rotation and saves once',
    (tester) async {
      final keyboard = ValueNotifier(0.0);
      addTearDown(keyboard.dispose);
      const reply = (quote: 'Sow seeds', text: 'In **spring**', from: '');
      final replies = Replies([reply]);
      addTearDown(replies.dispose);
      var done = 0;
      await showPhonePage(
        tester,
        Scaffold(
          body: Center(
            child: Builder(
              builder: (context) => ReplyCards(
                replies,
                onDone: () => done++,
              ).chip(context, 0, alone: true),
            ),
          ),
        ),
        keyboard: keyboard,
      );
      Future<web.HTMLTextAreaElement> edit() async {
        await tester.tap(find.text(reply.text));
        await tester.pumpAndSettle();
        final area = mountArea(tester);
        expect(area.value, reply.text);
        await focusEditor(tester, area);
        return area;
      }

      final area = await edit();
      final state = tester.state(find.byType(BrowserField));
      area
        ..value = '${reply.text}\n' * 12
        ..dispatchEvent(web.Event('input'))
        ..setSelectionRange(5, 11, 'backward');
      for (final (size, inset) in const [
        (Size(390, 844), 300.0),
        (Size(844, 390), 203.0),
        (Size(430, 932), 340.0),
      ]) {
        tester.view.physicalSize = size;
        keyboard.value = inset;
        await tester.pumpAndSettle();
        expect(tester.state(find.byType(BrowserField)), same(state));
        expect(web.document.activeElement, area);
        expect(
          (area.selectionStart, area.selectionEnd, area.selectionDirection),
          (5, 11, 'backward'),
        );
        final field = tester.getRect(find.byType(HtmlElementView));
        expect(field.top, greaterThanOrEqualTo(8));
        expect(field.height, greaterThanOrEqualTo(44));
        expect(
          field.bottom,
          lessThanOrEqualTo(tester.getTopLeft(find.text('Save')).dy),
        );
      }
      area
        ..value = 'Discard'
        ..dispatchEvent(web.Event('input'));
      await tester.tap(find.text('Cancel'));
      await tester.pumpAndSettle();
      expect(replies.value.single, reply);
      final next = await edit();
      next
        ..value = '  In **summer**  '
        ..dispatchEvent(web.Event('input'));
      enterIn(next);
      await tester.pumpAndSettle();
      expect(replies.value.single.text, 'In **summer**');
      expect(done, 2);
      await tester.pumpWidget(const SizedBox());
    },
  );
}
