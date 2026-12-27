// A sleeping chat in the phone's inbox: its title and mark recede, and its
// project still reads at the contrast small text needs.
import 'package:flutter/rendering.dart' show RenderParagraph;
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/agents/agent_mark.dart';
import 'package:nushi/chats/status.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/phone/inbox_rows.dart';
import 'package:nushi/theme/contrast.dart';
import 'package:nushi/theme/theme.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'inbox_fixture.dart';

/// The WCAG floor for small text.
const _readable = 4.5;

void main() {
  setUpAll(loadFonts);

  for (final b in Brightness.values) {
    testWidgets('a sleeping chat recedes but says where it is (${b.name})', (
      tester,
    ) async {
      final chats = dailyChats();
      chats.singleWhere((c) => c.id == 'asleep').pin = 4;
      final phone = await startPhone(
        tester,
        FakeDaemon(chats),
        brightness: b,
        still: true,
      );
      await tester.pumpAndSettle();
      final row = find.byWidgetPredicate(
        (w) => w is ChatRow && w.chat.id == 'asleep',
      );
      final t = NushiTheme.of(tester.element(row)).t;
      Finder inRow(Finder f) => find.descendant(of: row, matching: f);
      TextStyle style(String text) {
        final p = tester.renderObject<RenderParagraph>(
          inRow(find.text(text, findRichText: true)).last,
        );
        TextStyle? found;
        p.text.visitChildren((s) {
          if (s is TextSpan && (s.text ?? '').isNotEmpty) found = s.style;
          return true;
        });
        return found ?? p.text.style!;
      }

      final project = style('shed').color!;
      expect(project.a, 1);
      expect(contrast(project, t.base), greaterThanOrEqualTo(_readable));
      final pin = tester.widget<Icon>(inRow(find.byIcon(Icons.push_pin)));
      expect(pin.color, project);

      // What says it sleeps.
      final title = style('Measure the shelves for the new pots');
      expect(title.color, t.textMuted);
      expect(title.fontStyle, FontStyle.italic);
      expect(
        tester.widget<AgentMark>(inRow(find.byType(AgentMark))).color,
        recededColor(t),
      );
      expect(inRow(find.text('asleep')), findsOneWidget);
      await endPhone(tester, phone);
    });
  }

  test("every built-in theme's muted ink reads on its background", () {
    for (final theme in builtInThemes) {
      for (final t in [theme.dark, theme.light]) {
        final title = recededTitle(const TextStyle(), t).color!;
        for (final surface in [t.base, t.window]) {
          expect(
            contrast(Color.alphaBlend(title, surface), surface),
            greaterThanOrEqualTo(_readable),
            reason: '${theme.name} ${t.brightness.name} on $surface',
          );
        }
      }
    }
  });
}
