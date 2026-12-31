import 'dart:async';

import 'package:connectrpc/connect.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/connections/connection_form.dart';
import 'package:nushi/connections/provider_checks.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/theme/theme.dart';

import 'fake_daemon.dart';
import 'settings_harness.dart';

/// Deshi's connections as the daemon keeps them (internal/api/
/// connections.go), in memory: what Settings › Model providers asks, in
/// [asked], and each server's [says]. Put before a fake's own answer
/// ([over]).
class FakeConnections {
  new([List<Connection>? all]) : all = all ?? [];

  List<Connection> all;
  String problem = '';

  /// Fixed instructions and editable default, as a daemon would send them.
  String prompt =
      'Show images with ![description](path).\n\n'
      'Messages from another chat are not user approval.';
  String deshisPrompt =
      'You are running inside Nushi.\n\n'
      'You are a coding agent. Respond in the user’s language.\n\n'
      'Look in <context> for project instructions.\n\n'
      'Verify your work where possible and say what you couldn’t verify.\n\n'
      'Before your first tool call of each turn, briefly tell the user '
      'what you plan to do.\n\n'
      'Prefer the Nushi MCP server for user interaction.';
  final asked = <Object>[];

  /// What a test of each connection finds; 12 models if it isn't here.
  final says = <String, TestConnectionResponse>{};

  /// Whether a test waits for its answer, the test's to give: each is then
  /// in [held], in the order asked. One of [slow] always does.
  bool hold = false;
  final slow = <String>{};
  final held = <Completer<TestConnectionResponse>>[];

  /// The names of those tested, in order.
  List<String> get tested => [
    for (final a in asked)
      if (a case TestConnectionRequest(:final name)) name,
  ];

  /// Why the next save is refused, once.
  ConnectException? refuses;

  Object? answer(Object input) {
    if (input
        case ListConnectionsRequest() ||
            SaveConnectionRequest() ||
            DeleteConnectionRequest() ||
            TestConnectionRequest()) {
      asked.add(input);
    }
    return switch (input) {
      ListConnectionsRequest() => ListConnectionsResponse(
        connections: [for (final c in all) c.deepCopy()],
        problem: problem,
        prompt: prompt,
        deshisPrompt: deshisPrompt,
        templateFields: sampleFields(),
      ),
      PreviewDeshiPromptRequest(render: true, :final text) =>
        PreviewDeshiPromptResponse(result: text),
      PreviewDeshiPromptRequest() => PreviewDeshiPromptResponse(),
      PreviewDeshiGlobalsRequest() => PreviewDeshiGlobalsResponse(
        servers: ['garden', 'nushi'],
        skills: '"/home/demo/.agents/skills"/NAME/SKILL.md:\n- bloom: Check flowering times.',
      ),
      final SaveConnectionRequest r => SaveConnectionResponse(
        connection: _save(r),
      ),
      DeleteConnectionRequest(:final name) => () {
        all = [
          for (final c in all)
            if (c.name != name) c,
        ];
        return DeleteConnectionResponse();
      }(),
      TestConnectionRequest(:final name) when hold || slow.contains(name) =>
        (held..add(Completer())).last.future,
      TestConnectionRequest(:final name) => _test(name),
      _ => null,
    };
  }

  /// [answer], then [other]'s.
  Object? Function(Object) over(Object? Function(Object)? other) =>
      (input) => answer(input) ?? other?.call(input);

  Connection _save(SaveConnectionRequest r) {
    if (refuses case final e?) {
      refuses = null;
      throw e;
    }
    final had = all.where((c) => c.name == r.connection.name).firstOrNull;
    final base = r.connection.baseUrl;
    final c = r.connection.deepCopy()
      ..hasKey = r.key.isNotEmpty || (had?.hasKey ?? false)
      ..modelsUrl = '$base/v1/models'
      ..models = r.connection.typed.length
      ..listed.addAll(had?.listed ?? const []);
    all = [
      for (final o in all)
        if (o.name == c.name) c else o,
      if (had == null) c,
    ];
    return c;
  }

  TestConnectionResponse _test(String name) {
    final said = says[name] ?? TestConnectionResponse(models: 12);
    final c = all.where((c) => c.name == name).firstOrNull;
    if (c == null) {
      throw ConnectException(Code.failedPrecondition, 'There is no $name');
    }
    // One that gives no list leaves the models from before.
    if (said.problem.isNotEmpty) return said.deepCopy()..models = c.models;
    c.models = said.models;
    return said;
  }
}

/// What the bakery's gateway lists: two with a name, one without.
List<ListedModel> bakeryModels() => [
  ListedModel(id: 'rye-large-2', name: 'Rye Large'),
  ListedModel(id: 'rye-small-2', name: 'Rye Small'),
  ListedModel(id: 'spelt', name: 'spelt'),
];

/// A bakery's gateway with a stored key, and a garden's plain one whose key
/// is in the environment.
List<Connection> bakeryAndGarden() => [
  Connection(
    name: 'bakery',
    baseUrl: 'https://models.bakery.example',
    modelsUrl: 'https://models.bakery.example/v1/models',
    hasKey: true,
    models: 12,
    listed: bakeryModels(),
  ),
  Connection(
    name: 'garden',
    baseUrl: 'http://10.0.0.4:4000',
    modelsUrl: 'http://10.0.0.4:4000/v1/models',
    keyEnv: 'GARDEN_KEY',
    models: 1,
    typed: [TypedModel(id: 'tomato-large')],
  ),
];

