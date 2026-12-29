part of 'pickers.dart';

/// Display labels for a multi-provider menu and its pill. Neither a provider
/// alias nor a shorter path should make distinct choices look the same.
class _ModelCatalog {
  new(List<ConfigValue> models) {
    final seen = <(String, String)>{};
    for (final v in models) {
      (groups[v.group] ??= []).add(v);
      final key = (v.group, shortModelName(v.name));
      if (!seen.add(key)) _repeated.add(key);
    }
  }

  final groups = <String, List<ConfigValue>>{};
  final _repeated = <(String, String)>{};

  String modelName(ConfigValue v) {
    final short = shortModelName(v.name);
    return _repeated.contains((v.group, short)) ? v.name : short;
  }

  /// Group names come from the agent, not from billing information.
  String providerName(String group) {
    final label = group.isEmpty ? 'Other models' : providerLabel(group);
    return groups.containsKey(label) ? group : label;
  }
}

Widget _mark(Tokens t, String group) => switch (group.toLowerCase()) {
  'chatgpt' || 'openai' => AgentMark('codex', color: t.toolAccent),
  'anthropic' => const AgentMark('claude'),
  'api.fireworks.ai' ||
  'fireworks' => Icon(Icons.flare, size: 15, color: t.inlineCodeText),
  _ => Icon(
    Icons.layers_outlined,
    size: 15,
    color: t.avatars[fnv1a32Units(group.codeUnits) % t.avatars.length],
  ),
};

/// Deshi qualifies IDs with a slash; Ante uses a unit separator (ADR 0151).
String _modelId(ConfigValue v) => v.value.replaceAll('\u001f', '/');

Widget _modelLabel(
  NushiTheme theme,
  ConfigOption? model,
  ConfigOption? effort,
  _ModelCatalog? catalog,
) {
  final t = theme.t;
  final selected = catalog != null && model != null
      ? model.values
            .where(
              (v) => v.value == (model.waits ? model.pending : model.current),
            )
            .firstOrNull
      : null;
  final text = Text.rich(
    TextSpan(
      children: [
        if (model != null)
          TextSpan(
            text: model.unpicked
                ? pickAModel
                : selected == null
                ? model.shownName
                : catalog!.modelName(selected),
            style: model.waits || model.unpicked
                ? theme.ui(t.accentInk, size: 13)
                : null,
          ),
        if (selected != null && selected.group.isNotEmpty)
          TextSpan(
            text: ', ${catalog!.providerName(selected.group)}',
            style: theme.ui(t.textMuted, size: 13),
          ),
        if (effort != null)
          TextSpan(
            text: '${model == null ? '' : '  '}${effort.shownName}',
            style: theme.ui(effort.waits ? t.accentInk : t.textMuted, size: 12),
          ),
      ],
    ),
  );
  if (selected == null) return text;
  return Row(
    mainAxisSize: MainAxisSize.min,
    spacing: 6,
    children: [
      _mark(t, selected.group),
      Flexible(child: text),
    ],
  );
}

// MenuAnchor leaves the cross axis unconstrained. Keep its 8-point margin
// and the panel's own padding inside the safe area, even at larger text sizes.
double _menuWidth(MediaQueryData media) => min(
  390,
  media.size.width - media.padding.horizontal - 2 * (8 + NushiTheme.menuPad),
);

/// The agent supplies both the note and its page for the current model,
/// independent of the provider being browsed. Only the link opens the page.
Widget _modelNote(
  BuildContext context,
  ConfigOption model,
  Uri page,
  VoidCallback close,
) {
  final theme = NushiTheme.of(context);
  return Container(
    constraints: BoxConstraints(maxWidth: _menuWidth(MediaQuery.of(context))),
    padding: const EdgeInsets.symmetric(horizontal: 10),
    child: Wrap(
      alignment: WrapAlignment.spaceBetween,
      crossAxisAlignment: WrapCrossAlignment.center,
      spacing: 10,
      children: [
        Text(model.note, style: theme.ui(theme.t.textMuted, size: 12)),
        IntrinsicWidth(
          child: Tap(
            onTap: () {
              close();
              return openLinkOrSay(context, page);
            },
            child: ConstrainedBox(
              constraints: const BoxConstraints(minHeight: 30),
              child: Row(
                mainAxisSize: MainAxisSize.min,
                spacing: 4,
                children: [
                  Flexible(
                    child: Text(
                      model.notePage.name,
                      style: theme.ui(theme.t.text, size: 12),
                    ),
                  ),
                  Icon(
                    Icons.north_east,
                    size: 13,
                    color: theme.t.textSecondary,
                  ),
                ],
              ),
            ),
          ),
        ),
      ],
    ),
  );
}
