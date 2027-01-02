import 'dart:convert';
import 'dart:io';
import 'dart:math';

import 'package:flutter/foundation.dart';
import 'package:nushi/composer/draft.dart';
import 'package:nushi/composer/drafts_mac.dart';
import 'package:nushi/composer/first_send.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart' show ImageData;
import 'package:nushi/native/file_mode.dart';

/// The drafts available to edit and the IDs of records the store couldn't
/// restore (`unread`). A missing image alone doesn't make a record unread.
typedef LoadedDrafts = ({List<LocalDraft> drafts, List<String> unread});

/// A prompt and its destination and agent choices before a chat exists.
/// The desktop app listens for changes and saves them with [LocalDrafts.save].
final class LocalDraft extends ChangeNotifier {
  new _(this.id, this._dir) : _files = DraftFiles(_dir.path) {
    for (final l in <Listenable>[
      draft,
      folder,
      worktree,
      agent,
      model,
      effort,
      _missing,
    ]) {
      l.addListener(notifyListeners);
    }
  }

  /// An opaque ID on this device, independent of any daemon chat ID.
  final String id;
  final draft = Draft();

  /// The project folder, or an empty string to request a scratch folder.
  final ValueNotifier<String> folder = ValueNotifier('');

  /// Whether to request a worktree. Saving the draft doesn't create one.
  final ValueNotifier<bool> worktree = ValueNotifier(false);
  final ValueNotifier<String> agent = ValueNotifier('');
  final ValueNotifier<String> model = ValueNotifier('');
  final ValueNotifier<String> effort = ValueNotifier('');

  final _missing = ValueNotifier<List<String>>(const []);

  /// Names of images the store couldn't read. Saves retain their places in
  /// attachment order until [forgetMissingImage] removes the references.
  ValueListenable<List<String>> get missingImages => _missing;

  /// Removes all references to [name] from [missingImages] in memory.
  /// The desktop app saves the change like any other edit.
  void forgetMissingImage(String name) =>
      _missing.value = [..._missing.value.where((n) => n != name)];

  /// The saved first Send, if any. Its presence does not prove delivery.
  /// Setting or removing it does not notify listeners: it is not an edit.
  FirstSend? get pendingSend => _pendingSend;
  FirstSend? _pendingSend;

  final Directory _dir;

  // For its images only: its save would delete every file it doesn't know.
  final DraftFiles _files;

  // What the record held when last read or written here; null for none.
  String? _last;

  // The image names in it, in order.
  List<String> _names = const [];
  bool _discarded = false;

  File get _record => File('${_dir.path}/draft.json');
  File get _tmp => File('${_record.path}.tmp');
  Directory get _images => Directory('${_dir.path}/drafts');

  // The names and types DraftFiles reads back. Anything else could name a
  // file outside the folder, or one never found again.
  static final _imageName = RegExp(r'^[0-9]+-[0-9]+\.[a-z]+$');
  static final _imageType = RegExp(r'^image/[a-z]+$');

  /// Whether [draft] is empty and no missing image remains. Destination
  /// and agent choices alone don't keep a draft on disk. A [pendingSend]
  /// does, even while this is true.
  bool get isEmpty => draft.isEmpty && _missing.value.isEmpty;

  Map<String, Object?> _json(List<String> images) => {
    'folder': folder.value,
    'worktree': worktree.value,
    'agent': agent.value,
    'model': model.value,
    'effort': effort.value,
    'draft': {...draft.toJson(), if (images.isNotEmpty) 'images': images},
    // Left out when there is none: an older build leaves a record with a key
    // it doesn't know as it is, and must still open the others.
    'pendingSend': ?_pendingSend?.toJson(),
  };

  // images with each missing one back after the one it followed.
  List<String> _withMissing(List<String> images) {
    final all = [...images];
    for (final name in _missing.value) {
      final before = _names.sublist(0, _names.indexOf(name));
      all.insert(all.lastIndexWhere(before.contains) + 1, name);
    }
    return all;
  }

  // A link could take a read, a write or a cleanup out of the store.
  void _refuseLinks() {
    for (final e in [_dir.parent, _dir, _images, _record, _tmp]) {
      if (FileSystemEntity.isLinkSync(e.path)) {
        throw FileSystemException('', e.path);
      }
    }
  }

  bool _isLink(String image) =>
      FileSystemEntity.isLinkSync('${_images.path}/$image');

  String? get _now => _record.existsSync() ? _record.readAsStringSync() : null;

  Never _changed() => throw FileSystemException('', _record.path);

