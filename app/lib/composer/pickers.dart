import 'package:nushi/composer/config_menus.dart';
import 'package:nushi/composer/config_picks.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/markdown/markdown.dart' show webLink;
import 'package:nushi/settings/settings.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/web/web_page.dart' show openLinkOrSay;

/// The agent's config options in the prompt box's row (ADR 0111), without
/// labels, as in Claude Code, each a quiet pill with a ▾: the mode's value
/// (`Auto`), then the model menu (`Opus 5.5  High`): four models, the ones
/// picked last first, then the agent's first (1–4 pick them), Effort ▸,
/// and More models ▸ with the rest; then a "⋯" menu with every option that
/// isn't mode, model or effort (fast mode, agent, Ultracode, ...), and
/// "Ultracode" while that is on. In a narrow row the two values are cut
/// short before anything leaves it.
///
/// [onClose] runs when a menu closes (the composer takes the focus back).
/// A pick shows in its pill at once ([picks], ADR 0153), its call's error
/// as the menu's pick shows one. A change that waits for the agent to be
/// done (`ConfigOption.pending`, ADR 0060) shows as the value it will be
/// in the accent's ink, a clock in its pill's ▾'s place and its tooltip
/// saying when; in the menu its row has a Queued pill, the check staying
/// on the value in force, which cancels the wait. One of ⋯'s waits as a
/// note after it, as Ultracode shows while on.
/// With no model picked yet the model's pill says so in the accent's ink
/// ([pickAModel]); [menus] opens the pills' menus from elsewhere. An agent
/// whose models come from connections has the way there while it has none
/// ([onConnections]). A model of the same name as another provider's has its
/// provider after it. What an option's menu has to say of its values
/// ([ConfigOption.note]) is at its foot, with the page that goes with it.
class Pickers extends StatelessWidget {
  const new({
    required this.options,
    required this.onPick,
    required this.picks,
    super.key,
    this.onClose,
    this.menus,
    this.onConnections,
  });

  final ConfigMenus? menus;
  final VoidCallback? onConnections;

