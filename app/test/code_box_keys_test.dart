import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/composer/code_box_keys.dart';
import 'package:nushi/composer/completions.dart';
import 'package:nushi/composer/composer.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/spelling/spell_check.dart';
import 'package:nushi/text/clock.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/transcript/vim/transcript_vim.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'transcript_vim_app.dart';

// The prompt box's code box keys (ADR 0169). `|` marks the caret.

TextEditingValue _v(String marked) {
  final caret = marked.indexOf('|');
  return TextEditingValue(
    text: marked.replaceFirst('|', ''),
    selection: TextSelection.collapsed(offset: caret),
  );
}

String _m(TextEditingValue v) {
  expect(v.selection.isCollapsed, isTrue, reason: v.text);
  return v.text.replaceRange(v.selection.start, v.selection.start, '|');
}

Finder get _field => find.descendant(
  of: find.byType(Composer),
  matching: find.byType(TextField),
);

/// The app on a chat of its own, its box focused: the fake, the chat,
/// the box's text, and what closes the app.
Future<(FakeDaemon, ChatState, ComposerText, Future<void> Function())> _app(
  WidgetTester tester, {
  Size size = const Size(1200, 700),
}) async {
  showDetails.value = false;
  final fake = FakeDaemon([chat('c', 'claude', 'Bakery')]);
  final d = await openApp(tester, fake, size: size);
  await tester.tap(_field);
  await tester.pump();
  final text = tester.widget<TextField>(_field).controller! as ComposerText;
  return (fake, d.chats['c']!, text, () => closeView(tester, d));
}

