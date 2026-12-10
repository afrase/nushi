import 'dart:math';

import 'package:flutter/services.dart';
import 'package:nushi/changes/change_rows.dart';
import 'package:nushi/changes/commit_box.dart';
import 'package:nushi/changes/file_list_keys.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/text/line_counts.dart';
import 'package:nushi/text/plain_text.dart';
import 'package:nushi/text/text_width.dart';
import 'package:nushi/theme/theme.dart';

/// The changed files as a tree or a flat list ([changesFlat]), one stop
/// for the keyboard ([focusNode]): ↑ and ↓ pick the file before and after
/// in the order shown, Home and End the first and last, each showing its
/// diff as a click does (a held arrow's only where it rests, [HeldPick]),
/// and the picked one stays in view; Space ticks its checkbox; Tab goes
/// to [onTab]. The picked row is on the accent's tint while the list has
/// the keys, grey otherwise. Rows are as wide as their names, never cut:
/// the list scrolls sideways, as JetBrains' tree does, when the widest is
/// wider than the pane. With [menu] a file's right-click opens its rows
/// (Blame, issue #78).
class FileList extends StatefulWidget {
  const new({
    required this.files,
    required this.selected,
    required this.onSelect,
    super.key,
    this.marks = const {},
    this.onStage,
    this.menu,
    this.focusNode,
    this.onTab,
  });

  final List<FileChange> files;
  final String? selected;
  final ValueChanged<String> onSelect;
  final Map<String, int> marks; // review comments, by file

  /// Staging from a checkbox on each row; none in a view of what's committed.
  final void Function(List<FileChange>, {required bool on})? onStage;

  /// A file's right-click menu's rows; none: no menu.
  final List<MenuEntry> Function(FileChange file)? menu;

  /// The list's focus, for a view that gives it the keys; its own if none.
  final FocusNode? focusNode;

  /// Tab, which the view takes to the diff: whether it went there.
  final bool Function()? onTab;

  @override
  State<FileList> createState() => _FileListState();
}

class _FileListState extends State<FileList> {
  static const _row = 26.0;
  static const _pad = 6.0; // the list's, each side
  final _scroll = ScrollController();
  final _sideways = ScrollController();
  FocusNode? _own;
  FocusNode get _focus => widget.focusNode ?? (_own ??= FocusNode());
  late final _held = HeldPick((p) => widget.onSelect(p));
  final _collapsed = <String>{};
  final _widths = <String, double>{}; // rows' widths, by what they show
  List<ChangeRow> _rows = [];

  /// The file picked: the one a held arrow went to, else the one shown.
  String? get _picked => _held.at ?? widget.selected;

  @override
  void initState() {
    super.initState();
    _take(_focus);
  }

  /// The list is one stop for Tab, its rows and checkboxes none, and its
  /// picked row shows whether it has the keys.
  void _take(FocusNode node) {
    node
      ..descendantsAreTraversable = false
      ..addListener(_focused);
  }

  void _focused() => setState(() {});

  @override
  void didUpdateWidget(FileList old) {
    super.didUpdateWidget(old);
    if (old.focusNode != widget.focusNode) {
      (old.focusNode ?? _own)?.removeListener(_focused);
      _take(_focus);
    }
    if (old.selected != widget.selected) {
      // A pick from elsewhere (a click, the find, a reload without the
      // file) leaves no file the keys went to.
      if (widget.selected != _held.sent) _held.drop();
      WidgetsBinding.instance.addPostFrameCallback((_) => _reveal());
    }
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    _widths.clear(); // the text's size may have changed
  }

  @override
  void dispose() {
    _focus.removeListener(_focused);
    _held.dispose();
    _scroll.dispose();
    _sideways.dispose();
    _own?.dispose();
    super.dispose();
  }

  void _reveal() {
    final i = _rows.indexWhere((r) => r.file?.path == _picked);
    if (i >= 0) revealRowAt(_scroll, i, _row);
  }

  static final Set<LogicalKeyboardKey> _arrows = {
    LogicalKeyboardKey.arrowDown,
    LogicalKeyboardKey.arrowUp,
    LogicalKeyboardKey.home,
    LogicalKeyboardKey.end,
  };

