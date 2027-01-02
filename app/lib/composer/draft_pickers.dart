import 'dart:async';

import 'package:nushi/agents/agent_mark.dart';
import 'package:nushi/agents/agents.dart';
import 'package:nushi/composer/draft_choices.dart';
import 'package:nushi/composer/local_drafts.dart';
import 'package:nushi/composer/model_names.dart';
import 'package:nushi/composer/pickers.dart' show ModelMenu;
import 'package:nushi/controls/menu.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/theme/theme.dart';

/// Agent and model menus for one desktop draft.
///
/// The widget creates and loads [DraftChoices] on mount and disposes it on
/// unmount. Picks change only [local]. The editor contacts a provider only
/// when the user chooses **Refresh models**.
class DraftPickers extends StatefulWidget {
  const new({
    required this.daemon,
    required this.local,
    super.key,
    this.onClose,
  });

  /// The local daemon that supplies options for this draft.
  final Daemon daemon;

  /// The draft that keeps the user's picks across changes of agent.
  final LocalDraft local;

  /// Runs when either menu closes, even without a pick.
  final VoidCallback? onClose;

  @override
  State<DraftPickers> createState() => _DraftPickersState();
}

class _DraftPickersState extends State<DraftPickers> {
  late final LocalDraft _local = widget.local;
  late final _choices = DraftChoices(widget.daemon, _local);
  late final _shown = Listenable.merge([_choices, agentList]);

  @override
  void initState() {
    super.initState();
    unawaited(_choices.load());
  }

  @override
  void dispose() {
    _choices.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: _shown,
    builder: (context, _) {
      final agent = _local.agent.value;
      final settled = _choices.options != null || !_choices.loading;
      return Row(
        children: [
          Flexible(child: _agentPill(context, agent)),
          if (agent.isNotEmpty && (settled || _local.model.value.isNotEmpty))
            Flexible(child: _modelPill()),
        ],
      );
    },
  );

  Widget _agentPill(BuildContext context, String agent) {
    final theme = NushiTheme.of(context);
    return MenuField(
      pill: true,
      tooltip: 'Agent',
      onClose: widget.onClose,
      entries: [
        for (final a in knownAgents.values)
          if (installed(a))
            MenuEntry(
              agentTitle(a.name),
              detail: a.ready ? '' : a.problem,
              muted: !a.ready,
              mark: AgentMark(a.name, size: 16),
              checked: a.name == agent,
              onPick: () => _local.pickAgent(a.name),
            ),
      ],
      label: agent.isEmpty
          ? Text('Pick an agent', style: theme.ui(theme.t.accentInk, size: 13))
          : Row(
              mainAxisSize: MainAxisSize.min,
              spacing: 6,
              children: [
                AgentMark(agent),
                Flexible(child: Text(agentTitle(agent))),
              ],
            ),
    );
  }

  Widget _modelPill() {
    final options = _choices.options;
    final models = options?.models ?? const <DraftModel>[];
    final model = _choices.model;
    final needsPick =
        options != null &&
        (options.providers.isNotEmpty ||
            options.state == DraftOptionsState.DRAFT_OPTIONS_STATE_NEEDS_SETUP);
    final missing = model.isNotEmpty && _choices.selected == null
        ? model.replaceAll('\u001f', '/')
        : null;
    final effort = _effort(models);
    final cantTake =
        _local.effort.value.isNotEmpty &&
        !effort.values.any((v) => v.value == _local.effort.value);
    final hasEffort = effort.current.isNotEmpty || effort.values.isNotEmpty;
    return ModelMenu(
      tooltip: hasEffort ? 'Model, Effort' : 'Model',
      label: model.isEmpty && !needsPick ? 'Agent default' : missing,
      model: ConfigOption(
        current: model,
        values: [
          for (final m in models)
            ConfigValue(
              value: m.value,
              name: m.name,
              description: m.description,
              group: m.group.isEmpty ? m.provider : m.group,
              isDefault: m.isDefault,
            ),
        ],
      ),
      onModel: (v) => _local.model.value = v,
      effort: hasEffort ? effort : null,
      onEffort: (v) => _local.effort.value = v,
      onClearEffort: cantTake ? () => _local.effort.value = '' : null,
      empty: _noModels(options),
      below: [
        if (missing != null && models.isNotEmpty)
          MenuEntry.note('$missing isn’t on this list.'),
        if (_choices.loadError != null) ...[
          MenuEntry.note(
            'Couldn’t load models.',
            detail: _choices.stale ? 'Some models may be out of date.' : '',
          ),
          MenuEntry('Try again', onPick: _load, running: ''),
        ] else if (_choices.stale)
          const MenuEntry.note('Some models may be out of date.'),
        if (_choices.supported) ..._refreshRows(options),
      ],
      onClose: widget.onClose,
    );
  }

