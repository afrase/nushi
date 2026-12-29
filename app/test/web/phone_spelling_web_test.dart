@TestOn('browser')
library;

import 'dart:js_interop';

import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/composer/browser_field_web.dart';
import 'package:nushi/controls/browser_line_web.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/phone/chat_sheet.dart';
import 'package:nushi/phone/keyboard_web.dart';
import 'package:nushi/theme/theme.dart';
import 'package:web/web.dart' as web;

import '../fake_daemon.dart';

// Serve the same face the relay ships, without building the web app.
const _styles = '''
import 'dart:convert';
import 'dart:io';
void hybridMain(dynamic channel) {
  final css = File('web/app.css').readAsStringSync();
  final font = File('../tools/webbuild/cut/IBMPlexSans.ttf').readAsBytesSync();
  channel.sink.add(css.replaceAll(
    'assets/fonts/IBMPlexSans.ttf',
    'data:font/ttf;base64,' + base64Encode(font),
  ));
}
''';

void main() {
  setUpAll(() async {
    final css = await spawnHybridCode(_styles).stream.first as String;
    final sheet = web.HTMLStyleElement()..textContent = css;
    web.document.head!.append(sheet);
    void removeSheet() => sheet.remove();
    addTearDown(removeSheet);
    final faces = await web.document.fonts
        .load('16px "${NushiTheme.uiFont}"', 'sprout')
        .toDart;
    expect(faces.toDart.single.status, 'loaded');
  });

  test('focus restores spelling for prose but leaves pairing out', () {
    final host = web.HTMLDivElement()..spellcheck = false;
    watchSpelling(host);
    final field = web.HTMLTextAreaElement()..spellcheck = false;
    host.append(field);
    for (final value in ['on', 'off']) {
      field
        ..setAttribute('autocorrect', value)
        ..dispatchEvent(web.FocusEvent('focus'));
      expect(field.spellcheck, value == 'on');
    }
    final input = web.HTMLInputElement()
      ..spellcheck = false
      ..setAttribute('autocorrect', 'on');
    host.append(input);
    input.dispatchEvent(web.FocusEvent('focus'));
    expect(input.spellcheck, isFalse);
    expect(host.spellcheck, isFalse);
  });

  testWidgets('Rename keeps the title and its selection in one browser input', (
    tester,
  ) async {
    const title = '🌱 Water the fern before moving it to the greenhouse';
    final fake = FakeDaemon([chat('c', 'claude', title)]);
    final daemon = Daemon(transport: fake, remote: true);
    await daemon.ping();
    for (var i = 0; i < 5; i++) {
      await tester.pump();
    }
    final host = web.HTMLDivElement()..id = 'app';
    web.document.body!.append(host);
    addTearDown(() {
      host.remove();
      daemon.dispose();
      tester.view.reset();
    });
    tester.view
      ..devicePixelRatio = 1
      ..physicalSize = const Size(390, 844);
    await tester.pumpWidget(
      MaterialApp(
        theme: const NushiTheme(Tokens.light).toThemeData().copyWith(
          platform: TargetPlatform.iOS,
          visualDensity: VisualDensity.standard,
        ),
        builder: (_, child) => TouchTargets(
          child: MediaQuery.withClampedTextScaling(
            minScaleFactor: 1.15,
            child: child!,
          ),
        ),
        home: Builder(
          builder: (context) => Scaffold(
            body: ChatSheet(daemon, daemon.chats['c']!, screen: context),
          ),
        ),
      ),
    );
    final line = find.byType(BrowserLine);
    Future<web.HTMLInputElement> open() async {
      await tester.tap(find.text('Rename…'));
      await tester.pumpAndSettle();
      expect(find.byType(EditableText), findsNothing);
      final size = tester.getSize(find.byType(HtmlElementView));
      expect(size.height, greaterThanOrEqualTo(TouchTargets.size));
      host.style
        ..width = '${size.width}px'
        ..height = '${size.height}px';
      final input = web.HTMLInputElement();
      tester.state<BrowserLineState>(line).attach(input);
      // Flutter creates the element before adding it to the page. Let the
      // browser deliver the first resize and focus on its own clock.
      await tester.runAsync(() async {
        final focused = input.onFocus.first;
        host.append(input);
        await focused.timeout(const Duration(seconds: 5));
      });
      await tester.pump();
      expect(web.document.activeElement, input);
      expect(input.value, title);
      expect(input.selectionStart, title.length);
      expect(input.selectionEnd, title.length);
      return input;
    }

    final input = await open();
    expect(input.getAttribute('aria-label'), 'Rename');
    expect(input.spellcheck, isFalse);
    expect(input.scrollWidth, greaterThan(input.clientWidth));
    expect(input.scrollLeft + input.clientWidth, closeTo(input.scrollWidth, 1));
    final style = web.window.getComputedStyle(input);
    expect(style.fontFamily, contains(NushiTheme.uiFont));
    expect(style.fontSize, '18.4px');
    expect(style.color, isNot('rgba(0, 0, 0, 0)'));
    expect(
      web.window.getComputedStyle(input, '::selection').backgroundColor,
      isNot('rgba(0, 0, 0, 0)'),
    );

    final start = title.indexOf('fern');
    input
      ..setSelectionRange(start, start + 4, 'backward')
      ..scrollLeft = 0;
    for (final (size, keyboard) in const [
      (Size(390, 844), 320.0),
      (Size(844, 390), 203.0),
      (Size(430, 932), 340.0),
    ]) {
      tester.view
        ..physicalSize = size
        ..viewInsets = FakeViewPadding(bottom: keyboard);
      await tester.pumpAndSettle();
      final view = tester.getRect(find.byType(HtmlElementView));
      expect(view.bottom, lessThanOrEqualTo(size.height - keyboard));
      host.style.width = '${view.width}px';
      expect(web.document.activeElement, input);
      expect(input.scrollLeft, 0);
      expect(input.selectionStart, start);
      expect(input.selectionEnd, start + 4);
      expect(input.selectionDirection, 'backward');
    }

    void enter({int keyCode = 13}) {
      input.dispatchEvent(
        web.KeyboardEvent(
          'keydown',
          web.KeyboardEventInit(key: 'Enter', code: 'Enter', keyCode: keyCode),
        ),
      );
    }

    input
      ..dispatchEvent(web.Event('compositionstart'))
      ..setRangeText('苗', start, start + 4, 'end')
      ..dispatchEvent(web.Event('input'));
    enter();
    await tester.sendKeyEvent(LogicalKeyboardKey.escape);
    input.dispatchEvent(web.Event('compositionend'));
    enter(keyCode: 229);
    await tester.pumpAndSettle();
    expect(line, findsOneWidget);
    expect(input.selectionStart, start + 1);
    expect(fake.calls.whereType<RenameChatRequest>(), isEmpty);
    enter();
    await tester.pumpAndSettle();
    expect(line, findsNothing);
    expect(
      fake.calls.whereType<RenameChatRequest>().single.title,
      title.replaceFirst('fern', '苗'),
    );
    input.remove();

    Future<void> finish(String text, String button) async {
      final next = await open();
      next
        ..value = text
        ..dispatchEvent(web.Event('input'));
      await tester.tap(find.text(button).last);
      await tester.pumpAndSettle();
      expect(line, findsNothing);
      next.remove();
    }

    await finish('Not this title', 'Cancel');
    await finish('  ', 'Rename');
    expect(fake.calls.whereType<RenameChatRequest>(), hasLength(1));
    await finish('  Move the pots  ', 'Rename');
    expect(
      fake.calls.whereType<RenameChatRequest>().last.title,
      'Move the pots',
    );
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('the browser edits the visible draft through layout changes', (
    tester,
  ) async {
    final text = TextEditingController(text: '🌱 **fern**');
    final focus = FocusNode();
    final host = web.HTMLDivElement()..id = 'app';
    host.style
      ..width = '180px'
      ..height = '44px';
    final area = web.HTMLTextAreaElement();
    host.append(area);
    web.document.body!.append(host);
    addTearDown(() {
      host.remove();
      text.dispose();
      focus.dispose();
    });

    Future<BrowserFieldState> draw({int lines = 3, bool locked = false}) async {
      final field = browserField(
        text,
        focus,
        hint: 'Message',
        locked: locked,
        lines: lines,
      );
      await tester.pumpWidget(
        MaterialApp(
          theme: const NushiTheme(Tokens.dark).toThemeData(),
          home: MediaQuery(
            data: const MediaQueryData(textScaler: TextScaler.linear(1.15)),
            child: Center(child: SizedBox(width: 180, child: field)),
          ),
        ),
      );
      return tester.state<BrowserFieldState>(find.byWidget(field));
    }

    final state = await draw();
    state.attach(area);
    final platform = find.byType(HtmlElementView);
    double height() => tester.getSize(platform).height;
    expect(height(), 44);
    expect(area.value, text.text);
    expect(area.spellcheck, isTrue);
    expect(area.placeholder, 'Message');
    final style = web.window.getComputedStyle(area);
    expect(style.fontFamily, contains(NushiTheme.uiFont));
    expect(style.fontSize, '16.1px');
    expect(style.paddingLeft, '6px');
    expect(style.backgroundColor, 'rgba(0, 0, 0, 0)');
    expect(
      web.window.getComputedStyle(area, '::selection').backgroundColor,
      isNot('rgba(0, 0, 0, 0)'),
    );

    area
      ..focus()
      ..setSelectionRange(5, 9, 'backward');
    web.document.dispatchEvent(web.Event('selectionchange'));
    // The browser delivered focus outside the widget test's fake clock.
    await tester.runAsync(() => Future<void>.delayed(Duration.zero));
    await tester.pump();
    expect(focus.hasFocus, isTrue);
    expect(text.selection, const TextSelection(baseOffset: 9, extentOffset: 5));
    expect(await draw(lines: 1), same(state));
    expect(area.selectionStart, 5);
    expect(area.selectionDirection, 'backward');
    expect(web.document.activeElement, area);

    // A tap beside the text gives the focus to what holds the field: it
    // comes back, and the keyboard stays. Another field keeps it.
    Future<void> focusOn(web.HTMLElement e) async {
      e.focus();
      await tester.runAsync(() => Future<void>.delayed(Duration.zero));
      await tester.pump();
    }

    host.tabIndex = -1;
    await focusOn(host);
    expect(web.document.activeElement, area);
    expect(focus.hasFocus, isTrue);
    expect(area.selectionStart, 5);
    final other = web.HTMLInputElement();
    host.append(other);
    await focusOn(other);
    expect(web.document.activeElement, other);
    expect(focus.hasFocus, isFalse);
    other.remove();
    await focusOn(area);
    expect(focus.hasFocus, isTrue);

    area
      ..dispatchEvent(web.Event('compositionstart'))
      ..setRangeText('芽', 5, 9, 'end')
      ..dispatchEvent(web.Event('input'));
    await draw();
    expect(text.text, '🌱 **芽**');
    expect(area.selectionStart, 6);
    area
      ..dispatchEvent(web.Event('compositionend'))
      ..value = 'one\ntwo\nthree\nfour'
      ..dispatchEvent(web.Event('input'));
    await tester.pump();
    expect(height(), closeTo(44 + 2 * 16.1 * 1.4, 0.01));
    expect(text.text, area.value);
    host.style.height = '${height()}px';
    area
      ..setSelectionRange(1, 4)
      ..scrollTop = 10;
    web.document.dispatchEvent(web.Event('selectionchange'));
    expect(area.scrollTop, 10);
    await draw(lines: 1, locked: true);
    expect(area.readOnly, isTrue);
    area
      ..value = 'late edit'
      ..dispatchEvent(web.Event('compositionend'));
    expect(text.text, 'one\ntwo\nthree\nfour');
    expect(area.value, text.text);
    expect(height(), 44);
    await draw();
    expect(area.readOnly, isFalse);
    openMenus.value++;
    expect(area.style.pointerEvents, 'none');
    openMenus.value--;
    expect(area.style.pointerEvents, 'auto');

    text.value = const TextEditingValue(
      text: '/grow fern',
      selection: TextSelection.collapsed(offset: 6),
    );
    await tester.pump();
    expect(area.value, text.text);
    expect(area.selectionStart, 6);
    expect(height(), 44);
    text.text =
        'a long [link](https://example.org/seeds/growing/fern) that wraps';
    await tester.pump();
    expect(height(), greaterThan(44));
    text.clear();
    expect(area.value, isEmpty);
    focus.unfocus();
    await tester.pump();
    expect(web.document.activeElement, isNot(area));
    await tester.pumpWidget(const SizedBox());
    area
      ..value = 'gone'
      ..dispatchEvent(web.Event('input'));
    expect(text.text, isEmpty);
  });
}
