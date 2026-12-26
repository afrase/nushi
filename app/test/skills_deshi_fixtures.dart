import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

import 'fake_daemon.dart';
import 'harness.dart';

// Deshi's skills for the tests and renders of Settings › Skills: a bakery's
// site, invented, with a skill in every state that the daemon says, and the
// same shared ones as Codex and Claude have them.

const bakery = '/Users/me/bakery-site';
const _shared = '$bakery/.agents/skills';
const _yours = '/Users/me/.agents/skills';

/// Why Deshi can't use glaze, and why it doesn't use your proof here.
const noEnd = 'Not used: its front matter has no closing ---.';
const hidden = 'Not used here: ~/bakery-site/.agents/skills/proof comes first.';

/// A skill whose name is all that chats have room for.
const nameOnly = 'The list is full: chats get only its name.';

Skill _skill(
  String name,
  String description,
  String path, {
  List<SkillAgent> agents = const [],
  int tokens = 24,
}) => Skill(
  name: name,
  description: description,
  source: 'shared',
  path: '$path/$name',
  everywhere: path == _yours,
  tokens: tokens,
  agents: agents,
);

SkillAgent _on(String agent, [String state = 'on', String problem = '']) =>
    SkillAgent(agent: agent, state: state, problem: problem);

/// The shared rows, as [page]'s agent gets them: a problem of its own is the
/// row's, and one that no agent can use is only on Deshi's page.
List<Skill> bakeryShared(String page) => [
  for (final s in [
    _skill(
      'glaze',
      '',
      _shared,
      tokens: 2,
      agents: [_on('deshi', 'unusable', noEnd)],
    ),
    _skill(
      'icing',
      'Mixes the icing for a cake page. Use when a page has a cake.',
      _shared,
      agents: [_on('codex'), _on('deshi', 'unusable', noEnd)],
    ),
    _skill(
      'proof',
      'Checks a recipe page for wrong amounts. Use before a page is '
          'published.',
      _shared,
      agents: [_on('codex'), _on('deshi')],
    ),
    _skill(
      'scale',
      'Works out the amounts for more or fewer loaves.',
      _shared,
      agents: [_on('codex', 'off'), _on('deshi', 'model-only')],
    ),
    _skill(
      'crumb',
      'Says what went wrong with a loaf from a photo of its crumb.',
      _yours,
      agents: [_on('codex'), _on('deshi', 'off')],
    ),
    _skill(
      'pantry',
      'Lists what is in the pantry, with the date each bag was opened.',
      _yours,
      agents: [_on('codex'), _on('deshi', 'on', nameOnly)],
    ),
    _skill(
      'proof',
      'Checks any text for typing mistakes.',
      _yours,
      agents: [_on('codex'), _on('deshi', 'unusable', hidden)],
    ),
    _skill(
      'publish',
      'Puts a page online once you say so.',
      _yours,
      agents: [_on('codex'), _on('deshi', 'user-invocable-only')],
    ),
  ])
    if (s.agents.any((a) => a.agent == page || a.state != 'unusable'))
      s
        ..problem = [
          for (final a in s.agents)
            if (a.agent == page) a.problem,
        ].join(),
];

/// Why the daemon has no Delete for the skill at [path], one of Claude's.
String _claudes(String path) =>
    "Nushi moves $path to the Trash only on Claude's page, as it is in "
    "Claude's folder";

ListSkillsResponse bakerySkills(String agent) => switch (agent) {
  'deshi' => ListSkillsResponse(
    readsShared: true,
    about: {
      'user': 'In every folder: skills in Claude’s ~/.claude/skills.',
      'project': 'In this folder only: Claude’s .claude/skills.',
    }.entries,
    skills: [
      Skill(
        name: 'tidy',
        description: 'Sorts the photos of a page by the day they were taken.',
        source: 'user',
        path: '/Users/me/.claude/skills/tidy',
        state: 'on',
        tokens: 19,
        noTrash: true,
        trashWhy: _claudes('~/.claude/skills/tidy'),
      ),
      Skill(
        name: 'label',
        description: 'Writes the allergy label for a loaf.',
        source: 'project',
        path: '$bakery/.claude/skills/label',
        state: 'on',
        tokens: 14,
        noTrash: true,
        trashWhy: _claudes('~/bakery-site/.claude/skills/label'),
      ),
      Skill(
        name: 'oven',
        source: 'project',
        path: '$bakery/.claude/skills/oven',
        state: 'unusable',
        problem: noEnd,
        tokens: 2,
        noTrash: true,
        trashWhy: _claudes('~/bakery-site/.claude/skills/oven'),
      ),
      ...bakeryShared(agent),
    ],
  ),
  'codex' => ListSkillsResponse(
    readsShared: true,
    about: {
      'user': 'In every folder: skills in your Codex folder.',
      'project': 'In this folder only: .codex/skills.',
    }.entries,
    skills: bakeryShared(agent),
  ),
  _ => ListSkillsResponse(skills: bakeryShared(agent)),
};

/// The app with Settings › Skills open on [bakery], on [agent]'s page.
Future<(FakeDaemon, Daemon)> bakeryPage(
  WidgetTester tester,
  String agent, {
  Size size = const Size(1700, 1100),
  Brightness? brightness,
}) async {
  final fake = FakeDaemon([chat('c', 'deshi', 'Loaf page', folder: bakery)])
    ..answer = (input) => switch (input) {
      ListSkillsRequest(:final agent) => bakerySkills(agent),
      _ => null,
    };
  final d = await openApp(tester, fake, size: size, brightness: brightness);
  d.showSkills(bakery, agent: agent);
  await tester.pumpAndSettle();
  return (fake, d);
}
