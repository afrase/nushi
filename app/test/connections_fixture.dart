import 'package:connectrpc/connect.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

/// Deshi's connections as the daemon keeps them (internal/api/
/// connections.go), in memory: what Settings › Model providers asks, in
/// [asked], and each server's [says]. Put before a fake's own answer
/// ([over]).
class FakeConnections {
  new([List<Connection>? all]) : all = all ?? [];

  List<Connection> all;
  String problem = '';
  final asked = <Object>[];

  /// What a test of each connection finds; 12 models if it isn't here.
  final says = <String, TestConnectionResponse>{};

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
        connections: all.map((c) => c.deepCopy()),
        problem: problem,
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
      ..modelsUrl =
          '${base.isEmpty ? 'https://api.anthropic.com' : base}/v1/models'
      ..models = r.connection.typed.length;
    all = [
      for (final o in all)
        if (o.name == c.name) c else o,
      if (had == null) c,
    ];
    return c;
  }

  TestConnectionResponse _test(String name) {
    final said = says[name] ?? TestConnectionResponse(models: 12);
    final c = all.firstWhere((c) => c.name == name);
    if (said.models > 0) c.models = said.models;
    return said;
  }
}

/// A bakery's gateway with a stored key, and a garden's plain one whose key
/// is in the environment.
List<Connection> bakeryAndGarden() => [
  Connection(
    name: 'bakery',
    api: 'messages',
    baseUrl: 'https://models.bakery.example',
    modelsUrl: 'https://models.bakery.example/v1/models',
    hasKey: true,
    models: 12,
  ),
  Connection(
    name: 'garden',
    api: 'messages',
    baseUrl: 'http://10.0.0.4:4000',
    modelsUrl: 'http://10.0.0.4:4000/v1/models',
    keyEnv: 'GARDEN_KEY',
    models: 1,
    typed: [TypedModel(id: 'tomato-large')],
  ),
];
