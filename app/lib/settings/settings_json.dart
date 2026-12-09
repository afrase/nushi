import 'dart:async';
import 'dart:convert';

import 'package:connectrpc/connect.dart' show Code, ConnectException;
import 'package:crypto/crypto.dart' show sha256;
import 'package:flutter/foundation.dart';
import 'package:nushi/app_log.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/editor/syntax.dart' show languageKey, sourceLanguage;
import 'package:nushi/editor/syntax_spans.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/settings/settings_file.dart';
import 'package:sumi/sumi.dart';

/// The daemon's API with the settings file's text (`ReadSettingsText`,
/// `SaveSettingsText`; ADR 0166): an older daemon shows no JSON view.
const settingsJsonApi = 168;

/// What a file deleted while the view shows holds: an empty object under
/// a line that says what goes in it. A save makes the file again. (The
/// view's first read makes a file not made yet, as VS Code does.)
const settingsJsonStart =
    '// Only what you change goes here; Default settings lists every '
    'setting.\n{\n}\n';

/// UTF-8's byte order mark, which some editors put first in a file: kept
/// out of the editor and put back on a save, as VS Code keeps it.
const _bom = '﻿';

/// How the settings file's view stands.
enum SettingsJsonState {
  /// Its text is on its way.
  loading,

  /// Its text is in the [SettingsJson.controller].
  ready,

  /// The file can't be read at all ([SettingsJson.unreadable] says why).
  unreadable,

  /// The read failed for another reason ([SettingsJson.error]).
  failed,
}

/// The settings file in Settings' JSON view (ADR 0166), as VS Code's
/// editor holds `settings.json`: its text in sumi's controller, kept
/// while Settings is shut or shows its rows only while it has unsaved
/// edits, so they are never lost by a move the user didn't make (a chat
/// opened from a notification); saved whole, only on the text it was
/// opened on.
/// A change of the file while there are no unsaved edits is taken in;
/// with unsaved edits [changedOnDisk] says so, and nothing is dropped
/// until the user picks, as the Files pane's editor asks: Compare
/// ([diskText]), [useTheirs] or [overwrite]. One per [SettingsFileLink],
/// the Mac's.
final class SettingsJson extends ChangeNotifier {
  new(this.link) {
    link.addListener(_fileChanged);
  }

  /// The link whose file this is.
  final SettingsFileLink link;

  Daemon get daemon => link.daemon;

  CodeTextController? _controller;

  /// The text being edited; null until first read.
  CodeTextController? get controller => _controller;

  SettingsJsonState _state = SettingsJsonState.loading;
  SettingsJsonState get state => _state;

  /// Why the file can't be read ("it isn't a plain file").
  String unreadable = '';

  /// What failed reading it otherwise.
  Object? error;

  /// The sum of the text the editor's saved snapshot is: the file's as
  /// read or saved; "" for no file.
  String _base = '';
  String _baseText = '';

  bool _missing = false;
  bool _hadBom = false;
  bool _saving = false;
  bool _reading = false;
  bool _disposed = false;

  /// The file went while the view showed it: the view shows
  /// [settingsJsonStart], and a save makes it again.
  bool get missing => _missing;

  /// The file changed on disk since its text was read or saved, while
  /// the editor has unsaved edits: neither is dropped until the user
  /// picks.
  bool get changedOnDisk => _changedOnDisk;
  set changedOnDisk(bool on) {
    _changedOnDisk = on;
    if (!on) _compared = null;
  }

  bool _changedOnDisk = false;

  /// The sum of the disk's text Compare last showed, while the file is
  /// changed on disk: Overwrite with mine writes over that text only.
  String? _compared;

  /// Whether the editor's text differs from the file it was read from.
  bool get unsaved => _controller?.isClean == false;

  /// Whether a save has something to do: unsaved edits, or a file not
  /// made yet.
  bool get canSave =>
      _state == SettingsJsonState.ready && (unsaved || _missing);

  /// The text in the editor, as a save writes it.
  String get text => _controller?.document.rawChunks().join() ?? '';

  /// The text it was opened on, or last saved.
  String get savedText => _baseText;

  /// Reads the file into the editor, unless it holds a text already; a
  /// file not made yet is made first, empty, as VS Code's Open User
  /// Settings (JSON) makes it.
  Future<void> open() async {
    if (_reading || _controller != null && _state == SettingsJsonState.ready) {
      return;
    }
    await _read(into: _controller, make: true);
  }

