import 'package:flutter/gestures.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:markdown_view/flutter_ui.dart';
import 'package:markdown_view/markdown_view.dart';

// A drag over a table's cell of several lines takes that cell alone, from
// or back to its first letter and the gap before it, not the short cell
// beside it.

const _style = MarkdownStyle(
  body: TextStyle(fontSize: 13.5, height: 1.5),
  code: TextStyle(fontSize: 12.5),
  codeBackground: Colors.black12,
  codeRadius: 6,
  border: Colors.grey,
  muted: Colors.grey,
  link: Colors.blue,
  highlight: _plain,
);

TextSpan? _plain(String language, String code, TextStyle style) => null;

const _long =
    'Dahlias want full sun and a deep bed with plenty of compost dug in '
    'before the first frost of the year comes round again';

void main() {
  for (final (where, dx) in [
    ('on its first letter', 1.0),
    ('in the gap before it', -5.0),
  ]) {
    for (final back in [false, true]) {
      testWidgets('a drag ${back ? 'back to' : 'from'} a long cell $where '
          'leaves the cell before it', (tester) async {
        String? selected;
        await tester.pumpWidget(
          MaterialApp(
            home: Scaffold(
              body: SelectionArea(
                onSelectionChanged: (c) => selected = c?.plainText,
                child: const Align(
                  alignment: Alignment.topLeft,
                  child: SizedBox(
                    width: 420,
                    child: StreamingMarkdown(
                      '| Bed | Notes |\n|---|---|\n| Oats | Sow early |\n'
                      '| Beds | $_long |\n| Peas | Late |',
                      style: _style,
                      streaming: false,
                    ),
                  ),
                ),
              ),
            ),
          ),
        );
        final cell = tester
            .renderObjectList<RenderParagraph>(find.byType(RichText))
            .firstWhere((p) => p.text.toPlainText() == _long);
        final box = cell.localToGlobal(Offset.zero) & cell.size;
        expect(box.height, greaterThan(50)); // three lines or more
        final first = box.topLeft + Offset(dx, 8);
        final last = box.bottomLeft + const Offset(60, -8);
        final (from, to) = back ? (last, first) : (first, last);
        final drag = await tester.startGesture(
          from,
          kind: PointerDeviceKind.mouse,
        );
        await tester.pump();
        await drag.moveTo(Offset.lerp(from, to, 0.5)!);
        await tester.pump();
        await drag.moveTo(to);
        await tester.pump();
        await drag.up();
        await tester.pumpAndSettle();
        expect(selected, startsWith('Dahlias want'));
        expect(selected, isNot(contains('Beds')));
      });
    }
  }
}
