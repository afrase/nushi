import 'dart:async';

import 'package:nushi/controls/toast.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/native/native.dart';
import 'package:nushi/settings/settings_file.dart';

/// How long a settings file's toast stays, unless closed: long enough to
/// read the line it names and reach its button.
const settingsNoticeFor = Duration(seconds: 12);

/// Says what the Mac's settings file link has to say
/// ([SettingsFileLink.notices]) as failure toasts, under the window's
/// [ToastHost]: a file noticed broken, once until it reads again (taken
/// away when it does), and a change it refused. Each has **Edit as
/// JSON**, the file in Settings, where it is fixed (with a daemon before
/// the file's text calls, **Open file**: the user's editor).
class SettingsNotices extends StatefulWidget {
  const new({required this.daemon, required this.child, super.key});

  final Daemon daemon;
  final Widget child;

  @override
  State<SettingsNotices> createState() => _SettingsNoticesState();
}

class _SettingsNoticesState extends State<SettingsNotices> {
  StreamSubscription<SettingsNotice>? _heard;
  StreamSubscription<void>? _mended;

  /// Takes away the toast that said the file is broken, while it shows.
  VoidCallback? _broken;

  @override
  void initState() {
    super.initState();
    if (!widget.daemon.remote) {
      _heard = widget.daemon.settingsFile.notices.listen(_say);
      _mended = widget.daemon.settingsFile.mended.listen((_) => _fixed());
    }
  }

  @override
  void dispose() {
    unawaited(_heard?.cancel());
    unawaited(_mended?.cancel());
    super.dispose();
  }

  void _fixed() {
    _broken?.call();
    _broken = null;
  }

  void _say(SettingsNotice n) {
    if (!mounted) return;
    final close = showFailure(
      Toasts.maybeOf(context),
      n.text,
      duration: settingsNoticeFor,
      replace: true,
      action: switch (n.path) {
        '' => null,
        // The file in Settings itself, as VS Code's Open Settings.
        _ when widget.daemon.settingsFile.hasText => (
          label: 'Edit as JSON',
          onPressed: () => widget.daemon.openSettings(json: true),
        ),
        final path => (
          label: 'Open file',
          // design: the editor opening is the press's effect
          onPressed: () => unawaited(native.desktop.openAsText(path)),
        ),
      },
      key: ValueKey('settings-file ${n.text}'),
    );
    if (n.broken) _broken = close;
  }

  @override
  Widget build(BuildContext context) => widget.child;
}