  /// The view went: a text with no unsaved edits is let go, so nothing
  /// reads the file for a view no one sees; the next [open] reads it
  /// afresh. Unsaved edits are kept, and only said changed on disk.
  void close() {
    final c = _controller;
    if (_disposed || c == null || unsaved || _saving) return;
    _controller = null;
    _state = SettingsJsonState.loading;
    changedOnDisk = false;
    c
      ..clean.removeListener(notifyListeners)
      ..dispose();
  }

  /// Reads the file again after a failure, or once it can be read.
  Future<void> retry() => _read(into: _controller);

  /// The file as the link had it when the last read started: a read
  /// that failed is tried again only for a newer one.
  SettingsFile? _tried;

  /// Reads the file: into a new controller ([into] null) or, the one
  /// there being clean (or [force]), into it, the place kept; with
  /// [make] a file not made yet is made first.
  Future<void> _read({
    required CodeTextController? into,
    bool force = false,
    bool make = false,
  }) async {
    _reading = true;
    final seen = _tried = link.value;
    if (into == null) {
      _state = SettingsJsonState.loading;
      notifyListeners();
    }
    try {
      var r = await daemon.client.readSettingsText(ReadSettingsTextRequest());
      if (make && r.missing && !_disposed) {
        try {
          await link.made();
          r = await daemon.client.readSettingsText(ReadSettingsTextRequest());
        } on Object catch (e) {
          // Not made: shown as no file, which a save makes.
          appLog.warn('making settings.json', {'err': '$e'});
        }
      }
      if (_disposed) return;
      final (text, bom) = _decode(r.text, missing: r.missing);
      final c = _controller;
      if (c != null && c.isComposing) c.commitComposing();
      if (c != null && !c.isClean && !force) {
        // Typed into meanwhile, or kept through a time the file couldn't
        // be read (Use theirs then failed): shown again, the user picks.
        changedOnDisk = r.sha256 != _base;
        _state = SettingsJsonState.ready;
        return;
      }
      _missing = r.missing;
      _hadBom = bom;
      _base = r.sha256;
      _baseText = text;
      changedOnDisk = false;
      if (c == null) {
        _controller = _make(text);
      } else {
        c
          ..replaceAll(text, history: ExternalHistory.clear)
          ..markSaved(c.document);
      }
      _state = SettingsJsonState.ready;
    } on ConnectException catch (e) {
      if (_disposed) return;
      if (e.code == Code.failedPrecondition) {
        unreadable = e.message;
        _state = SettingsJsonState.unreadable;
      } else if (_controller == null) {
        error = e;
        _state = SettingsJsonState.failed;
      } else {
        rethrow;
      }
    } finally {
      _reading = false;
      if (!_disposed) {
        notifyListeners();
        // The file changed while it was read: the change, not dropped.
        if (!identical(link.value, seen)) _fileChanged();
      }
    }
  }

  CodeTextController _make(String text) {
    final c = CodeTextController(
      text,
      readOnly: false,
      tabSize: 2,
      indent: const IndentUnit.spaces(2),
      language: switch (sourceLanguage('settings.json', text)) {
        final language? => languageKey(language),
        null => null,
      },
      syntax: nushiSyntax,
    );
    c.clean.addListener(notifyListeners);
    return c;
  }

  /// Saves the editor's text whole, on the text it was read from. The
  /// file changed since: [changedOnDisk], nothing written, and refused
  /// with what to do instead ([SettingsJsonConflict]), so the press shows
  /// something (in the leave dialog too), whether the watch said the
  /// change first or the daemon's refusal did. A refusal (read-only) is
  /// thrown, for the press to show.
  Future<void> save() async {
    const changed = SettingsJsonConflict(
      'settings.json changed on disk: Compare, Use theirs or Overwrite '
      'with mine',
    );
    if (changedOnDisk && unsaved) throw changed;
    if (!await _save(over: null)) throw changed;
  }

  /// Saves the editor's text whole over the file as it is on disk
  /// (Overwrite with mine): over the text Compare showed, once compared,
  /// else over the newest the watch said. The file changed again since
  /// it was compared: refused ([SettingsJsonConflict]), the bar staying.
  Future<void> overwrite() async {
    final over = _compared ?? link.value?.sha256 ?? _base;
    if (!await _save(over: over)) {
      throw const SettingsJsonConflict(
        'settings.json changed on disk again: Compare it again, then '
        'Overwrite with mine or Use theirs',
      );
    }
  }

