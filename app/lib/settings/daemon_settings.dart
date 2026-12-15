import 'dart:async';

import 'package:flutter/foundation.dart';

import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/settings/file_settings.dart';
import 'package:nushi/settings/settings_file.dart';

/// The daemon's settings while Settings is open (ADR 0087): asked for as
/// it opens, asked again once the daemon is back if it was gone, and
/// changed one change after another. Settings makes one and disposes it
/// as it closes, and hands it to the pages that show a daemon setting; the
/// next open asks again, so nothing kept here outlives a look at the page
/// (a paired device or a newer daemon may have changed them meanwhile).
/// Its value is null until the daemon said. With a daemon that has the
/// settings file (ADR 0166), a change is an edit of the file, and a
/// change of the file (a hand edit too) asks again, so the rows follow it.
class DaemonSettings extends ValueNotifier<Settings?> {
  /// Asks [daemon] for its settings at once.
  new(this.daemon) : super(null) {
    _ask();
    if (!daemon.remote) daemon.settingsFile.addListener(_fileChanged);
  }

  /// Whose settings these are.
  final Daemon daemon;

  Settings? _set; // as the last change set them
  bool _asking = false;
  bool _disposed = false;

  // The settings asked for while the daemon was gone.
  late final _again = LoadAgain(daemon, () {
    if (!_disposed) _ask();
  });

  /// The changes being made, one after another: each sends every setting
  /// (SetSettings), so each starts from what the one before set.
  Future<void> _changes = Future.value();

  void _ask() {
    if (value != null || _asking) return;
    _asking = true;
    unawaited(
      daemon.client
          .getSettings(GetSettingsRequest())
          .then(
            (r) => _disposed ? null : value = r.settings,
            onError: _again.failed, // asked again when the daemon is back
          )
          .whenComplete(() => _asking = false),
    );
  }

  // The file changed: its values are asked for again, unless a change
  // is being made, which asks itself.
  void _fileChanged() {
    if (_disposed || _asking || _changing > 0 || value == null) return;
    _asking = true;
    unawaited(
      daemon.client
          .getSettings(GetSettingsRequest())
          .then(
            (r) {
              if (_disposed || _changing > 0) return;
              _set = r.settings;
              value = r.settings;
            },
            onError: (Object _) {}, // asked again with the next change
          )
          .whenComplete(() => _asking = false),
    );
  }

  int _changing = 0;

  /// Sets the daemon's settings: [f] applied to them, after the changes
  /// asked before it. Only once they came (a row shows only then). With
  /// the settings file watched, the settings [f] changed are edited in
  /// it; one it refuses (broken) was said in a toast, and the row keeps
  /// the value in force.
  Future<void> change(void Function(Settings) f) {
    _changing++;
    final done = _changes
        .then((_) async {
          final was = _set ?? value!;
          final set = was.deepCopy();
          f(set);
          final link = daemon.remote ? null : daemon.settingsFile;
          if (link != null && link.live) {
            final edits = {
              for (final d in daemonFileSettings)
                if (d.value case final v? when v(was) != v(set)) d.id: v(set),
            };
            try {
              if (edits.isNotEmpty) await link.edit(edits);
            } on SettingsRefused {
              return;
            }
            final now = (await daemon.client.getSettings(GetSettingsRequest()))
                .settings;
            _set = now;
            if (!_disposed) value = now;
            return;
          }
          await daemon.client.setSettings(SetSettingsRequest(settings: set));
          _set = set; // the next change's start, closed or not
          if (!_disposed) value = set;
        })
        .whenComplete(() => _changing--);
    _changes = done.then((_) {}, onError: (_) {}); // a failure is the asker's
    return done;
  }

  @override
  void dispose() {
    _disposed = true;
    if (!daemon.remote) daemon.settingsFile.removeListener(_fileChanged);
    _again.cancel();
    super.dispose();
  }
}
