import 'package:flutter/gestures.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/composer/composer.dart';
import 'package:nushi/composer/replies.dart';
import 'package:nushi/controls/widgets.dart' show confirm;
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/native/conventions.dart';
import 'package:nushi/native/native.dart';
import 'package:nushi/native/window_drag_windows.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/web/web_find.dart';

import 'assistant_fixture.dart';
import 'fake_daemon.dart';
import 'fake_page_finder.dart';
import 'harness.dart';

// Type to write (ADR 0121): a character typed with nothing that takes text
// focused goes into the chat's box, as if typed there.

const _answer =
    'The timestamp is parsed once when the chat loads and kept as a '
    'DateTime, so sorting compares instants rather than strings.';

Future<Daemon> _open(WidgetTester tester) async {
  showDetails.value = false;
  final c = chat('c', 'claude', 'Timestamps in the sidebar');
  final fake = FakeDaemon([c])
    ..chatItems['c'] = [
      Item(
        id: 'u1',
        kind: ItemKind.ITEM_KIND_USER_MESSAGE,
        text: 'Why sort by time?',
      ),
      Item(id: 'm1', kind: ItemKind.ITEM_KIND_AGENT_MESSAGE, text: _answer),
    ];
  final d = await openApp(tester, fake, size: const Size(1400, 700));
  return d;
}

/// The chat's box's text field.
Finder get _box => find
    .descendant(of: find.byType(Composer), matching: find.byType(EditableText))
    .first;

String _boxText(WidgetTester tester) =>
    tester.widget<EditableText>(_box).controller.text;

bool _boxFocused(WidgetTester tester) =>
    tester.widget<EditableText>(_box).focusNode.hasFocus;

/// A click on the agent's message: the transcript takes the focus.
Future<void> _clickTranscript(WidgetTester tester) async {
  final text = find.textContaining('kept as a', findRichText: true).last;
  final gesture = await tester.startGesture(
    tester.getCenter(text),
    kind: PointerDeviceKind.mouse,
  );
  await gesture.up();
  await tester.pumpAndSettle();
}

/// Selects "kept as a" in the agent's message with the mouse.
Future<void> _select(WidgetTester tester) async {
  final text = find.textContaining('kept as a', findRichText: true).last;
  final para = tester.renderObject<RenderParagraph>(text);
  final whole = para.text.toPlainText();
  final from = whole.indexOf('kept as a');
  Offset at(int i, {bool right = false}) {
    final box = para
        .getBoxesForSelection(TextSelection(baseOffset: i, extentOffset: i + 1))
        .first
        .toRect();
    return para.localToGlobal(
      Offset(right ? box.right - 1 : box.left + 1, box.center.dy),
    );
  }

  final drag = await tester.startGesture(
    at(from),
    kind: PointerDeviceKind.mouse,
  );
  await tester.pump();
  await drag.moveTo(at(from + 'kept as a'.length - 1, right: true));
  await tester.pump();
  await drag.up();
  await tester.pumpAndSettle();
}

Future<void> _type(WidgetTester tester, LogicalKeyboardKey key) async {
  await tester.sendKeyEvent(key);
  await tester.pumpAndSettle();
}

