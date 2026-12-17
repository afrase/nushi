import 'dart:math';

import 'package:flutter/services.dart';
import 'package:nushi/changes/change_rows.dart';
import 'package:nushi/changes/commit_box.dart';
import 'package:nushi/changes/file_list_keys.dart';
import 'package:nushi/changes/file_list_row.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/controls/tree_arrows.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/text/text_width.dart';
import 'package:nushi/theme/theme.dart';

/// The changed files as a tree or a flat list ([changesFlat]), one stop
/// for the keyboard ([focusNode]): ↑ and ↓ go to the row before and after
/// in the order shown, a folder's too, Home and End to the first and last
/// file, a file showing its diff as a click does (a held arrow's only
/// where it rests, [HeldPick]) and a folder leaving the diff as it is; ←
/// and → fold and open folders ([treeArrow]: ← on a file folds the folder
/// holding it and goes to its row), and ⏎ folds or opens the folder the
/// keys are on, as a click does. The keys' row stays in view, and is never
/// one a fold hid: folding the folder that holds it, by a click too, puts
/// them on the folder's row. Space ticks its checkbox; Tab goes to
/// [onTab]. The keys' row is on the accent's tint while the list has the
/// keys, grey otherwise. Rows are as wide as their names, never cut:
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

  /// The folder whose row the keys are on; null: the file picked's.
  String? _folderAt;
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
      // file) leaves no file or folder the keys went to; the keys' own
      // pick has them where they went since, a folder's row maybe.
      if (widget.selected != _held.sent) {
        _held.drop();
        _folderAt = null;
      }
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
    final i = _at();
    if (i >= 0) revealRowAt(_scroll, i, _row);
  }

  /// The row the keys are on: [_folderAt]'s, else the picked file's, or
  /// when a fold hides it the row of the folder that does; -1 for none.
  int _at() {
    if (_folderAt case final folder?) {
      final i = _rows.indexWhere((r) => r.file == null && r.path == folder);
      if (i >= 0) return i;
    }
    final picked = _picked;
    if (picked == null) return -1;
    final i = _rows.indexWhere((r) => r.file != null && r.path == picked);
    if (i >= 0) return i;
    var at = -1;
    for (final (j, r) in _rows.indexed) {
      if (r.file == null && picked.startsWith('${r.path}/')) at = j;
    }
    return at;
  }

  /// The keys go to row [i]: a file's shows its diff, a folder's leaves
  /// the diff as it is.
  void _go(int i, {bool repeat = false}) {
    final row = _rows[i];
    setState(() {
      if (row.file == null) {
        _folderAt = row.path;
        _held.stay();
      } else {
        _folderAt = null;
        _held.go(row.path, repeat: repeat);
      }
    });
    WidgetsBinding.instance.addPostFrameCallback((_) => _reveal());
  }

  /// Folds or opens [folder], as its chevron does; folded, a row it hides
  /// that has the keys gives them to the folder's row.
  void _fold(String folder, {required bool open}) {
    setState(() {
      if (open) {
        _collapsed.remove(folder);
        return;
      }
      final at = _at();
      final inside = at >= 0 && _rows[at].path.startsWith('$folder/');
      _collapsed.add(folder);
      if (inside) {
        _folderAt = folder;
        _held.stay();
      }
    });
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
    final at = _at();
    if (key == LogicalKeyboardKey.arrowLeft ||
        key == LogicalKeyboardKey.arrowRight) {
      final step = treeArrow(
        [
          for (final r in _rows)
            (
              folder: r.file == null,
              open: !_collapsed.contains(r.path),
              depth: r.depth,
            ),
        ],
        at,
        right: key == LogicalKeyboardKey.arrowRight,
      );
      if (step case (:final to, :final open)) {
        if (open != null) _fold(_rows[to].path, open: open);
        _go(to);
      }
      // Nothing to do, the key is still the list's, as at an end.
      return KeyEventResult.handled;
    }
    if (key == LogicalKeyboardKey.enter ||
        key == LogicalKeyboardKey.numpadEnter) {
      if (at < 0 || _rows[at].file != null) return KeyEventResult.ignored;
      if (e is KeyDownEvent) {
        final folder = _rows[at].path;
        _fold(folder, open: _collapsed.contains(folder));
      }
      return KeyEventResult.handled;
    }
    if (!_arrows.contains(key)) return KeyEventResult.ignored;
    // At an end, or with no rows, the key is still the list's: it doesn't
    // move the focus out of it.
    if (_rows.isEmpty) return KeyEventResult.handled;
    final files = [
      for (final (i, r) in _rows.indexed)
        if (r.file != null) i,
    ];
    final to = switch (key) {
      LogicalKeyboardKey.home => files.firstOrNull,
      LogicalKeyboardKey.end => files.lastOrNull,
      _ when at < 0 => 0,
      LogicalKeyboardKey.arrowDown => min(at + 1, _rows.length - 1),
      _ => max(at - 1, 0),
    };
    if (to != null && to != at) {
      _go(to, repeat: e is KeyRepeatEvent);
    } else if (to != null) {
      _held.rest(); // held against an end: the diff comes now
    }
    return KeyEventResult.handled;
  }

  /// Space: the checkbox of the row the keys are on, a file's or a
  /// folder's, where the rows have one (ADR 0079: the user's own press, as
  /// a click on it).
  KeyEventResult _tick({required bool repeat}) {
    final stage = widget.onStage;
    final at = _at();
    if (stage == null || at < 0) return KeyEventResult.ignored;
    final files = _rows[at].files;
    if (!files.every(stageable)) return KeyEventResult.ignored;
    if (!repeat) stage(files, on: stagedValue(files) != true);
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
          fileListLabel(
            theme,
            r,
            flat: flat,
            comments: comments,
            open: r.file != null,
          ),
        );
        final check = widget.onStage == null ? 0.0 : StageCheck.size;
        final w =
            FileListRow.indent(r) +
            check +
            FileListRow.lead +
            label +
            FileListRow.end;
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
      // A folder gone from the rows lets the keys go, never to come back
      // to it; one a fold hid isn't gone ([_fold] moved them up).
      if (_folderAt case final f?
          when !_rows.any((r) => r.file == null && r.path == f)) {
        _folderAt = null;
      }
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
                    child: _list(flat, _at()),
                  ),
                ),
              ),
            ),
          ),
        ),
      );
    },
  );

  /// The rows, [at] the keys' (worked out once a build, not once a row).
  Widget _list(bool flat, int at) => ListView.builder(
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
      Widget built(GestureTapUpCallback? onMenu) => FileListRow(
        row,
        onMenu: onMenu,
        flat: flat,
        selected: i == at,
        shown: row.file != null && row.path == _picked,
        keys: _focus.hasFocus,
        open: !_collapsed.contains(row.path),
        comments: widget.marks[row.file?.path] ?? 0,
        onStage: widget.onStage,
        onTap: () {
          _focus.requestFocus();
          if (row.file == null) {
            // The keys go to it, as on the Files pane's tree.
            _fold(row.path, open: _collapsed.contains(row.path));
            setState(() => _folderAt = row.path);
          } else {
            setState(() => _folderAt = null);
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
