import 'package:flutter/rendering.dart' show RenderEditable;
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/composer/code_box.dart';
import 'package:nushi/composer/code_box_syntax.dart';
import 'package:nushi/composer/composer.dart';
import 'package:nushi/composer/composer_code.dart';
import 'package:nushi/editor/syntax.dart' show codeCaptures, codeHighlighter;
import 'package:nushi/editor/syntax.dart' as syntax show maxBlock;
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/main.dart';
import 'package:nushi/settings/settings.dart' show colorTheme, showDetails;
import 'package:nushi/spelling/spell_check.dart';
import 'package:nushi/theme/nord.dart' show nordDark, nordLight;
import 'package:nushi/theme/theme.dart';

import 'composer_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';

// A code box's code in its language's colours (ADR 0169): the
// transcript's highlighter and inks, colour only, kept per box.

const _ruby = '''
def proof(dough, minutes: 45)
  # a warm spot by the oven
  dough.rest("covered", minutes)
  :ready
end''';

const _python = '''
def bake(loaves, temp=220):
    """Bake each loaf."""
    for loaf in loaves:
        loaf.score(depth=0.5)
    return f"{len(loaves)} loaves"''';

const _ink = Color(0xFF123456);

/// Each character's colour in [span], from [from] to [to], [_ink] where
/// nothing sets one.
List<Color?> _colours(InlineSpan span, int from, int to) {
  final out = <Color?>[];
  void walk(InlineSpan s, Color? inherited) {
    if (s is! TextSpan) return;
    final c = s.style?.color ?? inherited;
    for (var i = 0; i < (s.text?.length ?? 0); i++) {
      out.add(c);
    }
    for (final child in s.children ?? const <InlineSpan>[]) {
      walk(child, c);
    }
  }

  walk(span, _ink);
  return out.sublist(from, to);
}

/// The box's code drawn with its colours alone, each character's colour.
List<Color?> _boxColours(String text, Tokens t) {
  final b = boxesOf(text).single;
  final span = paintedSpan(text, const TextStyle(color: _ink), [
    BoxColours().of(text, boxesOf(text), t),
  ]);
  return _colours(span, b.body, b.close - 1);
}

/// The transcript's code block of [code] in [language], each character's
/// colour.
List<Color?> _transcriptColours(String language, String code, Tokens t) {
  final span = codeHighlighter(t)(
    language,
    code,
    const TextStyle(color: _ink),
  )!;
  return _colours(span, 0, code.length);
}

Finder get _field => find.descendant(
  of: find.byType(Composer),
  matching: find.byType(TextField),
);

RenderEditable _editable(WidgetTester tester) =>
    tester.state<EditableTextState>(find.byType(EditableText)).renderEditable;

Future<void> _set(
  WidgetTester tester,
  ComposerText text,
  String s, {
  TextRange composing = TextRange.empty,
}) async {
  text.value = TextEditingValue(
    text: s,
    selection: TextSelection.collapsed(
      offset: composing.isValid ? composing.end : s.length,
    ),
    composing: composing,
  );
  await tester.pump();
}

