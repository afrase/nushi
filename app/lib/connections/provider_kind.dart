import 'package:nushi/connections/chatgpt.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

/// What a model provider can be. The first two are a vendor's own server, whose
/// [address] is known, so a key is all the form asks for. Nothing else is told
/// apart: which API a model is asked over is found out, or chosen in the form.
enum ProviderKind {
  openai(
    'OpenAI',
    address: 'https://api.openai.com',
    variable: 'OPENAI_API_KEY',
  ),
  anthropic(
    'Anthropic',
    address: 'https://api.anthropic.com',
    variable: 'ANTHROPIC_API_KEY',
  ),
  gateway('Gateway or other server', variable: 'GATEWAY_API_KEY');

  new(this.title, {required this.variable, this.address = ''});

  /// What [c] is, by its address.
  factory of(Connection c) => at(c.baseUrl);

  /// What a server at [address] is; before API 190 an empty one was
  /// Anthropic's.
  static ProviderKind at(String address) {
    final root = address
        .trim()
        .toLowerCase()
        .replaceFirst(RegExp(r'/+$'), '')
        .replaceFirst(RegExp(r'/v1$'), '');
    if (root.isEmpty) return anthropic;
    return values.where((k) => k.address == root).firstOrNull ?? gateway;
  }

  final String title;

  /// Its server, where every one of the kind has the same; else empty.
  final String address;

  /// An example of a variable that has its key.
  final String variable;

  /// What it takes to add one, with a daemon that speaks all [apis] or only
  /// Anthropic's.
  String takes({required bool apis}) => switch (this) {
    openai || anthropic => 'An API key is all it takes.',
    gateway when apis =>
      'Works with OpenAI’s and Anthropic’s APIs, local servers too.',
    gateway => 'Works with Anthropic’s API, local servers too.',
  };
}

/// The address of [c]'s server, in full where an older daemon left it out.
String serverOf(Connection c) =>
    c.baseUrl.isEmpty ? ProviderKind.anthropic.address : c.baseUrl;

/// Where [c]'s server is, in short: its vendor's name, or its host.
String placeOf(Connection c) => switch (ProviderKind.of(c)) {
  _ when c.hasChatGpt() => planPlace(c),
  .gateway => switch (Uri.tryParse(c.baseUrl)?.authority) {
    final host? when host.isNotEmpty => host,
    _ => c.baseUrl,
  },
  final kind => kind.title,
};

/// The scheme, host and port of [address], which a key is kept for.
String originOf(String address) {
  final u = Uri.tryParse(address.trim());
  return u == null ? '' : '${u.scheme}://${u.host}:${u.port}';
}

/// A name for a provider at [address] that none of [taken] has: its vendor's,
/// or its host.
String nameFor(String address, Set<String> taken) {
  final kind = address.trim().isEmpty
      ? ProviderKind.gateway
      : ProviderKind.at(address);
  final host = (Uri.tryParse(address.trim())?.host ?? '')
      .replaceAll(RegExp('[^A-Za-z0-9.-]'), '')
      .replaceFirst(RegExp('^[^A-Za-z0-9]+'), '');
  final cut = host.length > 60 ? host.substring(0, 60) : host;
  final base = kind != .gateway
      ? kind.name
      : cut.isEmpty
      ? 'server'
      : cut;
  var name = base;
  for (var n = 2; taken.contains(name); n++) {
    name = '$base-$n';
  }
  return name;
}
