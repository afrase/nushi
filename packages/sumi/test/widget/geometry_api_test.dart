import 'package:flutter_test/flutter_test.dart';
import 'package:sumi/sumi.dart' show CodeSelection, SelectionRange;
import 'package:sumi/testing.dart';

import '../support/widget/rows.dart';
import '../support/widget/surface.dart';

void main() {
  group('B-API', () {
    // B-API-5: the rows of lines in view, in global coordinates.
    testWidgets('rect of lines', (t) async {
      final c = testController(codeLines(1000));
      await pumpCode(t, c);
      verticalOf(t).jumpTo(17.0 * 100);
      await t.pump();
      final rect = c.globalRectOfLines(110, 112)!;
      final box = codeBox(t);
      final origin = box.localToGlobal(Offset.zero);
      expect(rect.top, origin.dy + rowY(t, 110));
      expect(rect.bottom, origin.dy + rowY(t, 112) + 17);
      expect(rect.left, origin.dx + box.geometry!.textArea.left);
      expect(c.globalRectOfLines(0, 5), isNull, reason: 'scrolled away');
      expect(c.globalRectOfLines(900, 999), isNull);
    });

    // The selection's part in view, for a host's actions over it.
    testWidgets('rect of the selection', (t) async {
      final c = testController(codeLines(1000));
      await pumpCode(t, c);
      expect(c.globalRectOfSelection(), isNull, reason: 'nothing selected');
      final doc = c.document;
      c.selection = CodeSelection.single(
        SelectionRange(doc.lineStart(2) + 1, doc.lineStart(4) + 2),
      );
      await t.pump();
      final rect = c.globalRectOfSelection()!;
      final box = codeBox(t);
      final origin = box.localToGlobal(Offset.zero);
      expect(rect.top, origin.dy + rowY(t, 2));
      expect(rect.bottom, origin.dy + rowY(t, 4) + 17);
      expect(rect.left, greaterThanOrEqualTo(origin.dx));
      verticalOf(t).jumpTo(17.0 * 100);
      await t.pump();
      expect(c.globalRectOfSelection(), isNull, reason: 'scrolled away');
    });

    // Where the selection lies, shown or not: a host's actions follow it
    // and stay at the edge it went past.
    testWidgets('place of the selection', (t) async {
      final c = testController(codeLines(1000));
      await pumpCode(t, c);
      expect(c.globalSelectionPlace(), isNull, reason: 'nothing selected');
      final doc = c.document;
      c.selection = CodeSelection.single(
        SelectionRange(doc.lineStart(200) + 1, doc.lineStart(202) + 2),
      );
      await t.pump();
      final box = codeBox(t);
      final view = box.localToGlobal(Offset.zero) & box.size;
      final under = c.globalSelectionPlace()!;
      expect(under.top, greaterThan(view.bottom), reason: 'under the view');
      expect(under.height, 0);
      verticalOf(t).jumpTo(17.0 * 195);
      await t.pump();
      expect(c.globalSelectionPlace(), c.globalRectOfSelection());
      expect(c.globalSelectionPlace()!.top, view.top + rowY(t, 200));
      verticalOf(t).jumpTo(17.0 * 400);
      await t.pump();
      final over = c.globalSelectionPlace()!;
      expect(over.bottom, lessThan(view.top), reason: 'over the view');
      expect(over.height, 0);
      // Ending at a line's start, the selection has nothing of that line.
      c.selection = CodeSelection.single(
        SelectionRange(doc.lineStart(398), doc.lineStart(400)),
      );
      await t.pump();
      expect(c.globalSelectionPlace()!.bottom, lessThanOrEqualTo(view.top));
    });
  });
}
