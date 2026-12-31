import 'dart:math';

import 'package:nushi/controls/kept_scrolls.dart';
import 'package:nushi/controls/loading.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/settings/setting_mark.dart';
import 'package:nushi/settings/settings_corner.dart';
import 'package:nushi/settings/settings_scroll.dart';
import 'package:nushi/theme/theme.dart';

// Settings' parts, as macOS System Settings lays them out: a section's
// title, then rounded groups of rows, each row its label (and a muted
// line under it) on the left and its control on the right, at the
// group's edge.

/// A section of Settings: [title] (with [actions] at the end of its line and
/// [about], a line of what the page is, under it) and [children], then any
/// [slivers] (a long list built lazily), in a column at most [maxWidth] wide,
/// [gutter] from the nav (left-aligned: centered, a wide window put the content
/// far from the nav it belongs to); [bottom] stays under it all, outside the
/// scroll. A [head] (a search field) goes under the title, and the two then
/// stay in view while the rest scrolls. A [fill] takes the rest of the page's
/// height under the title in place of a scroll (the settings file's editor), in
/// the same column, so the title's actions stay where they are. Every page ends
/// on the right at the corner's [edge], under the right edge of what sits
/// before Close, and the modal is no wider than a [maxWidth] column needs, so
/// no page leaves an empty band there.
class SettingsPage extends StatelessWidget {
  const new({
    required this.title,
    super.key,
    this.about,
    this.actions = const [],
    this.children = const [],
    this.slivers = const [],
    this.head,
    this.bottom,
    this.fill,
    this.titleNote,
    this.setting,
  });

  /// The content's widest.
  static const maxWidth = 740.0;

  /// How far the modal's Close sits in from the page's right edge.
  static const closeInset = 12.0;

  /// The title's line: how far down the page it starts, and its height.
  /// The modal's Close and the Settings and JSON segments sit level with
  /// its middle.
  static const titleTop = 18.0;
  static const titleHeight = 30.0;

  /// The room the modal's Close takes from the page's right edge: its
  /// inset, its 26-point box and a 12-point gap before the title's
  /// actions, so they never crowd it.
  static const double closeRoom = closeInset + 26 + 12;

  /// The least room right of a page's column: Close's inset, its 26-point
  /// box and the 8 points before it, so the column ends under the right
  /// edge of the Settings and JSON segments, on every page.
  static const double edge = closeInset + 26 + 8;

  /// The space between the nav and the content, and at least this on the
  /// right.
  static const gutter = 32.0;

  final String title;
  final String? about;
  final List<Widget> actions;
  final List<Widget> children;
  final List<Widget> slivers;
  final Widget? head;
  final Widget? bottom;
  final Widget? fill;

  /// A state of the page's after its title (the settings file's Unsaved):
  /// it takes none of the actions' room, so they never move.
  final Widget? titleNote;

  /// The settings file's id of the one setting the whole page is (the
  /// Keyboard shortcuts' keys): its marks on the title's line, Changed
  /// after the title and the ⋯ before the actions
  /// ([SettingsRow.setting]).
  final String? setting;

  /// The right padding that keeps the column at most [maxWidth] wide in
  /// [width], and at least [edge].
  static double right(double width) => max(edge, width - gutter - maxWidth);

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return SettingsScroll(
      builder: (context, {required scrolled, required room}) => LayoutBuilder(
        builder: (context, box) {
          final margin = right(box.maxWidth);
          final pad = EdgeInsets.only(left: gutter, right: margin);
          final words = Text(
            title,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: theme.ui(t.text, size: 20, weight: FontWeight.w600),
          );
          // The title's line stays clear of Close in the corner, and of
          // what sits before it (Settings and JSON): its room, less what
          // the page's margin keeps already.
          final corner = SettingsCorner.of(context);
          final closeLess = max(0.0, closeRoom - margin);
          final kept = switch (corner) {
            null => null,
            final c => CornerRoom(
              room: c.room,
              less: max(0, margin - closeRoom),
            ),
          };
          Widget line(Widget inside) => SizedBox(
            height: titleHeight,
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Expanded(child: inside),
                ?kept,
              ],
            ),
          );
          // Narrow, the actions go under the title rather than cut it.
          final width = box.maxWidth - gutter - margin;
          Widget titled(Widget? changed, Widget? more) {
            final narrow =
                width - (corner?.about ?? 0) < 520 && actions.isNotEmpty;
            // Narrow, the setting's marks go after the actions, so the
            // title keeps its room: the ⋯ first, so Changed coming and
            // going moves nothing.
            final notes = [if (!narrow) ?changed, ?titleNote];
            final name = notes.isEmpty
                ? words as Widget
                : Row(
                    spacing: 10,
                    children: [
                      Flexible(child: words),
                      ...notes,
                    ],
                  );
            return Padding(
              padding: EdgeInsets.only(
                bottom: about == null ? 18 : 2,
                right: closeLess,
              ),
              child: narrow
                  ? Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      spacing: 10,
                      children: [
                        line(name),
                        // Narrower still, they wrap rather than run off the
                        // page's edge (the MCP page's Checking…, Check again
                        // and Add server in a narrow window).
                        Wrap(
                          spacing: 8,
                          runSpacing: 8,
                          crossAxisAlignment: WrapCrossAlignment.center,
                          children: [...actions, ?more, ?changed],
                        ),
                      ],
                    )
                  : line(
                      Row(
                        spacing: 8,
                        children: [
                          Expanded(child: name),
                          ?more,
                          ...actions,
                        ],
                      ),
                    ),
            );
          }

