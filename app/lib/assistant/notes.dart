import 'dart:async';

import 'package:connectrpc/connect.dart' as connect;
import 'package:flutter/foundation.dart';

import 'package:nushi/assistant/memory_files.dart' show FolderWatch;
import 'package:nushi/chats/chat.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

/// The home's folder the assistant writes its notes in (ADR 0168's
/// amendment of 2026-12-14).
const notesFolder = 'notes';

/// How many notes Today's Notes shows; the rest are in the Files pane.
const notesShown = 6;

/// One document the assistant wrote for the user (the daemon's
/// `AssistantNote`).
@immutable
final class NoteRow {
  const new({required this.path, this.title = '', this.changed});

  /// [n] as the daemon sends it.
  factory of(AssistantNote n) => NoteRow(
    path: n.path,
    title: n.title,
    changed: n.changed == 0
        ? null
        : DateTime.fromMillisecondsSinceEpoch(n.changed.toInt()),
  );

  /// Its path in the home ("notes/1-1-ben.md").
  final String path;

  /// Its first heading, or an HTML page's title; empty for none.
  final String title;

  /// When it last changed; null when the daemon didn't say.
  final DateTime? changed;

  /// What its row says: its title, else its file's name.
  String get name => title.isNotEmpty ? title : path.split('/').last;

  @override
  bool operator ==(Object other) =>
      other is NoteRow &&
      other.path == path &&
      other.title == title &&
      other.changed == changed;

  @override
  int get hashCode => Object.hash(path, title, changed);
}

/// The notes as the daemon lists them (ListAssistantNotes, API 172): the
/// newest, newest change first, and how many there are.
@immutable
final class NotesList {
  const new({this.notes = const [], this.total = 0});

  /// [r] as the daemon sends it.
  factory of(ListAssistantNotesResponse r) => NotesList(
    notes: [for (final n in r.notes) NoteRow.of(n)],
    total: r.total,
  );

  final List<NoteRow> notes;
  final int total;

  @override
  bool operator ==(Object other) =>
      other is NotesList &&
      other.total == total &&
      listEquals(other.notes, notes);

  @override
  int get hashCode => Object.hash(total, Object.hashAll(notes));
}

/// Today's notes, kept current while Today's column shows: listed as it
/// opens, again as the assistant's turn ends (what it wrote), and as
/// `notes/` changes in the Files pane's watch of it (what anyone wrote),
/// one listing at a time. [list] is null until the first answer; a
/// failure is [error], the last list kept.
class NotesWatch extends ChangeNotifier {
  new(this.daemon, this.chat) {
    _busy = chat.busy;
    chat.addListener(_chatChanged);
    _fetch();
  }

  final Daemon daemon;

  /// The assistant's chat, whose home's `notes/` this lists.
  final ChatState chat;

  NotesList? list;

  /// Why the last listing failed; empty once one goes.
  String error = '';

  bool _busy = false;
  bool _fetching = false;
  bool _again = false;
  bool _disposed = false;

  /// The Files pane's watch of `notes/`, made once the folder has notes
  /// (a watch of a missing folder is refused, and stays so).
  FolderWatch? _folder;

  /// What [_folder] last listed: names and times, so only a change lists
  /// the notes again, not the watch's first answer.
  String? _seen;

  void _chatChanged() {
    final was = _busy;
    _busy = chat.busy;
    if (was && !_busy) _fetch();
  }

  void _folderChanged() {
    final entries = _folder?.entries;
    if (entries == null) return;
    final seen = [
      for (final e in entries) '${e.name} ${e.kind} ${e.modifiedMs}',
    ].join('\n');
    final first = _seen == null;
    _seen = seen;
    if (!first) _fetch();
  }

  /// Lists the notes, or once more after the one going.
  void _fetch() {
    if (_fetching) {
      _again = true;
      return;
    }
    _fetching = true;
    unawaited(_list());
  }

  Future<void> _list() async {
    try {
      final now = await daemon.listAssistantNotes(limit: notesShown);
      if (_disposed) return;
      error = '';
      if (now != list) list = now;
      if (now.total > 0 && _folder == null) _watchFolder();
    } on connect.ConnectException catch (e) {
      if (_disposed) return;
      error = e.message;
    } finally {
      _fetching = false;
    }
    if (_disposed) return;
    notifyListeners();
    if (_again) {
      _again = false;
      _fetch();
    }
  }

  void _watchFolder() {
    _folder = FolderWatch(daemon, chat.id, notesFolder)
      ..addListener(_folderChanged);
  }

  @override
  void dispose() {
    _disposed = true;
    chat.removeListener(_chatChanged);
    _folder
      ?..removeListener(_folderChanged)
      ..dispose();
    super.dispose();
  }
}
