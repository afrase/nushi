import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/composer/code_box.dart';
import 'package:nushi/composer/code_box_caret.dart';
import 'package:nushi/composer/code_box_guard.dart';
import 'package:nushi/composer/code_box_text.dart';
import 'package:nushi/flutter_ui.dart';

// Where the caret may rest around a code box whose fences are drawn as
// nothing, and the edits that keep the box whole (ADR 0169). `|` marks a
// caret; `[` a selection's base and `]` its extent, in either order.

TextEditingValue _v(String marked) {
  final caret = marked.indexOf('|');
  if (caret >= 0) {
    return TextEditingValue(
      text: marked.replaceFirst('|', ''),
      selection: TextSelection.collapsed(offset: caret),
    );
  }
  final base = marked.indexOf('[');
  final extent = marked.indexOf(']');
  return TextEditingValue(
    text: marked.replaceFirst('[', '').replaceFirst(']', ''),
    selection: TextSelection(
      baseOffset: base < extent ? base : base - 1,
      extentOffset: extent < base ? extent : extent - 1,
    ),
  );
}

String _m(TextEditingValue v) {
  final s = v.selection;
  if (s.isCollapsed) return v.text.replaceRange(s.start, s.start, '|');
  final (b, e) = (s.baseOffset, s.extentOffset);
  final first = b < e ? (b, '[') : (e, ']');
  final last = b < e ? (e, ']') : (b, '[');
  return v.text
      .replaceRange(last.$1, last.$1, last.$2)
      .replaceRange(first.$1, first.$1, first.$2);
}

/// The caret at [from] moved to where [lands] puts it, as the field would,
/// then put on a drawn spot.
String _move(String from, String lands, {PointerAbove? above}) {
  final old = _v(from);
  final now = _v(lands);
  if (from != '|') expect(now.text, old.text);
  final s = snapToDrawn(
    now.text,
    boxesOf(now.text),
    old.selection,
    now.selection,
    above: above,
  );
  return _m(now.copyWith(selection: s));
}

/// A pointer above ([high]) or below the middle of the row it's on.
PointerAbove _at({required bool high}) =>
    (at, {required base}) => high;