  /// The options as the daemon says them; [picks] puts what's being
  /// picked in their place.
  final List<ConfigOption> options;
  final Future<void> Function(String configId, String value) onPick;
  final ConfigPicks picks;
  final VoidCallback? onClose;

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: picks,
    builder: (context, _) => _pills(context, picks.shown(options)),
  );

  Widget _pills(BuildContext context, List<ConfigOption> options) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    ConfigOption? of(String category) =>
        options.where((o) => o.category == category).firstOrNull;
    final (:mode, :model, :effort, :rest) = ConfigMenus.pills(options);
    final ultracode = of('ultracode');

    List<MenuEntry> note(ConfigOption o) => [
      if (o.note.isNotEmpty) MenuEntry.note(o.note, detail: o.noteMore),
      if (webLink(o.notePage.id) case final page?)
        MenuEntry(
          o.notePage.name,
          onPick: () => openLinkOrSay(context, page),
          running: '', // the browser shows it
        ),
    ];

    /// [values] of [o] (all of them by default) under their groups' names,
    /// each description on its row, or with [tips] as its tooltip. A list with
    /// a filter has no headings, so each row says its group.
    List<MenuEntry> rows(
      ConfigOption o, {
      List<ConfigValue>? values,
      bool tips = false,
    }) {
      String? group;
      final all = values ?? o.shownValues;
      final bare =
          all.length > menuFilterPast &&
          o.shownValues.any((v) => v.group != all.first.group);
      return [
        for (final v in all) ...[
          if (v.group.isNotEmpty && v.group != group)
            MenuEntry.heading(group = v.group),
          MenuEntry(
            v.name,
            detail: bare
                ? v.group
                : tips
                ? ''
                : v.description,
            tooltip: v.value == o.pending
                ? waitWords(o)
                : tips
                ? v.description
                : '',
            pill: v.value == o.pending ? waitingPill : '',
            pillTone: NoteTone.accent,
            checked: v.value == o.current,
            onPick: () => picks.pick(o.id, v.value, () async {
              await onPick(o.id, v.value);
              if (o == model) {
                recentModels.value = [
                  v.value,
                  ...recentModels.value.where((r) => r != v.value),
                ].take(20).toList();
              }
            }),
            // The pill shows it at once: no toast.
            running: '',
          ),
        ],
        // Part of the values goes without: the note is about all of them.
        if (values == null) ...note(o),
      ];
    }

    // A submenu's row has the pill while a value of it waits: More
    // models' only when the waiting model is one of its own.
    MenuEntry submenu(String name, ConfigOption o, [List<ConfigValue>? vs]) {
      final waits =
          o.waits && (vs == null || vs.any((v) => v.value == o.pending));
      return MenuEntry(
        name,
        detail: vs == null ? o.shownName : '',
        pill: waits ? waitingPill : '',
        pillTone: NoteTone.accent,
        tooltip: waits ? waitWords(o) : '',
        submenu: rows(o, values: vs, tips: o == model),
      );
    }

    // Four models: those picked last, the last first, then the agent's
    // first, skipping its "use the default"; the rest (that one included)
    // under More models.
    final models = model == null ? <ConfigValue>[] : model.shownValues;
    final picked = [
      for (final r in recentModels.value)
        ?models.where((v) => v.value == r && !v.isDefault).firstOrNull,
    ];
    var top = [
      ...picked,
      ...models.where((v) => !v.isDefault && !picked.contains(v)),
    ].take(4).toList();
    // Each group's together (a connection's), so it has one heading.
    top = [
      for (final group in {for (final v in models) v.group})
        ...top.where((v) => v.group == group),
    ];
    final more = [
      for (final v in models)
        if (!top.contains(v)) v,
    ];
    return Row(
      children: [
        if (mode != null)
          Flexible(
            child: MenuField(
              pill: true,
              waiting: mode.waits,
              tooltip: mode.waits
                  ? waitWords(mode)
                  : mode.description.isEmpty
                  ? mode.name
                  : mode.description,
              onClose: onClose,
              controller: menus?.mode,
              entries: rows(mode),
              label: Text(
                mode.shownName,
                style: mode.waits ? theme.ui(t.accentInk, size: 13) : null,
              ),
            ),
          ),
        if (model != null || effort != null)
          Flexible(
            child: MenuField(
              pill: true,
              waiting: (model?.waits ?? false) || (effort?.waits ?? false),
              tooltip: [
                for (final o in [?model, ?effort])
                  if (o.waits) waitWords(o),
              ].join('\n').ifEmpty([?model?.name, ?effort?.name].join(', ')),
              onClose: onClose,
              digits: true,
              controller: menus?.model,
              entries: [
                if (model != null) ...rows(model, values: top, tips: true),
                if (model != null && models.isEmpty && model.unpicked) ...[
                  const MenuEntry.note('No models yet'),
                  if (onConnections case final open?)
                    MenuEntry('Add a model provider…', onPick: open),
                ],
                if (model != null && effort != null) MenuEntry.divider,
                if (effort != null) submenu('Effort', effort),
                if (model != null && more.isNotEmpty)
                  submenu('More models', model, more),
                if (model != null && model.note.isNotEmpty) ...[
                  MenuEntry.divider,
                  ...note(model),
                ],
              ],
              label: Text.rich(
                TextSpan(
                  children: [
                    if (model != null)
                      TextSpan(
                        text: model.unpicked ? pickAModel : model.shownName,
                        style: model.waits || model.unpicked
                            ? theme.ui(t.accentInk, size: 13)
                            : null,
                      ),
                    if (model != null && model.shownGroup.isNotEmpty)
                      TextSpan(
                        text: ', ${model.shownGroup}',
                        style: theme.ui(t.textMuted, size: 13),
                      ),
                    if (effort != null)
                      TextSpan(
                        text: '${model == null ? '' : '  '}${effort.shownName}',
                        style: theme.ui(
                          effort.waits ? t.accentInk : t.textMuted,
                          size: 12,
                        ),
                      ),
                  ],
                ),
              ),
            ),
          ),
        if (rest.isNotEmpty)
          MenuIcon.line(
            LineIcon.more,
            tooltip: [for (final o in rest) o.name].join(', '),
            onClose: onClose,
            controller: menus?.rest,
            entries: [for (final o in rest) submenu(o.name, o)],
          ),
        for (final o in rest)
          if (o.waits)
            _WaitNote(o)
          else if (o == ultracode && o.current == 'true')
            Padding(
              padding: const EdgeInsets.only(left: 6),
              child: tooltip(
                context,
                o.description,
                Text(
                  'Ultracode',
                  maxLines: 1,
                  softWrap: false,
                  style: theme.ui(t.accentInk, size: 12),
                ),
              ),
            ),
      ],
    );
  }
}

