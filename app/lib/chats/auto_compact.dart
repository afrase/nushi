import 'dart:async' show FutureOr;

import 'package:nushi/chats/context_report.dart' show fineTokens;
import 'package:nushi/chats/panel_widgets.dart' show PanelType;
import 'package:nushi/controls/menu.dart';
import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/theme/theme.dart';

/// The daemon API whose GetContextUsage says the agent's auto-compact
/// window ([AutoCompact]); below it the Context card has no row for it.
const autoCompactApi = 174;

/// The sizes the menu offers, largest first, as Claude Code's own menu:
/// a model whose whole window is smaller ([AutoCompact.limit]) is offered
/// none above it.
const autoCompactSizes = [1000000, 500000, 400000, 300000];

/// The Auto choice's words: "Auto (400k)" with what Claude's own pick
/// gives the model, plain "Auto" when it didn't say.
String autoLabel(AutoCompact a) =>
    a.autoWindow > 0 ? 'Auto (${fineTokens(a.autoWindow.toInt())})' : 'Auto';

/// What the button reads: Claude's own pick as [autoLabel], a chosen size
/// in the card's header's style ("300k", "1M"), or "Off".
String autoCompactLabel(AutoCompact a) => !a.enabled
    ? 'Off'
    : a.auto
    ? autoLabel(a)
    : fineTokens(a.window.toInt());

/// The words for [n] tokens as `/autocompact` takes them: "300k", "1m".
String autoCompactArg(int n) => fineTokens(n).toLowerCase();

/// One row of the menu: its words, the value `/autocompact` is sent,
/// whether it's the window now, and whether it's Claude's own pick (its
/// "Recommended" pill).
typedef AutoCompactChoice = ({
  String label,
  String arg,
  bool checked,
  bool auto,
});

/// The menu's rows for [a]: Auto, then each of [autoCompactSizes] the
/// model can take, and a size chosen elsewhere that isn't one of them
/// (typed in a terminal) as its own checked row, in size order, so the
/// menu always shows the window Claude reports.
List<AutoCompactChoice> autoCompactChoices(AutoCompact a) {
  final limit = a.limit.toInt();
  final chosen = a.auto ? null : a.window.toInt();
  final sizes = {
    for (final n in autoCompactSizes)
      if (limit == 0 || n <= limit) n,
    ?chosen,
  }.toList()..sort((x, y) => y.compareTo(x));
  return [
    (label: autoLabel(a), arg: 'auto', checked: a.auto, auto: true),
    for (final n in sizes)
      (
        label: fineTokens(n),
        arg: autoCompactArg(n),
        checked: n == chosen,
        auto: false,
      ),
  ];
}

/// Why the button takes no pick now, as its tooltip says it; null when
/// it does. [busy]: the chat's turn runs. Off goes first: then no window
/// is used, whatever sets it.
String? autoCompactGate(AutoCompact a, {required bool busy}) =>
    autoCompactHeld(a) ?? (busy ? 'Works while the chat is idle' : null);

/// Why the button takes no pick whatever the chat does: auto-compact is
/// off, the environment holds the window, or the model's whole window is
/// below every size, so Auto is the menu's only row. Null when none holds.
String? autoCompactHeld(AutoCompact a) => switch (a) {
  _ when !a.enabled =>
    "Auto-compact is off: Claude's /config in a terminal, or "
        'DISABLE_AUTO_COMPACT',
  _ when a.fixedBy == 'env' =>
    "Set by CLAUDE_CODE_AUTO_COMPACT_WINDOW in the agent's environment",
  _ when autoCompactChoices(a).length == 1 =>
    "No other size to pick: this model's whole window is "
        '${fineTokens(a.limit.toInt())}',
  _ => null,
};

/// Whether [a] is the window [pick] (a sent value: "300k", "auto") asked
/// for.
bool pickKept(String pick, AutoCompact a) => pick == 'auto'
    ? a.auto
    : !a.auto && autoCompactArg(a.window.toInt()) == pick;

/// Claude's reply to the last `/autocompact [pick]` in [items], which
/// says in its words what kept another window ("…but a higher-priority
/// override is active (250k tokens)"); null when the transcript hasn't it.
String? pickReply(List<Item> items, String pick) {
  final sent = items.lastIndexWhere(
    (i) =>
        i.kind == ItemKind.ITEM_KIND_USER_MESSAGE &&
        i.text.trim() == '/autocompact $pick',
  );
  if (sent < 0) return null;
  final reply = items
      .skip(sent + 1)
      .where((i) => i.kind == ItemKind.ITEM_KIND_AGENT_MESSAGE)
      .lastOrNull
      ?.text
      .trim();
  return reply == null || reply.isEmpty ? null : reply;
}

