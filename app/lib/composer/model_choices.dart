part of 'pickers.dart';

/// The model part of the menu for an agent with several providers. Its
/// filter stays put while the rows change. Effort and the active connection's
/// note belong to the menu, not to the provider being browsed.
class _ModelChoices extends StatefulWidget {
  const new({
    required this.model,
    required this.catalog,
    required this.top,
    required this.onPick,
  });

  final ConfigOption model;
  final _ModelCatalog catalog;
  final List<ConfigValue> top;
  final ValueChanged<ConfigValue> onPick;

  @override
  State<_ModelChoices> createState() => _ModelChoicesState();
}

class _ModelChoicesState extends State<_ModelChoices> {
  final _query = TextEditingController();
  final _field = FocusNode(debugLabel: 'model search');
  final _scroll = ScrollController();
  String? _provider;
  int? _at;
  bool _typing = false;
  _ModelRows? _matches;

  @override
  void initState() {
    super.initState();
    // Effort takes focus on hover. Its arrows and Enter still belong to it.
    FocusManager.instance.addEarlyKeyEventHandler(_digit);
  }

  @override
  void didUpdateWidget(_ModelChoices oldWidget) {
    super.didUpdateWidget(oldWidget);
    _matches = null;
  }

  @override
  void dispose() {
    FocusManager.instance.removeEarlyKeyEventHandler(_digit);
    _query.dispose();
    _field.dispose();
    _scroll.dispose();
    super.dispose();
  }

  void _show(String? provider) {
    setState(() {
      _provider = provider;
      _at = null;
      _matches = null;
      _typing = false;
    });
    if (_scroll.hasClients) _scroll.jumpTo(0);
    if (!TouchTargets.of(context)) _field.requestFocus();
  }

  void _clear() {
    _query.clear();
    _show(null);
  }

  // A click lets a search begin with a shortcut digit. On a phone the
  // browser gets the tap, so focus itself means a search.
  KeyEventResult _digit(KeyEvent e) {
    final typing = TouchTargets.of(context) ? _field.hasFocus : _typing;
    if (e is KeyDownEvent &&
        !typing &&
        _provider == null &&
        _query.text.isEmpty &&
        !HardwareKeyboard.instance.isMetaPressed &&
        !HardwareKeyboard.instance.isControlPressed &&
        !HardwareKeyboard.instance.isAltPressed) {
      final n = int.tryParse(e.character ?? '') ?? 0;
      if (n > 0 && n <= widget.top.length) {
        widget.onPick(widget.top[n - 1]);
        return KeyEventResult.handled;
      }
    }
    return KeyEventResult.ignored;
  }

  // Derive the rows from the field for both drawing and keys. Typing,
  // moving and pressing Enter can all happen before the next frame.
  _ModelRows get _rows {
    final groups = widget.catalog.groups;
    final query = _query.text.trim();
    if (query.isNotEmpty) {
      return _matches ??= _ModelRows([
        for (final v in widget.model.values)
          if (matchesWords(
            '${v.name} ${widget.catalog.modelName(v)} '
            '${v.value} ${_modelId(v)} ${v.description} '
            '${v.group} ${widget.catalog.providerName(v.group)}',
            query,
          ))
            v,
      ]);
    }
    if (groups[_provider] case final models?) {
      return _ModelRows(models, provider: _provider);
    }
    return _ModelRows(widget.top, providers: groups.keys.toList());
  }

  void _pick() {
    final rows = _rows;
    if (rows.count == 0) return;
    final at = rows.at(_at, widget.model.current);
    if (at < rows.choices.length) {
      widget.onPick(rows.choices[at]);
    } else {
      _show(rows.providers[at - rows.choices.length]);
    }
  }

  KeyEventResult _key(FocusNode _, KeyEvent e) {
    final rows = _rows;
    return pickKey(
      e,
      count: rows.count,
      at: rows.at(_at, widget.model.current),
      move: (to, by) {
        setState(() => _at = to);
        revealRowAt(_scroll, rows.index(to), _height);
      },
      pick: _pick,
      escape: !rows.home || _query.text.isNotEmpty ? _clear : null,
    );
  }

  double get _height => TouchTargets.of(context) ? TouchTargets.size : 30;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final model = widget.model;
    final groups = widget.catalog.groups;
    final rows = _rows;
    final choices = rows.choices;
    final provider = rows.provider;
    final home = rows.home;
    final at = rows.at(_at, model.current);
    final touch = TouchTargets.of(context);
    final height = _height;
    final media = MediaQuery.of(context);
    // Leave room for the search field, menu edges, effort and the plan note.
    final room =
        media.size.height -
        media.viewInsets.bottom -
        media.padding.vertical -
        media.textScaler.scale(180);
    // Hold the top edge still as the list narrows above the composer.
    final listHeight = min(
      room.clamp(height, 360.0),
      (widget.top.length + groups.length + 2) * height,
    );
    final recent = home && choices.isNotEmpty;
    // Give people time to scan the next row before the model ID covers it.
    final modelTips = TooltipTheme.of(context)
        .copyWith(waitDuration: const Duration(seconds: 1));

    Widget heading(String text, {bool line = false}) => Container(
      decoration: line
          ? BoxDecoration(
              border: Border(top: BorderSide(color: t.line)),
            )
          : null,
      padding: const EdgeInsets.symmetric(horizontal: 10),
      child: Align(
        alignment: Alignment.centerLeft,
        child: Text(
          text,
          style: theme.ui(t.textMuted, size: 11.5, weight: FontWeight.w600),
        ),
      ),
    );

