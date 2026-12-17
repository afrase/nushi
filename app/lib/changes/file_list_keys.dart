import 'dart:async';

import 'package:flutter/services.dart';
import 'package:nushi/motion/motion.dart';

/// Where [key] takes the file list's pick among [files], the order shown,
/// from [at]: ↑ and ↓ the file before and after, stopping at the ends
/// (with none picked, the first); Home and End the first and the last.
/// Null for another key, or no files.
String? fileListStep(List<String> files, String? at, LogicalKeyboardKey key) {
  if (files.isEmpty) return null;
  final i = files.indexOf(at ?? '');
  return switch (key) {
    LogicalKeyboardKey.home => files.first,
    LogicalKeyboardKey.end => files.last,
    LogicalKeyboardKey.arrowDown when i < 0 => files.first,
    LogicalKeyboardKey.arrowUp when i < 0 => files.first,
    LogicalKeyboardKey.arrowDown => files[(i + 1).clamp(0, files.length - 1)],
    LogicalKeyboardKey.arrowUp => files[(i - 1).clamp(0, files.length - 1)],
    _ => null,
  };
}

/// The file list's pick as its keys move it: a press picks at once, as a
/// click does, and the diff shows; while an arrow is held its repeats move
/// the pick ([ahead]) without a diff for each file passed, and the diff
/// follows once the key comes up, or rests for [Waits.typing] (a key up
/// the list never saw, the focus having moved meanwhile).
class HeldPick {
  new(this._select);

  /// Shows a file's diff.
  final ValueChanged<String> _select;

  /// The file a held arrow went to, whose diff waits; null when the diff
  /// shows the pick.
  String? ahead;

  /// The file the keys last showed, until the view shows it: the next key
  /// moves on from there, even before the view is built again.
  String? sent;

  Timer? _rest;

  /// The keys moved the pick to [path]: from a [repeat], ahead of the
  /// diff.
  void go(String path, {required bool repeat}) {
    _rest?.cancel();
    if (!repeat) {
      ahead = null;
      _select(sent = path);
      return;
    }
    ahead = path;
    _rest = Timer(Waits.typing, rest);
  }

  /// The arrow came up, or rested: the diff follows the pick.
  void rest() {
    _rest?.cancel();
    final path = ahead;
    if (path == null) return;
    ahead = null;
    _select(sent = path);
  }

  /// Where the keys are: ahead of the view, or what they last showed.
  String? get at => ahead ?? sent;

  /// The keys went to a folder's row: no diff waits, and the diff stays
  /// on the file it shows.
  void stay() {
    _rest?.cancel();
    ahead = null;
  }

  /// The pick moved by other means (a click, the find): no diff waits.
  void drop() {
    _rest?.cancel();
    ahead = sent = null;
  }

  void dispose() => _rest?.cancel();
}