void main() {
  group('what is drawn', () {
    const text = 'Sow:\n```ruby  \nrake(3)\n```\nThen water.';

    test('the code and the language word; not the rest of the fences', () {
      final boxes = boxesOf(text);
      bool drawn(String marked) =>
          drawnAt(text, boxes, _v(marked).selection.baseOffset);
      expect(drawn('Sow:|\n```ruby  \nrake(3)\n```\nThen water.'), isTrue);
      expect(drawn('Sow:\n|```ruby  \nrake(3)\n```\nThen water.'), isFalse);
      expect(drawn('Sow:\n``|`ruby  \nrake(3)\n```\nThen water.'), isFalse);
      expect(drawn('Sow:\n```|ruby  \nrake(3)\n```\nThen water.'), isTrue);
      expect(drawn('Sow:\n```ruby|  \nrake(3)\n```\nThen water.'), isTrue);
      expect(drawn('Sow:\n```ruby |\nrake(3)\n```\nThen water.'), isFalse);
      expect(drawn('Sow:\n```ruby  \n|rake(3)\n```\nThen water.'), isTrue);
      expect(drawn('Sow:\n```ruby  \nrake(3)|\n```\nThen water.'), isTrue);
      expect(drawn('Sow:\n```ruby  \nrake(3)\n|```\nThen water.'), isFalse);
      expect(drawn('Sow:\n```ruby  \nrake(3)\n```|\nThen water.'), isFalse);
      expect(drawn('Sow:\n```ruby  \nrake(3)\n```\n|Then water.'), isTrue);
    });

    test("a bare opener's end, where a language is typed", () {
      const bare = '```\nrake(3)\n```';
      final boxes = boxesOf(bare);
      expect(drawnAt(bare, boxes, 3), isTrue);
      expect(drawnAt(bare, boxes, 2), isFalse);
    });
  });

  group('the keys', () {
    test('← from the code goes through the label, then out', () {
      expect(
        _move('Sow:\n```rb\n|rake\n```', 'Sow:\n```rb|\nrake\n```'),
        'Sow:\n```rb|\nrake\n```',
      );
      expect(
        _move('Sow:\n```|rb\nrake\n```', 'Sow:\n``|`rb\nrake\n```'),
        'Sow:|\n```rb\nrake\n```',
      );
      expect(
        _move('Sow:\n```|\nrake\n```', 'Sow:\n``|`\nrake\n```'),
        'Sow:|\n```\nrake\n```',
      );
    });

    test('→ from the line above goes to the label or its place', () {
      expect(
        _move('Sow:|\n```rb\nrake\n```', 'Sow:\n|```rb\nrake\n```'),
        'Sow:\n```|rb\nrake\n```',
      );
      expect(
        _move('Sow:|\n```\nrake\n```', 'Sow:\n|```\nrake\n```'),
        'Sow:\n```|\nrake\n```',
      );
      // Past hidden blanks after the word, into the code.
      expect(
        _move('```rb|  \nrake\n```', '```rb | \nrake\n```'),
        '```rb  \n|rake\n```',
      );
    });

    test('→ at the end of the code leaves; ← comes back', () {
      expect(
        _move('```\nrake|\n```\nwater', '```\nrake\n|```\nwater'),
        '```\nrake\n```\n|water',
      );
      expect(
        _move('```\nrake\n```\n|water', '```\nrake\n```|\nwater'),
        '```\nrake|\n```\nwater',
      );
      // Nothing after the box: it stays.
      expect(_move('```\nrake|\n```', '```\nrake\n|```'), '```\nrake|\n```');
    });

    test('boxes back to back are stepped over in one go', () {
      expect(
        _move('```\na|\n```\n```py\nb\n```', '```\na\n|```\n```py\nb\n```'),
        '```\na\n```\n```|py\nb\n```',
      );
      expect(
        _move('```\na\n```\n```|py\nb\n```', '```\na\n```\n``|`py\nb\n```'),
        '```\na|\n```\n```py\nb\n```',
      );
    });

    test('Home, End and word moves on the label row stay on it', () {
      // Home or ⌘← from inside the word lands on the row's start.
      expect(
        _move('Sow:\n```ru|by\nx\n```', 'Sow:\n|```ruby\nx\n```'),
        'Sow:\n```|ruby\nx\n```',
      );
      // ⇧⌘←: the word's start, never the break before the box.
      expect(
        _move('Sow:\n```ru|by\nx\n```', 'Sow:\n[```ru]by\nx\n```'),
        'Sow:\n```[ru]by\nx\n```',
      );
      expect(
        _move('Sow:\n```|ruby  \nx\n```', 'Sow:\n```ruby  |\nx\n```'),
        'Sow:\n```ruby|  \nx\n```',
      );
    });

    test('a selection: both ends snap, the way each moved', () {
      // ⇧→ past the end of the code takes the box's end with it.
      expect(
        _move('```\n[rake]\n```\nwater', '```\n[rake\n]```\nwater'),
        '```\n[rake\n```\n]water',
      );
      // A base left on a hidden spot (by an undo, say) moves too.
      expect(
        _move('|```\nrake\n```\nwater', '```[\nra]ke\n```\nwater'),
        '```[\nra]ke\n```\nwater',
      );
      expect(
        _move('Sow:|\n```\nrake\n```\nwater', 'Sow:\n``[`\nra]ke\n```\nwater'),
        'Sow:\n```[\nra]ke\n```\nwater',
      );
    });

    test('select all keeps both fences', () {
      expect(_move('```\nra|ke\n```', '[```\nrake\n```]'), '[```\nrake\n```]');
    });

    test('a caret put on a hidden spot by a change goes forward first', () {
      expect(_move('|', '```\nrake\n|```\nwater'), '```\nrake\n```\n|water');
      expect(_move('|', '```\nrake\n|```'), '```\nrake|\n```');
    });
  });

  group('a pointer', () {
    test("on the closing row: its upper half the code's end, its lower "
        'the line after', () {
      const at = '```\nrake\n``|`\nwater';
      expect(_move('|', at, above: _at(high: true)), '```\nrake|\n```\nwater');
      expect(_move('|', at, above: _at(high: false)), '```\nrake\n```\n|water');
      // Nothing after: the code's end.
      expect(
        _move('|', '```\nrake\n``|`', above: _at(high: false)),
        '```\nrake|\n```',
      );
    });

    test('on a bare opener: its upper half the line before, its lower the '
        "label's place", () {
      const at = 'Sow:\n``|`\nrake\n```';
      expect(_move('|', at, above: _at(high: true)), 'Sow:|\n```\nrake\n```');
      expect(_move('|', at, above: _at(high: false)), 'Sow:\n```|\nrake\n```');
      // Even where the field put it on the place itself.
      expect(
        _move('|', 'Sow:\n```|\nrake\n```', above: _at(high: true)),
        'Sow:|\n```\nrake\n```',
      );
    });

    test('on a labelled opener: on the word, whichever half', () {
      expect(
        _move('|', 'Sow:\n`|``rb\nrake\n```', above: _at(high: true)),
        'Sow:\n```|rb\nrake\n```',
      );
      expect(
        _move('|', 'Sow:\n```r|b\nrake\n```', above: _at(high: true)),
        'Sow:\n```r|b\nrake\n```',
      );
    });

    test('a drag from the gap under a box starts outside it', () {
      expect(
        _move('|', '```\nra]ke\n```[\nwater', above: _at(high: false)),
        '```\nra]ke\n```\n[water',
      );
    });

    test('a double click on the closing row selects nothing hidden', () {
      expect(
        _move('|', '```\nrake\n[```]\nwater', above: _at(high: true)),
        '```\nrake|\n```\nwater',
      );
    });

    test('a double click on a fence row lands as a click there', () {
      const close = 'Sow:\n```\nrake\nhoe[\n```\n]water';
      expect(
        _move('|', close, above: _at(high: true)),
        'Sow:\n```\nrake\nhoe|\n```\nwater',
      );
      expect(
        _move('|', close, above: _at(high: false)),
        'Sow:\n```\nrake\nhoe\n```\n|water',
      );
      const py = 'Sow:\n```py\nrake\nhoe[\n```\n]water';
      expect(
        _move('|', py, above: _at(high: true)),
        'Sow:\n```py\nrake\nhoe|\n```\nwater',
      );
      const open = 'Sow:[\n```\n]rake\n```';
      expect(_move('|', open, above: _at(high: true)), 'Sow:|\n```\nrake\n```');
      expect(
        _move('|', open, above: _at(high: false)),
        'Sow:\n```|\nrake\n```',
      );
      // A drag over drawn text keeps it.
      expect(
        _move('|', 'Sow:\n```\nra[ke\n```\nwa]ter', above: _at(high: true)),
        'Sow:\n```\nra[ke\n```\nwa]ter',
      );
    });

    test("a triple click on the label's row takes the word only", () {
      expect(
        _move('|', 'Sow:\n[```ruby\n]rake\n```', above: _at(high: false)),
        'Sow:\n```[ruby]\nrake\n```',
      );
    });
  });

  group('deletes from a caret', () {
    String? del(String from, String to) =>
        switch (keepFences(_v(from), _v(to), boxesOf(_v(from).text))) {
          final v? => _m(v),
          null => null,
        };

    test("⌘⌫ at the label's end takes the word only", () {
      expect(del('```ruby|\nx\n```', '|\nx\n```'), '```|\nx\n```');
    });

    test("⌥⌫ after a first line's indent takes the indent only", () {
      expect(del('```py\n    |x\n```', '```|x\n```'), '```py\n|x\n```');
    });

    test('one that would take only hidden characters takes nothing', () {
      expect(
        del('```\nx\n```\n|bake', '```\nx\n```|bake'),
        '```\nx\n```\n|bake',
      );
      expect(del('```|\nx\n```', '``|\nx\n```'), '```|\nx\n```');
      expect(del('```\nx|\n```', '```\nx|```'), '```\nx|\n```');
    });

    test('in the code, and an empty line beside the box, as usual', () {
      expect(del('```\nab|\n```', '```\na|\n```'), isNull);
      expect(del('```\nx\n```\n|', '```\nx\n```|'), isNull);
      expect(del('|\n```\nx\n```', '|```\nx\n```'), isNull);
    });

    test('a transpose over a fence is undone', () {
      expect(del('```|ruby\nx\n```', '``r`|uby\nx\n```'), '```|ruby\nx\n```');
    });

    test('a selection cut or pasted over is never kept from a fence', () {
      expect(del('[```\nx]\n```', '|\n```'), isNull);
    });

    test('typing at a hidden caret goes to the next drawn spot', () {
      expect(del('```\nx\n|```', '```\nx\nq|```'), '```\nxq|\n```');
      expect(del('```\nx\n```|\nok', '```\nx\n```q|\nok'), '```\nx\n```\nq|ok');
    });
  });

  group('a line after a box that ends the text', () {
    String after(String marked) => _m(lineAfterBox(_v(marked), boxesOf));

    test('the caret at its end goes on a line after it', () {
      expect(after('Look:\n```\nx\n```|'), 'Look:\n```\nx\n```\n|');
      expect(after('```\nx\n~~~\n```|'), '```\nx\n~~~\n```\n|');
    });

    test('a closer committed by a dead key goes on a line after it', () {
      final f = LineAfterBox(_BoxText());
      const marked = TextEditingValue(
        text: 'Look:\n```\nx\n```',
        selection: TextSelection.collapsed(offset: 15),
        composing: TextRange(start: 14, end: 15),
      );
      final committed = marked.copyWith(composing: TextRange.empty);
      expect(
        _m(f.formatEditUpdate(marked, committed)),
        'Look:\n```\nx\n```\n|',
      );
    });

    test('nowhere else', () {
      expect(after('```\nx|\n```'), '```\nx|\n```');
      expect(after('Look: ```|'), 'Look: ```|');
      expect(after('```\nx|'), '```\nx|');
    });
  });
}

class _BoxText extends TextEditingController with CodeBoxText {
  @override
  List<CodeBox> boxesIn(String text) => boxesOf(text);
}
