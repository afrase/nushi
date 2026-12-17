import 'package:flutter/gestures.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:markdown_view/flutter_ui.dart';
import 'package:markdown_view/markdown_view.dart';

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

/// The middle of [text] where it's drawn.
Offset _at(WidgetTester tester, String text) {
  final p = tester.renderObject<RenderParagraph>(
    find.textContaining(text, findRichText: true).first,
  );
  final start = p.text.toPlainText().indexOf(text);
  final box = p
      .getBoxesForSelection(
        TextSelection(baseOffset: start, extentOffset: start + text.length),
      )
      .first
      .toRect();
  return p.localToGlobal(box.center);
}

void main() {
  for (final chips in [false, true]) {
    final drawn = chips ? 'by a builder' : 'as the body draws them';
    testWidgets(
      'a link’s tooltip, with links drawn $drawn; its tap still opens',
      (tester) async {
        final tapped = <String>[];
        await tester.pumpWidget(
          MaterialApp(
            home: Scaffold(
              body: StreamingMarkdown(
                'See **[the docs](https://x.test/docs)** and [a file](a.md).',
                style: _style,
                streaming: false,
                onTapLink: (href, _) => tapped.add(href),
                linkTip: (href) => 'goes to $href',
                linkBuilder: chips
                    ? (context, href, text, style) => null
                    : null,
              ),
            ),
          ),
        );
        final mouse = await tester.createGesture(kind: PointerDeviceKind.mouse);
        await mouse.addPointer(location: Offset.zero);
        addTearDown(mouse.removePointer);
        await mouse.moveTo(_at(tester, 'the docs'));
        await tester.pumpAndSettle();
        expect(find.text('goes to https://x.test/docs'), findsOneWidget);
        // Asking where a link goes opened nothing.
        expect(tapped, isEmpty);
        await mouse.moveTo(_at(tester, 'a file'));
        await tester.pumpAndSettle();
        expect(find.text('goes to a.md'), findsOneWidget);
        expect(find.text('goes to https://x.test/docs'), findsNothing);
        await mouse.moveTo(_at(tester, 'See'));
        await tester.pumpAndSettle();
        expect(find.textContaining('goes to'), findsNothing);
        await tester.tapOnText(find.textRange.ofSubstring('a file'));
        expect(tapped, ['a.md']);
      },
    );
  }
}
