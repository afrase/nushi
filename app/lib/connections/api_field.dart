import 'package:nushi/controls/menu.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';

/// The APIs a provider or a model can be asked over (`Connection.api`), by
/// their owners' names for them, and whose each is.
const _apis = [
  ('responses', 'Responses', 'OpenAI’s'),
  ('messages', 'Messages', 'Anthropic’s'),
  ('chat', 'Chat Completions', 'OpenAI’s older one, common on local servers'),
];

/// Picks the API of a provider, or with [provider], the provider's own, of one
/// of its models, called [of]: [api], or '' to leave it open. It keeps the
/// width of its widest name, so a pick moves nothing.
class ApiField extends StatelessWidget {
  const new(
    this.api, {
    required this.onPick,
    super.key,
    this.provider,
    this.of = '',
  });

  final String api;
  final String? provider;
  final String of;

  /// Off without one, as while the form saves.
  final ValueChanged<String>? onPick;

  /// What leaving it open is called: for a model of a provider with a chosen
  /// API that is the provider's, which the library doesn't look past.
  String get _open =>
      (provider ?? '').isEmpty ? 'Automatic' : 'As the provider';

  @override
  Widget build(BuildContext context) {
    final names = {
      '': _open,
      for (final (id, name, _) in _apis) id: name,
      // One of a newer daemon keeps its place.
      if (api.isNotEmpty && _apis.every((a) => a.$1 != api)) api: api,
    };
    final pick = onPick;
    return MenuField(
      tooltip: of.isEmpty ? 'API' : 'API of $of',
      entries: [
        if (pick != null)
          for (final MapEntry(key: id, value: name) in names.entries)
            MenuEntry(
              name,
              detail: switch (id) {
                '' when _open == 'Automatic' => 'Finds the one that works',
                _ => _apis.where((a) => a.$1 == id).firstOrNull?.$3 ?? '',
              },
              checked: id == api,
              onPick: () => pick(id),
            ),
      ],
      label: IndexedStack(
        alignment: AlignmentDirectional.centerStart,
        index: names.keys.toList().indexOf(api),
        children: [for (final n in names.values) Text(n)],
      ),
    );
  }
}
