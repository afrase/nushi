import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/text/plain_text.dart';

/// A row of the changed files: a folder (no [file]) or a file.
class ChangeRow {
  new folder(
    this.path,
    String name,
    this.depth,
    this.added,
    this.removed,
    this.files,
  ) : name = plainName(name),
      file = null;
  new file(FileChange this.file, String name, this.depth)
    : path = file.path,
      name = plainName(name),
      added = file.added,
      removed = file.removed,
      files = [file];

  final String path;
  // A file's name (its path when flat), or folders; plain text, as an agent
  // chooses them.
  final String name;
  final int depth;
  final FileChange? file;
  final int added;
  final int removed;

  /// The file, or every file under the folder.
  final List<FileChange> files;
}

class _Folder {
  final folders = <String, _Folder>{};
  final files = <FileChange>[];

  /// Every file under it.
  List<FileChange> get all => [
    ...files,
    for (final d in folders.values) ...d.all,
  ];

  (int, int) get totals {
    var (a, r) = (0, 0);
    for (final f in files) {
      (a, r) = (a + f.added, r + f.removed);
    }
    for (final d in folders.values) {
      final (da, dr) = d.totals;
      (a, r) = (a + da, r + dr);
    }
    return (a, r);
  }
}

/// The rows of [files] (sorted by path): with [flat] the files alone, else
/// a tree, folders first, a chain of single folders as one (`app/lib`),
/// without what's inside the [collapsed] folders.
List<ChangeRow> changeRows(
  List<FileChange> files, {
  required bool flat,
  Set<String> collapsed = const {},
}) {
  if (flat) return [for (final f in files) ChangeRow.file(f, f.path, 0)];
  final root = _Folder();
  for (final f in files) {
    final parts = f.path.split('/');
    var d = root;
    for (final p in parts.take(parts.length - 1)) {
      d = d.folders[p] ??= _Folder();
    }
    d.files.add(f);
  }
  final rows = <ChangeRow>[];
  void walk(_Folder d, String parent, int depth) {
    for (final name in d.folders.keys.toList()..sort()) {
      var (label, sub) = (name, d.folders[name]!);
      while (sub.files.isEmpty && sub.folders.length == 1) {
        final MapEntry(:key, :value) = sub.folders.entries.single;
        (label, sub) = ('$label/$key', value);
      }
      final path = '$parent$label';
      final (a, r) = sub.totals;
      rows.add(ChangeRow.folder(path, label, depth, a, r, sub.all));
      if (!collapsed.contains(path)) walk(sub, '$path/', depth + 1);
    }
    for (final f in d.files) {
      rows.add(ChangeRow.file(f, f.path.split('/').last, depth));
    }
  }

  walk(root, '', 0);
  return rows;
}