  KeyEventResult _key(FocusNode _, KeyEvent e) {
    final key = e.logicalKey;
    if (e is KeyUpEvent) {
      if (_arrows.contains(key)) _held.rest();
      return KeyEventResult.ignored;
    }
    final keys = HardwareKeyboard.instance;
    if (keys.isMetaPressed || keys.isControlPressed || keys.isAltPressed) {
      return KeyEventResult.ignored;
    }
    if (keys.isShiftPressed) return KeyEventResult.ignored;
    if (key == LogicalKeyboardKey.tab) {
      return widget.onTab?.call() ?? false
          ? KeyEventResult.handled
          : KeyEventResult.ignored;
    }
    if (key == LogicalKeyboardKey.space) {
      return _tick(repeat: e is! KeyDownEvent);
    }
    if (!_arrows.contains(key)) return KeyEventResult.ignored;
    final files = [for (final r in _rows) ?r.file?.path];
    // At an end, or with no files, the key is still the list's: it
    // doesn't move the focus out of it.
    final to = fileListStep(files, _picked, key);
    if (to != null && to != _picked) {
      setState(() => _held.go(to, repeat: e is KeyRepeatEvent));
      WidgetsBinding.instance.addPostFrameCallback((_) => _reveal());
    } else if (to != null) {
      _held.rest(); // held against an end: the diff comes now
    }
    return KeyEventResult.handled;
  }

  /// Space: the picked file's checkbox, where the rows have one (ADR
  /// 0079: the user's own press, as a click on it).
  KeyEventResult _tick({required bool repeat}) {
    final stage = widget.onStage;
    if (stage == null) return KeyEventResult.ignored;
    final file = widget.files.where((f) => f.path == _picked).firstOrNull;
    if (file == null || !stageable(file)) return KeyEventResult.ignored;
    if (!repeat) stage([file], on: stagedValue([file]) != true);
    return KeyEventResult.handled;
  }

  /// The width of the widest row.
  double _widest(NushiTheme theme, bool flat) {
    var widest = 0.0;
    for (final r in _rows) {
      final comments = widget.marks[r.file?.path] ?? 0;
      final key =
          '${r.depth} ${r.file != null} $flat $comments '
          '${r.added} ${r.removed} ${r.name}';
      final w = _widths[key] ??= () {
        final label = spanWidth(
          context,
          _label(
            theme,
            r,
            flat: flat,
            comments: comments,
            open: r.file != null,
          ),
        );
        final check = widget.onStage == null ? 0.0 : StageCheck.size;
        final w = _Row.indent(r) + check + _Row.lead + label + _Row.end;
        return w.ceilToDouble();
      }();
      widest = max(widest, w);
    }
    return widest + 2 * _pad;
  }

  @override
  Widget build(BuildContext context) => ValueListenableBuilder(
    valueListenable: changesFlat,
    builder: (context, flat, _) {
      _rows = changeRows(widget.files, flat: flat, collapsed: _collapsed);
      final widest = _widest(NushiTheme.of(context), flat);
      return Focus(
        focusNode: _focus,
        onKeyEvent: _key,
        child: LayoutBuilder(
          builder: (context, box) => MacScrollbar(
            controller: _scroll,
            notificationPredicate: (n) => n.metrics.axis == Axis.vertical,
            child: MacScrollbar(
              controller: _sideways,
              notificationPredicate: (n) =>
                  n.depth == 0 && n.metrics.axis == Axis.horizontal,
              child: ScrollConfiguration(
                behavior: ScrollConfiguration.of(context)
                    .copyWith(scrollbars: false),
                child: SingleChildScrollView(
                  controller: _sideways,
                  scrollDirection: Axis.horizontal,
                  child: SizedBox(
                    width: max(box.maxWidth, widest),
                    child: _list(flat),
                  ),
                ),
              ),
            ),
          ),
        ),
      );
    },
  );

