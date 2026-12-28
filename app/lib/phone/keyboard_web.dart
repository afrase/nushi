import 'dart:async' show Timer;
import 'dart:js_interop';

import 'package:flutter/foundation.dart';
import 'package:nushi/phone/keyboard.dart';
import 'package:web/web.dart' as web;

/// Keeps [inset] at the on-screen keyboard's height over the app's box,
/// from the visual viewport (iOS's keyboard shrinks it, not the layout
/// viewport the box is in), and keeps the page from scrolling: iOS scrolls
/// a focused field into view by moving the whole page, which would take
/// the app's top (its header) off the screen.
void watchKeyboard(ValueNotifier<double> inset) {
  final vv = web.window.visualViewport;
  final app = web.document.querySelector('#app');
  if (app == null) return;
  watchSpelling(app);
  if (vv == null) return;
  void update() {
    final w = web.window;
    // Not while pinch-zoomed: then the page moves on purpose.
    if ((w.scrollX != 0 || w.scrollY != 0 || vv.offsetTop > 0) &&
        unzoomed(vv.scale)) {
      w.scrollTo(0.toJS, 0);
    }
    inset.value = keyboardInset(
      appBottom: app.getBoundingClientRect().bottom,
      viewportTop: vv.offsetTop,
      viewportHeight: vv.height,
      scale: vv.scale,
      typing: _typing(),
    );
  }

  final listener = ((web.Event _) => update()).toJS;
  vv
    ..addEventListener('resize', listener)
    ..addEventListener('scroll', listener);
  web.window
    ..addEventListener('resize', listener)
    ..addEventListener('scroll', listener);
  // A keyboard gone with no word of it would leave its room empty, and one
  // back as high would be over the field. Another field may be taking the
  // focus, which keeps the keyboard.
  web.document.addEventListener('focusin', listener);
  web.document.addEventListener(
    'focusout',
    ((web.Event _) {
      Timer(_settles, update);
    }).toJS,
  );
  update();
}

/// Longer than the focus takes from one field to the next.
// design: the browser's pace, no motion or wait of the app's
const _settles = Duration(milliseconds: 300);

/// Whether what has the browser's focus can be typed in. A page shown in a
/// frame has fields of its own.
bool _typing() {
  final e = web.document.activeElement;
  return e != null &&
      (e.isA<web.HTMLInputElement>() ||
          e.isA<web.HTMLTextAreaElement>() ||
          e.isA<web.HTMLIFrameElement>());
}

/// Flutter turns spelling off on the host. Restore it for multiline prose
/// fields when Flutter creates their textarea. The pairing link disables
/// autocorrection and must stay out of the browser's spell checker.
void watchSpelling(web.Element app) {
  app.addEventListener(
    'focus',
    ((web.Event e) {
      final target = e.target;
      if (target != null && target.isA<web.HTMLTextAreaElement>()) {
        final field = target as web.HTMLTextAreaElement;
        field.spellcheck = field.getAttribute('autocorrect') == 'on';
      }
    }).toJS,
    true.toJS,
  );
}
