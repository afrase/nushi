// The caret's rect for a host's float (a completion list): asked once, and
// followed as typing, a scroll and a resize move it, measured only while
// someone listens.

import 'package:flutter/foundation.dart';
import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:sumi/sumi.dart';
import 'package:sumi/testing.dart';

import '../support/widget/editing.dart';
import '../support/widget/keys.dart';
import '../support/widget/rows.dart';
import '../support/widget/surface.dart';

void main() {
  testWidgets('the caret rect is the caret where the view drew it', (t) async {
    final c = testController(codeLines(1000));
    await pumpCode(t, c);
    final doc = c.document;
    caretAt(c, doc.lineStart(3) + 2);
    await t.pump();
    final rect = c.globalRectOfCaret()!;
    final origin = codeBox(t).localToGlobal(Offset.zero);
    expect(rect.top, origin.dy + rowY(t, 3));
    expect(rect.height, 17);
    expect(rect.left, greaterThan(origin.dx));
    verticalOf(t).jumpTo(17.0 * 100);
    await t.pump();
    expect(c.globalRectOfCaret(), isNull, reason: 'scrolled away');
  });

  // Editable is desktop only, so the web skips it.
  testWidgets(
    'a listener follows the caret through typing and a scroll',
    skip: kIsWeb,
    (t) async {
      final c = await pumpEditable(t, '${codeLines(400)}\n', caret: 0);
      final heard = <Rect?>[];
      void listen() => heard.add(c.caretRect.value);
      c.caretRect.addListener(listen);
      addTearDown(() => c.caretRect.removeListener(listen));
      await t.pump();
      expect(heard, hasLength(1), reason: 'measured once a listener came');
      final first = c.caretRect.value!;

      await typeText(t, 'ab');
      expect(heard, hasLength(2));
      expect(c.caretRect.value!.left, greaterThan(first.left));
      expect(c.caretRect.value!.top, first.top);
      expect(c.caretRect.value, c.globalRectOfCaret());

      verticalOf(t).jumpTo(17.0 * 3);
      await t.pump();
      expect(c.caretRect.value, isNull, reason: 'its line scrolled out');
      verticalOf(t).jumpTo(0);
      await t.pump();
      expect(c.caretRect.value!.top, first.top);

      c.caretRect.removeListener(listen);
      expect(c.caretRect.value, isNull, reason: 'forgotten with nobody left');
    },
  );

  // Editable is desktop only, so the web skips it.
  testWidgets('nothing is measured while nobody listens', skip: kIsWeb, (
    t,
  ) async {
    final c = await pumpEditable(t, codeLines(400), caret: 0);
    CodeTextStats.reset();
    await typeEach(t, 'typing with nobody following the caret');
    verticalOf(t).jumpTo(17.0 * 20);
    await t.pump();
    expect(CodeTextStats.caretRectsMeasured, 0);

    void listen() {}
    c.caretRect.addListener(listen);
    await t.pump();
    final once = CodeTextStats.caretRectsMeasured;
    expect(once, 1);
    await t.pump();
    expect(CodeTextStats.caretRectsMeasured, once, reason: 'no layout ran');
    c.caretRect.removeListener(listen);
    await typeEach(t, 'and again');
    expect(CodeTextStats.caretRectsMeasured, once);
  });
}