  Widget _list(bool flat) => ListView.builder(
    controller: _scroll,
    itemExtent: _row,
    padding: const EdgeInsets.symmetric(horizontal: _pad),
    itemCount: _rows.length,
    itemBuilder: (context, i) {
      final row = _rows[i];
      final entries = switch ((row.file, widget.menu)) {
        (final file?, final menu?) => menu(file),
        _ => const <MenuEntry>[],
      };
      Widget built(GestureTapUpCallback? onMenu) => _Row(
        row,
        onMenu: onMenu,
        flat: flat,
        selected: row.file != null && row.path == _picked,
        keys: _focus.hasFocus,
        open: !_collapsed.contains(row.path),
        comments: widget.marks[row.file?.path] ?? 0,
        onStage: widget.onStage,
        onTap: () {
          _focus.requestFocus();
          if (row.file == null) {
            setState(() {
              if (!_collapsed.remove(row.path)) _collapsed.add(row.path);
            });
          } else {
            widget.onSelect(row.path);
          }
        },
      );
      if (entries.isEmpty) return built(null);
      return Menu(
        filter: false,
        entries: entries,
        builder: (context, open) => built((d) => open(d.localPosition)),
      );
    },
  );
}

/// A row's text: its name (a flat list's folders muted; semibold for the
/// file that's [open], ADR 0111), its review comments and its line counts.
TextSpan _label(
  NushiTheme theme,
  ChangeRow row, {
  required bool flat,
  required int comments,
  bool open = false,
}) {
  final t = theme.t;
  final file = row.file;
  final slash = flat && file != null ? row.name.lastIndexOf('/') + 1 : 0;
  const mark = Icons.mode_comment_outlined;
  return TextSpan(
    style: theme.ui(t.text),
    children: [
      TextSpan(
        text: row.name.substring(0, slash),
        style: theme.ui(t.textMuted),
      ),
      TextSpan(
        text: row.name.substring(slash),
        style: theme.ui(
          file == null ? t.textSecondary : t.text,
          weight: open ? FontWeight.w600 : null,
        ),
      ),
      if (comments > 0) ...[
        TextSpan(
          text: '  ${String.fromCharCode(mark.codePoint)}',
          style: TextStyle(
            fontFamily: mark.fontFamily,
            package: mark.fontPackage,
            // design: an icon's glyph set as text, at an icon's size.
            fontSize: 12,
            color: t.accentInk,
          ),
        ),
        TextSpan(text: ' $comments', style: theme.ui(t.accentInk, size: 11)),
      ],
      const TextSpan(text: ' '),
      ...lineCountSpans(theme, row.added, row.removed, zeros: false, lead: ' '),
    ],
  );
}

class _Row extends StatelessWidget {
  const new(
    this.row, {
    required this.flat,
    required this.selected,
    required this.keys,
    required this.open,
    required this.comments,
    required this.onTap,
    this.onStage,
    this.onMenu,
  });

  final ChangeRow row;
  final bool flat;
  final bool selected;

  /// Whether the list has the keys: its picked row on the accent's tint.
  final bool keys;
  final bool open;
  final int comments;
  final VoidCallback onTap;
  final void Function(List<FileChange>, {required bool on})? onStage;

  /// A right-click, which opens its menu; none without one.
  final GestureTapUpCallback? onMenu;

  /// Before the text: the indent, then the chevron or status letter's
  /// column; after it, the end's padding.
  static double indent(ChangeRow row) => 8.0 + row.depth * 14;
  static const lead = 18.0;
  static const end = 6.0;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final file = row.file;
    final (letter, color) = switch (file?.status) {
      'added' => ('A', t.done),
      'untracked' => ('U', t.done),
      'deleted' => ('D', t.crashed),
      'renamed' => ('R', t.running),
      _ => ('M', t.running),
    };
    final notes = comments == 0
        ? ''
        : ', ${counted(comments, 'review comment')}';
    return Tap(
      onTap: onTap,
      onSecondaryTapUp: onMenu,
      selected: selected,
      fill: selected && keys ? t.accentSoft : null,
      tooltip: file == null
          ? ''
          : file.status == 'renamed'
          ? '${file.oldPath} → ${file.path}$notes'
          : '${file.path}$notes',
      padding: EdgeInsets.only(left: indent(row), right: end),
      child: Row(
        children: [
          if (onStage case final stage?)
            if (row.files.every(stageable))
              StageCheck(row.files, onStage: stage)
            else
              const SizedBox(width: StageCheck.size),
          SizedBox(
            width: lead,
            child: file == null
                ? Chevron(open: open)
                : Text(letter, style: theme.code(color, size: 12)),
          ),
          Text.rich(
            _label(theme, row, flat: flat, comments: comments, open: selected),
            maxLines: 1,
            softWrap: false,
          ),
        ],
      ),
    );
  }
}