/// What the box and the model's pill say while the chat has no model.
const pickAModel = 'Pick a model';

/// The pill a menu's row of a waiting value has: the change is queued
/// (the glossary's Queued change), not the chat waiting on you.
const waitingPill = 'Queued';

/// When [o]'s waiting change happens, as its tooltips say it: "Effort
/// changes to High once the agent is done", true of a turn and of a step
/// on the session alike; Ultracode's waits for the agent's background
/// work and side chats too, since it restarts it.
String waitWords(ConfigOption o) {
  final when = o.category == 'ultracode'
      ? 'once the agent is done: no turn, background task or side chat '
            'running'
      : 'once the agent is done';
  if (o.type == 'boolean') {
    return '${o.name} turns ${o.pending == 'true' ? 'on' : 'off'} $when';
  }
  return '${o.name} changes to ${o.nameOf(o.pending)} $when';
}

/// One of ⋯'s options whose change waits, after it: a clock and the
/// option's name in the accent's ink, its waiting value after it (struck
/// through, for Ultracode turning off, whose name alone shows while on).
class _WaitNote extends StatelessWidget {
  const new(this.o);

  final ConfigOption o;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final ultracode = o.category == 'ultracode';
    final style = theme.ui(t.accentInk, size: 12);
    return Padding(
      padding: const EdgeInsets.only(left: 6),
      child: tooltip(
        context,
        waitWords(o),
        Row(
          mainAxisSize: MainAxisSize.min,
          spacing: 3,
          children: [
            Icon(Icons.schedule, size: 13, color: t.accentInk),
            Text(
              ultracode ? o.name : '${o.name} ${o.shownName}',
              maxLines: 1,
              softWrap: false,
              style: ultracode && o.pending == 'false'
                  ? style.copyWith(
                      decoration: TextDecoration.lineThrough,
                      decorationColor: t.accentInk,
                    )
                  : style,
            ),
          ],
        ),
      ),
    );
  }
}

/// What an agent's option and its values are called, wherever they show.
extension ConfigNames on ConfigOption {
  /// Its values as they're picked; a boolean's are On and Off.
  List<ConfigValue> get shownValues => type == 'boolean'
      ? [
          ConfigValue(value: 'true', name: 'On'),
          ConfigValue(value: 'false', name: 'Off'),
        ]
      : values;

  /// [value]'s name, or the value itself when the agent doesn't list it
  /// (a model id set elsewhere).
  String nameOf(String value) =>
      shownValues.where((v) => v.value == value).firstOrNull?.name ?? value;

  /// The current value's name.
  String get currentName => nameOf(current);

  /// Whether it has no value yet: a new chat's model, for an agent with no
  /// default of its own (deshi).
  bool get unpicked => current.isEmpty && pending.isEmpty;

  /// Whether a change of it waits for the agent (ADR 0060).
  bool get waits => pending.isNotEmpty;

  /// The name its pill shows: the waiting value's, else the current's.
  String get shownName => nameOf(waits ? pending : current);

  /// The group of the value its pill shows, a model's provider, when another
  /// group has one of the same name; else empty.
  String get shownGroup {
    final value = waits ? pending : current;
    final v = values.where((v) => v.value == value).firstOrNull;
    return v != null &&
            values.any((o) => o.name == v.name && o.group != v.group)
        ? v.group
        : '';
  }
}

extension on String {
  String ifEmpty(String other) => isEmpty ? other : this;
}
