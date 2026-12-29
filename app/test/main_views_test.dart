// Keep pixel comparisons in their own set. The fixtures' interaction
// tests run in the regular Linux shards.
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/main.dart';
import 'package:nushi/native/native.dart';
import 'package:nushi/phone/phone_app.dart';
import 'package:nushi/settings/settings.dart' show sidebarHidden;
import 'package:nushi/theme/theme.dart';
import 'package:nushi/window/place.dart';

import 'assistant_memory_test.dart' as memory;
import 'assistant_today_test.dart' as today;
import 'chat_spacing_test.dart' show openTurn;
import 'fake_daemon.dart';
import 'github_fixture.dart' as github;
import 'harness.dart';
import 'jira_fixture.dart' as jira;
import 'phone_test.dart' show openPhoneList;
import 'pull_fixture.dart';
import 'related_worktrees_golden_test.dart' show openChanges;
import 'settings_harness.dart';
import 'sidebar_fixture.dart';
import 'sidebar_test.dart' show sidebarChats;
import 'spell_harness.dart' show FakeSpeller;

void main() {
  setUpAll(loadFonts);
  for (final tokens in [Tokens.dark, Tokens.light]) {
    final b = tokens.brightness;
    final name = b.name;
    Future<void> compare(String view, {Finder? of}) => expectLater(
      of ?? find.byType(NushiApp),
      matchesGoldenFile('goldens/${view}_$name.png'),
    );

    for (final width in [1700.0, 720.0]) {
      testWidgets('a turn, $name, ${width.toInt()} wide', (tester) async {
        final d = await openTurn(tester, width, b);
        await compare('spacing_turn_${width.toInt()}');
        d.dispose();
      }, variant: onMac);
    }

    testWidgets('the sidebar, $name', (tester) async {
      final (d, _) = await arrangedSidebar(
        tester,
        chats: sidebarChats,
        tokens: tokens,
        size: const Size(400, 600),
        height: 540,
        settle: false,
      );
      await compare('sidebar', of: find.byKey(const Key('shot')));
      d.dispose();
    });

    testWidgets('Changes, $name', (tester) async {
      sidebarHidden.value = true;
      final d = await openChanges(tester, const Size(1700, 900), b);
      await compare('related_changes_1700');
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('Pull request, $name', (tester) async {
      sidebarHidden.value = true;
      final (d, _) = await openPullTab(
        tester,
        fixturePull(),
        size: const Size(1440, 1000),
        brightness: b,
      );
      await compare('pull_tab_1440');
      d.dispose();
    }, variant: onMac);

    testWidgets('General settings, $name', (tester) async {
      sidebarHidden.value = true;
      native.speller = FakeSpeller({});
      final d = await pumpSettingsApp(
        tester,
        settingsFake(),
        SettingsSection.general,
        brightness: b,
      );
      await compare('settings_general_wide', of: find.byType(MaterialApp));
      d.dispose();
    }, variant: onMac);

    for (final (view, open) in [
      ('today', today.openAssistantWindow),
      ('memory', memory.openAssistantWindow),
    ]) {
      testWidgets('assistant $view, $name', (tester) async {
        sidebarHidden.value = true;
        final d = await open(tester, b);
        await compare('assistant_${view}_1700');
        await closeView(tester, d);
      }, variant: onMac);
    }

    testWidgets('GitHub, $name', (tester) async {
      final (_, d) = await github.openView(
        tester,
        tokens: tokens,
        size: const Size(1700, 900),
        window: true,
      );
      expect(find.text('Add Sub and Neg'), findsOne);
      expectTextInside(tester, 1700);
      await compare('github_window_1700');
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('Jira, $name', (tester) async {
      final (_, d) = await jira.openView(
        tester,
        tokens: tokens,
        size: const Size(1700, 900),
        window: true,
      );
      expect(find.text('Log in with a passkey'), findsOne);
      expectTextInside(tester, 1700);
      await compare('jira_window_1700');
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('phone chat list and question, $name', (tester) async {
      final phone = await openPhoneList(tester, b);
      await compare('phone_chats', of: find.byType(PhoneApp));
      await tester.tap(find.text('Review the Noise channel'));
      await tester.pumpAndSettle();
      await compare('phone_question', of: find.byType(PhoneApp));
      await endPhone(tester, phone);
    });
  }
}
