part of 'pickers.dart';

/// A model and effort pill for callers without a live chat.
///
/// The first four rows favor recent models, then follow the agent's order.
/// If the current model would fall outside those four, it takes the last
/// slot. These rows exclude the agent's default option. Picking a model
/// here doesn't update the list of recent models.
class ModelMenu extends StatelessWidget {
  const new({
    required this.model,
    required this.onModel,
    required this.onEffort,
    super.key,
    this.label,
    this.effort,
    this.onClearEffort,
    this.empty = const [],
    this.below = const [],
    this.tooltip = '',
    this.onClose,
  });

  /// The available models and current choice. The choice can be absent
  /// from the list.
  final ConfigOption model;

  /// Receives the model's exact value, not its display name.
  final ValueChanged<String> onModel;

  /// Text to show in the pill instead of the model's name and provider.
  final String? label;

  /// The pill shows the current effort even when no levels are available.
  /// The Effort submenu appears only when the model lists levels.
  final ConfigOption? effort;

  /// Receives the selected effort's exact value.
  final ValueChanged<String> onEffort;

  /// Clears an explicit effort choice. Omit to hide **Clear effort**.
  final VoidCallback? onClearEffort;

  /// Rows to show in place of the models when the list is empty.
  final List<MenuEntry> empty;

  /// The last section of the menu, for notes and actions such as
  /// **Refresh models**.
  final List<MenuEntry> below;

  /// The tooltip for the combined pill.
  final String tooltip;

  /// Runs when the menu closes, even without a pick.
  final VoidCallback? onClose;

  @override
  Widget build(BuildContext context) => ValueListenableBuilder(
    valueListenable: recentModels,
    builder: (context, recent, _) => _pill(NushiTheme.of(context), recent),
  );

  Widget _pill(NushiTheme theme, List<String> recent) {
    final models = model.values;
    final catalog = models.any((v) => v.group != models.first.group)
        ? _ModelCatalog(models)
        : null;
    final top = _top(recent);
    final more = [
      if (catalog == null)
        for (final v in models)
          if (!top.contains(v)) v,
    ];
    final sections = [
      if (models.isEmpty)
        empty
      else if (catalog != null)
        [
          MenuEntry.row(
            (close) => _ModelChoices(
              model: model,
              catalog: catalog,
              top: top,
              onPick: (v) {
                close();
                onModel(v.value);
              },
            ),
          ),
        ]
      else
        _models(top),
      [
        if (effort case final effort? when effort.values.isNotEmpty)
          MenuEntry(
            'Effort',
            detail: effort.shownName,
            submenu: [
              for (final v in effort.values)
                MenuEntry(
                  v.name,
                  detail: v.description,
                  checked: v.value == effort.current,
                  onPick: () => onEffort(v.value),
                ),
              if (effort.note.isNotEmpty)
                MenuEntry.note(effort.note, detail: effort.noteMore),
            ],
          ),
        if (onClearEffort case final clear?)
          MenuEntry('Clear effort', onPick: clear),
        if (more.isNotEmpty) MenuEntry('More models', submenu: _models(more)),
      ],
      below,
    ].where((s) => s.isNotEmpty);
    return MenuField(
      pill: true,
      tooltip: tooltip,
      digits: catalog == null && top.isNotEmpty,
      onClose: onClose,
      entries: [
        for (final (i, section) in sections.indexed) ...[
          if (i > 0) MenuEntry.divider,
          ...section,
        ],
      ],
      label: _modelLabel(
        theme,
        label == null ? model : ConfigOption(current: label),
        (effort?.current ?? '').isEmpty ? null : effort,
        label == null ? catalog : null,
      ),
    );
  }

  List<ConfigValue> _top(List<String> recent) {
    final models = model.values.where((v) => !v.isDefault);
    final top = {
      for (final r in recent) ...models.where((v) => v.value == r),
      ...models,
    }.take(4).toList();
    final now = models.where((v) => v.value == model.current).firstOrNull;
    if (now != null && !top.contains(now)) top.last = now;
    return top;
  }

  List<MenuEntry> _models(List<ConfigValue> models) => [
    if (model.values.first.group case final group when group.isNotEmpty)
      MenuEntry.heading(providerLabel(group)),
    for (final v in models)
      MenuEntry(
        v.name,
        tooltip: v.description,
        checked: v.value == model.current,
        onPick: () => onModel(v.value),
      ),
  ];
}
