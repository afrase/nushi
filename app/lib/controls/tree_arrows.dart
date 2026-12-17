/// A row of a folder tree as its ← and → see it: a folder, open or not, or
/// a file, at its depth (a row's folder is the nearest row above it that
/// is less deep).
typedef TreeArrowRow = ({bool folder, bool open, int depth});

/// Where ← or → ([right]) takes the keys from row [at] of [rows], the
/// tree's rows that show, in order; the Changes list's tree and the Files
/// pane's share it. `to` is the row they go to, and `open` (when not null)
/// opens or folds that row's folder on the way. Null: nothing to do.
///
/// ← folds an open folder and stays on it; on a file it folds the folder
/// holding it and goes to that folder's row; on a folded folder, or a file
/// at the top, it goes to the folder above, if there's one. → opens a
/// folded folder and stays on it, and on an open one goes to its first
/// row; on a file it does nothing.
({int to, bool? open})? treeArrow(
  List<TreeArrowRow> rows,
  int at, {
  required bool right,
}) {
  if (at < 0 || at >= rows.length) return null;
  final row = rows[at];
  if (right) {
    if (!row.folder) return null;
    if (!row.open) return (to: at, open: true);
    final first = at + 1;
    return first < rows.length && rows[first].depth > row.depth
        ? (to: first, open: null)
        : null;
  }
  if (row.folder && row.open) return (to: at, open: false);
  var up = at - 1;
  while (up >= 0 && rows[up].depth >= row.depth) {
    up--;
  }
  if (up < 0) return null;
  return (to: up, open: row.folder ? null : false);
}
