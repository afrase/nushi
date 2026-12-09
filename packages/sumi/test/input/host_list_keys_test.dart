// A host's list over an editable view (a completion list) takes the keys
// it moves and picks with while it shows, before the editor's own
// commands, Esc's `onEscape` and the input method (B.9.2 step 2,
// `CodeTextKeys.passThrough`); once it says it doesn't want them the
// editor has them again.
import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:sumi/sumi.dart';

import '../support/widget/editing.dart';
import '../support/widget/keys.dart';
import '../support/widget/surface.dart';

final List<LogicalKeyboardKey> _listKeys = [
  LogicalKeyboardKey.arrowUp,
  LogicalKeyboardKey.arrowDown,
  LogicalKeyboardKey.pageUp,
  LogicalKeyboardKey.pageDown,
  LogicalKeyboardKey.enter,
  LogicalKeyboardKey.tab,
  LogicalKeyboardKey.escape,
];

void main() {
  testWidgets('the list takes its keys while it shows, then lets go', (
    t,
  ) async {
    if (kIsWeb) return;
    final c = testController('ab', readOnly: false);
    final focus = FocusNode();
    addTearDown(focus.dispose);
    var shows = true;
    var escapes = 0;
    final heard = <LogicalKeyboardKey>[];
    await pumpOnSurface(
      t,
      Focus(
        onKeyEvent: (_, e) {
          if (e is KeyUpEvent || !shows) return KeyEventResult.ignored;
          heard.add(e.logicalKey);
          return KeyEventResult.handled;
        },
        child: CodeText(
          controller: c,
          theme: testTheme(),
          focusNode: focus,
          onEscape: () => escapes++,
          keys: CodeTextKeys(
            passThrough: (e) => shows && _listKeys.contains(e.logicalKey),
          ),
        ),
      ),
    );
    focus.requestFocus();
    await t.pump();
    await t.pump();
    caretAt(c, 2);
    await t.pump();
    for (final key in _listKeys) {
      await press(t, key);
    }
    expect(heard, _listKeys);
    expect(c.document.text, 'ab', reason: 'Tab and Enter typed nothing');
    expect(escapes, 0);

    shows = false;
    await press(t, LogicalKeyboardKey.tab);
    expect(c.document.text, isNot('ab'), reason: 'Tab indents again');
    await press(t, LogicalKeyboardKey.escape);
    // macOS runs its own Esc (`cancelOperation:`); Linux passes it up.
    final mac = defaultTargetPlatform == TargetPlatform.macOS;
    expect(escapes, mac ? 1 : 0);
    expect(heard, hasLength(_listKeys.length));
  }, variant: macAndLinux);
}
