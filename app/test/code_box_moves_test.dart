import 'package:flutter/gestures.dart'
    show PointerDeviceKind, kDoubleTapTimeout;
import 'package:flutter/rendering.dart' show RenderEditable;
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/composer/composer.dart';
import 'package:nushi/composer/draft.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/spelling/spell_check.dart';

import 'fake_daemon.dart';
import 'harness.dart';

// Moving, clicking and typing around a code box whose fences are drawn as
// nothing (ADR 0169): the caret never rests where nothing is drawn, and
// the box stays whole. `|` marks the caret, `[` and `]` a selection.

TextEditingValue _v(String marked) {
  final caret = marked.indexOf('|');
  return TextEditingValue(
    text: marked.replaceFirst('|', ''),
    selection: TextSelection.collapsed(offset: caret),
  );
}

String _m(TextEditingValue v) {
  final s = v.selection;
  if (s.isCollapsed) return v.text.replaceRange(s.start, s.start, '|');
  return v.text
      .replaceRange(s.end, s.end, ']')
      .replaceRange(s.start, s.start, '[');
}

Finder get _field => find.descendant(
  of: find.byType(Composer),
  matching: find.byType(TextField),
);

RenderEditable _editable(WidgetTester tester) => tester
    .state<EditableTextState>(
      find.descendant(of: _field, matching: find.byType(EditableText)),
    )
    .renderEditable;

Future<(FakeDaemon, ComposerText, Future<void> Function())> _app(
  WidgetTester tester,
) async {
  showDetails.value = false;
  final fake = FakeDaemon([chat('c', 'claude', 'Garden')]);
  final d = await openApp(tester, fake, size: const Size(1200, 700));
  await tester.tap(_field);
  await tester.pump();
  final text = tester.widget<TextField>(_field).controller! as ComposerText;
  return (fake, text, () => closeView(tester, d));
}

Future<void> _set(WidgetTester tester, ComposerText text, String marked) async {
  text.value = _v(marked);
  await tester.pump();
}

Future<void> _key(
  WidgetTester tester,
  LogicalKeyboardKey key, {
  bool shift = false,
  bool cmd = false,
}) => press(tester, key, shift: shift, cmd: cmd, settle: false);

List<String> _sent(FakeDaemon fake) => [
  for (final r in fake.calls.whereType<SendPromptRequest>()) r.text,
];

