// An agent whose CLI is gone (never installed, or removed with its
// folders left behind) on Settings › Skills and the phone's New chat: no
// tab, not offered, the page on an installed one instead, even when it was
// the one picked or the app still thought it installed. The MCP servers
// page's: mcp_gone_test.dart.
import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/agents/agent_tabs.dart';
import 'package:nushi/agents/skills/skills.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/phone/phone.dart';
import 'package:nushi/theme/theme.dart';

import 'agent_gone_fixtures.dart';
import 'fake_daemon.dart';
import 'harness.dart';

/// A fake daemon whose every agent has one skill of its own.
FakeDaemon _skillsDaemon() =>
    FakeDaemon([])
      ..answer = (input) => input is ListSkillsRequest
          ? ListSkillsResponse(
              skills: [
                Skill(
                  name: '${input.agent}-tidy',
                  description: 'Tidies the notes folder.',
                  source: 'user',
                  path: '/Users/me/.${input.agent}/skills/${input.agent}-tidy',
                  state: 'on',
                  tokens: 8,
                ),
              ],
            )
          : null;

/// The tabs the Skills view offers.
List<String> _tabs(WidgetTester tester) =>
    tester.widget<AgentTabs>(find.byType(AgentTabs)).agents;

/// The phone's New chat screen, opened.
Future<Phone> _phoneNewChat(WidgetTester tester, FakeDaemon fake) async {
  final phone = await startPhone(tester, fake, still: true);
  await tester.tap(find.bySemanticsLabel('New chat'));
  await tester.pumpAndSettle();
  return phone;
}

