import 'package:flutter/rendering.dart' show RenderEditable;
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/composer/code_box_panels.dart';
import 'package:nushi/composer/composer.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/settings/settings.dart' show showDetails;
import 'package:nushi/spelling/spell_check.dart';

import 'fake_daemon.dart';
import 'harness.dart';

// The code boxes' panels behind the prompt box's text (ADR 0169).

Finder get _field => find.descendant(
  of: find.byType(Composer),
  matching: find.byType(TextField),
);

Future<(ComposerText, Future<void> Function())> _app(
  WidgetTester tester,
) async {
  showDetails.value = false;
  final fake = FakeDaemon([chat('c', 'claude', 'Garden')]);
  final d = await openApp(tester, fake, size: const Size(1200, 800));
  await tester.tap(_field);
  await tester.pump();
  final text = tester.widget<TextField>(_field).controller! as ComposerText;
  return (text, () => closeView(tester, d));
}

RenderCodePanels _panels(WidgetTester tester) =>
    tester.allRenderObjects.whereType<RenderCodePanels>().toSet().single;

RenderEditable _editable(WidgetTester tester) =>
    tester.state<EditableTextState>(find.byType(EditableText)).renderEditable;

/// The caret's rect at [offset] in the panels' coordinates.
Rect _caret(WidgetTester tester, int offset) {
  final e = _editable(tester);
  final r = e.getLocalRectForCaret(TextPosition(offset: offset));
  final p = _panels(tester);
  return Rect.fromPoints(
    p.globalToLocal(e.localToGlobal(r.topLeft)),
    p.globalToLocal(e.localToGlobal(r.bottomRight)),
  );
}

double _row(WidgetTester tester) => _editable(tester).preferredLineHeight;

Future<void> _show(WidgetTester tester, ComposerText text, String s) async {
  text.value = TextEditingValue(
    text: s,
    selection: TextSelection.collapsed(offset: s.length),
  );
  await tester.pump();
}

