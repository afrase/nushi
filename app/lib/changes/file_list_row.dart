import 'package:nushi/changes/change_rows.dart';
import 'package:nushi/changes/commit_box.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/text/line_counts.dart';
import 'package:nushi/text/plain_text.dart';
import 'package:nushi/theme/theme.dart';

/// A row's text: its name (a flat list's folders muted; semibold for the
/// file that's [open], ADR 0111), its review comments and its line counts.
TextSpan fileListLabel(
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

/// A row of the changed files' list (`FileList`): a folder's chevron or a
/// file's status letter, its checkbox where it stages, and its text.
class FileListRow extends StatelessWidget {
  const new(
    this.row, {
    required this.flat,
    required this.selected,
    required this.shown,
    required this.keys,
    required this.open,
    required this.comments,
    required this.onTap,
    super.key,
    this.onStage,
    this.onMenu,
  });

  final ChangeRow row;
  final bool flat;

  /// Whether the keys are on it.
  final bool selected;

  /// Whether it's the file whose diff shows: its name semibold.
  final bool shown;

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
            fileListLabel(
              theme,
              row,
              flat: flat,
              comments: comments,
              open: shown,
            ),
            maxLines: 1,
            softWrap: false,
          ),
        ],
      ),
    );
  }
}
