import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/composer/code_box.dart';
import 'package:nushi/flutter_ui.dart';

// The code box's pure edits (ADR 0169). `|` marks the caret, `[` and `]` a
// selection.

TextEditingValue _v(String marked) {
  final caret = marked.indexOf('|');
  if (caret >= 0) {
    return TextEditingValue(
      text: marked.replaceFirst('|', ''),
      selection: TextSelection.collapsed(offset: caret),
    );
  }
  final start = marked.indexOf('[');
  final end = marked.indexOf(']') - 1;
  return TextEditingValue(
    text: marked.replaceFirst('[', '').replaceFirst(']', ''),
    selection: TextSelection(baseOffset: start, extentOffset: end),
  );
}

String _m(TextEditingValue v) {
  final s = v.selection;
  if (s.isCollapsed) return v.text.replaceRange(s.start, s.start, '|');
  return v.text
      .replaceRange(s.end, s.end, ']')
      .replaceRange(s.start, s.start, '[');
}

String? _open(String marked) => switch (openBox(_v(marked))) {
  final v? => _m(v),
  null => null,
};

CodeBox _only(String text) => boxesOf(text).single;

void main() {
  group('a box is made', () {
    test('after a bare fence, the caret between the fences', () {
      expect(_open('```|'), '```\n|\n```');
      expect(_open('Look:\n\n```|'), 'Look:\n\n```\n|\n```');
    });

    test("of the opener's run: tildes and longer fences", () {
      expect(_open('~~~|'), '~~~\n|\n~~~');
      expect(_open('````|'), '````\n|\n````');
    });

    test('with a language word, the closer bare', () {
      expect(_open('```py|'), '```py\n|\n```');
      expect(_open('``` dart |'), '``` dart \n|\n```');
    });

    test('above prose, which stays out of it', () {
      expect(_open('```|\nThen bake.'), '```\n|\n```\nThen bake.');
    });

    test('above an existing block, both kept as they were', () {
      expect(
        _open('intro\n```|\nlater\n```\ncode\n```'),
        'intro\n```\n|\n```\nlater\n```\ncode\n```',
      );
    });
  });

  group('no box', () {
    test('mid-line or with a selection', () {
      expect(_open('``|`'), isNull);
      expect(_open('``|`py'), isNull);
      expect(_open('[```]'), isNull);
    });

    test('on a closer', () {
      expect(_open('```\nflour\n```|'), isNull);
    });

    test('on the opener of a block already closed', () {
      expect(_open('```|\nflour\n```'), isNull);
    });

    test("in a quote, indented, or under a quote's open fence", () {
      expect(_open('> ```|'), isNull);
      expect(_open(' ```|'), isNull);
      expect(_open('> ```py\n> partial\n```|'), isNull);
    });

    test('for a backtick info string holding a backtick, or two ticks', () {
      expect(_open('```a`b|'), isNull);
      expect(_open('``|'), isNull);
      expect(_open('text ```|'), isNull);
    });
  });

  group('the boxes', () {
    test("are closed fences at a line's start", () {
      const text = '```py\nx = 1\n```';
      final b = _only(text);
      expect(b.start, 0);
      expect(b.body, 6);
      expect(b.close, 12);
      expect(b.end, text.length);
      expect(b.fence, '```');
      expect(languageOf(text, b), (3, 5));
    });

    test('leave out quoted, list-indented and unclosed blocks', () {
      expect(boxesOf('> ```\n> x\n> ```'), isEmpty);
      expect(boxesOf('- item\n\n  ```\n  x\n  ```'), isEmpty);
      expect(boxesOf('```\nx'), isEmpty);
      expect(boxesOf('- ```\n  x\n  ```'), isEmpty);
    });

    test('an empty one has one empty line and no language', () {
      final b = _only('```\n\n```');
      expect(b.close, b.body + 1);
      expect(languageOf('```\n\n```', b), isNull);
      expect(isEmptyBox('```\n\n```', b), isTrue);
      expect(isEmptyBox('```\nx\n```', _only('```\nx\n```')), isFalse);
    });

    test('none with no line between its fences: its backticks show', () {
      expect(boxesOf('```\n```'), isEmpty);
      expect(boxesOf('```py\n```\nafter'), isEmpty);
    });
  });

  test("Enter is in the box from the opener's end to the closer's start", () {
    const text = '```\nx\n```';
    final boxes = boxesOf(text);
    bool inBox(int at) =>
        enterBox(boxes, TextSelection.collapsed(offset: at)) != null;
    expect(inBox(2), isFalse); // in the opening fence
    expect(inBox(3), isTrue); // its end
    expect(inBox(5), isTrue);
    expect(inBox(6), isTrue); // the closer's start
    expect(inBox(7), isFalse);
    expect(inBox(text.length), isFalse); // after the closer: Enter sends
  });

  test('a line in the box keeps the indent and starts no list', () {
    expect(
      _m(lineInBox(_v('```\n    if x:|\n```'))),
      '```\n    if x:\n    |\n```',
    );
    expect(_m(lineInBox(_v('```\n- a|\n```'))), '```\n- a\n|\n```');
    expect(_m(lineInBox(_v('```\n[ab]\n```'))), '```\n\n|\n```');
  });

  group('leaving', () {
    String down(String marked) {
      final v = _v(marked);
      final all = boxesOf(v.text);
      return _m(leaveDown(v, boxAt(all, v.selection.start)!, all));
    }

    String up(String marked) {
      final v = _v(marked);
      final all = boxesOf(v.text);
      return _m(leaveUp(v, boxAt(all, v.selection.start)!, all));
    }

    test('down at the end of the text adds a line', () {
      expect(down('```\nx|\n```'), '```\nx\n```\n|');
    });

    test('down into prose goes to its start', () {
      expect(down('```\nx|\n```\nbake'), '```\nx\n```\n|bake');
    });

    test('down between two boxes adds a line between them', () {
      expect(down('```\na|\n```\n```\nb\n```'), '```\na\n```\n|\n```\nb\n```');
    });

    test('up at the start of the text adds a line', () {
      expect(up('```\n|x\n```'), '|\n```\nx\n```');
    });

    test('up into prose goes to its end', () {
      expect(up('bake\n```\nx|\n```'), 'bake|\n```\nx\n```');
    });

    test('up between two boxes adds a line between them', () {
      expect(up('```\na\n```\n```\n|b\n```'), '```\na\n```\n|\n```\nb\n```');
    });
  });

  group('removing an empty box', () {
    test('the whole text', () {
      final v = _v('```\n|\n```');
      expect(removesBox(v.text, _only(v.text), 4), isTrue);
      expect(_m(removeBox(v, _only(v.text))), '|');
    });

    test('between prose', () {
      final v = _v('intro\n```py\n|\n```\nafter');
      final b = _only(v.text);
      expect(removesBox(v.text, b, v.selection.start), isTrue);
      expect(_m(removeBox(v, b)), 'intro\n|\nafter');
    });

    test('not one with code', () {
      const text = '```\nx\n```';
      expect(removesBox(text, _only(text), 4), isFalse);
    });
  });

  group('edges', () {
    int? back(String marked) {
      final v = _v(marked);
      return edgeStop(v.text, _only(v.text), v.selection.start, back: true);
    }

    int? del(String marked) {
      final v = _v(marked);
      return edgeStop(v.text, _only(v.text), v.selection.start, back: false);
    }

    test("Backspace at the first line of code stops at the opener's end", () {
      expect(back('```\n|x = 1\n```'), 3);
    });

    test("Backspace at the first line of code stops at the label's end", () {
      expect(back('```py\n|x = 1\n```'), 5);
      expect(back('```py  \n|x = 1\n```'), 5); // not on a hidden blank
    });

    test("Backspace at the label's start, or its empty place, stays", () {
      expect(back('```|\nx = 1\n```'), 3);
      expect(back('```|py\nx = 1\n```'), 3);
      expect(back('```p|y\nx = 1\n```'), isNull); // in the word, as usual
    });

    test('Backspace never joins the line after to the box', () {
      expect(back('```\nx\n```\n|bake'), 5);
      expect(back('```\nx\n```\n|'), isNull); // an empty line goes
    });

    test("Delete at the label's end and the code's end stops", () {
      expect(del('```|\nx = 1\n```'), 4);
      expect(del('```py|\nx = 1\n```'), 6);
      expect(del('```\nx = 1|\n```\nbake'), 14);
      expect(del('```\nx = 1|\n```'), 9); // nothing after: stays
      expect(del('bake|\n```py\nx\n```'), 8); // into the label
      expect(del('bake|\n```\nx\n```'), 8);
      expect(del('bake\n|\n```\nx\n```'), isNull); // an empty line goes
    });

    test('in the code, nothing stops', () {
      expect(back('```\nx|y\n```'), isNull);
      expect(del('```\nx|y\n```'), isNull);
    });
  });

  group('Tab', () {
    test('four spaces at a caret', () {
      expect(_m(indent(_v('```\nif x:|\n```'))), '```\nif x:    |\n```');
    });

    test('each line touched indented, empty ones left', () {
      expect(
        _m(indent(_v('```\n[a\n\nb]\n```'))),
        '```\n    [a\n\n    b]\n```',
      );
    });

    test('⇧Tab takes up to four spaces or a tab off each line', () {
      expect(
        _m(outdent(_v('```\n      [a\n\tb\nc]\n```'))),
        '```\n  [a\nb\nc]\n```',
      );
    });

    test('only in code, not on a fence', () {
      final b = _only('```\nx\n```');
      expect(inCode(b, const TextSelection.collapsed(offset: 5)), isTrue);
      expect(inCode(b, const TextSelection.collapsed(offset: 6)), isFalse);
      expect(inCode(b, const TextSelection.collapsed(offset: 3)), isFalse);
    });
  });

  group('the closing fence typed by hand', () {
    TextEditingValue? typed(String marked, String c) {
      final old = _v(marked);
      final at = old.selection.start;
      final now = TextEditingValue(
        text: old.text.replaceRange(at, at, c),
        selection: TextSelection.collapsed(offset: at + 1),
      );
      return closerTypedThrough(old, now);
    }

    test('steps over the closer that is there', () {
      // To the line after: the fence's end is drawn as nothing.
      expect(_m(typed('```\nx = 1\n``|\n```', '`')!), '```\nx = 1\n```\n|');
      expect(_m(typed('~~~\nx\n~~|\n~~~\nafter', '~')!), '~~~\nx\n~~~\n|after');
    });

    test('not a fence that opens an inner block, nor a shorter one', () {
      expect(typed('````\nx\n``|\n````', '`'), isNull);
      expect(typed('```\nx\n```p|\n```', 'y'), isNull);
    });

    test('not above the last line of code', () {
      expect(typed('```\n``|\nx\n```', '`'), isNull);
    });

    test('committed by a dead key, as typed', () {
      // U.S. International: the third tick is marked text first, then
      // committed as it is; the commit is the typing.
      const marked = TextEditingValue(
        text: '```\nx = 1\n```\n```',
        selection: TextSelection.collapsed(offset: 13),
        composing: TextRange(start: 12, end: 13),
      );
      expect(closerTypedThrough(_v('```\nx = 1\n``|\n```'), marked), isNull);
      final committed = marked.copyWith(composing: TextRange.empty);
      expect(_m(closerTypedThrough(marked, committed)!), '```\nx = 1\n```\n|');
    });

    test('not an input method word committed in the code', () {
      const marked = TextEditingValue(
        text: '```\nbread\n```',
        selection: TextSelection.collapsed(offset: 9),
        composing: TextRange(start: 4, end: 9),
      );
      final committed = marked.copyWith(composing: TextRange.empty);
      expect(closerTypedThrough(marked, committed), isNull);
    });
  });
}
