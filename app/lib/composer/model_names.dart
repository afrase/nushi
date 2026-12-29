import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

/// Provider labels for the picker and chat list. These are names the agent
/// supplies, not a guess about billing from the model's name.
String providerLabel(String group) => switch (group) {
  'chatgpt' => 'ChatGPT',
  'api.fireworks.ai' => 'Fireworks',
  'openai' => 'OpenAI',
  'anthropic' => 'Anthropic',
  _ => group,
};

final _account = RegExp(r'^accounts/[^/]+/(models|routers)/(.+)$');

/// Some catalogs only offer a path as the name. Keep the part that differs,
/// including the router distinction, and leave supplied display names alone.
String shortModelName(String name) {
  final match = _account.firstMatch(name);
  if (match == null) return name;
  return match[1] == 'routers' ? '${match[2]} (Router)' : match[2]!;
}

/// A chat can have only a saved ID, or no groups in a single-provider
/// catalog. Split only the agents' known qualifiers (ADR 0151): a slash
/// can also be part of the model ID itself.
String modelAndProvider(String agent, ConfigValue? model) {
  if (model == null || model.value.isEmpty) return '';
  final id = model.value;
  var provider = model.group;
  var name = model.name.isEmpty ? id : model.name;
  final at = switch (agent) {
    'deshi' || 'pi' || 'pig' || 'omp' || 'opencode' => id.indexOf('/'),
    'ante' => id.indexOf('\u001f'),
    _ => -1,
  };
  if (at > 0) {
    if (provider.isEmpty) provider = id.substring(0, at);
    // OpenCode qualifies the display name too.
    if (name == id ||
        agent == 'opencode' && name.startsWith(id.substring(0, at + 1))) {
      name = name.substring(at + 1);
    }
  }
  final short = shortModelName(name);
  return provider.isEmpty ? short : '$short via ${providerLabel(provider)}';
}
