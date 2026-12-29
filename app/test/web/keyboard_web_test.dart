// The keyboard's height as a phone's browser tells it, and the size iOS sees
// of Flutter's own fields.
// Run with: flutter test --platform chrome test/web
@TestOn('browser')
library;

import 'package:flutter/foundation.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/phone/keyboard_web.dart';
import 'package:web/web.dart' as web;

const _css = '''
import 'dart:io';
void hybridMain(dynamic channel) =>
    channel.sink.add(File('web/app.css').readAsStringSync());
''';

/// Takes [e] off the page after the test.
void _removed(web.Element e) => addTearDown(() {
  e.remove();
});

void main() {
  test(
    'room is left for the keyboard only while something is typed in',
    () async {
      // An app 200 taller than what shows, as under a keyboard.
      final app = web.HTMLDivElement()..id = 'app';
      app.style
        ..position = 'fixed'
        ..top = '0'
        ..height = '${web.window.innerHeight + 200}px';
      final field = web.HTMLInputElement();
      final other = web.HTMLTextAreaElement();
      app
        ..append(field)
        ..append(other);
      web.document.body!.append(app);
      _removed(app);
      // Not disposed: what listens to the page outlives the test.
      final inset = ValueNotifier<double>(0);
      void moved() => web.window.dispatchEvent(web.Event('resize'));

      watchKeyboard(inset);
      expect(inset.value, 0);
      field.focus();
      moved();
      expect(inset.value, 200);
      other.focus();
      moved();
      expect(inset.value, 200, reason: 'the next field keeps it');
      other.blur();
      await Future<void>.delayed(const Duration(milliseconds: 400));
      expect(inset.value, 0, reason: 'gone with no word of it');
      field.focus();
      expect(inset.value, 200, reason: 'back with none either');
    },
  );

  test('no field of Flutter’s is so small that iOS zooms in on it', () async {
    final css = await spawnHybridCode(_css).stream.first as String;
    final rule = RegExp(r'#app input:not[^{}]*\{[^}]*\}').firstMatch(css)![0]!;
    // Chrome skips it where it stands, in a condition only iOS meets.
    final sheet = web.HTMLStyleElement()..textContent = rule;
    web.document.head!.append(sheet);
    _removed(sheet);
    final app = web.HTMLDivElement()..id = 'app';
    web.document.body!.append(app);
    _removed(app);
    String size(web.HTMLElement e) {
      e.style.font = '400 13px sans-serif';
      app.append(e);
      return web.window.getComputedStyle(e).fontSize;
    }

    expect(size(web.HTMLInputElement()), '16px');
    expect(size(web.HTMLTextAreaElement()), '16px');
    expect(size(web.HTMLInputElement()..className = 'line'), '13px');
    expect(size(web.HTMLTextAreaElement()..className = 'draft'), '13px');
  });
}
