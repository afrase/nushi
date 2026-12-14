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
/// opens, again as the assistant's turn ends (what it wrote), and as the
/// Files pane's watches see `notes/` change (what anyone wrote): the
/// home's own listing, for `notes/` made, removed or given a file, and
/// `notes/`'s, for a note's change. One listing at a time. [list] is null
/// until the first answer; a failure is [error], the last list kept.
class NotesWatch extends ChangeNotifier {
  new(this.daemon, this.chat) {
    _busy = chat.busy;
    chat.addListener(_chatChanged);
    _home = FolderWatch(daemon, chat.id, '')..addListener(_homeChanged);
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

  /// The watch of the home's own folder, for `notes/`'s entry in it.
  late final FolderWatch _home;

  /// What [_home] last said of `notes/` (its kind and time, "" for none);
  /// null before its first answer, which lists nothing again.
  String? _homeSeen;

  /// The watch of `notes/`, made while the home lists it as a folder and
  /// made again when it comes back (a watch of a missing folder is
  /// refused, and stays so).
  FolderWatch? _folder;

  /// What [_folder] last listed: names and times, so only a change lists
  /// the notes again, not the watch's first answer.
  String? _seen;

  void _chatChanged() {
    final was = _busy;
    _busy = chat.busy;
    if (was && !_busy) _fetch();
  }

  void _homeChanged() {
    final entries = _home.entries;
    if (entries == null) return;
    final notes = entries.where((e) => e.name == notesFolder).firstOrNull;
    final seen = notes == null ? '' : '${notes.kind} ${notes.modifiedMs}';
    final was = _homeSeen;
    if (seen == was) return;
    _homeSeen = seen;
    final folder = notes?.kind == 'folder';
    if (!folder) {
      _unwatchFolder();
    } else if (_folder == null || was == '') {
      // Made, or made again: a new watch, the old one refused.
      _unwatchFolder();
      _folder = FolderWatch(daemon, chat.id, notesFolder)
        ..addListener(_folderChanged);
    }
    if (was != null) _fetch();
  }

  void _folderChanged() {
    final entries = _folder?.entries;
    if (entries == null) return;
    final seen = [
      for (final e in entries) '${e.name} ${e.kind} ${e.modifiedMs}',
    ].join('\n');
    final first = _seen == null;
    if (seen == _seen) return;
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

  void _unwatchFolder() {
    _folder
      ?..removeListener(_folderChanged)
      ..dispose();
    _folder = null;
    _seen = null;
  }

  @override
  void dispose() {
    _disposed = true;
    chat.removeListener(_chatChanged);
    _home
      ..removeListener(_homeChanged)
      ..dispose();
    _unwatchFolder();
    super.dispose();
  }
}