void main() {
  setUpAll(loadFonts);

  testWidgets('a labelled panel takes in its label row and ends at the '
      "closing row's middle", (tester) async {
    final (text, close) = await _app(tester);
    const s = 'Water:\n```sh\nwater --beds 3\n```\nthen weed.';
    await _show(tester, text, s);
    final rects = _panels(tester).debugPanels;
    expect(rects, hasLength(1));
    final opener = _caret(tester, s.indexOf('```'));
    final closer = _caret(tester, s.lastIndexOf('```'));
    final before = _caret(tester, 0);
    final after = _caret(tester, s.indexOf('then'));
    expect(
      rects.single.top,
      closeTo(opener.center.dy - _row(tester) / 2 + 2, 1),
    );
    expect(rects.single.top, greaterThan(before.bottom));
    expect(rects.single.bottom, closeTo(closer.center.dy, 0.01));
    expect(rects.single.bottom, lessThan(after.top));
    // Wider than the text: into the card's padding.
    expect(rects.single.left, 0);
    expect(rects.single.width, greaterThan(_editable(tester).size.width));
    await close();
  }, variant: onMac);

  testWidgets("a bare box's panel holds only its code: from the opening "
      "row's middle, or its top while a language is typed there", (
    tester,
  ) async {
    final (text, close) = await _app(tester);
    const s = 'Sow:\n```\nseeds\n```\nwater';
    await _show(tester, text, s);
    final opener = _caret(tester, 5);
    expect(
      _panels(tester).debugPanels.single.top,
      closeTo(opener.center.dy, 0.01),
    );
    text.value = const TextEditingValue(
      text: s,
      selection: TextSelection.collapsed(offset: 8), // the opener's end
    );
    await tester.pump();
    expect(
      _panels(tester).debugPanels.single.top,
      closeTo(opener.center.dy - _row(tester) / 2 - 1, 1),
    );
    await close();
  }, variant: onMac);

  testWidgets("a bare opener's place for a language goes with the focus", (
    tester,
  ) async {
    final (text, close) = await _app(tester);
    const s = 'Sow:\n```\nseeds\n```\nwater';
    await _show(tester, text, s);
    text.value = const TextEditingValue(
      text: s,
      selection: TextSelection.collapsed(offset: 8), // the opener's end
    );
    await tester.pump();
    final opener = _caret(tester, 5);
    final focus = tester.widget<TextField>(_field).focusNode!..unfocus();
    await tester.pump();
    expect(text.selection, const TextSelection.collapsed(offset: 8));
    expect(
      _panels(tester).debugPanels.single.top,
      closeTo(opener.center.dy, 0.01),
    );
    focus.requestFocus();
    await tester.pump();
    expect(
      _panels(tester).debugPanels.single.top,
      closeTo(opener.center.dy - _row(tester) / 2 - 1, 1),
    );
    await close();
  }, variant: onMac);

  testWidgets('a box that starts the text keeps its top edge', (tester) async {
    final (text, close) = await _app(tester);
    for (final s in ['```\nseeds\n```', '```py\nseeds\n```']) {
      await _show(tester, text, s);
      final p = _panels(tester);
      final panel = p.debugPanels.single;
      expect(panel.top, greaterThanOrEqualTo(p.debugClip.top), reason: s);
      expect(panel.top, lessThan(_caret(tester, 0).bottom), reason: s);
    }
    await close();
  }, variant: onMac);

  testWidgets('two boxes in a row: a row apart, half a row and a seam with a '
      'label', (tester) async {
    final (text, close) = await _app(tester);
    final row = _row(tester);
    await _show(tester, text, '```\nrake\n```\n```\nhoe\n```');
    var rects = _panels(tester).debugPanels;
    expect(rects, hasLength(2));
    expect(rects[1].top - rects[0].bottom, closeTo(row, 0.01));
    await _show(tester, text, '```\nrake\n```\n```py\nhoe\n```');
    rects = _panels(tester).debugPanels;
    expect(rects[1].top - rects[0].bottom, closeTo(row / 2 + 2, 1));
    await close();
  }, variant: onMac);

  testWidgets('none for a quoted, unclosed or command text', (tester) async {
    final (text, close) = await _app(tester);
    for (final s in [
      '> ```\n> seeds\n> ```',
      '```\nseeds',
      '- ```\n  seeds\n  ```',
      '!cat <<EOF\n```\nseeds\n```',
      'plain words',
    ]) {
      await _show(tester, text, s);
      expect(_panels(tester).debugPanels, isEmpty, reason: s);
    }
    await close();
  }, variant: onMac);

  testWidgets('the panel follows the field as it scrolls', (tester) async {
    final (text, close) = await _app(tester);
    final rows = List.generate(20, (i) => 'row $i').join('\n');
    await _show(tester, text, '```\n$rows\n```');
    await tester.pump();
    final scrolled = _panels(tester).debugPanels.single;
    final field = _caret(tester, 0); // the first row, scrolled out of sight
    expect(scrolled.top, lessThan(field.bottom));
    final top = _editable(tester).localToGlobal(Offset.zero);
    final panelsTop = _panels(tester).localToGlobal(Offset.zero);
    expect(panelsTop.dy + scrolled.top, lessThan(top.dy));
    await close();
  }, variant: onMac);

  testWidgets('no line or caret moves for the panels', (tester) async {
    final (text, close) = await _app(tester);
    const s = '```py\nprune(roses)\n```\nnext';
    await _show(tester, text, s);
    final drawn = [
      for (final at in [6, 12, s.length]) _caret(tester, at),
    ];
    final height = _editable(tester).size.height;
    text
      ..drawsBoxes = false
      ..notifyListeners();
    await tester.pump();
    expect(_panels(tester).debugPanels, isEmpty);
    expect([
      for (final at in [6, 12, s.length]) _caret(tester, at),
    ], drawn);
    expect(_editable(tester).size.height, height);
    await close();
  }, variant: onMac);
}