void main() {
  setUpAll(loadFonts);

  testWidgets('typing reclaims the keyboard from a web preview even when '
      'Flutter still has the box focused', (tester) async {
    final d = await _open(tester);
    await tester.showKeyboard(_box);
    await tester.pumpAndSettle();
    final page = FakePageFinder('Details')..hasKeys = true;
    final preview = WebFind(page);
    pageFinds.add(preview);
    addTearDown(preview.dispose);
    expect(_boxFocused(tester), isTrue);

    // WebKit passes letters through but would keep Space. Ask the native
    // text input to take the keys before the next character.
    final input = tester.testTextInput;
    input.log.clear();
    input.enterText('hi');
    await tester.pumpAndSettle();
    expect(input.log.map((c) => c.method), contains('TextInput.show'));

    page.hasKeys = false;
    input.log.clear();
    input.enterText('hi ');
    await tester.pumpAndSettle();
    expect(_boxText(tester), 'hi ');
    expect(input.log.map((c) => c.method), isNot(contains('TextInput.show')));
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a letter typed on the transcript lands at the box’s end, '
      'the focus with it; / opens the commands as if typed there', (
    tester,
  ) async {
    final d = await _open(tester);
    d.chats['c']!.draft.text.text = 'Hello';
    await _clickTranscript(tester);
    expect(_boxFocused(tester), isFalse);
    await _type(tester, LogicalKeyboardKey.keyW);
    expect(_boxText(tester), 'Hellow');
    expect(_boxFocused(tester), isTrue);
    final caret = tester.widget<EditableText>(_box).controller.selection;
    expect(caret, const TextSelection.collapsed(offset: 6));

    d.chats['c']!.draft.text.text = '';
    await _clickTranscript(tester);
    await _type(tester, LogicalKeyboardKey.slash);
    expect(_boxText(tester), '/');
    expect(_boxFocused(tester), isTrue);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('keys with ⌘, Control or Option, Esc, arrows, Tab, Enter and '
      'Space keep their meaning', (tester) async {
    final d = await _open(tester);
    await _clickTranscript(tester);
    for (final key in [
      LogicalKeyboardKey.escape,
      LogicalKeyboardKey.arrowDown,
      LogicalKeyboardKey.enter,
      LogicalKeyboardKey.space,
    ]) {
      await _type(tester, key);
    }
    for (final held in [
      LogicalKeyboardKey.metaLeft,
      LogicalKeyboardKey.controlLeft,
      LogicalKeyboardKey.altLeft,
    ]) {
      await tester.sendKeyDownEvent(held);
      await tester.sendKeyEvent(LogicalKeyboardKey.keyE);
      await tester.sendKeyUpEvent(held);
      await tester.pumpAndSettle();
    }
    expect(_boxText(tester), '');
    expect(_boxFocused(tester), isFalse);
    // Tab moves the focus, and types nothing.
    await _type(tester, LogicalKeyboardKey.tab);
    expect(_boxText(tester), '');
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('on Windows AltGr, Control and right Alt there, types its '
      'character; Control or Alt alone keeps its meaning', (tester) async {
    native
      ..conventions = windowsConventions
      ..window = const WindowsWindow();
    final d = await _open(tester);
    await _clickTranscript(tester);
    Future<void> held(List<LogicalKeyboardKey> keys, String c) async {
      for (final k in keys) {
        await tester.sendKeyDownEvent(k, platform: 'windows');
      }
      await tester.sendKeyDownEvent(
        LogicalKeyboardKey.digit2,
        platform: 'windows',
        character: c,
      );
      await tester.sendKeyUpEvent(LogicalKeyboardKey.digit2);
      for (final k in keys.reversed) {
        await tester.sendKeyUpEvent(k, platform: 'windows');
      }
      await tester.pumpAndSettle();
    }

    await held([LogicalKeyboardKey.altLeft], '2');
    await held([LogicalKeyboardKey.controlLeft], '2');
    expect(_boxText(tester), '');
    await held([
      LogicalKeyboardKey.controlLeft,
      LogicalKeyboardKey.altRight,
    ], '@');
    expect(_boxText(tester), '@');
    expect(_boxFocused(tester), isTrue);
    await closeView(tester, d);
  }, variant: TargetPlatformVariant.only(TargetPlatform.windows));

  testWidgets('R on a selection still replies', (tester) async {
    final d = await _open(tester);
    await _select(tester);
    await _type(tester, LogicalKeyboardKey.keyR);
    expect(find.byType(ReplyBox), findsOneWidget);
    expect(_boxText(tester), '');
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a letter in a text field stays there', (tester) async {
    final d = await _open(tester);
    // The find bar's field.
    await press(tester, LogicalKeyboardKey.keyF, cmd: true);
    final focus = FocusManager.instance.primaryFocus;
    expect(
      focus?.context?.findAncestorStateOfType<EditableTextState>(),
      isNotNull,
    );
    await _type(tester, LogicalKeyboardKey.keyQ);
    expect(_boxText(tester), '');
    expect(FocusManager.instance.primaryFocus, focus);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a letter in a dialog doesn’t reach the box', (tester) async {
    final d = await _open(tester);
    await _clickTranscript(tester);
    final context = tester.element(find.byType(Composer));
    final asked = confirm(context, 'Delete?', 'It goes.', 'Delete');
    await tester.pumpAndSettle();
    await _type(tester, LogicalKeyboardKey.keyQ);
    expect(_boxText(tester), '');
    await tester.sendKeyEvent(LogicalKeyboardKey.escape);
    await tester.pumpAndSettle();
    await asked;
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a letter while a menu is open doesn’t reach the box', (
    tester,
  ) async {
    final d = await _open(tester);
    await _clickTranscript(tester);
    await tester.tap(find.byTooltip('Chat menu').first);
    await tester.pumpAndSettle();
    await _type(tester, LogicalKeyboardKey.keyQ);
    expect(_boxText(tester), '');
    await closeView(tester, d);
  }, variant: onMac);

  // The assistant's Schedules page takes the transcript's place (ADR
  // 0168), so a letter typed there is not the chat's: it never goes on to
  // the chat's box. The page builds no box, so a stand-in for one catches
  // anything handed on.
  testWidgets('on the assistant’s Schedules page a letter doesn’t reach '
      'its box; on Today it does', (tester) async {
    viewport(tester, const Size(1700, 900));
    final d = await withAssistant(
      FakeDaemon([chat('c', 'claude', 'Prune the roses')]),
    ).connect(tester);
    d
      ..select('c')
      ..go(const AssistantPlace(AssistantPage.today));
    await tester.pumpWidget(NushiApp(daemon: d));
    await tester.pumpAndSettle();
    d.go(const AssistantPlace(AssistantPage.schedules));
    await tester.pumpAndSettle();
    final draft = d.assistantChat!.draft;
    final handed = <String>[];
    draft.typed = (c) {
      handed.add(c);
      return true;
    };
    await _type(tester, LogicalKeyboardKey.keyW);
    expect(handed, isEmpty);
    expect(draft.text.text, '');

    d.go(const AssistantPlace(AssistantPage.today));
    await tester.pumpAndSettle();
    final said = find.textContaining('the seed order', findRichText: true);
    final click = await tester.startGesture(
      tester.getCenter(said.last),
      kind: PointerDeviceKind.mouse,
    );
    await click.up();
    await tester.pumpAndSettle();
    expect(_boxFocused(tester), isFalse);
    await _type(tester, LogicalKeyboardKey.keyW);
    expect(draft.text.text, 'w');
    expect(_boxFocused(tester), isTrue);
    expect(handed, isEmpty);
    await closeView(tester, d);
  }, variant: onMac);
}
