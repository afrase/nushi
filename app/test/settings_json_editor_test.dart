// Settings' JSON view's editor is the Files pane's (ADR 0166): its
// right-click menu, ⌘F's find, ⌃G's Go to line, and Esc closing its menu
// before Settings.
import 'package:flutter/gestures.dart'
    show PointerDeviceKind, kSecondaryButton;
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/controls/transcript_find.dart' show FindBar;
import 'package:nushi/flutter_ui.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'settings_json_harness.dart';

final Finder _editor = find.byKey(const ValueKey('settings-json-editor'));

void main() {
  setUpAll(loadFonts);

  testWidgets('a right-click opens the editor menu, Esc closes it before '
      'Settings; ⌘F finds in the file and ⌃G goes to a line', (tester) async {
    final fake = fakeWithSize();
    final d = await jsonApp(tester, fake);
    await openJson(tester);
    await typeInJson(tester, d, 2, '');

    await tester.tapAt(
      tester.getTopLeft(_editor) + const Offset(80, 30),
      buttons: kSecondaryButton,
      kind: PointerDeviceKind.mouse,
    );
    await tester.pumpAndSettle();
    final menu = find.byType(Menu);
    for (final row in ['Cut', 'Copy', 'Paste', 'Copy path', 'Find…']) {
      expect(
        find.descendant(of: menu, matching: find.text(row)),
        findsWidgets,
        reason: row,
      );
    }
    expect(find.text('Quote in reply'), findsNothing, reason: 'no chat');
    await press(tester, LogicalKeyboardKey.escape);
    await tester.pumpAndSettle();
    expect(find.text('Copy path'), findsNothing);
    expect(d.settingsOpen?.json, isTrue, reason: 'the menu shut first');

    await press(tester, LogicalKeyboardKey.keyF, cmd: true);
    await tester.pumpAndSettle();
    expect(find.byType(FindBar), findsOneWidget);
    await press(tester, LogicalKeyboardKey.escape);
    await tester.pumpAndSettle();
    expect(find.byType(FindBar), findsNothing);

    await tester.tap(_editor);
    await tester.pump();
    await press(tester, LogicalKeyboardKey.keyG, ctrl: true);
    await tester.pumpAndSettle();
    expect(find.widgetWithText(TextField, 'Go to line'), findsOneWidget);
    await press(tester, LogicalKeyboardKey.escape);
    await tester.pumpAndSettle();
    await closeView(tester, d);
  }, variant: onMac);
}