          final marked = switch (setting) {
            final id? => SettingMarks(
              id: id,
              builder: (_, c, m) => titled(c, m),
            ),
            null => titled(null, null),
          };
          final heading = switch (about) {
            final about? => Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                marked,
                Padding(
                  padding: const EdgeInsets.only(bottom: 18),
                  child: Text(about, style: theme.ui(t.textMuted)),
                ),
              ],
            ),
            null => marked,
          };
          if (fill case final body?) {
            return FocusTraversalGroup(
              child: Padding(
                padding: pad.copyWith(top: titleTop, bottom: 20),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    heading,
                    Expanded(child: body),
                  ],
                ),
              ),
            );
          }
          // The title's line stays put, the page's full width, and the
          // list scrolls under it, cut at its lower edge, as a pane's bar:
          // with a [head] (a search field) that stays too. A hairline under
          // it once the list has scrolled under it, so the cut reads as an
          // edge (as macOS draws it): with a head its room kept before,
          // without one drawn over the heading's own gap, so a page at
          // rest is laid out as when its title scrolled with it.
          final top = Padding(
            padding: pad.copyWith(top: titleTop),
            child: switch (head) {
              null => heading,
              final h => Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [heading, h],
              ),
            },
          );
          final edge = scrolled
              ? Border(bottom: BorderSide(color: t.line))
              : null;
          final pinned = head == null
              ? DecoratedBox(
                  key: const ValueKey('settings-head-edge'),
                  position: DecorationPosition.foreground,
                  decoration: BoxDecoration(border: edge),
                  child: top,
                )
              : Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    top,
                    SizedBox(
                      key: const ValueKey('settings-head-edge'),
                      height: 1,
                      child: scrolled ? ColoredBox(color: t.line) : null,
                    ),
                  ],
                );
          // Its own traversal group: Tab goes through the page in order,
          // not to the nav beside it and back by where each stop sits.
          return FocusTraversalGroup(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                pinned,
                Expanded(
                  child: keptScroll(
                    'settings $title', // kept across launches
                    CustomScrollView(
                      slivers: [
                        SliverPadding(
                          padding: pad,
                          sliver: SliverList.list(children: children),
                        ),
                        for (final s in slivers)
                          SliverPadding(padding: pad, sliver: s),
                        const SliverToBoxAdapter(child: SizedBox(height: 28)),
                        room,
                      ],
                    ),
                  ),
                ),
                if (bottom case final b?) Padding(padding: pad, child: b),
              ],
            ),
          );
        },
      ),
    );
  }
}

/// A group of rows in a card, an optional [title] over it (with [actions]
/// at the end of its line, and [about], what the group holds, under it)
/// and a [footer] under it; a hairline between rows, and [empty] ("None")
/// in the box without any, after a spinner while [busy] ("Checking…": the
/// rows are on their way).
class SettingsGroup extends StatelessWidget {
  const new({
    required this.children,
    super.key,
    this.title,
    this.about,
    this.titleEnd,
    this.footer,
    this.empty,
    this.busy = false,
    this.actions = const [],
    this.setting,
  });

  final String? title;

