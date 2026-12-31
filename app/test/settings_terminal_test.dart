import 'package:flutter/rendering.dart' show RenderParagraph;
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/main.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/settings/settings_rows.dart';
import 'package:nushi/terminals/terminal_find.dart' show terminalStyle;

import 'fake_daemon.dart';
import 'harness.dart';
import 'settings_harness.dart';

void main() {
  setUpAll(loadFonts);

  final shell = find.byKey(const ValueKey('terminal-preview'));

  testWidgets('preview icons wrap with their filenames at 720', (tester) async {
    final d = await pumpSettingsApp(
      tester,
      settingsFake(),
      SettingsSection.terminal,
      size: const Size(720, 900),
    );
    final preview = tester.renderObject<RenderParagraph>(shell);
    final text = preview.text.toPlainText();
    double top(int at) =>
        preview.getOffsetForCaret(TextPosition(offset: at), Rect.zero).dy;
    for (final icon in RegExp('[\ue000-\uf8ff]').allMatches(text)) {
      // The icon and its name use different fonts on the same line.
      expect(top(icon.start), closeTo(top(icon.end + 2), 2));
    }
    d.dispose();
  }, variant: onMac);

  // The preview draws its Nerd Font icons as the terminal does: through
  // the bundled fallback, not the picked font's ?-box
  // (docs/history/decisions-2026-10.md, [controls]).
  testWidgets('the terminal preview draws its icons from the bundled Nerd '
      'Font', (tester) async {
    final d = await FakeDaemon([]).connect(tester);
    await pumpSettings(tester, d, SettingsSection.terminal);
    final preview = tester.widget<Text>(shell);
    final style = preview.style!;
    expect(style.fontFamilyFallback, terminalStyle().fontFamilyFallback);
    double width(String s, TextStyle style) {
      final p = TextPainter(
        text: TextSpan(text: s, style: style),
        textDirection: TextDirection.ltr,
      )..layout();
      final w = p.width;
      p.dispose();
      return w;
    }

    final icons = {
      for (final r in preview.textSpan!.toPlainText().runes)
        if (r >= 0xe000 && r <= 0xf8ff) String.fromCharCode(r),
    };
    expect(icons, hasLength(4)); // folder, TypeScript, JSON, CSS
    final symbols = TextStyle(
      fontFamily: 'Symbols Nerd Font Mono',
      fontSize: style.fontSize,
    );
    final alone = TextStyle(
      fontFamily: style.fontFamily,
      fontSize: style.fontSize,
    );
    for (final icon in icons) {
      final code = icon.runes.single.toRadixString(16);
      expect(width(icon, style), width(icon, symbols), reason: code);
      // JetBrains Mono alone draws its ?-box, of another width.
      expect(width(icon, alone), isNot(width(icon, symbols)), reason: code);
    }
    d.dispose();
  });

  testWidgets(
    'the size steps from a custom value and stops at the menu limits',
    (tester) async {
      final fake = settingsFake()
        ..settingsValues['terminal.fontSize'] = '12.25';
      final d = await fake.connect(tester);
      await pumpSettings(tester, d, SettingsSection.terminal);
      expect(find.text('12.25'), findsOne);
      final more = find.byTooltip('Increase font size');
      final less = find.byTooltip('Decrease font size');
      Future<void> pick(String current, String size) async {
        await tester.tap(find.text(current));
        await tester.pumpAndSettle();
        await tester.tap(find.text(size));
        await tester.pumpAndSettle();
      }

      await tester.tap(more);
      await tester.pumpAndSettle();
      expect(tester.widget<Text>(shell).style!.fontSize, 12.5);
      await pick('12.5', '20');
      expect(tester.widget<Text>(shell).style!.fontSize, 20);
      IconTap button(String label) => tester
          .widgetList<IconTap>(find.byType(IconTap))
          .singleWhere((b) => b.tooltip == label);
      expect(button('Increase font size').onTap, isNull);
      await tester.tap(less);
      await tester.pumpAndSettle();
      expect(terminalFontSize.value, 18);
      await pick('18', '10');
      expect(button('Decrease font size').onTap, isNull);
      await closeView(tester, d);
    },
    variant: macAndLinux,
  );

  testWidgets(
    'Characters follows font changes without switching back to Shell',
    (tester) async {
      final fake = settingsFake();
      final d = await fake.connect(tester);
      await pumpSettings(
        tester,
        d,
        SettingsSection.terminal,
        size: const Size(720, 1000),
      );
      await tester.tap(find.text('Characters'));
      await tester.pumpAndSettle();
      expect(fake.settingsEdits, isEmpty);
      await tester.tap(find.text('JetBrains Mono'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Menlo', findRichText: true));
      await tester.pumpAndSettle();
      await tester.tap(find.byTooltip('Increase font size'));
      await tester.pumpAndSettle();
      final sample = tester.widget<Text>(find.textContaining('0 O o'));
      expect(sample.style!.fontFamily, 'Menlo');
      expect(sample.style!.fontSize, 13);
      expect(find.text('Nerd Font icons'), findsOne);
      await tester.tap(find.text('Shell'));
      await tester.pumpAndSettle();
      expect(tester.widget<Text>(shell).style, sample.style);
      await closeView(tester, d);
    },
    variant: macAndLinux,
  );

  for (final width in [1700.0, 720.0]) {
    for (final b in renderThemes) {
      final suffix = '${width.toInt()}_${b.name}';
      renderTest('looks: terminal $suffix', (tester) async {
        final fake = settingsFake();
        if (b == Brightness.dark) {
          fake.settingsValues['appearance.theme'] = '"tokyo-night"';
        }
        final d = await pumpSettingsApp(
          tester,
          fake,
          SettingsSection.terminal,
          size: Size(width, 1000),
          brightness: b,
        );
        Future<void> look(String view) async {
          final page = tester.getRect(find.byType(SettingsPage));
          final bottom = tester.getRect(find.byType(SettingsGroup).last).bottom;
          await render(
            tester,
            find.byType(NushiApp),
            'terminal_${view}_$suffix',
            crop: Rect.fromLTRB(page.left, page.top, page.right, bottom + 16),
          );
        }

        await look('shell');
        await tester.tap(find.text('Characters'));
        await tester.pumpAndSettle();
        await look('characters');
        if (width == 720) {
          await tester.tap(find.text('12.5'));
          await tester.pumpAndSettle();
          await tester.tap(find.text('20'));
          await tester.pumpAndSettle();
          await look('characters_large');
          await tester.tap(find.text('Shell'));
          await tester.pumpAndSettle();
          await look('shell_large');
        }
        await closeView(tester, d);
      }, variant: onMac);
    }
  }
}