  void _restore() {
    _refuseLinks();
    final text = _record.readAsStringSync();
    final record = jsonDecode(text);
    if (record case {
      'folder': final String folder,
      'worktree': final bool worktree,
      'agent': final String agent,
      'model': final String model,
      'effort': final String effort,
      'draft': final Map<String, Object?> written,
    }) {
      this.folder.value = folder;
      this.worktree.value = worktree;
      this.agent.value = agent;
      this.model.value = model;
      this.effort.value = effort;
      final names = <String>[];
      final missing = <String>[];
      draft.restore(
        written,
        image: (name) {
          if (!_imageName.hasMatch(name) || _isLink(name)) {
            throw const FormatException();
          }
          names.add(name);
          final image = _files.image(name);
          if (image == null) missing.add(name);
          return image;
        },
      );
      _names = names;
      _missing.value = missing;
      if (record case {'pendingSend': final send}) {
        _pendingSend = FirstSend.fromJson(send);
      }
    } else {
      throw const FormatException();
    }
    // A newer build's key or a damaged item would be lost by the next save.
    if (!_covers(_json(_names), record)) throw const FormatException();
    _last = text;
  }

  // Values may differ: restoring can move the cursor or end a code box.
  static bool _covers(Object? read, Object? written) => switch ((
    read,
    written,
  )) {
    (final Map<String, Object?> r, final Map<String, Object?> w) =>
      w.entries.every(
        (e) => r.containsKey(e.key) && _covers(r[e.key], e.value),
      ),
    (final List<Object?> r, final List<Object?> w) =>
      r.length == w.length && w.indexed.every((e) => _covers(r[e.$1], e.$2)),
    (_, Map() || List()) => false,
    _ => true,
  };

  String _keep(ImageData image) =>
      _files.keepImage(image) ?? (throw const FileSystemException());

  void _write() {
    _refuseLinks();
    // Another run or a newer build wrote or removed it since: not ours to
    // replace or bring back.
    if (_now != _last) _changed();
    for (final image in draft.images.value) {
      if (!_imageType.hasMatch(image.mimeType)) {
        throw ArgumentError.value(image.mimeType);
      }
    }
    // Draft.toJson would leave out a file that has only its bytes.
    if (draft.files.value.any((f) => f.data != null || f.path.isEmpty)) {
      throw ArgumentError();
    }
    privateDir(_dir.parent);
    privateDir(_dir);
    final names = _withMissing([...draft.images.value.map(_keep)]);
    // One already kept may be a link by now, which no load would read.
    if (names.any(_isLink)) throw const FileSystemException();
    final text = jsonEncode(_json(names));
    // writeWhole writes into a file left there, which may be a hard link to
    // another draft's record.
    final left = FileSystemEntity.typeSync(_tmp.path, followLinks: false);
    if (left == FileSystemEntityType.file) {
      _tmp.deleteSync();
    } else if (left != FileSystemEntityType.notFound) {
      throw FileSystemException('', _tmp.path);
    }
    writeWhole(_record, utf8.encode(text));
    _last = text;
    _names = names;
    try {
      _sweep({...names});
    } on Object {
      // The draft is saved. The next save or discard sweeps again.
    }
  }

  void _eraseRecord() {
    _refuseLinks();
    final now = _now;
    if (now != null) {
      if (now != _last) _changed();
      _record.deleteSync();
    }
    _last = null;
  }

  void _eraseRest() {
    if (_tmp.existsSync()) _tmp.deleteSync();
    _sweep(const {});
    _removeEmpty(_dir);
    _removeEmpty(_dir.parent);
  }

  // Only names DraftFiles makes, and what a write cut short left of one.
  void _sweep(Set<String> kept) {
    if (!_images.existsSync()) return;
    for (final f in _images.listSync(followLinks: false).whereType<File>()) {
      final name = f.uri.pathSegments.last;
      final made = name.endsWith('.tmp')
          ? name.substring(0, name.length - 4)
          : name;
      if (_imageName.hasMatch(made) && !kept.contains(name)) f.deleteSync();
    }
    _removeEmpty(_images);
  }

  static void _removeEmpty(Directory dir) {
    if (dir.existsSync() && dir.listSync().isEmpty) dir.deleteSync();
  }
}

/// Desktop drafts kept apart from chat drafts (ADR 0062). Each draft
/// has its own record and images under `local-drafts/<id>/`.
///
/// On macOS and Linux, files get mode 0600 before rename and new folders
/// get mode 0700. Existing folder permissions stay unchanged.
///
/// [save] and [discard] reject another store's open draft. Both check for
/// changes to the record since the last read or write. These checks don't
/// serialize simultaneous writers.
final class LocalDrafts {
  /// Uses [dataDir] as the data folder. Call [load] to read saved drafts.
  new(String dataDir) : _root = Directory('$dataDir/local-drafts');

  final Directory _root;
  final _open = <String, LocalDraft>{};

