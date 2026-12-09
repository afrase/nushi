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
/// [ToastHost]: a file noticed broken, once until it reads again, and a
/// change it refused. Each has **Open file**, which opens the file in the
/// user's editor, where it is fixed.
class SettingsNotices extends StatefulWidget {
  const new({required this.daemon, required this.child, super.key});

  final Daemon daemon;
  final Widget child;

  @override
  State<SettingsNotices> createState() => _SettingsNoticesState();
}

class _SettingsNoticesState extends State<SettingsNotices> {
  StreamSubscription<SettingsNotice>? _heard;

  @override
  void initState() {
    super.initState();
    if (!widget.daemon.remote) {
      _heard = widget.daemon.settingsFile.notices.listen(_say);
    }
  }

  @override
  void dispose() {
    unawaited(_heard?.cancel());
    super.dispose();
  }

  void _say(SettingsNotice n) {
    if (!mounted) return;
    showFailure(
      Toasts.maybeOf(context),
      n.text,
      duration: settingsNoticeFor,
      replace: true,
      action: n.path.isEmpty
          ? null
          : (
              label: 'Open file',
              // design: the editor opening is the press's effect
              onPressed: () => unawaited(native.desktop.openAsText(n.path)),
            ),
      key: ValueKey('settings-file ${n.text}'),
    );
  }

  @override
  Widget build(BuildContext context) => widget.child;
}