  /// The settings file's id of the one setting the whole group is (the
  /// theme picker, What reply cards ask): its marks on the title's line
  /// ([SettingsRow.setting]).
  final String? setting;
  final List<Widget> actions;
  final String? about;
  final Widget? titleEnd;
  final Widget? footer;
  final String? empty;
  final bool busy;
  final List<Widget> children;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final muted = theme.ui(t.textMuted, size: 12);
    return Padding(
      padding: const EdgeInsets.only(bottom: 24),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          if (title != null || about != null)
            Padding(
              padding: const EdgeInsets.only(left: 2, bottom: 7),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                mainAxisSize: MainAxisSize.min,
                children: [
                  if (title case final title?)
                    switch (setting) {
                      final id? => SettingMarks(
                        id: id,
                        small: true,
                        builder: (context, changed, more) =>
                            _title(theme, title, changed, more),
                      ),
                      null => _title(theme, title, null, null),
                    },
                  if (about case final about?) Text(about, style: muted),
                ],
              ),
            ),
          // A card on the modal's pane (ADR 0111): its fill and corners, no
          // outline, its rows cut to the corners (a row's hover fill).
          Container(
            clipBehavior: Clip.antiAlias,
            decoration: cardBox(t),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                if (children.isEmpty && empty != null)
                  Padding(
                    padding: const EdgeInsets.all(10),
                    child: busy
                        ? BusyWords(empty!)
                        : Text(empty!, style: muted),
                  ),
                for (final (i, c) in children.indexed) ...[
                  if (i > 0) Container(height: 1, color: t.line),
                  c,
                ],
              ],
            ),
          ),
          if (footer case final f?)
            Padding(
              padding: const EdgeInsets.only(left: 2, top: 7),
              child: DefaultTextStyle(style: muted, child: f),
            ),
        ],
      ),
    );
  }
}

extension on SettingsGroup {
  /// The title's line: [title], Changed after it, then the ⋯ and the
  /// actions at its end.
  Widget _title(NushiTheme theme, String title, Widget? changed, Widget? more) {
    final t = theme.t;
    final words = Text(
      title,
      style: theme.ui(t.textSecondary, size: 12, weight: FontWeight.w600),
    );
    // The pill and the ⋯ as tall as the title's line, reaching into the
    // room under it: the group keeps its place as they come and go.
    Widget level(Widget w, double height) =>
        Align(widthFactor: 1, heightFactor: 15 / height, child: w);
    return SizedBox(
      height: actions.isEmpty ? null : 30,
      child: Row(
        spacing: 8,
        children: [
          Expanded(
            child: changed == null && titleEnd == null
                ? words
                : Row(
                    spacing: 8,
                    children: [
                      Flexible(child: words),
                      if (changed != null) level(changed, NotePill.smallHeight),
                      ?titleEnd,
                    ],
                  ),
          ),
          if (more != null) level(more, SettingMarks.moreWidth),
          ...actions,
        ],
      ),
    );
  }
}

/// A row's height at least.
const settingsRowHeight = 46.0;

/// The words' room a row's ⋯ needs beside them: its own and a label's
/// least.
const double _roomForMore = SettingMarks.moreWidth + 8 + 60;

/// A row of a [SettingsGroup]: [label] and its [description] on the left
/// (cut to [descriptionLines] when given: text that isn't Nushi's own, as
/// a reply card's words), then [note], [control] on the right, at the
/// group's edge.
class SettingsRow extends StatelessWidget {
  const new(
    this.label, {
    super.key,
    this.description,
    this.labelEnd,
    this.control,
    this.descriptionColor,
    this.descriptionLines,
    this.descriptionBusy = false,
    this.note,
    this.stackBelow,
    this.setting,
  });

  final String label;
  final Widget? labelEnd;

  /// The settings file's id of the setting the row is (ADR 0166): it then
  /// shows Changed while the file sets it away from its default, and has
  /// a ⋯ of the setting's actions left of [control] (`SettingMarks`).
  final String? setting;
  final String? description;
  final Widget? control;
  final Color? descriptionColor;
  final int? descriptionLines;

  /// Whether [description] says what's on its way (Remote access's
  /// "Connecting…"): a spinner before it.
  final bool descriptionBusy;

  /// A muted line of its own under [description], what holds whatever it
  /// says (Remote access's "Keeps the Mac awake" under its state, which
  /// can be an error): never joined onto the description with a comma.
  final String? note;

  /// The row's width under which [control] goes under the label, at its
  /// left, rather than squeeze the label beside a wide control (a field,
  /// two buttons); null keeps it beside at any width.
  final double? stackBelow;

  @override
  Widget build(BuildContext context) => switch (setting) {
    final id? => SettingMarks(id: id, builder: _row),
    null => _row(context, null, null),
  };