/// A box for a chat whose turn runs.
Future<(FakeDaemon, Daemon, ComposerText)> _busy(WidgetTester tester) async {
  final fake = FakeDaemon([]);
  final d = await fake.connect(tester);
  final chat = ChatState('c', '/Users/me/bakery')
    ..agent = 'claude'
    ..loaded = true
    ..busy = true
    ..started = clock();
  d.chats['c'] = chat;
  await tester.pumpWidget(
    themed(
      Align(
        alignment: Alignment.bottomCenter,
        child: Container(
          width: 640,
          color: Tokens.dark.base,
          padding: const EdgeInsets.all(12),
          child: Composer(chat: chat, daemon: d),
        ),
      ),
    ),
  );
  await tester.tap(find.byType(TextField));
  await tester.pump();
  final text = tester.widget<TextField>(find.byType(TextField)).controller!;
  return (fake, d, text as ComposerText);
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

  testWidgets('⇧⏎ after a fence makes a box; ⏎ there sends as before', (
    tester,
  ) async {
    final (fake, _, text, close) = await _app(tester);
    text.value = _v('```py|');
    await tester.pump();
    await _key(tester, LogicalKeyboardKey.enter, shift: true);
    expect(_m(text.value), '```py\n|\n```');
    expect(text.boxes, hasLength(1));
    text.value = _v('```|');
    await tester.pump();
    await _key(tester, LogicalKeyboardKey.enter);
    expect(_sent(fake), ['```']);
    await close();
  }, variant: onMac);

  for (final lines in [false, true]) {
    testWidgets('in a box Enter keeps its keys: the line key adds a line, '
        'the send key sends the whole block (Enter starts a new line '
        '${lines ? 'on' : 'off'})', (tester) async {
      enterStartsLine.value = lines;
      final (fake, _, text, close) = await _app(tester);
      text.value = _v('```py\n    x = 1|\n```');
      await tester.pump();
      await _key(tester, LogicalKeyboardKey.enter, shift: !lines);
      expect(_m(text.value), '```py\n    x = 1\n    |\n```');
      await _key(tester, LogicalKeyboardKey.enter, shift: true);
      expect(_m(text.value), '```py\n    x = 1\n    \n    |\n```');
      expect(_sent(fake), isEmpty);
      text.value = _v('```py\nx = 1|\n```');
      await tester.pump();
      await _key(tester, LogicalKeyboardKey.enter, cmd: lines);
      expect(_sent(fake), ['```py\nx = 1\n```']);
      expect(text.text, isEmpty);
      // ⌘⏎ sends with the setting off too, as it does outside a box.
      if (!lines) {
        text.value = _v('```\n|rise\n```');
        await tester.pump();
        await _key(tester, LogicalKeyboardKey.enter, cmd: true);
        expect(_sent(fake).last, '```\nrise\n```');
      }
      await close();
    }, variant: onMac);
  }

  testWidgets('⏎ after the closing fence sends', (tester) async {
    final (fake, _, text, close) = await _app(tester);
    text.value = _v('Check:\n```\nx = 1\n```|');
    await tester.pump();
    await _key(tester, LogicalKeyboardKey.enter);
    expect(_sent(fake), ['Check:\n```\nx = 1\n```']);
    await close();
  }, variant: onMac);

  testWidgets('↓ leaves below, ↑ above, adding the line at either end', (
    tester,
  ) async {
    final (_, _, text, close) = await _app(tester);
    text.value = _v('```\nflour|\n```');
    await tester.pump();
    await _key(tester, LogicalKeyboardKey.arrowDown);
    expect(_m(text.value), '```\nflour\n```\n|');
    await _key(tester, LogicalKeyboardKey.arrowDown); // held: a plain move
    expect(_m(text.value), '```\nflour\n```\n|');
    text.value = _v('```\n|flour\n```\n');
    await tester.pump();
    await _key(tester, LogicalKeyboardKey.arrowUp);
    expect(_m(text.value), '|\n```\nflour\n```\n');
    text.value = _v('Knead:\n```\nfl|our\n```\nThen rest.');
    await tester.pump();
    await _key(tester, LogicalKeyboardKey.arrowDown);
    expect(_m(text.value), 'Knead:\n```\nflour\n```\n|Then rest.');
    text.value = _v('Knead:\n```\nfl|our\n```\nThen rest.');
    await tester.pump();
    await _key(tester, LogicalKeyboardKey.arrowUp);
    expect(_m(text.value), 'Knead:|\n```\nflour\n```\nThen rest.');
    await close();
  }, variant: onMac);

  testWidgets('↓ on the first row of a wrapped last line stays in it', (
    tester,
  ) async {
    final (_, _, text, close) = await _app(tester, size: const Size(720, 700));
    final long = List.filled(40, 'sugar').join(' ');
    text.value = _v('```\n|$long\n```');
    await tester.pump();
    await _key(tester, LogicalKeyboardKey.arrowDown);
    final at = text.selection.baseOffset;
    expect(at, inInclusiveRange(5, 4 + long.length)); // still in the line
    text.value = _v('```\n$long|\n```');
    await tester.pump();
    await _key(tester, LogicalKeyboardKey.arrowDown);
    expect(_m(text.value), '```\n$long\n```\n|');
    await close();
  }, variant: onMac);

  testWidgets('⌫ takes an empty box away; held, it stops at an empty box', (
    tester,
  ) async {
    final (_, _, text, close) = await _app(tester);
    text.value = _v('Recipe:\n```\n|\n```\nBake.');
    await tester.pump();
    await _key(tester, LogicalKeyboardKey.backspace);
    expect(_m(text.value), 'Recipe:\n|\nBake.');
    text.value = _v('```py\nx|\n```');
    await tester.pump();
    await tester.sendKeyDownEvent(LogicalKeyboardKey.backspace);
    for (var i = 0; i < 4; i++) {
      await tester.sendKeyRepeatEvent(LogicalKeyboardKey.backspace);
    }
    await tester.sendKeyUpEvent(LogicalKeyboardKey.backspace);
    await tester.pump();
    expect(_m(text.value), '```py\n|\n```');
    await close();
  }, variant: onMac);

  testWidgets("a held ⌫ or ⌦ stops at a box's edge for the whole hold", (
    tester,
  ) async {
    // Called directly: the harness never passes a repeat the box ignores
    // on to the field, so through it a repeat that went on would pass too.
    final (_, _, text, close) = await _app(tester);
    KeyEventResult? key(KeyEvent e) => codeBoxKey(
      e,
      text,
      field: () {
        final f = find.descendant(
          of: _field,
          matching: find.byType(EditableText),
        );
        return f.evaluate().isEmpty ? null : tester.state(f);
      },
    );
    (PhysicalKeyboardKey, LogicalKeyboardKey) of(LogicalKeyboardKey k) => (
      k == LogicalKeyboardKey.backspace
          ? PhysicalKeyboardKey.backspace
          : PhysicalKeyboardKey.delete,
      k,
    );
    KeyEvent down(LogicalKeyboardKey k) => KeyDownEvent(
      physicalKey: of(k).$1,
      logicalKey: k,
      timeStamp: Duration.zero,
    );
    KeyEvent again(LogicalKeyboardKey k) => KeyRepeatEvent(
      physicalKey: of(k).$1,
      logicalKey: k,
      timeStamp: Duration.zero,
    );
    KeyEvent up(LogicalKeyboardKey k) => KeyUpEvent(
      physicalKey: of(k).$1,
      logicalKey: k,
      timeStamp: Duration.zero,
    );
    Future<void> hold(LogicalKeyboardKey k, String from, String to) async {
      text.value = _v(from);
      await tester.pump();
      expect(key(down(k)), KeyEventResult.handled, reason: from);
      expect(_m(text.value), to, reason: from);
      for (var i = 0; i < 4; i++) {
        expect(key(again(k)), KeyEventResult.handled, reason: from);
        expect(_m(text.value), to, reason: from);
      }
      expect(key(up(k)), isNull, reason: from);
    }

    const back = LogicalKeyboardKey.backspace;
    const del = LogicalKeyboardKey.delete;
    await hold(back, '```py\n|x = 1\n```', '```py|\nx = 1\n```');
    // Let go, a new press is the field's again.
    expect(key(down(back)), isNull);
    await hold(back, '```\nx = 1\n```\n|ok', '```\nx = 1|\n```\nok');
    await hold(del, 'ok|\n```\nx = 1\n```', 'ok\n```|\nx = 1\n```');
    await hold(back, 'Recipe:\n```\n|\n```', 'Recipe:\n|');
    // An empty line after a box goes, and the hold stops at the code.
    await hold(back, '```\nx = 1\n```\n|', '```\nx = 1|\n```');
    await hold(back, '```\nx = 1\n```\n|\nok', '```\nx = 1|\n```\nok');
    // A hold that began elsewhere stops when its repeats reach an edge.
    text.value = _v('```\nx = 1\n```\n|ok');
    await tester.pump();
    expect(key(again(back)), KeyEventResult.handled);
    expect(_m(text.value), '```\nx = 1\n```\n|ok');
    // Another key going down ends the hold.
    text.value = _v('```py\n|x = 1\n```');
    await tester.pump();
    expect(key(down(back)), KeyEventResult.handled);
    expect(key(down(LogicalKeyboardKey.keyA)), isNull);
    expect(key(again(back)), isNull);
    expect(key(up(back)), isNull);
    await close();
  }, variant: onMac);

  testWidgets("⌫ and ⌦ at a box's edges move the caret, never join lines "
      'nor take a hidden character, with any modifier', (tester) async {
    final (_, _, text, close) = await _app(tester);
    Future<void> check(
      String from,
      LogicalKeyboardKey key,
      String to, {
      bool alt = false,
      bool cmd = false,
    }) async {
      text.value = _v(from);
      await tester.pump();
      await press(tester, key, alt: alt, cmd: cmd, settle: false);
      expect(_m(text.value), to, reason: '$from $key alt $alt cmd $cmd');
    }

    const back = LogicalKeyboardKey.backspace;
    const del = LogicalKeyboardKey.delete;
    await check('```py\n|x = 1\n```', back, '```py|\nx = 1\n```');
    await check('```py\n|x = 1\n```', back, '```py|\nx = 1\n```', alt: true);
    await check('```py\n|x = 1\n```', back, '```py|\nx = 1\n```', cmd: true);
    await check('```|py\nx = 1\n```', back, '```|py\nx = 1\n```');
    await check('```|\nx = 1\n```', back, '```|\nx = 1\n```', alt: true);
    await check('```py|\nx = 1\n```', del, '```py\n|x = 1\n```');
    await check('```\nx = 1|\n```\nok', del, '```\nx = 1\n```\n|ok');
    await check('```\nx = 1\n```\n|ok', back, '```\nx = 1|\n```\nok');
    await check('ok|\n```\nx = 1\n```', del, 'ok\n```|\nx = 1\n```');
    // ⌥⌫ in the word takes the word, never the backticks before it.
    await check('```ruby|\nx = 1\n```', back, '```|\nx = 1\n```', alt: true);
    await close();
  }, variant: onMac);

  testWidgets('Tab indents code; ⇧Tab outdents it', (tester) async {
    final (_, _, text, close) = await _app(tester);
    text.value = _v('```\nif rising:|\n```');
    await tester.pump();
    await _key(tester, LogicalKeyboardKey.tab);
    expect(_m(text.value), '```\nif rising:    |\n```');
    text.value = _v('```\n    |bake()\n```');
    await tester.pump();
    await _key(tester, LogicalKeyboardKey.tab, shift: true);
    expect(_m(text.value), '```\n|bake()\n```');
    await close();
  }, variant: onMac);

  testWidgets('nothing while an input method composes', (tester) async {
    final (_, _, text, close) = await _app(tester);
    text.value = const TextEditingValue(
      text: '```',
      selection: TextSelection.collapsed(offset: 3),
      composing: TextRange(start: 2, end: 3),
    );
    await tester.pump();
    await _key(tester, LogicalKeyboardKey.enter, shift: true);
    expect(text.text, isNot(contains('\n```')));
    await close();
  }, variant: onMac);

  testWidgets('nothing in command mode', (tester) async {
    final (_, _, text, close) = await _app(tester);
    text.value = _v('!cat <<EOF\n```|');
    await tester.pump();
    await _key(tester, LogicalKeyboardKey.enter, shift: true);
    expect(_m(text.value), '!cat <<EOF\n```\n|');
    expect(text.boxes, isEmpty);
    await close();
  }, variant: onMac);

  testWidgets('Enter starts a new line on: ⏎ makes the box, ⌘⏎ sends', (
    tester,
  ) async {
    enterStartsLine.value = true;
    final (fake, _, text, close) = await _app(tester);
    text.value = _v('```|');
    await tester.pump();
    await _key(tester, LogicalKeyboardKey.enter);
    expect(_m(text.value), '```\n|\n```');
    await tester.enterText(_field, '```\nrise\n```');
    text.value = _v('```\nrise|\n```');
    await tester.pump();
    await _key(tester, LogicalKeyboardKey.enter, cmd: true);
    expect(_sent(fake), ['```\nrise\n```']);
    await close();
  }, variant: onMac);

  for (final lines in [false, true]) {
    testWidgets('the closing fence typed by hand steps over the closer '
        '(Enter starts a new line ${lines ? 'on' : 'off'})', (tester) async {
      enterStartsLine.value = lines;
      final (fake, _, text, close) = await _app(tester);
      text.value = _v('```|');
      await tester.pump();
      await _key(tester, LogicalKeyboardKey.enter, shift: true);
      text.value = _v('```\nx = 1|\n```');
      await tester.pump();
      await _key(tester, LogicalKeyboardKey.enter, shift: true);
      text.value = _v('```\nx = 1\n``|\n```');
      await tester.pump();
      tester.testTextInput.updateEditingValue(
        const TextEditingValue(
          text: '```\nx = 1\n```\n```',
          selection: TextSelection.collapsed(offset: 13),
        ),
      );
      await tester.pump();
      // On the line after: the closing fence's end is drawn as nothing.
      expect(_m(text.value), '```\nx = 1\n```\n|');
      await _key(tester, LogicalKeyboardKey.enter);
      if (lines) {
        expect(_m(text.value), '```\nx = 1\n```\n\n|');
        expect(_sent(fake), isEmpty);
        await _key(tester, LogicalKeyboardKey.enter, cmd: true);
        expect(_sent(fake), ['```\nx = 1\n```']);
      } else {
        expect(_sent(fake), ['```\nx = 1\n```']);
      }
      await close();
    }, variant: onMac);
  }

  testWidgets('with the Vim keys on, ↓ leaves and Esc still enters the '
      'transcript', (tester) async {
    final (d, _) = await vimApp(tester);
    vimBox(tester).requestFocus();
    await tester.pump();
    final text = tester.widget<TextField>(_field).controller! as ComposerText
      ..value = _v('```\nx|\n```');
    await tester.pump();
    await _key(tester, LogicalKeyboardKey.arrowDown);
    expect(_m(text.value), '```\nx\n```\n|');
    text.value = _v('```\nx|\n```');
    await tester.pump();
    await _key(tester, LogicalKeyboardKey.escape);
    expect(vimOf(d).mode, VimMode.normal);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('one undo takes the box away, slow or fast', (tester) async {
    final (_, _, text, close) = await _app(tester);
    text.value = _v('```|');
    await tester.pump(const Duration(seconds: 1)); // its own undo step
    await _key(tester, LogicalKeyboardKey.enter, shift: true);
    await tester.pump(const Duration(seconds: 1));
    await _key(tester, LogicalKeyboardKey.keyZ, cmd: true);
    expect(_m(text.value), '```|');
    // Typed within half a second of each other, the fence and the box are
    // one undo step (docs/chats.md says so).
    text.value = _v('Bread|');
    await tester.pump(const Duration(seconds: 1));
    text.value = _v('Bread\n```|');
    await tester.pump(const Duration(milliseconds: 100));
    await _key(tester, LogicalKeyboardKey.enter, shift: true);
    await tester.pump(const Duration(seconds: 1));
    await _key(tester, LogicalKeyboardKey.keyZ, cmd: true);
    expect(_m(text.value), 'Bread|');
    await close();
  }, variant: onMac);

  testWidgets('a held ⌘Z undoes each paste whole', (tester) async {
    final (_, _, text, close) = await _app(tester);
    text.value = _v('Sow:|');
    await tester.pump(const Duration(seconds: 2));
    void paste(String what) => tester.testTextInput.updateEditingValue(
      TextEditingValue(
        text: '${text.text}$what',
        selection: TextSelection.collapsed(
          offset: text.text.length + what.length,
        ),
      ),
    );
    paste('\n```\nrake\n```\nwater');
    await tester.pump(const Duration(seconds: 2));
    paste('\n```\nhoe\n```');
    await tester.pump(const Duration(seconds: 2));
    await tester.sendKeyDownEvent(LogicalKeyboardKey.metaLeft);
    await tester.sendKeyDownEvent(LogicalKeyboardKey.keyZ);
    await tester.pump();
    expect(_m(text.value), 'Sow:\n```\nrake\n```\nwater|');
    await tester.sendKeyRepeatEvent(LogicalKeyboardKey.keyZ);
    await tester.pump();
    expect(_m(text.value), 'Sow:|');
    await tester.sendKeyUpEvent(LogicalKeyboardKey.keyZ);
    await tester.sendKeyUpEvent(LogicalKeyboardKey.metaLeft);
    await tester.pump();
    expect(tester.takeException(), isNull);
    await close();
  }, variant: onMac);

  testWidgets('a draft put back with a box: drawn, and ↓ leaves', (
    tester,
  ) async {
    final (_, chat, text, close) = await _app(tester);
    chat.draft.restore({
      'text': 'Look:\n```go\nfmt.Println("hi")\n```',
      'cursor': [27, 27],
    });
    await tester.pump();
    expect(text.boxes, hasLength(1));
    await _key(tester, LogicalKeyboardKey.arrowDown);
    expect(_m(text.value), 'Look:\n```go\nfmt.Println("hi")\n```\n|');
    await close();
  }, variant: onMac);

  testWidgets('fenced text pasted into a new box lengthens its fences', (
    tester,
  ) async {
    final (_, _, text, close) = await _app(tester);
    text.value = _v('```|');
    await tester.pump();
    await _key(tester, LogicalKeyboardKey.enter, shift: true);
    tester.testTextInput.updateEditingValue(
      const TextEditingValue(
        text: '```\nSee:\n```sh\nls\n```\n\n```',
        selection: TextSelection.collapsed(offset: 22),
      ),
    );
    await tester.pump();
    expect(text.text, '````\nSee:\n```sh\nls\n```\n\n````');
    expect(text.boxes, hasLength(1));
    await close();
  }, variant: onMac);

  testWidgets('@ in a box offers no files', (tester) async {
    final (_, _, text, close) = await _app(tester);
    text.value = _v('```py\n@|\n```');
    await tester.pumpAndSettle();
    expect(find.byType(ChoiceList), findsNothing);
    await close();
  }, variant: onMac);

  testWidgets('a character typed elsewhere goes after a box, on its own '
      'line', (tester) async {
    final (_, chat, text, close) = await _app(tester);
    text.value = _v('```\nx\n```|');
    await tester.pump();
    expect(chat.draft.typed!('S'), isTrue);
    expect(_m(text.value), '```\nx\n```\nS|');
    await close();
  }, variant: onMac);

  for (final lines in [false, true]) {
    testWidgets('while a turn runs, the box queues and stops and sends as '
        'outside it (Enter starts a new line ${lines ? 'on' : 'off'})', (
      tester,
    ) async {
      enterStartsLine.value = lines;
      final (fake, d, text) = await _busy(tester);
      text.value = _v('```\nproof|\n```');
      await tester.pump();
      await _key(tester, LogicalKeyboardKey.enter, cmd: lines);
      var sent = fake.calls.whereType<SendPromptRequest>().last;
      expect(
        (sent.text, sent.queue, sent.now),
        ('```\nproof\n```', true, false),
      );
      text.value = _v('```\nshape|\n```');
      await tester.pump();
      await _key(tester, LogicalKeyboardKey.enter, cmd: true, shift: lines);
      sent = fake.calls.whereType<SendPromptRequest>().last;
      expect((sent.text, sent.now), ('```\nshape\n```', true));
      d.dispose();
    }, variant: onMac);
  }
}