    Widget row(BuildContext context, int position) {
      var i = position;
      if (recent) {
        if (i == 0) return heading('Quick picks');
        i--;
      }
      if (home && i >= choices.length) {
        if (i == choices.length) {
          return heading('Browse by provider', line: recent);
        }
        i--;
      }
      final lit = i == at && (_at != null || !home);
      if (i < choices.length) {
        final v = choices[i];
        return TooltipTheme(
          data: modelTips,
          child: _modelRow(
            theme,
            v,
            lit: lit,
            provider: provider == null,
            digit: home ? i + 1 : null,
          ),
        );
      }
      final name = rows.providers[i - choices.length];
      final items = groups[name]!;
      final queued =
          model.waits &&
          items.any((v) => v.value == model.pending && !choices.contains(v));
      return Tap(
        onTap: () => _show(name),
        tooltip: queued ? waitWords(model) : name,
        fill: lit ? t.hover : null,
        padding: const EdgeInsets.symmetric(horizontal: 10),
        child: Row(
          spacing: 8,
          children: [
            _mark(t, name),
            Expanded(
              child: Text(
                widget.catalog.providerName(name),
                style: theme.ui(t.text),
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
              ),
            ),
            if (queued)
              const NotePill(waitingPill, tone: NoteTone.accent, small: true),
            Text('${items.length}', style: theme.ui(t.textMuted, size: 12)),
            LineIcon.chevron.view(size: 14, color: t.textSecondary),
          ],
        ),
      );
    }

    return SizedBox(
      width: _menuWidth(media),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Focus(
            onKeyEvent: _key,
            skipTraversal: true,
            child: TextField(
              controller: _query,
              focusNode: _field,
              autofocus: !touch,
              autocorrect: !touch,
              selectAllOnFocus: false,
              style: theme.ui(t.text),
              onTap: () => _typing = true,
              onChanged: (_) => _show(null),
              onSubmitted: touch ? (_) => _pick() : null,
              decoration: InputDecoration(
                hintText: 'Search models or providers',
                border: InputBorder.none,
                prefixIcon: const Icon(Icons.search, size: 16),
                prefixIconConstraints: const BoxConstraints(minWidth: 30),
                suffixIconConstraints: const BoxConstraints(minWidth: 30),
                suffixIcon: _query.text.isEmpty
                    ? null
                    : IconTap(
                        Icons.close,
                        tooltip: 'Clear search',
                        onTap: _clear,
                      ),
              ),
            ).nativeOnPhone(context, inMenu: true),
          ),
          const Divider(height: 1),
          if (provider != null)
            Tap(
              onTap: _clear,
              tooltip: 'Back to quick picks',
              padding: const EdgeInsets.symmetric(horizontal: 10),
              child: SizedBox(
                height: height,
                child: Row(
                  spacing: 8,
                  children: [
                    LineIcon.chevronBack.view(size: 14, color: t.textSecondary),
                    _mark(t, provider),
                    Expanded(
                      child: Text(
                        widget.catalog.providerName(provider),
                        style: theme.ui(t.text, weight: FontWeight.w600),
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                      ),
                    ),
                    Text(
                      '${choices.length}',
                      style: theme.ui(t.textMuted, size: 12),
                    ),
                  ],
                ),
              ),
            ),
          SizedBox(
            height: provider == null || listHeight <= height
                ? listHeight
                : listHeight - height,
            child: rows.count == 0
                ? heading('No match')
                : ListView.builder(
                    controller: _scroll,
                    primary: false,
                    padding: EdgeInsets.zero,
                    itemExtent: height,
                    itemCount: rows.index(rows.count),
                    itemBuilder: row,
                  ),
          ),
        ],
      ),
    );
  }

  Widget _modelRow(
    NushiTheme theme,
    ConfigValue v, {
    required bool lit,
    required bool provider,
    required int? digit,
  }) {
    final t = theme.t;
    final checked = v.value == widget.model.current;
    final queued = widget.model.waits && v.value == widget.model.pending;
    return Tap(
      onTap: () => widget.onPick(v),
      selected: checked,
      fill: lit ? t.accentSoft : null,
      tooltip: [
        _modelId(v),
        if (v.description.isNotEmpty) v.description,
        if (queued) waitWords(widget.model),
      ].join('\n'),
      padding: const EdgeInsets.symmetric(horizontal: 10),
      child: Row(
        spacing: 8,
        children: [
          Expanded(
            child: Text(
              widget.catalog.modelName(v),
              style: theme.ui(t.text),
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
            ),
          ),
          if (queued)
            const NotePill(waitingPill, tone: NoteTone.accent, small: true),
          if (checked) Icon(Icons.check, size: 14, color: t.accentInk),
          if (provider) ...[
            _mark(t, v.group),
            SizedBox(
              width: 78,
              child: Text(
                widget.catalog.providerName(v.group),
                style: theme.ui(t.textSecondary, size: 12),
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
              ),
            ),
          ],
          if (digit != null)
            SizedBox(
              width: MediaQuery.textScalerOf(context).scale(12),
              child: Text(
                '$digit',
                textAlign: TextAlign.right,
                style: theme.ui(t.textMuted, size: 12),
              ),
            ),
        ],
      ),
    );
  }
}

/// Selectable rows, not including the two section headings.
class _ModelRows {
  const new(this.choices, {this.providers = const [], this.provider});

  final List<ConfigValue> choices;
  final List<String> providers;
  final String? provider;
  bool get home => providers.isNotEmpty;
  int get count => choices.length + providers.length;

  int at(int? cursor, String current) {
    final selected =
        cursor ?? (home ? choices.indexWhere((v) => v.value == current) : 0);
    return selected.clamp(0, count == 0 ? 0 : count - 1);
  }

  /// List position including headings, also the list length for [count].
  int index(int i) =>
      i +
      (home && choices.isNotEmpty ? 1 : 0) +
      (home && i >= choices.length ? 1 : 0);
}