  static final _id = RegExp(r'^[0-9a-f]{32}$');

  /// Creates a draft in memory with a new local ID. Writes nothing to disk.
  LocalDraft create() {
    final id = _newId();
    return _open[id] = _at(id);
  }

  static String _newId() {
    final random = Random.secure();
    return [
      for (var i = 0; i < 16; i++)
        random.nextInt(256).toRadixString(16).padLeft(2, '0'),
    ].join();
  }

  LocalDraft _at(String id) => LocalDraft._(id, Directory('${_root.path}/$id'));

  /// Lists saved drafts and reuses those already open in this store.
  /// Leaves records it can't restore untouched and returns their IDs in
  /// `unread`.
  LoadedDrafts load() {
    final drafts = <LocalDraft>[];
    final unread = <String>[];
    if (!_root.existsSync()) return (drafts: drafts, unread: unread);
    final ids = [
      for (final d in _root.listSync(followLinks: false).whereType<Directory>())
        d.uri.pathSegments.lastWhere((s) => s.isNotEmpty),
    ]..sort();
    for (final id in ids.where(_id.hasMatch)) {
      final draft = _open[id] ?? _at(id);
      final record = FileSystemEntity.typeSync(
        draft._record.path,
        followLinks: false,
      );
      if (record == FileSystemEntityType.notFound) continue;
      if (!_open.containsKey(id)) {
        try {
          draft._restore();
        } on Object {
          unread.add(id);
          continue;
        }
        _open[id] = draft;
      }
      drafts.add(draft);
    }
    return (drafts: drafts, unread: unread);
  }

  // Whether draft is still this store's: not once it's discarded. Another
  // store's is refused.
  bool _holds(LocalDraft draft) {
    if (identical(_open[draft.id], draft)) return true;
    if (draft._discarded) return false;
    throw ArgumentError.value(draft.id);
  }

  /// Saves [draft], or removes its saved copy if it is empty and no first
  /// Send is pending. Ignores late saves of a discarded draft. Refuses to
  /// recreate a record deleted elsewhere.
  ///
  /// Throws for unsupported attachments or failed writes. Only the record
  /// replacement is atomic. A failed save can leave unused images. The next
  /// save or discard retries image cleanup if it failed after the write.
  void save(LocalDraft draft) {
    // A save still on its way mustn't bring a discarded draft back.
    if (!_holds(draft) || draft._discarded) return;
    if (draft.isEmpty && draft._pendingSend == null) {
      draft
        .._eraseRecord()
        .._eraseRest();
    } else {
      draft._write();
    }
  }

  /// Saves [draft] and a snapshot of its first Send in one write, then
  /// returns the snapshot. Returns null and writes nothing if the draft is
  /// ineligible or a Send is already pending. Throws if the write fails,
  /// which leaves no Send pending.
  FirstSend? prepare(LocalDraft draft) {
    if (!_holds(draft) ||
        draft._discarded ||
        draft._pendingSend != null ||
        draft._missing.value.isNotEmpty ||
        draft.agent.value.isEmpty ||
        !isPlainText(draft.draft)) {
      return null;
    }
    final send = FirstSend(
      requestId: _newId(),
      text: draft.draft.text.text,
      folder: draft.folder.value,
      worktree: draft.worktree.value,
      agent: draft.agent.value,
      model: draft.model.value,
      effort: draft.effort.value,
    );
    _savePending(draft, send);
    return send;
  }

  /// Saves [draft] without its pending Send if [requestId] matches, and
  /// returns whether it did. If this throws, [LocalDraft.pendingSend] says
  /// whether the snapshot is still saved.
  bool resolve(LocalDraft draft, String requestId) {
    if (!_holds(draft) || draft._pendingSend?.requestId != requestId) {
      return false;
    }
    _savePending(draft, null);
    return true;
  }

  // In memory the draft has what its record has, also when the save throws:
  // it may have failed before the record changed, or in the cleanup after.
  void _savePending(LocalDraft draft, FirstSend? send) {
    final LocalDraft(_pendingSend: was, _last: record) = draft;
    draft._pendingSend = send;
    try {
      save(draft);
    } on Object {
      if (draft._last == record) draft._pendingSend = was;
      rethrow;
    }
  }

  /// Deletes the record, then removes only recognized image and temporary
  /// files for this draft. Leaves linked files alone. If cleanup throws,
  /// call [discard] again to retry it. Throws a [StateError] and deletes
  /// nothing while a first Send is pending.
  void discard(LocalDraft draft) {
    if (!_holds(draft)) return;
    if (draft._pendingSend != null) throw StateError('a Send is pending');
    draft
      .._eraseRecord()
      .._discarded = true
      .._eraseRest(); // one that fails can be tried again
    _open.remove(draft.id);
  }
}