/// What the row says about itself: when Claude summarizes, and that the
/// pick is Claude's own setting, kept for the model.
const autoCompactTip =
    'When Claude summarizes the conversation. Claude keeps the pick for '
    'this model in its own settings, so new chats and the terminal use it '
    'too';

/// The trade a lower window makes, under the row.
const autoCompactHelp = 'Lower is cheaper per turn but summarizes sooner.';

/// The Context card's auto-compact row, as Claude Code's widget has it
/// under its bar: "Auto-compact at" and a menu button with the window
/// ([auto]), then a muted line on the trade (not while the window can't
/// be changed here: [autoCompactHeld]). Without [auto] (not asked yet in
/// this run) the button's place is a skeleton of its size, or [waiting]'s
/// words when the ask waits on a message (asleep). [stale]: the model
/// changed and its window is being asked, a skeleton too. [picking]: a
/// pick was sent and the card waits for Claude's answer, the button's
/// spinner beside its words, its size kept. [onPick] sends a choice's
/// value.
class AutoCompactRow extends StatelessWidget {
  const new({
    required this.auto,
    required this.onPick,
    super.key,
    this.busy = false,
    this.waiting,
    this.stale = false,
    this.picking = false,
  });

  final AutoCompact? auto;
  final bool busy;
  final String? waiting;
  final bool stale;
  final bool picking;
  final FutureOr<void> Function(String arg) onPick;

  /// The button's widest words, so it keeps one width whatever it reads.
  static const _room = ['Auto (999.9k)', 'Off'];

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Row(
          spacing: 12,
          children: [
            Expanded(
              child: Text(
                'Auto-compact at',
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: theme.ui(t.textSecondary),
              ),
            ),
            _value(context),
          ],
        ),
        if (auto == null || autoCompactHeld(auto!) == null) ...[
          const SizedBox(height: 4),
          Text(
            autoCompactHelp,
            style: theme.ui(t.textMuted, size: PanelType.detail),
          ),
        ],
      ],
    );
  }

  Widget _value(BuildContext context) {
    final theme = NushiTheme.of(context);
    final a = auto;
    if (a == null || stale) {
      if (waiting case final w? when a == null) {
        return SizedBox(
          height: ControlSize.of(context).height,
          child: Center(
            child: Text(w, style: theme.ui(theme.t.textMuted, size: 12)),
          ),
        );
      }
      // The button's shape while its value comes.
      return _sized(
        Shimmer(
          later: false,
          child: Skeleton.block(
            width: double.infinity,
            height: ControlSize.of(context).height,
            radius: ControlSize.of(context).radius,
          ),
        ),
      );
    }
    final label = autoCompactLabel(a);
    if (picking) {
      // Its spinner's room is kept at rest too ([_sized]), never taken
      // from its ends.
      return _sized(
        Button(
          label: label,
          runningLabel: label,
          running: true,
          held: true,
          menu: true,
          roomFor: _room,
          onPressed: null,
        ),
      );
    }
    final gate = autoCompactGate(a, busy: busy);
    // It ends under the button's right edge, clear of the window's.
    return TrailingMenus(
      child: Menu(
        filter: false,
        entries: [
          for (final c in autoCompactChoices(a))
            MenuEntry(
              c.label,
              checked: c.checked,
              lit: c.checked,
              pill: c.auto ? 'Recommended' : '',
              // The window it is already: the menu just closes.
              onPick: c.checked ? () {} : () => onPick(c.arg),
              running: '',
            ),
        ],
        builder: (context, open) => Button(
          label: label,
          // The spinner's room a pick will show, kept unseen (no width
          // change as a pick starts).
          runningLabel: label,
          running: false,
          menu: true,
          roomFor: _room,
          tooltip: gate ?? autoCompactTip,
          onPressed: gate == null ? open : null,
        ),
      ),
    );
  }

  /// [over] laid over the button's own size at rest, which an unseen
  /// button of no words and the same room sets: a skeleton or a running
  /// button is as wide as the button it stands for.
  static Widget _sized(Widget over) => Stack(
    children: [
      const ExcludeSemantics(
        child: IgnorePointer(
          child: Opacity(
            opacity: 0,
            child: Button(
              label: '',
              runningLabel: '',
              running: false,
              menu: true,
              roomFor: _room,
              onPressed: null,
            ),
          ),
        ),
      ),
      Positioned.fill(child: over),
    ],
  );
}
