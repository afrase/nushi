// A host's replace of a range (a completion's insert): one undo step of
// its own, the selection it asks for, and refused where an edit can't go.
import 'package:flutter/foundation.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:sumi/sumi.dart';

import '../support/widget/deltas.dart';
import '../support/widget/editing.dart';

void main() {
  // Editable is desktop only, so the web skips it.
  testWidgets(
    'a replace is one undo step and selects inside its text',
    skip: kIsWeb,
    (t) async {
      final c = await pumpEditable(t, '{\n  \n}\n', caret: 4);
      await typeEach(t, '"fo');
      expect(c.document.text, '{\n  "fo\n}\n');

      final ok = c.replaceRange(
        const CodeRange(4, 7),
        '"font.size": 14',
        select: const CodeRange(13, 15),
      );
      await t.pump();
      expect(ok, isTrue);
      expect(c.document.text, '{\n  "font.size": 14\n}\n');
      expect(c.selectedText, '14', reason: 'the default selected');

      await typeText(t, '16');
      expect(c.document.text, '{\n  "font.size": 16\n}\n');

      c.undo();
      expect(c.document.text, '{\n  "font.size": 14\n}\n');
      c.undo();
      expect(c.document.text, '{\n  "fo\n}\n', reason: 'one step back');
      expect(c.selection.primary.head, 7);
      c.redo();
      expect(c.document.text, '{\n  "font.size": 14\n}\n');
    },
  );

  // Editable is desktop only, so the web skips it.
  testWidgets(
    'without a selection the caret goes after the text',
    skip: kIsWeb,
    (t) async {
      final c = await pumpEditable(t, 'ab', caret: 1);
      expect(c.replaceRange(const CodeRange(1, 1), 'x\r\ny'), isTrue);
      expect(c.document.text, 'ax\nyb');
      expect(c.selection.primary.isEmpty, isTrue);
      expect(c.selection.primary.head, 4);
    },
  );

  // Editable is desktop only, so the web skips it.
  testWidgets(
    'refused while read-only, composing or out of the text',
    skip: kIsWeb,
    (t) async {
      final c = await pumpEditable(t, 'ab', caret: 2);
      expect(c.replaceRange(const CodeRange(1, 9), 'x'), isFalse);
      await compose(t, 'か');
      expect(c.replaceRange(const CodeRange(0, 1), 'x'), isFalse);
      c.commitComposing();
      await t.pump();
      c.readOnly = true;
      expect(c.replaceRange(const CodeRange(0, 1), 'x'), isFalse);
      expect(c.document.text, 'abか');
    },
  );
}