  /// Saves on the text whose sum is [over], or the editor's base: false
  /// when the daemon refused it, the file changed since.
  Future<bool> _save({required String? over}) async {
    final c = _controller;
    if (c == null || _saving || !canSave && over == null) return true;
    if (c.isComposing) c.commitComposing();
    final doc = c.document;
    final raw = doc.rawChunks().join();
    final bytes = utf8.encode(_hadBom ? '$_bom$raw' : raw);
    _saving = true;
    notifyListeners();
    SettingsFile? after; // the file once saved
    var refused = false;
    try {
      final r = await daemon.client.saveSettingsText(
        SaveSettingsTextRequest(text: bytes, baseSha256: over ?? _base),
      );
      if (_disposed) return true;
      // The editor holds what was sent, so that is its base: the file can
      // hold more (the daemon's one-time move adds the old settings to
      // the first good save), and then it differs from it, and is read
      // again below, or the next save would drop what was added unseen.
      _base = sha256.convert(bytes).toString();
      _baseText = raw;
      _missing = false;
      changedOnDisk = false;
      c.markSaved(doc);
      after = r.file;
    } on ConnectException catch (e) {
      if (e.code != Code.aborted) rethrow;
      // Said on the view, with what to do: its effect. Compared text
      // stays compared: only what Compare showed may be written over.
      // The watch may not have said the change yet: the bar stays all
      // the same, not taken down by the older sum it still has.
      refused = true;
      if (!_disposed) _changedOnDisk = true;
    } finally {
      _saving = false;
      if (!_disposed) {
        notifyListeners();
        switch (after) {
          case null when !refused:
            _fileChanged();
          case final f? when f.sha256 != _base && !unsaved:
            unawaited(_read(into: c).catchError((Object _) {}));
          case final f? when (link.value?.version ?? f.version) > f.version:
            // The watch said a later change while the save was answered,
            // which the view didn't look at then: looked at now.
            _fileChanged();
          case _:
          // Saved as sent, a watch behind the save changing nothing; or
          // refused, the change on disk said until the watch's next word.
        }
      }
    }
    return !refused;
  }

  /// The file's text as it is on disk now, for Compare: what Overwrite
  /// with mine then writes over.
  Future<String> diskText() async {
    final r = await daemon.client.readSettingsText(ReadSettingsTextRequest());
    if (changedOnDisk) _compared = r.sha256;
    return _decode(r.text, missing: r.missing).$1;
  }

  /// Takes the file as it is on disk, the unsaved edits dropped (Discard,
  /// Use theirs).
  Future<void> useTheirs() => _read(into: _controller, force: true);

  /// The file changed (the link's watch): taken in when the editor has
  /// no unsaved edits, else said ([changedOnDisk]). A view that couldn't
  /// read it reads it again once the file can be read, whatever its sum
  /// (the same text back, permission given again).
  void _fileChanged() {
    final f = link.value;
    final c = _controller;
    if (f == null || _saving || _reading || _disposed) return;
    if (_state != SettingsJsonState.ready) {
      if (_state == SettingsJsonState.loading ||
          identical(f, _tried) ||
          f.problems.any((p) => p.kind == 'unreadable')) {
        return;
      }
      unawaited(_read(into: c).catchError((Object _) {}));
      return;
    }
    if (c == null) return;
    if (f.sha256 == _base) {
      if (changedOnDisk) {
        changedOnDisk = false; // put back as it was
        notifyListeners();
      }
      return;
    }
    if (!unsaved) {
      unawaited(_read(into: c).catchError((Object _) {}));
    } else if (!changedOnDisk) {
      changedOnDisk = true;
      notifyListeners();
    }
  }

  @override
  void dispose() {
    _disposed = true;
    link.removeListener(_fileChanged);
    _controller?.clean.removeListener(notifyListeners);
    _controller?.dispose();
    super.dispose();
  }
}

/// The file's [bytes] as the editor shows them, a byte order mark taken
/// off (true when there was one); [settingsJsonStart] for no file. The
/// mark is told from the bytes: Dart's UTF-8 decoder drops it unsaid.
(String, bool) _decode(List<int> bytes, {required bool missing}) {
  if (missing) return (settingsJsonStart, false);
  final bom =
      bytes.length >= 3 &&
      bytes[0] == 0xEF &&
      bytes[1] == 0xBB &&
      bytes[2] == 0xBF;
  final text = utf8.decode(bytes, allowMalformed: true);
  return (text.startsWith(_bom) ? text.substring(1) : text, bom);
}

/// A save the file's change on disk stands in the way of, saying what to
/// do instead.
final class SettingsJsonConflict implements Exception {
  const new(this.message);

  final String message;

  @override
  String toString() => message;
}
