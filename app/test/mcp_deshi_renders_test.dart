import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

import 'assistant/u5_fakes.dart';
import 'assistant_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';
import 'mcp_deshi_fixtures.dart';

// Deshi's part of Settings › MCP servers, its forms, its chat's widget and
// the assistant's sheets on it, at full size to look at (`make renders
// TEST=test/mcp_deshi_renders_test.dart`); its tests are
// mcp_deshi_test.dart.
void main() {
  setUpAll(loadFonts);
  rendersOnly();

  for (final b in Brightness.values) {
    for (final width in [1700.0, 720.0]) {
      final size = Size(width, 1100);
      final at = '${width.toInt()}_${b.name}';

      void page(
        String name,
        FakeDaemon Function() fake, [
        Future<void> Function(WidgetTester tester)? then,
      ]) => renderTest('$name, $at', (tester) async {
        final d = await deshiPage(tester, fake(), size: size, brightness: b);
        await then?.call(tester);
        await render(tester, deshiWindow, '${name}_$at');
        await closeView(tester, d);
      }, variant: onMac);

      page('page', deshiFake);
      if (width < 1000) {
        page('page_project', deshiFake, (tester) async {
          await tester.ensureVisible(find.text('labels').last);
          await tester.pumpAndSettle();
        });
      }
      page('page_untrusted', () => deshiFake(servers: deshiUntrusted), (
        tester,
      ) async {
        await tester.ensureVisible(find.text('labels').last);
        await tester.pumpAndSettle();
      });
      page('page_empty', () => deshiFake(servers: () => []));
      page(
        'page_empty_others',
        () => deshiFake(servers: () => [], others: true),
      );
      page('form_add', deshiFake, _openAdd);
      page('form_add_project', () => deshiFake(trusted: false), (tester) async {
        await _openAdd(tester);
        await tester.tap(find.text('Project').last);
        await tester.pumpAndSettle();
      });
      page('form_add_url', deshiFake, (tester) async {
        await _openAdd(tester);
        await tester.tap(find.text('HTTP'));
        await tester.pumpAndSettle();
      });
      page('form_edit', deshiFake, _openEdit);
      page('form_edit_json', deshiFake, (tester) async {
        await _openEdit(tester);
        await tester.tap(buttonLabeled('Edit as JSON'));
        await tester.pumpAndSettle();
      });
      page('menu', deshiFake, (tester) async {
        final more = find
            .descendant(
              of: find.byWidgetPredicate((w) => w is Scrollable),
              matching: find.byTooltip('More'),
            )
            .at(2);
        await tester.tap(more);
        await tester.pumpAndSettle();
      });
      page('remove', deshiFake, (tester) async {
        final more = find.byTooltip('More').last;
        await tester.ensureVisible(more);
        await tester.pumpAndSettle();
        await tester.tap(more);
        await tester.pumpAndSettle();
        await tester.tap(find.text('Remove…'));
        await tester.pumpAndSettle();
      });

      renderTest('trust card, $at', (tester) async {
        final d = await openApp(
          tester,
          deshiAsks(deshiFake(servers: deshiUntrusted)),
          size: size,
          brightness: b,
        );
        final start = d.startChat(bakery, 'deshi');
        await tester.pumpAndSettle();
        await render(tester, deshiWindow, 'trust_card_$at');
        d.trustAsk!.decide(start: false);
        await start;
        await closeView(tester, d);
      }, variant: onMac);

      renderTest('assistant turn on, $at', (tester) async {
        final d = await _assistant(tester, size, b, on: false);
        await tester.tap(buttonLabeled('Turn on…'));
        await tester.pumpAndSettle();
        await tester.tap(find.byKey(const ValueKey('assistant-agent')));
        await tester.pumpAndSettle();
        await tester.tap(find.text('Deshi').last);
        await tester.pumpAndSettle();
        await render(tester, deshiWindow, 'assistant_turn_on_$at');
        await closeView(tester, d);
      }, variant: onMac);

      renderTest('assistant home, $at', (tester) async {
        final fake = assistantWithMcp(agent: 'deshi', reads: {'deshi'})
          ..mcpServersIn.clear()
          ..answer = (input) => input is ListMcpServersRequest
              ? ListMcpServersResponse(
                  servers: [
                    for (final s in deshiUntrusted())
                      if ({'garden', 'meadow', 'labels'}.contains(s.name)) s,
                  ],
                  folderTrusted: false,
                )
              : null;
        fake.agents.firstWhere((a) => a.name == 'deshi').mcpShape =
            deshiShape();
        final d = await openApp(tester, fake, size: size, brightness: b);
        d.showMcp(assistantHome, agent: 'deshi');
        await tester.pumpAndSettle();
        await render(tester, deshiWindow, 'assistant_home_$at');
        await closeView(tester, d);
      }, variant: onMac);

      renderTest('assistant switch, $at', (tester) async {
        final d = await _assistant(tester, size, b, on: true);
        await tester.tap(find.byKey(const ValueKey('assistant-agent-change')));
        await tester.pumpAndSettle();
        await tester.tap(find.byKey(const ValueKey('assistant-switch-agent')));
        await tester.pumpAndSettle();
        await tester.tap(find.text('Deshi').last);
        await tester.pumpAndSettle();
        await render(tester, deshiWindow, 'assistant_switch_$at');
        await closeView(tester, d);
      }, variant: onMac);
    }
    // The details, and the widget in them, hide in a narrower window.
    for (final width in [1700.0, 1180.0]) {
      final at = '${width.toInt()}_${b.name}';
      for (final (name, servers) in [
        ('widget', deshiServers),
        ('widget_untrusted', deshiUntrusted),
        ('widget_empty', () => <McpServer>[]),
      ]) {
        renderTest('$name, $at', (tester) async {
          final d = await openApp(
            tester,
            deshiFake(servers: servers),
            size: Size(width, 900),
            brightness: b,
          );
          await render(tester, deshiWindow, '${name}_$at');
          await closeView(tester, d);
        }, variant: onMac);
      }
    }
  }
}

Future<void> _openAdd(WidgetTester tester) async {
  await tester.tap(buttonLabeled('Add server'));
  await tester.pumpAndSettle();
}

/// Opens the first server's edit form from its ⋯ menu.
Future<void> _openEdit(WidgetTester tester) async {
  await tester.tap(find.byTooltip('More').first);
  await tester.pumpAndSettle();
  await tester.tap(find.text('Edit…'));
  await tester.pumpAndSettle();
}

/// Settings › Assistant, [on] Claude or not turned on yet, with Deshi's
/// servers read too.
Future<Daemon> _assistant(
  WidgetTester tester,
  Size size,
  Brightness b, {
  required bool on,
}) async {
  final fake = FakeDaemon([chat('c', 'claude', 'Prune the roses')]);
  if (on) withAssistant(fake);
  fake.readsMcpOf({'claude', 'deshi'});
  final d = await openApp(tester, fake, size: size, brightness: b);
  d.openSettings(section: SettingsSection.assistant);
  await tester.pumpAndSettle();
  return d;
}