void main() {
  setUpAll(loadFonts);
  tearDown(() => BoxColours.highlight = codeCaptures);

  group('colours as the transcript has them', () {
    for (final (tag, language, code) in [
      ('ruby', 'ruby', _ruby),
      ('rb', 'ruby', _ruby),
      ('python', 'python', _python),
      ('py', 'python', _python),
    ]) {
      test('a $tag box', () {
        for (final t in [Tokens.dark, Tokens.light]) {
          final text = 'For the bakery:\n```$tag\n$code\n```\nThanks.';
          final box = _boxColours(text, t);
          expect(box, _transcriptColours(language, code, t));
          expect(box.where((c) => c != _ink).toSet().length, greaterThan(2));
        }
      });
    }

    test('the language is the first word after the fence', () {
      const text = '```ruby title=proof.rb\n$_ruby\n```';
      expect(boxLanguage(text, boxesOf(text).single), 'ruby');
      expect(
        _boxColours(text, Tokens.dark),
        _transcriptColours('ruby', _ruby, Tokens.dark),
      );
    });

    test("a theme's bold is left out: colour only", () {
      const text = '```js\n/** @param {number} loaves */\nbake(loaves)\n```';
      final paints = BoxColours().of(text, boxesOf(text), nordDark);
      expect(paints, isNotEmpty);
      for (final (_, _, style) in paints) {
        expect(style, TextStyle(color: style.color));
      }
    });
  });

  test('no language, an unknown one, or an unclosed fence: one ink', () {
    for (final text in [
      '```\n$_ruby\n```',
      '```sourdough\n$_ruby\n```',
      '```ruby\n$_ruby',
    ]) {
      expect(BoxColours().of(text, boxesOf(text), Tokens.dark), isEmpty);
    }
  });

  test('editing one box highlights only that box again', () {
    final calls = <String>[];
    BoxColours.highlight = (language, code) {
      calls.add(language);
      return codeCaptures(language, code);
    };
    final colours = BoxColours();
    String two(String extra) =>
        '```ruby\n$_ruby\n```\nthen\n```python\n$_python$extra\n```';
    var text = two('');
    colours.of(text, boxesOf(text), Tokens.dark);
    expect(calls, ['ruby', 'python']);
    calls.clear();
    // The same text and boxes (a caret moved): nothing again.
    final boxes = boxesOf(text);
    final first = colours.of(text, boxes, Tokens.dark);
    expect(colours.of(text, boxes, Tokens.dark), same(first));
    expect(calls, isEmpty);
    text = two('\n# cool on a rack');
    colours.of(text, boxesOf(text), Tokens.dark);
    expect(calls, ['python']);
    calls.clear();
    // A theme change recolours from the kept tokens.
    final light = colours.of(text, boxesOf(text), Tokens.light);
    expect(calls, isEmpty);
    expect(light, isNot(first));
  });

  test("past the transcript's cap the box is plain", () {
    const line = 'puts "rye"\n';
    final under = line * (syntax.maxBlock ~/ line.length);
    final over = '$under${line * 2}';
    expect(
      BoxColours().of(
        '```ruby\n$under```',
        boxesOf('```ruby\n$under```'),
        Tokens.dark,
      ),
      isNotEmpty,
    );
    expect(
      BoxColours().of(
        '```ruby\n$over```',
        boxesOf('```ruby\n$over```'),
        Tokens.dark,
      ),
      isEmpty,
    );
  });

  test('an edit moves the tokens after it and drops the ones it touches', () {
    // "def", "proof" and ":ready" as start, length, capture triples.
    const was = 'def proof\n:ready';
    const spans = [0, 3, 1, 4, 5, 2, 10, 6, 3];
    expect(moved(was, was, spans), spans);
    // Typed in "proof": it goes, the rest stays or moves along by one.
    expect(moved(was, 'def prooof\n:ready', spans), [0, 3, 1, 11, 6, 3]);
    // Typed just after it: it stays, the new letter is plain.
    expect(moved(was, 'def proofs\n:ready', spans), [
      0, 3, 1, 4, 5, 2, 11, 6, 3, //
    ]);
    // A line added before ":ready" moves it alone.
    expect(moved(was, 'def proof\nrest\n:ready', spans), [
      0, 3, 1, 4, 5, 2, 15, 6, 3, //
    ]);
    // "def " taken away: "def" goes, the rest moves back four.
    expect(moved(was, 'proof\n:ready', spans), [0, 5, 2, 6, 6, 3]);
  });

  testWidgets('typing in a large box waits for a pause to highlight again', (
    tester,
  ) async {
    {
      var calls = 0;
      BoxColours.highlight = (language, code) {
        calls++;
        return codeCaptures(language, code);
      };
      var asked = 0;
      final colours = BoxColours(onLater: () => asked++);
      final big = '$_ruby\n' * (BoxColours.typedNow ~/ _ruby.length + 1);
      String box(String code) => 'Bake:\n```ruby\n$code\n```';
      List<Color?> drawn(String text) {
        final b = boxesOf(text).single;
        final span = paintedSpan(text, const TextStyle(color: _ink), [
          colours.of(text, boxesOf(text), Tokens.dark),
        ]);
        return _colours(span, b.body, b.close - 1);
      }

      // Shown first: highlighted at once.
      var text = box(big);
      final first = drawn(text);
      expect(calls, 1);
      // A key typed at its top: nothing highlighted, the tokens after it
      // moved along.
      text = box('x$big');
      final typed = drawn(text);
      expect(calls, 1);
      expect(typed.sublist(1), first);
      await tester.pump(BoxColours.pause ~/ 2);
      // Another key restarts the wait.
      text = box('xy$big');
      expect(drawn(text).sublist(2), first);
      await tester.pump(BoxColours.pause ~/ 2);
      expect((calls, asked), (1, 0));
      await tester.pump(BoxColours.pause);
      expect((calls, asked), (1, 1));
      // Drawn again: highlighted once, as the transcript colours it.
      final whole = drawn(text);
      expect(calls, 2);
      final code = text.substring(boxesOf(text).single.body, text.length - 4);
      expect(whole, _transcriptColours('ruby', code, Tokens.dark));
      // A small box is highlighted on every key, with no wait.
      text = box(_ruby);
      drawn(text);
      text = box('$_ruby\nx');
      drawn(text);
      expect(calls, 4);
      // A small box grown large by a key waits too. Going away stops a
      // wait (a timer left would fail the test).
      text = box('x$big');
      drawn(text);
      text = box('xy$big');
      drawn(text);
      colours.dispose();
      await tester.pump(BoxColours.pause * 2);
      expect((calls, asked), (4, 1));
    }
  });

  test('a half-typed token never throws and stays in the code', () {
    for (final (language, code) in [
      ('ruby', '$_ruby\nx = <<~EOS\n  "#{a'),
      ('python', '$_python\ns = """open\nr\u0027\\'),
      ('js', r'const a = `crust ${b /* c'),
      ('sh', r'echo "$(date "+%H'),
    ]) {
      for (var n = 0; n <= code.length; n++) {
        final text = '```$language\n${code.substring(0, n)}\n```';
        final boxes = boxesOf(text);
        final b = boxes.single;
        for (final (from, to, _) in BoxColours().of(text, boxes, Tokens.dark)) {
          expect(from, greaterThanOrEqualTo(b.body));
          expect(to, lessThanOrEqualTo(b.close - 1));
          expect(from, lessThan(to));
        }
      }
    }
  });

  group('in the prompt box', () {
    Future<(ComposerText, Future<void> Function())> app(
      WidgetTester tester,
    ) async {
      showDetails.value = false;
      final fake = FakeDaemon([chat('c', 'claude', 'Bakery')]);
      final d = await openApp(tester, fake, size: const Size(1200, 800));
      await tester.tap(_field);
      await tester.pump();
      final text = tester.widget<TextField>(_field).controller! as ComposerText;
      return (text, () => closeView(tester, d));
    }

    List<Color?> drawn(WidgetTester tester, String s) {
      final b = boxesOf(s).single;
      return _colours(_editable(tester).text!, b.body, b.close - 1);
    }

    testWidgets('rows and carets are where the plain box has them', (
      tester,
    ) async {
      final (text, close) = await app(tester);
      const s = 'Proof first:\n```ruby\n$_ruby\n```\nthen bake.';
      List<Rect> carets() => [
        for (var i = 0; i <= s.length; i++)
          _editable(tester).getLocalRectForCaret(TextPosition(offset: i)),
      ];
      BoxColours.highlight = (_, _) => null;
      await _set(tester, text, s);
      final plain = carets();
      final plainSize = _editable(tester).size;
      expect(drawn(tester, s).toSet(), hasLength(1));
      // Another box between, so the plain tokens aren't kept for this one.
      await _set(tester, text, '```ruby\nputs 1\n```');
      BoxColours.highlight = codeCaptures;
      await _set(tester, text, s);
      expect(drawn(tester, s).toSet().length, greaterThan(2));
      expect(carets(), plain);
      expect(_editable(tester).size, plainSize);
      await close();
    }, variant: onMac);

    testWidgets('a caret move highlights nothing again; a theme recolours', (
      tester,
    ) async {
      final (text, close) = await app(tester);
      var calls = 0;
      BoxColours.highlight = (language, code) {
        calls++;
        return codeCaptures(language, code);
      };
      const s = '```py\n$_python\n```\n```rb\n$_ruby\n```';
      await _set(tester, text, s);
      expect(calls, 2);
      final dark = drawn(tester, '```py\n$_python\n```');
      text.selection = const TextSelection.collapsed(offset: 12);
      await tester.pump();
      text.selection = const TextSelection.collapsed(offset: 40);
      await tester.pump();
      expect(calls, 2);
      colorTheme.value = 'nord';
      await tester.pumpAndSettle();
      expect(calls, 2);
      final nord = drawn(tester, '```py\n$_python\n```');
      expect(nord, isNot(dark));
      final t = NushiTheme.of(tester.element(_field)).t;
      expect(t, anyOf(same(nordDark), same(nordLight)));
      // The box's own ink where the transcript leaves its code's.
      final ink = _editable(tester).text!.style?.color;
      expect(nord, [
        for (final c in _transcriptColours('python', _python, t))
          if (c == _ink) ink else c,
      ]);
      colorTheme.value = 'nushi';
      await tester.pumpAndSettle();
      await close();
    }, variant: onMac);

    testWidgets('a large box typed in is coloured again after a pause', (
      tester,
    ) async {
      final (text, close) = await app(tester);
      var calls = 0;
      BoxColours.highlight = (language, code) {
        calls++;
        return codeCaptures(language, code);
      };
      final big = '$_ruby\n' * (BoxColours.typedNow ~/ _ruby.length + 1);
      await _set(tester, text, '```ruby\n$big```');
      expect(calls, 1);
      for (final key in ['b', 'a', 'k', 'e']) {
        final s = text.text;
        await _set(tester, text, s.replaceFirst('```ruby\n', '```ruby\n$key'));
      }
      expect(calls, 1);
      await tester.pump(BoxColours.pause);
      await tester.pump();
      expect(calls, 2);
      final s = text.text;
      final b = boxesOf(s).single;
      final ink = _editable(tester).text!.style?.color;
      final t = NushiTheme.of(tester.element(_field)).t;
      expect(drawn(tester, s), [
        for (final c in _transcriptColours(
          'ruby',
          s.substring(b.body, b.close - 1),
          t,
        ))
          if (c == _ink) ink else c,
      ]);
      await close();
    }, variant: onMac);

    testWidgets('an input method composes in a coloured box', (tester) async {
      final (text, close) = await app(tester);
      // Composing a word in a string, coloured as one, and new text after
      // the code.
      const s = '```ruby\n$_ruby\n  "パン"\n```';
      final word = s.indexOf('covered');
      for (final composing in [
        TextRange(start: word, end: word + 'covered'.length),
        TextRange(start: s.indexOf('パン'), end: s.indexOf('パン') + 2),
      ]) {
        await _set(tester, text, s, composing: composing);
        expect(tester.takeException(), isNull);
        final span = _editable(tester).text! as TextSpan;
        expect(span.toPlainText(), s);
        final t = NushiTheme.of(tester.element(_field)).t;
        final string = t.ink(Capture.string).color;
        final under = <String>[];
        span.visitChildren((c) {
          if (c is TextSpan &&
              c.style?.decoration == TextDecoration.underline) {
            expect(c.style?.color, string);
            under.add(c.text!);
          }
          return true;
        });
        expect(under.join(), s.substring(composing.start, composing.end));
        expect(text.value.composing, composing);
      }
      await close();
    }, variant: onMac);

    testWidgets('command mode draws no colours', (tester) async {
      final (text, close) = await app(tester);
      const s = '!cat <<EOF\n```ruby\n$_ruby\n```\nEOF';
      await _set(tester, text, s);
      expect(text.boxes, isEmpty);
      await close();
    }, variant: onMac);
  });

  // Renders, looked at, never compared (NUSHI_RENDERS): a ruby box, a
  // python box, a box in a language the highlighter doesn't know, and a
  // ruby box between prose; wide and narrow, dark and light.
  const scenes = [
    ('ruby', '```ruby\n$_ruby\n```'),
    ('python', '```python\n$_python\n```'),
    ('unknown', '```sourdough\nfold: 4 times, 30 min apart\nproof: 12 h\n```'),
    (
      'prose',
      'The proofing helper reads oddly:\n```rb\n$_ruby\n```\n'
          'Could it wait for the dough to double instead?',
    ),
  ];
  for (final (size, sizeName) in [
    (const Size(1700, 1000), 'wide'),
    (const Size(720, 900), 'narrow'),
  ]) {
    for (final brightness in renderThemes) {
      renderTest('coloured code boxes, $sizeName, ${brightness.name}', (
        tester,
      ) async {
        EditableText.debugDeterministicCursor = true;
        addTearDown(() => EditableText.debugDeterministicCursor = false);
        showDetails.value = false;
        final fake = FakeDaemon([chat('c', 'claude', 'Bakery')]);
        final d = await openApp(
          tester,
          fake,
          size: size,
          brightness: brightness,
        );
        await tester.tap(_field);
        await tester.pump();
        final text = tester.widget<TextField>(_field).controller!;
        for (final (scene, s) in scenes) {
          text.value = TextEditingValue(
            text: s,
            selection: const TextSelection.collapsed(offset: 0),
          );
          await tester.pumpAndSettle();
          expect(tester.takeException(), isNull);
          final name = 'syntax_${sizeName}_${brightness.name}_$scene';
          await render(tester, find.byType(NushiApp), name);
          await render(
            tester,
            find.byType(NushiApp),
            '${name}_box',
            crop: tester.getRect(composerBox).inflate(16),
          );
        }
        await closeView(tester, d);
      }, variant: onMac);
    }
  }
}