void main() {
  setUpAll(loadFonts);

  testWidgets('← from the code walks through the label and out; → back in', (
    tester,
  ) async {
    final (_, text, close) = await _app(tester);
    await _set(tester, text, 'Sow:\n```rb\n|rake\n```');
    await _key(tester, LogicalKeyboardKey.arrowLeft);
    expect(_m(text.value), 'Sow:\n```rb|\nrake\n```');
    await _key(tester, LogicalKeyboardKey.arrowLeft);
    await _key(tester, LogicalKeyboardKey.arrowLeft);
    expect(_m(text.value), 'Sow:\n```|rb\nrake\n```');
    await _key(tester, LogicalKeyboardKey.arrowLeft);
    expect(_m(text.value), 'Sow:|\n```rb\nrake\n```');
    await _key(tester, LogicalKeyboardKey.arrowRight);
    expect(_m(text.value), 'Sow:\n```|rb\nrake\n```');
    // A bare box: its opener's end, then out.
    await _set(tester, text, 'Sow:\n```\n|rake\n```');
    await _key(tester, LogicalKeyboardKey.arrowLeft);
    expect(_m(text.value), 'Sow:\n```|\nrake\n```');
    await _key(tester, LogicalKeyboardKey.arrowLeft);
    expect(_m(text.value), 'Sow:|\n```\nrake\n```');
    await close();
  }, variant: onMac);

  testWidgets('→ at the end of the code leaves past the hidden closer; ← '
      'comes back', (tester) async {
    final (_, text, close) = await _app(tester);
    await _set(tester, text, '```\nrake|\n```\nwater');
    await _key(tester, LogicalKeyboardKey.arrowRight);
    expect(_m(text.value), '```\nrake\n```\n|water');
    await _key(tester, LogicalKeyboardKey.arrowLeft);
    expect(_m(text.value), '```\nrake|\n```\nwater');
    await close();
  }, variant: onMac);

  testWidgets('↓ from the line above goes into the first row of code, ↑ from '
      'the line below into the last, where the caret was across', (
    tester,
  ) async {
    final (_, text, close) = await _app(tester);
    const s =
        'Sow the beds:\n```\nrake --beds 3\nhoe --rows 4\n```\nThen water.';
    await _set(
      tester,
      text,
      'Sow t|he beds:\n```\nrake --beds 3\nhoe --rows 4\n```\nThen water.',
    );
    await _key(tester, LogicalKeyboardKey.arrowDown);
    final down = text.selection.baseOffset;
    expect(down, inInclusiveRange(s.indexOf('rake'), s.indexOf('rake') + 13));
    expect(down, greaterThan(s.indexOf('rake')));
    final x = _editable(tester)
        .getLocalRectForCaret(const TextPosition(offset: 5));
    final now = _editable(tester)
        .getLocalRectForCaret(TextPosition(offset: down));
    expect((now.left - x.left).abs(), lessThan(12));
    await _set(
      tester,
      text,
      'Sow the beds:\n```\nrake --beds 3\nhoe --rows 4\n```\nThe|n water.',
    );
    await _key(tester, LogicalKeyboardKey.arrowUp);
    final up = text.selection.baseOffset;
    expect(up, inInclusiveRange(s.indexOf('hoe') + 1, s.indexOf('hoe') + 12));
    // And out again: ↑ on the first row and ↓ on the last leave the box.
    await _set(
      tester,
      text,
      'Sow the beds:\n```\nra|ke --beds 3\nhoe --rows 4\n```\nThen water.',
    );
    await _key(tester, LogicalKeyboardKey.arrowUp);
    expect(
      _m(text.value),
      'Sow the beds:|\n```\nrake --beds 3\nhoe --rows 4\n```\nThen water.',
    );
    await _set(
      tester,
      text,
      'Sow the beds:\n```\nrake --beds 3\nho|e --rows 4\n```\nThen water.',
    );
    await _key(tester, LogicalKeyboardKey.arrowDown);
    expect(
      _m(text.value),
      'Sow the beds:\n```\nrake --beds 3\nhoe --rows 4\n```\n|Then water.',
    );
    await close();
  }, variant: onMac);

  testWidgets("Home and ⇧Home on the label's row stay on the label", (
    tester,
  ) async {
    final (_, text, close) = await _app(tester);
    await _set(tester, text, 'Sow:\n```ru|by\nx\n```');
    await _key(tester, LogicalKeyboardKey.arrowLeft, cmd: true);
    expect(_m(text.value), 'Sow:\n```|ruby\nx\n```');
    await _set(tester, text, 'Sow:\n```ru|by\nx\n```');
    await _key(tester, LogicalKeyboardKey.arrowLeft, cmd: true, shift: true);
    expect(_m(text.value), 'Sow:\n```[ru]by\nx\n```');
    // Typing over it changes the language; the box stays.
    tester.testTextInput.updateEditingValue(
      const TextEditingValue(
        text: 'Sow:\n```pyby\nx\n```',
        selection: TextSelection.collapsed(offset: 10),
      ),
    );
    await tester.pump();
    expect(text.boxes, hasLength(1));
    await close();
  }, variant: onMac);

  testWidgets("a language typed at a bare opener's end; the line key on the "
      "label's row starts a first line of code", (tester) async {
    final (fake, text, close) = await _app(tester);
    await _set(tester, text, '```|\nx\n```');
    tester.testTextInput.updateEditingValue(
      const TextEditingValue(
        text: '```rb\nx\n```',
        selection: TextSelection.collapsed(offset: 5),
      ),
    );
    await tester.pump();
    expect(_m(text.value), '```rb|\nx\n```');
    await _set(tester, text, '```r|b\nx\n```');
    await _key(tester, LogicalKeyboardKey.enter, shift: true);
    expect(_m(text.value), '```rb\n|\nx\n```');
    await _set(tester, text, '```r|b\nx\n```');
    await _key(tester, LogicalKeyboardKey.enter);
    expect(_sent(fake), ['```rb\nx\n```']); // the send key still sends
    await close();
  }, variant: onMac);

  testWidgets('select all keeps both fences, and copies the whole block', (
    tester,
  ) async {
    final (_, text, close) = await _app(tester);
    String? copied;
    tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
      SystemChannels.platform,
      (call) async {
        if (call.method == 'Clipboard.setData') {
          copied = (call.arguments as Map)['text'] as String;
        }
        return null;
      },
    );
    const s = '```py\nseeds.sow(rows=4)\n```';
    await _set(tester, text, '```py\nseeds|.sow(rows=4)\n```');
    await _key(tester, LogicalKeyboardKey.keyA, cmd: true);
    expect(
      text.selection,
      const TextSelection(baseOffset: 0, extentOffset: s.length),
    );
    await _key(tester, LogicalKeyboardKey.keyC, cmd: true);
    await tester.pump();
    expect(copied, s);
    tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
      SystemChannels.platform,
      null,
    );
    await close();
  }, variant: onMac);

  testWidgets('a fenced block pasted at the end leaves the caret on a line '
      'after it, so what follows is prose', (tester) async {
    final (_, text, close) = await _app(tester);
    await _set(tester, text, '|');
    tester.testTextInput.updateEditingValue(
      const TextEditingValue(
        text: '```\nfoo\n```',
        selection: TextSelection.collapsed(offset: 11),
      ),
    );
    await tester.pump();
    expect(_m(text.value), '```\nfoo\n```\n|');
    await _key(tester, LogicalKeyboardKey.enter, shift: true);
    expect(_m(text.value), '```\nfoo\n```\n\n|');
    await close();
  }, variant: onMac);

  testWidgets('a draft put back with its caret on a hidden fence: off it, '
      'and typing keeps the box', (tester) async {
    final draft = Draft()
      ..restore({
        'text': '```\nx\n```\nok',
        'cursor': [8, 8],
      });
    expect(_m(draft.text.value), '```\nx\n``|`\nok'); // not drawn yet
    draft.text.drawsBoxes = true;
    expect(_m(draft.text.value), '```\nx\n```\n|ok');
    // One saved with no caret, a box at its end: a line after it.
    final ends = Draft()..restore({'text': '```\nx\n```'});
    expect(_m(ends.text.value), '```\nx\n```\n|');
  });

  testWidgets("a click on a closing row: its upper half the code's end, its "
      'lower half the line after', (tester) async {
    final (_, text, close) = await _app(tester);
    const s = 'Sow:\n```\nrake\n```\nwater';
    await _set(tester, text, 'Sow:\n```\nrake\n```\nwater|');
    final e = _editable(tester);
    final row = e.getLocalRectForCaret(
      TextPosition(offset: s.lastIndexOf('```')),
    );
    Future<void> click(double dy) async {
      await tester.tapAt(
        e.localToGlobal(Offset(row.left + 40, row.center.dy + dy)),
        kind: PointerDeviceKind.mouse,
      );
      await tester.pump(kDoubleTapTimeout + const Duration(milliseconds: 50));
    }

    await click(-row.height / 4);
    expect(_m(text.value), 'Sow:\n```\nrake|\n```\nwater');
    await click(row.height / 4);
    expect(_m(text.value), 'Sow:\n```\nrake\n```\n|water');
    await close();
  }, variant: onMac);

  testWidgets('a double click on a fence row selects nothing hidden, so '
      'a key typed then keeps the box', (tester) async {
    final (_, text, close) = await _app(tester);
    const s = 'Sow:\n```\nrake --beds 3\nhoe\n```\nwater';
    final e = _editable(tester);
    for (final (row, dy, typed) in [
      (
        s.lastIndexOf('```'),
        -0.4,
        'Sow:\n```\nrake --beds 3\nhoeZ|\n```\nwater',
      ),
      (
        s.lastIndexOf('```'),
        0.25,
        'Sow:\n```\nrake --beds 3\nhoe\n```\nZ|water',
      ),
      (s.indexOf('```'), -0.25, 'Sow:Z|\n```\nrake --beds 3\nhoe\n```\nwater'),
      (s.indexOf('```'), 0.25, 'Sow:\n```Z|\nrake --beds 3\nhoe\n```\nwater'),
    ]) {
      await _set(tester, text, '$s|');
      final r = e.getLocalRectForCaret(TextPosition(offset: row));
      final at = e.localToGlobal(
        Offset(r.left + 20, r.center.dy + dy * r.height),
      );
      for (var i = 0; i < 2; i++) {
        await tester.tapAt(at, kind: PointerDeviceKind.mouse);
        await tester.pump(const Duration(milliseconds: 50));
      }
      await tester.pump(kDoubleTapTimeout + const Duration(milliseconds: 50));
      expect(text.selection.isCollapsed, isTrue, reason: _m(text.value));
      tester.testTextInput.updateEditingValue(
        text.value.copyWith(
          text: text.text.replaceRange(
            text.selection.start,
            text.selection.start,
            'Z',
          ),
          selection: TextSelection.collapsed(offset: text.selection.start + 1),
        ),
      );
      await tester.pump();
      expect(_m(text.value), typed);
      expect(text.boxes, hasLength(1));
    }
    await close();
  }, variant: onMac);

  testWidgets('an input method composes in the label untouched', (
    tester,
  ) async {
    final (_, text, close) = await _app(tester);
    await _set(tester, text, '```|\nx\n```');
    tester.testTextInput.updateEditingValue(
      const TextEditingValue(
        text: '```る\nx\n```',
        selection: TextSelection.collapsed(offset: 4),
        composing: TextRange(start: 3, end: 4),
      ),
    );
    await tester.pump();
    expect(text.value.composing, const TextRange(start: 3, end: 4));
    expect(
      _m(text.value.copyWith(composing: TextRange.empty)),
      '```る|\nx\n```',
    );
    await close();
  }, variant: onMac);
}
