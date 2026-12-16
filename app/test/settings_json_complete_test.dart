// settings.json's completion (ADR 0166), as VS Code's settings.json has
// it (autocomplete-facts §1 to §7): when the list opens and closes, its
// keys, what a pick inserts and its one undo step, and where it isn't.
// Keys are real key events through the test binding; text comes in as an
// input method sends it.
import 'package:flutter/gestures.dart' show PointerScrollEvent;
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/controls.dart' show Tap;
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/settings/settings.dart' show vimKeys;
import 'package:sumi/sumi.dart' show CodeRange, CodeText;

import 'fake_daemon.dart';
import 'harness.dart';
import 'ime_helpers.dart';
import 'settings_harness.dart' show settingsFake;
import 'settings_json_harness.dart';
import 'shown_source.dart' show flushWork;

// The list floats in the window's overlay, over the Settings modal's own;
// the finder's onstage walk doesn't follow an overlay child there once
// the list has shown and gone, so it looks at every element.
final Finder _list = find.byKey(
  const ValueKey('settings-json-completions'),
  skipOffstage: false,
);
final Finder _about = find.byKey(
  const ValueKey('settings-json-completion-about'),
  skipOffstage: false,
);

/// The rows the list shows, as their names read.
List<String> _rows(WidgetTester tester) => [
  for (final t in tester.widgetList<Text>(
    find.descendant(
      of: _list,
      matching: find.byType(Text, skipOffstage: false),
    ),
  ))
    if (t.textSpan case final TextSpan s? when s.children != null)
      s.toPlainText(),
];

/// The picked row's name.
String _picked(WidgetTester tester) {
  final tap = tester.widgetList<Tap>(
    find.descendant(of: _list, matching: find.byType(Tap, skipOffstage: false)),
  );
  final row = tap.firstWhere((t) => t.selected);
  final text = tester.widget<Text>(
    find.descendant(of: find.byWidget(row), matching: find.byType(Text)).first,
  );
  return text.textSpan!.toPlainText();
}

/// Where the first row's name starts, against the caret now.
(double, double) _namesAndCaret(WidgetTester tester, Daemon d) {
  final names = find.descendant(
    of: _list,
    matching: find.byWidgetPredicate(
      (w) => w is RichText && w.text.toPlainText().isNotEmpty,
      skipOffstage: false,
    ),
  );
  final caret = d.settingsFile.json.controller!.globalRectOfCaret()!;
  return (tester.getRect(names.first).left, caret.left);
}

/// A file of one setting, the caret on a new line after it.
FakeDaemon _fake() =>
    settingsFake()
      ..settingsText = '// mine\n{\n  "terminal.fontSize": 13,\n  \n}\n';

/// The JSON view open on [fake], the caret at [column] of [line].
Future<Daemon> _open(
  WidgetTester tester, {
  FakeDaemon? fake,
  int line = 3,
  int column = 2,
  Size size = const Size(1700, 1000),
}) async {
  final d = await jsonApp(tester, fake ?? _fake(), size: size);
  await openJson(tester);
  await typeInJson(tester, d, line, '', column: column);
  return d;
}

/// Types [text] a character at a time, as keys do.
Future<void> _type(WidgetTester tester, String text) async {
  for (final ch in text.characters) {
    await typeDeltas(tester, ch);
  }
  await tester.pump();
  await tester.pump();
}

Future<void> _key(
  WidgetTester tester,
  LogicalKeyboardKey key, {
  bool ctrl = false,
}) async {
  await press(tester, key, ctrl: ctrl, settle: false);
  await tester.pump();
  await tester.pump();
}