void main() {
  setUpAll(loadFonts);

  for (final (agent, title) in [
    ('pig', 'PiG'),
    ('codex', 'Codex'),
    ('ante', 'Ante'),
  ]) {
    testWidgets('Skills: $title, picked before, not installed now: no tab, '
        'the page on an installed agent', (tester) async {
      final fake = _skillsDaemon();
      uninstall(fake, agent);
      final d = await fake.connect(tester);
      d.skillsAgent = agent; // kept from a run when it was installed
      viewport(tester, const Size(1000, 860), ratio: 3);
      await tester.pumpWidget(
        themed(SkillsView(daemon: d, folder: '/Users/me/garden')),
      );
      await tester.pumpAndSettle();
      expect(_tabs(tester), isNot(contains(agent)));
      expect(find.text(title), findsNothing);
      expect(find.text('claude-tidy'), findsOneWidget);
      expect(
        fake.calls.whereType<ListSkillsRequest>().map((r) => r.agent).toSet(),
        {'claude'},
      );
      await closeView(tester, d);
    });

    testWidgets('Skills: $title removed while the app runs: the view lists '
        'the agents again as it opens, and its tab goes', (tester) async {
      final fake = _skillsDaemon();
      final d = await fake.connect(tester); // it was installed
      uninstall(fake, agent);
      d.skillsAgent = agent;
      viewport(tester, const Size(1000, 860), ratio: 3);
      await tester.pumpWidget(
        themed(SkillsView(daemon: d, folder: '/Users/me/garden')),
      );
      await tester.pumpAndSettle();
      expect(_tabs(tester), isNot(contains(agent)));
      expect(find.text('claude-tidy'), findsOneWidget);
      expect(fake.calls.whereType<ListSkillsRequest>().last.agent, 'claude');
      await closeView(tester, d);
    });

    testWidgets("the phone's New chat: $title, removed while the app runs, "
        'is not offered', (tester) async {
      final fake = FakeDaemon([]);
      final phone = await startPhone(tester, fake, still: true);
      uninstall(fake, agent); // after the phone heard of the agents
      await tester.tap(find.bySemanticsLabel('New chat'));
      await tester.pumpAndSettle();
      expect(find.text(title), findsNothing);
      expect(find.text('Claude'), findsOneWidget);
      await endPhone(tester, phone);
    });
  }

  // The daemon finds the agents after it has read a list of skills, so
  // the tabs follow the agents when they come, whichever is shown.
  for (final (change, name, title) in [
    ('removed', 'pig', 'PiG'),
    ('installed', 'codex', 'Codex'),
  ]) {
    testWidgets('Skills on Claude, $title $change while the app '
        'runs: its tab follows once the agents come, after the skills', (
      tester,
    ) async {
      final fake = _skillsDaemon();
      if (change == 'installed') uninstall(fake, name);
      final d = await fake.connect(tester);
      if (change == 'installed') {
        reinstall(fake, name);
      } else {
        uninstall(fake, name);
      }
      final held = Completer<ListAgentsResponse>();
      fake.on((input) => input is ListAgentsRequest ? held.future : null);
      d.skillsAgent = 'claude';
      viewport(tester, const Size(1000, 860), ratio: 3);
      await tester.pumpWidget(
        themed(SkillsView(daemon: d, folder: '/Users/me/garden')),
      );
      await tester.pumpAndSettle(); // the skills read, the agents not yet
      expect(find.text('claude-tidy'), findsOneWidget);
      expect(_tabs(tester).contains(name), change == 'removed');
      held.complete(ListAgentsResponse(agents: fake.agents));
      await tester.pumpAndSettle();
      expect(_tabs(tester).contains(name), change == 'installed');
      expect(find.text('claude-tidy'), findsOneWidget);
      expect(
        fake.calls.whereType<ListSkillsRequest>().map((r) => r.agent).toSet(),
        {'claude'},
      );
      await closeView(tester, d);
    });
  }

  testWidgets("the phone's New chat with no agent installed says so, and "
      'Start does nothing', (tester) async {
    final fake = FakeDaemon([]);
    // A daemon below API 186 has none built in.
    fake.agents = [
      for (final a in fake.agents)
        if (!a.builtIn) a,
    ];
    for (final a in [...fake.agents]) {
      uninstall(fake, a.name);
    }
    final phone = await _phoneNewChat(tester, fake);
    expect(find.text('No agent is installed on your computer.'), findsOne);
    expect(find.text('Claude'), findsNothing);
    await tester.scrollUntilVisible(
      find.text('Start'),
      200,
      scrollable: find.byType(Scrollable).first,
    );
    await tester.tap(find.text('Start'));
    await tester.pumpAndSettle();
    expect(fake.started, isEmpty);
    await endPhone(tester, phone);
  });

  // To look at (`make renders TEST=test/agent_gone_test.dart`): PiG gone,
  // then every agent (null).
  for (final (name, gone) in [
    ('pig_gone', {'pig'}),
    ('none', null),
  ]) {
    renderTest("the phone's New chat, $name", (tester) async {
      final fake = FakeDaemon([]);
      for (final a in [...fake.agents]) {
        if (gone?.contains(a.name) ?? true) uninstall(fake, a.name);
      }
      final phone = await _phoneNewChat(tester, fake);
      await render(tester, find.byType(MaterialApp), 'phone_new_chat_$name');
      await endPhone(tester, phone);
    });
  }

  // Skills on Claude once PiG's removal is heard, after the skills came.
  for (final tokens in [Tokens.dark, Tokens.light]) {
    final b = tokens.brightness;
    for (final width in [1700.0, 720.0]) {
      renderTest('Skills, PiG removed, ${width.toInt()} ${b.name}', (
        tester,
      ) async {
        final fake = _skillsDaemon();
        final d = await fake.connect(tester);
        uninstall(fake, 'pig');
        final held = Completer<ListAgentsResponse>();
        fake.on((input) => input is ListAgentsRequest ? held.future : null);
        d.skillsAgent = 'claude';
        viewport(tester, Size(width, 860));
        await tester.pumpWidget(
          themed(
            SkillsView(daemon: d, folder: '/Users/me/garden'),
            tokens: tokens,
            banner: false,
          ),
        );
        await tester.pumpAndSettle();
        held.complete(ListAgentsResponse(agents: fake.agents));
        await tester.pumpAndSettle();
        await render(
          tester,
          find.byType(MaterialApp),
          'skills_pig_gone_${width.toInt()}_${b.name}',
        );
        await closeView(tester, d);
      });
    }
  }
}
