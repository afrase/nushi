// Typing while a menu's long list is open filters it, wherever the focus
// is: the pointer over a row leaves the field its focus, and a key typed
// with the focus elsewhere goes to the field.
import 'package:flutter/gestures.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/flutter_ui.dart';

import 'harness.dart';

const _breads = [
  'Rye 1', 'Rye 2', 'Rye 3', 'Baguette', 'Brioche', 'Ciabatta', //
  'Focaccia', 'Naan', 'Pita', 'Pumpernickel', 'Sourdough', 'Stollen',
];

/// Opens a menu numbered 1–9 of two cakes and, in a submenu, [_breads], the
/// submenu opened by the pointer; what's picked goes to [picked].
Future<TestGesture> _open(WidgetTester tester, List<String> picked) async {
  await tester.pumpWidget(
    themed(
      Center(
        child: MenuField(
          digits: true,
          label: const Text('Bread'),
          entries: [
            for (final n in ['Tart', 'Scone'])
              MenuEntry(n, onPick: () => picked.add(n)),
            MenuEntry(
              'More breads',
              submenu: [
                for (final n in _breads)
                  MenuEntry(n, onPick: () => picked.add(n)),
              ],
            ),
          ],
        ),
      ),
    ),
  );
  await tester.tap(find.text('Bread'));
  await tester.pumpAndSettle();
  final mouse = await tester.createGesture(kind: PointerDeviceKind.mouse);
  await mouse.addPointer(location: Offset.zero);
  addTearDown(mouse.removePointer);
  await mouse.moveTo(tester.getCenter(find.text('More breads')));
  await tester.pumpAndSettle();
  expect(find.text('Filter'), findsOne);
  return mouse;
}

bool _focused(WidgetTester tester) =>
    tester.widget<EditableText>(find.byType(EditableText)).focusNode.hasFocus;

String _typed(WidgetTester tester) =>
    tester.widget<EditableText>(find.byType(EditableText)).controller.text;

void main() {
  testWidgets('the pointer over a row leaves the filter its focus', (
    tester,
  ) async {
    final mouse = await _open(tester, []);
    await tester.showKeyboard(find.byType(EditableText));
    await tester.pump();
    expect(_focused(tester), isTrue);
    await mouse.moveTo(tester.getCenter(find.text('Naan')));
    await tester.pumpAndSettle();
    expect(_focused(tester), isTrue);
  }, variant: onMac);

  testWidgets('a key typed with the focus elsewhere filters, a digit too', (
    tester,
  ) async {
    final picked = <String>[];
    await _open(tester, picked);
    FocusManager.instance.primaryFocus!.unfocus();
    await tester.pumpAndSettle();
    await tester.sendKeyEvent(LogicalKeyboardKey.digit2, character: '2');
    await tester.pumpAndSettle();
    expect(picked, isEmpty);
    expect(_typed(tester), '2');
    expect(_focused(tester), isTrue);
    // The next key goes after it, not in its place.
    final field = tester.widget<EditableText>(find.byType(EditableText));
    expect(
      field.controller.selection,
      const TextSelection.collapsed(offset: 1),
    );
    expect(find.text('Rye 2'), findsOne);
    expect(find.text('Naan'), findsNothing);
    await tester.sendKeyEvent(LogicalKeyboardKey.enter);
    await tester.pumpAndSettle();
    expect(picked, ['Rye 2']);
  }, variant: onMac);

  testWidgets("a digit typed in the filter isn't the menu's", (tester) async {
    final picked = <String>[];
    await _open(tester, picked);
    await tester.showKeyboard(find.byType(EditableText));
    await tester.pump();
    await tester.sendKeyEvent(LogicalKeyboardKey.digit2, character: '2');
    await tester.pumpAndSettle();
    expect(picked, isEmpty);
    expect(find.text('Filter'), findsOne);
  }, variant: onMac);

  testWidgets('a shortcut is no text', (tester) async {
    await _open(tester, []);
    FocusManager.instance.primaryFocus!.unfocus();
    await tester.pumpAndSettle();
    await tester.sendKeyDownEvent(LogicalKeyboardKey.metaLeft);
    await tester.sendKeyEvent(LogicalKeyboardKey.keyN, character: 'n');
    await tester.sendKeyUpEvent(LogicalKeyboardKey.metaLeft);
    await tester.pumpAndSettle();
    expect(_typed(tester), '');
  }, variant: onMac);
}