void main() {
  setUpAll(loadFonts);

  testWidgets('a quote opens the names not in the file; typing filters; '
      'Enter puts the setting in with its default selected, one undo '
      'step', (tester) async {
    final d = await _open(tester);
    await _type(tester, '"');
    expect(_list, findsOne);
    final names = _rows(tester);
    expect(names, isNot(contains('terminal.fontSize')), reason: 'set');
    expect(names.first, 'appearance.chatFullWidth', reason: 'by name');
    expect(_picked(tester), names.first);
    expect(tester.widget<Text>(_about).data, isNotEmpty);

    await _type(tester, 'slaft');
    expect(_rows(tester).first, 'chats.sleepAfterMinutes');
    await _key(tester, LogicalKeyboardKey.enter);
    expect(_list, findsNothing);
    expect(jsonText(d), contains('  "chats.sleepAfterMinutes": 30\n}'));
    final c = d.settingsFile.json.controller!;
    expect(c.selectedText, '30', reason: 'the default, to type over');

    await _type(tester, '45');
    expect(jsonText(d), contains('"chats.sleepAfterMinutes": 45\n'));
    c.undo();
    await tester.pump();
    c.undo();
    await tester.pump();
    expect(jsonText(d), contains('\n  "slaft\n}'), reason: 'one step back');
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a pick in a quote typed before a brace or a comment keeps '
      'them', (tester) async {
    final fake = settingsFake()..settingsText = '{}\n';
    final d = await _open(tester, fake: fake, line: 0, column: 1);
    await _type(tester, '"vim.e');
    await _key(tester, LogicalKeyboardKey.enter);
    expect(jsonText(d), '{"vim.enable": false}\n');
    await closeView(tester, d);

    final value = settingsFake()
      ..settingsText = '{"chats.copySelectionAs": }\n';
    final e = await _open(tester, fake: value, line: 0, column: 26);
    await _type(tester, '"');
    await _key(tester, LogicalKeyboardKey.enter);
    expect(jsonText(e), '{"chats.copySelectionAs": "markdown"}\n');
    await closeView(tester, e);

    final comment = settingsFake()..settingsText = '{\n  // later\n}\n';
    final f = await _open(tester, fake: comment, line: 1);
    await _type(tester, '"slaft');
    await _key(tester, LogicalKeyboardKey.enter);
    expect(
      jsonText(f),
      '{\n  "chats.sleepAfterMinutes": 30// later\n}\n',
      reason: 'the comment stays',
    );
    await closeView(tester, f);
  }, variant: onMac);

  testWidgets('held Enter after a pick adds nothing; a later Enter '
      'repeats as the editor has it', (tester) async {
    final d = await _open(tester);
    await _type(tester, '"vim.e');
    // The Enter that picks, held: its repeats would type new lines.
    expect(await tester.sendKeyDownEvent(LogicalKeyboardKey.enter), isTrue);
    expect(await tester.sendKeyRepeatEvent(LogicalKeyboardKey.enter), isTrue);
    await tester.sendKeyUpEvent(LogicalKeyboardKey.enter);
    await tester.pump();
    expect(jsonText(d), contains('  "vim.enable": false\n}'));
    final c = d.settingsFile.json.controller!;
    final line = c.document.lineAt(c.selection.primary.head);
    c.goTo(line, column: c.document.lineLength(line));
    await tester.pump();
    await _type(tester, ',');
    // A fresh Enter with the list shut: down and repeats go on to the
    // input method (unhandled), which types the lines.
    expect(_list, findsNothing);
    expect(await tester.sendKeyDownEvent(LogicalKeyboardKey.enter), isFalse);
    expect(await tester.sendKeyRepeatEvent(LogicalKeyboardKey.enter), isFalse);
    expect(await tester.sendKeyRepeatEvent(LogicalKeyboardKey.enter), isFalse);
    await tester.sendKeyUpEvent(LogicalKeyboardKey.enter);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('the names start at the caret: as a quote opens it, after '
      "an enum's pick and after a colon", (tester) async {
    final fake = settingsFake()..settingsText = '{\n  \n  "vim.enable"\n}\n';
    final d = await _open(tester, fake: fake, line: 1);
    await _type(tester, '"');
    var (names, caret) = _namesAndCaret(tester, d);
    expect(names, closeTo(caret, 2), reason: 'at the quote');
    await _type(tester, 'cpas');
    await _key(tester, LogicalKeyboardKey.enter);
    expect(_rows(tester), ['"markdown"', '"shown"']);
    (names, caret) = _namesAndCaret(tester, d);
    expect(names, closeTo(caret, 2), reason: 'after the pick, not before');
    await _key(tester, LogicalKeyboardKey.escape);

    d.settingsFile.json.controller!.goTo(2, column: 14);
    await tester.pump();
    await _type(tester, ':');
    expect(_rows(tester), ['false', 'true']);
    (names, caret) = _namesAndCaret(tester, d);
    expect(names, closeTo(caret, 2), reason: 'after the colon');
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('opened by hand with the caret out of view, it shows at '
      'the caret once the caret is revealed', (tester) async {
    final lines = [for (var i = 0; i < 80; i++) '  // line $i'].join('\n');
    final fake = settingsFake()..settingsText = '{\n$lines\n  \n}\n';
    final d = await _open(
      tester,
      fake: fake,
      line: 81,
      size: const Size(1700, 600),
    );
    final c = d.settingsFile.json.controller!;
    final at = c.selection.primary.head;
    c.reveal(const CodeRange.collapsed(0), at: 0);
    await tester.pump();
    await tester.pump();
    expect(c.globalRectOfCaret(), isNull, reason: 'out of view');
    await _key(tester, LogicalKeyboardKey.space, ctrl: true);
    expect(_list, findsNothing, reason: 'open, waiting for the caret');
    c.reveal(CodeRange.collapsed(at));
    await tester.pump();
    await tester.pump();
    await tester.pump();
    expect(_list, findsOne);
    final (names, caret) = _namesAndCaret(tester, d);
    expect(names, closeTo(caret, 2));
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Tab picks too; an enum opens its values; ↑ ↓ go round; the '
      "comma when a key follows; Tab leaves the default's place", (
    tester,
  ) async {
    final fake = settingsFake()
      ..settingsText = '{\n  \n  \n  "terminal.fontSize": 13\n}\n';
    final d = await _open(tester, fake: fake, line: 1);
    await _type(tester, '"cpas');
    expect(_rows(tester).first, 'chats.copySelectionAs');
    await _key(tester, LogicalKeyboardKey.tab);
    expect(jsonText(d), contains('  "chats.copySelectionAs": ,\n'));
    expect(_rows(tester), ['"markdown"', '"shown"']);
    expect(
      find.descendant(of: _list, matching: find.text('Default value')),
      findsOne,
    );
    await _key(tester, LogicalKeyboardKey.arrowDown);
    expect(_picked(tester), '"shown"');
    await _key(tester, LogicalKeyboardKey.arrowDown);
    expect(_picked(tester), '"markdown"', reason: 'round to the top');
    await _key(tester, LogicalKeyboardKey.arrowUp);
    expect(_picked(tester), '"shown"');
    await _key(tester, LogicalKeyboardKey.enter);
    expect(jsonText(d), contains('  "chats.copySelectionAs": "shown",\n'));
    expect(_list, findsNothing);

    // A number's default selected, then Tab to the end of the line.
    d.settingsFile.json.controller!.goTo(2, column: 2);
    await tester.pump();
    final c = d.settingsFile.json.controller!;
    await _type(tester, '"slaft');
    await _key(tester, LogicalKeyboardKey.tab);
    expect(c.selectedText, '30');
    await _key(tester, LogicalKeyboardKey.tab);
    final line = c.document.lineAt(c.selection.primary.head);
    expect(c.document.lineText(line), '  "chats.sleepAfterMinutes": 30,');
    expect(c.selection.primary.isEmpty, isTrue);
    expect(
      c.selection.primary.head,
      c.document.lineEnd(line),
      reason: 'after what was put in',
    );
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Esc closes the list only, a second one asks to leave; '
      'PageDown goes a page', (tester) async {
    final d = await _open(tester);
    await _type(tester, '"');
    await _key(tester, LogicalKeyboardKey.pageDown);
    expect(_picked(tester), _rows(tester)[11]);
    await _key(tester, LogicalKeyboardKey.pageUp);
    expect(_picked(tester), _rows(tester)[0]);
    await _key(tester, LogicalKeyboardKey.escape);
    expect(_list, findsNothing);
    expect(find.text('Save your changes to settings.json?'), findsNothing);
    expect(d.settingsOpen?.json, isTrue);
    await _key(tester, LogicalKeyboardKey.escape);
    await tester.pumpAndSettle();
    expect(
      find.text('Save your changes to settings.json?'),
      findsOne,
      reason: 'what Esc did before: Settings shuts, asking first',
    );
    await press(tester, LogicalKeyboardKey.escape);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a fold elsewhere leaves the list and its pick', (tester) async {
    final fake = settingsFake()
      ..settingsText = '{\n  "a": {\n    "b": 1\n  },\n  \n}\n';
    final d = await _open(tester, fake: fake, line: 4);
    await flushWork(tester);
    await _type(tester, '"');
    await _key(tester, LogicalKeyboardKey.pageDown);
    final picked = _rows(tester)[11];
    expect(_picked(tester), picked);
    final c = d.settingsFile.json.controller!;
    final folds = c.updates.value;
    expect(c.fold(1), isTrue);
    await tester.pump();
    expect(c.updates.value, isNot(same(folds)), reason: 'an update came');
    expect(c.updates.value!.foldsChanged, isTrue);
    expect(c.updates.value!.docChanged, isFalse);
    expect(_list, findsOne);
    expect(_picked(tester), picked, reason: 'a fold-only update moves nothing');
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a letter at a value opens its values; ⌃Space opens it by '
      'hand; nothing for a key Nushi does not know', (tester) async {
    final fake = settingsFake()
      ..settingsText = '{\n  "vim.enable": ,\n  "made.up": \n}\n';
    final d = await _open(tester, fake: fake, line: 1, column: 16);
    await _type(tester, 't');
    expect(_rows(tester), ['true']);
    await _key(tester, LogicalKeyboardKey.escape);
    expect(_list, findsNothing);
    await _key(tester, LogicalKeyboardKey.space, ctrl: true);
    expect(_rows(tester), ['true'], reason: 'by hand at the same place');
    await _key(tester, LogicalKeyboardKey.escape);

    d.settingsFile.json.controller!.goTo(2, column: 13);
    await tester.pump();
    await _type(tester, '"x');
    expect(_list, findsNothing, reason: 'nothing to offer, nothing shows');
    await _key(tester, LogicalKeyboardKey.space, ctrl: true);
    expect(
      find.descendant(of: _list, matching: find.text('No suggestions')),
      findsOne,
    );
    await _key(tester, LogicalKeyboardKey.escape);
    expect(_list, findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('never in a comment, nor in Default settings', (tester) async {
    final d = await _open(tester, line: 0, column: 7);
    await _type(tester, ' "te');
    expect(_list, findsNothing);
    await _key(tester, LogicalKeyboardKey.space, ctrl: true);
    expect(_list, findsNothing);

    await tester.tap(find.text('Default settings'));
    await tester.pumpAndSettle();
    final editor = find.descendant(
      of: find.byKey(const ValueKey('settings-json-defaults')),
      matching: find.byType(CodeText),
    );
    await tester.tap(editor);
    await tester.pump();
    await _key(tester, LogicalKeyboardKey.space, ctrl: true);
    expect(_list, findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('it closes as the caret leaves its word, on a click, a '
      'scroll and the focus going', (tester) async {
    final d = await _open(tester);
    final c = d.settingsFile.json.controller!;
    await _type(tester, '"no');
    expect(_list, findsOne);
    await _key(tester, LogicalKeyboardKey.backspace);
    await _type(tester, '');
    c.goTo(3, column: 2);
    await tester.pump();
    await tester.pump();
    expect(_list, findsNothing, reason: 'the caret went before the quote');

    c.goTo(3, column: 5);
    await tester.pump();
    await _key(tester, LogicalKeyboardKey.space, ctrl: true);
    expect(_list, findsOne);
    // Blank room in the bar over the text, right of its tabs.
    await tester.tapAt(
      tester
          .getRect(find.byKey(const ValueKey('settings-json-tabs')))
          .centerRight
          .translate(60, 0),
    );
    await tester.pump();
    expect(_list, findsNothing, reason: 'a click elsewhere');

    await typeInJson(tester, d, 3, '', column: 5);
    await _key(tester, LogicalKeyboardKey.space, ctrl: true);
    expect(_list, findsOne);
    // Over the text a line up, clear of the list under the caret's line.
    final over = c.globalRectOfCaret()!.topLeft - const Offset(0, 20);
    final mouse = await addMouse(tester);
    await mouse.moveTo(over);
    await tester.sendEventToBinding(
      PointerScrollEvent(position: over, scrollDelta: const Offset(0, 40)),
    );
    await tester.pump();
    expect(_list, findsNothing, reason: 'a scroll');

    await _key(tester, LogicalKeyboardKey.space, ctrl: true);
    expect(_list, findsOne);
    FocusManager.instance.primaryFocus?.unfocus();
    await tester.pump();
    await tester.pump();
    expect(_list, findsNothing, reason: 'the focus went');
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a click on a row picks it, after the list shut and came '
      'back too', (tester) async {
    final d = await _open(tester);
    await _type(tester, '"vim.e');
    await _key(tester, LogicalKeyboardKey.escape);
    expect(_list, findsNothing);
    await _key(tester, LogicalKeyboardKey.space, ctrl: true);
    expect(_rows(tester), ['vim.enable']);
    await tester.tap(
      find.descendant(
        of: _list,
        matching: find.byType(Tap, skipOffstage: false),
      ),
    );
    await tester.pump();
    expect(jsonText(d), contains('  "vim.enable": false\n'));
    expect(_list, findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('with Vim mode on, the list works as it does', (tester) async {
    vimKeys.value = true;
    final fake = settingsFake()..settingsText = '{\n  "vim.enable": true\n}\n';
    fake.settingsValues['vim.enable'] = 'true';
    final d = await _open(tester, fake: fake, line: 0, column: 1);
    await _type(tester, '"slaft');
    expect(_rows(tester).first, 'chats.sleepAfterMinutes');
    await _key(tester, LogicalKeyboardKey.escape);
    expect(_list, findsNothing);
    expect(d.settingsOpen?.json, isTrue);
    await _key(tester, LogicalKeyboardKey.space, ctrl: true);
    await _key(tester, LogicalKeyboardKey.enter);
    expect(jsonText(d), contains('{"chats.sleepAfterMinutes": 30,\n'));
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('near the window bottom it opens over the line and stays '
      'there as it narrows; at the right edge it stays in the window', (
    tester,
  ) async {
    final lines = [for (var i = 0; i < 40; i++) '  // line $i'].join('\n');
    final fake = settingsFake()
      ..settingsText =
          '{\n$lines\n  ${' ' * 70}\n  "terminal.fontSize": 13\n}\n';
    final d = await _open(
      tester,
      fake: fake,
      line: 41,
      column: 72,
      size: const Size(720, 900),
    );
    await flushWork(tester);
    await _type(tester, '"');
    final box = tester.getRect(_list);
    final caret = d.settingsFile.json.controller!.globalRectOfCaret()!;
    expect(box.bottom, lessThanOrEqualTo(caret.top), reason: 'over it');
    expect(box.right, lessThanOrEqualTo(720 - 8));
    expect(box.left, greaterThanOrEqualTo(8));
    expect(box.top, greaterThanOrEqualTo(8));
    expectTextInside(tester, 720);
    // Filtered down to rows that would fit under the line: it stays over
    // it, its bottom edge put.
    await _type(tester, 'turnF');
    expect(_rows(tester).length, lessThan(4));
    final small = tester.getRect(_list);
    final now = d.settingsFile.json.controller!.globalRectOfCaret()!;
    expect(small.bottom, closeTo(now.top - 2, 0.5), reason: 'kept over it');
    await closeView(tester, d);
  }, variant: onMac);
}