  Widget _row(BuildContext context, Widget? changed, Widget? more) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final text = Text(label, style: theme.ui(t.text));
    final name = labelEnd == null
        ? text
        : Row(
            mainAxisSize: MainAxisSize.min,
            spacing: 5,
            children: [
              Flexible(child: text),
              ?labelEnd,
            ],
          );
    final pill = changed ?? const _ChangedRoom();
    Widget words({bool pillBelow = false}) => Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      mainAxisSize: MainAxisSize.min,
      children: [
        if (more == null || pillBelow)
          name
        else
          // A long title wraps beside Changed. Its reserved space never
          // pushes the hint away from the last word of the title.
          Row(
            mainAxisSize: MainAxisSize.min,
            spacing: 8,
            children: [
              Flexible(child: name),
              Align(
                widthFactor: 1,
                heightFactor: 14 / NotePill.height,
                child: pill,
              ),
            ],
          ),
        if (description case final d? when d.isNotEmpty && descriptionBusy)
          BusyWords(d, color: descriptionColor)
        else if (description case final d? when d.isNotEmpty)
          Text(
            d,
            maxLines: descriptionLines,
            overflow: descriptionLines == null ? null : TextOverflow.ellipsis,
            style: theme.ui(descriptionColor ?? t.textMuted, size: 12),
          ),
        if (note case final n? when n.isNotEmpty)
          Text(n, style: theme.ui(t.textMuted, size: 12)),
        if (pillBelow) pill,
      ],
    );
    // The ⋯ keeps its room left of the control, as a key row's Reset
    // does, so the control stays at the group's edge; out of the words'
    // room, and only where the control leaves enough for both (a long
    // font's name at 720 doesn't): then a right-click opens its menu.
    Widget beside() => Row(
      children: [
        Expanded(
          child: more == null
              ? words()
              : LayoutBuilder(
                  builder: (context, box) {
                    final menu = box.maxWidth >= _roomForMore;
                    final room =
                        box.maxWidth - (menu ? SettingMarks.moreWidth + 8 : 0);
                    return Row(
                      children: [
                        // A wide field can leave less than a word beside
                        // the pill. Keep the whole label and hint together.
                        Expanded(child: words(pillBelow: room < 130)),
                        if (menu) ...[const SizedBox(width: 8), more],
                      ],
                    );
                  },
                ),
        ),
        if (control case final c?) ...[
          SizedBox(width: more == null ? 16 : 6),
          c,
        ],
      ],
    );
    return ConstrainedBox(
      constraints: const BoxConstraints(minHeight: settingsRowHeight),
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 8),
        child: switch ((stackBelow, control)) {
          (final below?, final c?) => LayoutBuilder(
            builder: (context, box) => box.maxWidth >= below
                ? beside()
                : Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    spacing: 8,
                    children: [
                      if (more == null)
                        words()
                      else
                        Row(
                          children: [
                            Expanded(child: words()),
                            more,
                          ],
                        ),
                      Align(alignment: Alignment.centerLeft, child: c),
                    ],
                  ),
          ),
          _ => beside(),
        },
      ),
    );
  }
}

/// A [SettingsRow] whose [SettingsSwitch] shows [pref] and sets it.
class PrefSwitchRow extends StatelessWidget {
  const new(this.label, this.pref, {super.key, this.description, this.setting});

  final String label;
  final ValueNotifier<bool> pref;
  final String? description;

  /// Its id in the settings file ([SettingsRow.setting]).
  final String? setting;

  @override
  Widget build(BuildContext context) => ValueListenableBuilder(
    valueListenable: pref,
    builder: (context, on, _) => SettingsRow(
      label,
      setting: setting,
      description: description,
      control: SettingsSwitch(value: on, onChanged: (v) => pref.value = v),
    ),
  );
}

/// A switch ([Toggle]), Settings' everywhere. [onChanged] takes a change; or
/// [run] makes it as a call, the switch off while it runs (a double click
/// sends once) and its error shown, through a [Runner]: a Toggle's
/// onChanged takes no Future to wait on. Off with neither.
class SettingsSwitch extends StatefulWidget {
  const new({required this.value, super.key, this.onChanged, this.run});

  final bool value;
  final ValueChanged<bool>? onChanged;
  final Future<void> Function({required bool on})? run;

  @override
  State<SettingsSwitch> createState() => _SettingsSwitchState();
}

class _SettingsSwitchState extends State<SettingsSwitch> {
  final _runner = Runner();

  @override
  void dispose() {
    _runner.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => ValueListenableBuilder(
    valueListenable: _runner,
    builder: (context, running, _) => Toggle(
      value: widget.value,
      onChanged: switch (widget.run) {
        null => widget.onChanged,
        _ when running => null,
        final run => (on) => _runner.run(context, () => run(on: on)),
      },
    ),
  );
}

/// The room of a row's Changed pill while it's away: the same pill,
/// unseen and unread.
class _ChangedRoom extends StatelessWidget {
  const new();

  @override
  Widget build(BuildContext context) => const ExcludeSemantics(
    child: Visibility.maintain(
      visible: false,
      child: NotePill('Changed', tone: NoteTone.accent),
    ),
  );
}