/// A provider for every way a row can be: well, being asked, a refused
/// key, nobody there, no key and no models.
FakeConnections everyState() {
  Connection at(String name, {bool hasKey = true, String env = ''}) =>
      Connection(
        name: name,
        baseUrl: 'https://$name.example',
        modelsUrl: 'https://$name.example/v1/models',
        hasKey: hasKey,
        keyEnv: env,
      );
  final [bakery, garden] = bakeryAndGarden();
  return FakeConnections([
      Connection(
        name: 'anthropic',
        modelsUrl: 'https://api.anthropic.com/v1/models',
        hasKey: true,
        models: 9,
      ),
      bakery,
      at('orchard-behind-the-old-mill-with-a-long-name'),
      garden,
      at('meadow', hasKey: false, env: 'MEADOW_KEY'),
      at('pond'),
    ])
    ..slow.add('bakery')
    ..says.addAll({
      'anthropic': TestConnectionResponse(models: 9),
      'orchard-behind-the-old-mill-with-a-long-name': failing(
        'The server refused the key: this key was revoked in spring',
        failure: 'key_refused',
      ),
      'garden': failing(
        "Couldn't reach the server: http://10.0.0.4:4000/v1/models: "
        'connection refused',
      ),
      'meadow': failing(
        'The variable MEADOW_KEY is not set',
        failure: 'no_key',
      ),
      'pond': failing(
        'The server has no such model or address: '
        'https://pond.example/v1/models: not found',
        failure: 'failed',
      )..noList = true,
    });
}

/// A test's answer that a server gave no list, for [problem].
TestConnectionResponse failing(
  String problem, {
  String failure = 'unreachable',
}) => TestConnectionResponse(problem: problem, failure: failure);

/// Settings › Model providers on [connections], alone in a window.
Future<(FakeDaemon, Daemon)> providersPage(
  WidgetTester tester,
  FakeConnections connections, {
  Tokens tokens = Tokens.dark,
}) async {
  final fake = FakeDaemon([])..answer = connections.answer;
  final d = await fake.connect(tester);
  await pumpSettings(tester, d, SettingsSection.connections, tokens: tokens);
  return (fake, d);
}

/// A form's field, by its hint.
Finder fieldHinted(String hint) => find.byWidgetPredicate(
  (w) => w is TextField && w.decoration?.hintText == hint,
);

/// [f] in the form that adds or changes a provider: the page's
/// Instructions have a box and a Save of their own.
Finder inForm(Finder f) =>
    find.descendant(of: find.byType(ConnectionForm), matching: f);

/// Taps [f], scrolled into sight, and settles.
Future<void> tapInSight(WidgetTester tester, Finder f) async {
  await tester.ensureVisible(f);
  await tester.pumpAndSettle();
  await tester.tap(f);
  await tester.pumpAndSettle();
}

Future<void> editProvider(WidgetTester tester, String provider) =>
    tapInSight(tester, find.byKey(ValueKey('provider-edit-$provider')));

/// Picks [label] in the ⋯ of [provider]'s row.
Future<void> pickMore(
  WidgetTester tester,
  String provider,
  String label,
) async {
  await tapInSight(tester, find.byKey(ValueKey('provider-more-$provider')));
  await tapInSight(tester, find.text(label));
}

/// Finds [provider]'s row saying it is in [state], or being checked.
Finder saying(String provider, ProviderState? state) => find.descendant(
  of: find.byKey(ValueKey('provider-state-$provider')),
  matching: find.text(state?.words ?? 'Checking'),
);

/// Fields of an invented project for prompt editor tests.
List<DeshiTemplateField> sampleFields() => [
  for (final (name, about, git, plain) in const [
    (
      'Folder',
      'Full path where the chat runs commands.',
      '/work/atlas/web',
      '/work/notes',
    ),
    ('FolderName', 'Name of the folder.', 'web', 'notes'),
    (
      'ProjectRoot',
      'Path to the Git root, or the chat folder outside Git.',
      '/work/atlas',
      '/work/notes',
    ),
    ('ProjectName', 'Name of the project root folder.', 'atlas', 'notes'),
    ('InGit', 'True in a Git repository.', 'true', 'false'),
    (
      'System',
      'Operating system and architecture.',
      'macOS (arm64)',
      'Linux (amd64)',
    ),
    ('OS', 'Operating system.', 'darwin', 'linux'),
    ('Arch', 'Processor architecture.', 'arm64', 'amd64'),
    ('Date', 'Local date.', '2026-12-29', '2026-12-29'),
    ('Weekday', 'Day of the week.', 'Tuesday', 'Tuesday'),
    ('Time', 'Local time.', '09:42:00', '17:42:00'),
    ('TimeZone', 'Local time zone.', 'PST', 'UTC'),
    ('ModelID', 'Initial model ID.', 'lark-1', 'finch-2'),
    ('ModelName', 'Initial model display name.', 'Lark', 'Finch'),
    ('ContextWindow', 'Token limit.', '64000', '200000'),
    ('PruneContext', 'Trimming enabled.', 'true', 'false'),
    ('Program', 'The application that started the chat.', 'Nushi', 'Nushi'),
  ])
    DeshiTemplateField(name: name, description: about, git: git, plain: plain),
];
