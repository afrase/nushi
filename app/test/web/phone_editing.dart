import 'dart:js_interop';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/browser_field_web.dart';
import 'package:nushi/controls/browser_line_web.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/phone/keyboard.dart';
import 'package:nushi/phone/touch_outside.dart';
import 'package:nushi/theme/theme.dart';
import 'package:web/web.dart' as web;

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

/// Load the shipped stylesheet and font into a browser widget test.
Future<void> loadPhoneStyles() async {
  final css = await spawnHybridCode(_styles).stream.first as String;
  final sheet = web.HTMLStyleElement()..textContent = css;
  web.document.head!.append(sheet);
  void removeSheet() => sheet.remove();
  addTearDown(removeSheet);
  final faces = await web.document.fonts
      .load('16px "${NushiTheme.uiFont}"', 'sprout')
      .toDart;
  expect(faces.toDart.single.status, 'loaded');
}

Future<void> showPhonePage(
  WidgetTester tester,
  Widget page, {
  ValueNotifier<double>? keyboard,
}) async {
  tester.view
    ..devicePixelRatio = 1
    ..physicalSize = const Size(390, 844);
  addTearDown(tester.view.reset);
  await tester.pumpWidget(
    MaterialApp(
      theme: const NushiTheme(Tokens.dark).toThemeData().copyWith(
        platform: TargetPlatform.iOS,
        materialTapTargetSize: MaterialTapTargetSize.padded,
        visualDensity: VisualDensity.standard,
      ),
      builder: (_, child) => TouchOutside(
        child: TouchTargets(
          child: MediaQuery.withClampedTextScaling(
            minScaleFactor: 1.15,
            child: keyboard == null
                ? child!
                : KeyboardInset(keyboard, child: child!),
          ),
        ),
      ),
      home: page,
    ),
  );
  await tester.pumpAndSettle();
}

/// Flutter widget tests don't mount platform views. Supply the real DOM
/// element in a box of the same size with the app's CSS.
void mountEditor(WidgetTester tester, Finder field, web.HTMLElement element) {
  final host = web.HTMLDivElement()..id = 'app';
  final size = tester.getSize(
    find.descendant(of: field, matching: find.byType(HtmlElementView)),
  );
  host.style
    ..width = '${size.width}px'
    ..height = '${size.height}px';
  host.append(element);
  web.document.body!.append(host);
  void removeHost() => host.remove();
  addTearDown(removeHost);
}

web.HTMLInputElement mountLine(WidgetTester tester) {
  final field = find.byType(BrowserLine);
  final input = web.HTMLInputElement();
  mountEditor(tester, field, input);
  tester.state<BrowserLineState>(field).attach(input);
  expect(find.byType(EditableText), findsNothing);
  expect(input.autocomplete, 'off');
  expect(input.spellcheck, isFalse);
  return input;
}

web.HTMLTextAreaElement mountArea(WidgetTester tester) {
  final field = find.byType(BrowserField);
  final area = web.HTMLTextAreaElement();
  mountEditor(tester, field, area);
  tester.state<BrowserFieldState>(field).attach(area);
  expect(find.byType(EditableText), findsNothing);
  return area;
}

Future<void> focusEditor(WidgetTester tester, web.HTMLElement field) async {
  field.focus();
  await tester.runAsync(() => Future<void>.delayed(Duration.zero));
  await tester.pumpAndSettle();
}

/// True if the app took Return rather than leaving it to the browser.
bool enterIn(web.HTMLElement input, {int code = 13, bool shift = false}) =>
    !input.dispatchEvent(
      web.KeyboardEvent(
        'keydown',
        web.KeyboardEventInit(
          key: 'Enter',
          keyCode: code,
          cancelable: true,
          shiftKey: shift,
        ),
      ),
    );