  ConfigOption _effort(List<DraftModel> models) {
    final selected = _choices.selected;
    final now = _choices.effort;
    final effort = selected != null && selected.hasEffort()
        ? selected.effort.deepCopy()
        : ConfigOption();
    final named = [
      effort,
      for (final m in models) m.effort,
    ].expand((o) => o.values).where((v) => v.value == now).firstOrNull;
    final listed = effort.values.any((v) => v.value == now);
    return effort..current = listed ? now : named?.name ?? now;
  }

  List<MenuEntry> _noModels(GetDraftOptionsResponse? options) =>
      switch (options?.state) {
        .DRAFT_OPTIONS_STATE_NEEDS_SETUP when options!.providers.isEmpty => [
          const MenuEntry.note('Add a provider in Settings › Model providers.'),
        ],
        .DRAFT_OPTIONS_STATE_NEEDS_SETUP ||
        .DRAFT_OPTIONS_STATE_KNOWN => [const MenuEntry.note('No models yet')],
        _ => [
          MenuEntry(
            'Agent default',
            checked: _local.model.value.isEmpty,
            onPick: () => _local.model.value = '',
          ),
          if (_choices.loadError == null)
            const MenuEntry.note('Nushi will check this when you send.'),
        ],
      };

  List<MenuEntry> _refreshRows(GetDraftOptionsResponse? options) {
    final providers = options?.providers ?? const <String>[];
    final listed = {...?options?.models.map((m) => m.provider)};
    String name(String provider) {
      final label = providerLabel(provider);
      return providers.contains(label) ? provider : label;
    }

    MenuEntry refresh(String provider, String label, String detail) {
      final running = 'Refreshing models from ${name(provider)}…';
      return _choices.refreshing(provider)
          ? loadingEntry(running)
          : MenuEntry(
              label,
              detail: detail,
              running: running,
              onPick: () => _refresh(provider, name(provider)),
            );
    }

    return [
      for (final p in providers)
        if (_choices.problem(p) != null)
          MenuEntry.note('Couldn’t refresh models from ${name(p)}.'),
      if (providers.length == 1)
        refresh(providers.single, 'Refresh models', name(providers.single))
      else if (providers.isNotEmpty)
        MenuEntry(
          'Refresh models',
          submenu: [
            for (final p in providers)
              refresh(p, name(p), listed.contains(p) ? '' : 'No models yet'),
          ],
        ),
    ];
  }

  Future<void> _load() async {
    final toasts = Toasts.maybeOf(context);
    await _choices.load();
    if (!mounted || _choices.loadError == null) return;
    showFailure(toasts, 'Couldn’t load models.', replace: true);
  }

  Future<void> _refresh(String provider, String name) async {
    final toasts = Toasts.maybeOf(context);
    await _choices.refresh(provider);
    if (!mounted || _choices.problem(provider) == null) return;
    showFailure(toasts, 'Couldn’t refresh models from $name.', replace: true);
  }
}
