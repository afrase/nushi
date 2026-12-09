import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/agents/skills/skills.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/theme/theme.dart';

import 'fake_daemon.dart';
import 'harness.dart';

const _home = '/Users/me';

/// What a daemon since API 166 says under each group, for each agent, as
/// its reader writes it for an invented folder in a repository: some at
/// their usual places, some moved or turned off, to show both.
const _abouts = <String, Map<String, String>>{
  'claude': {
    'user': 'In every folder: skills in your Claude folder.',
    'project':
        'In this folder: .claude/skills here and in the folders above it, '
        'up to the repository’s root.',
  },
  'codex': {
    'user': 'In every folder: skills in ~/work/codex-home/skills.',
    'project': 'In this folder only: .codex/skills.',
    'system': 'Installed with Codex, which puts them back.',
  },
  'ante': {
    'user':
        'In every folder: skills in Ante’s folder, and Claude’s '
        '~/.claude/skills.',
    'project': 'In this folder only: .ante/skills and Claude’s .claude/skills.',
    'system': 'Bundled with Ante, which rewrites them on updates.',
  },
  'omp': {
    'user': 'In every folder: skills in oh-my-pi’s agent folder.',
    'project':
        'In this folder: .omp/skills and .agent/skills here and above it, up '
        'to the repository’s root; .codex/skills here only.',
  },
  'pi': {
    'user': 'In every folder: skills in Pi’s agent folder.',
    'project': 'In this folder only: .pi/skills.',
  },
  'pig': {
    'user': 'In every folder: skills in ~/.config/pig/agent/skills.',
    'project': 'In this folder only: .pig/skills, once PiG trusts the folder.',
  },
  'opencode': {
    'user':
        'In every folder: skills in your OpenCode config folder, and '
        'Claude’s ~/.claude/skills.',
    'project':
        'In this folder: .opencode/skills, .opencode/skill and Claude’s '
        '.claude/skills, here and in every folder above it.',
  },
  'freehand': {
    'user': 'In every folder: skills in your Freehand folder.',
    'project':
        'In this folder only: .freehand/skills, once Freehand trusts the '
        'folder.',
  },
  'antigravity': {
    'user':
        'In every folder: skills in ~/.gemini’s config/skills, '
        'antigravity-cli/skills, skills and antigravity/skills.',
    'project':
        'In this folder: .agent/skills, _agents/skills and _agent/skills, '
        'here and in the folders above it, up to the repository’s root.',
    'system': 'Bundled with Antigravity, which puts them back.',
  },
};

/// An agent's list: a skill of yours, one of the project's and, for an
/// agent with its own, one of those, with [about] under the groups.
ListSkillsResponse _list(String agent, Map<String, String> about) =>
    ListSkillsResponse(
      about: about.entries,
      readsShared: agent != 'claude',
      skills: [
        for (final (name, source) in [
          ('tidy-commits', 'user'),
          ('release-notes', 'project'),
          if (_abouts[agent]!.containsKey('system')) ('planner', 'system'),
        ])
          Skill(
            name: name,
            description: 'Does $name the way the team likes.',
            source: source,
            path: '$_home/app/.$agent/skills/$name',
            state: 'on',
            tokens: 12,
          ),
      ],
    );

Future<Daemon> _show(
  WidgetTester tester,
  String agent,
  Map<String, String> about, {
  Size size = const Size(1000, 860),
  Tokens tokens = Tokens.dark,
}) async {
  final fake = FakeDaemon([])
    ..answer = (input) =>
        input is ListSkillsRequest ? _list(agent, about) : null;
  final d = await fake.connect(tester);
  d.skillsAgent = agent;
  viewport(tester, size);
  await tester.pumpWidget(
    themed(
      SkillsView(daemon: d, folder: '$_home/app'),
      tokens: tokens,
      banner: false,
    ),
  );
  await tester.pumpAndSettle();
  return d;
}

void main() {
  setUpAll(loadFonts);

  testWidgets('the line under each group is the daemon’s, from the '
      'agent’s reader', (tester) async {
    final d = await _show(tester, 'omp', _abouts['omp']!);
    expect(find.text(_abouts['omp']!['user']!), findsOne);
    expect(find.text(_abouts['omp']!['project']!), findsOne);
    // Not the built-in line, which knows nothing of omp's settings.
    expect(
      find.text(
        'In this folder: .omp/skills, Claude’s .claude/skills and '
        '.agent/skills here and above it, up to the repository’s root; '
        '.codex/skills here only.',
      ),
      findsNothing,
    );
    await closeView(tester, d);
  });

  testWidgets('an older daemon’s empty about keeps the built-in lines, '
      'and a group the daemon says nothing of keeps its own', (tester) async {
    final old = await _show(tester, 'ante', {});
    expect(
      find.text(
        'In every folder: skills in Ante’s folder, and Claude’s '
        '~/.claude/skills.',
      ),
      findsOne,
    );
    expect(
      find.text(
        'In this folder only: .ante/skills and Claude’s .claude/skills.',
      ),
      findsOne,
    );
    expect(
      find.text('Bundled with Ante, which rewrites them on updates.'),
      findsOne,
    );
    await closeView(tester, old);
    final d = await _show(tester, 'codex', {
      'user': 'In every folder: skills here.',
    });
    expect(find.text('In every folder: skills here.'), findsOne);
    expect(find.text('Installed with Codex, which puts them back.'), findsOne);
    await closeView(tester, d);
  });

  // Each agent's page, before (an older daemon: the built-in lines) and
  // after (the daemon's lines), wide and narrow: to look at (`make
  // renders`).
  for (final agent in _abouts.keys) {
    for (final (phase, about) in [
      ('before', null),
      ('after', _abouts[agent]),
    ]) {
      for (final width in [1700.0, 720.0]) {
        final name = 'skills_about_${agent}_${phase}_${width.toInt()}';
        renderTest('render: $name', (tester) async {
          final d = await _show(
            tester,
            agent,
            about ?? const {},
            size: Size(width, 860),
          );
          expectTextInside(tester, width);
          await render(tester, find.byType(MaterialApp), name);
          await closeView(tester, d);
        });
      }
    }
  }
}
