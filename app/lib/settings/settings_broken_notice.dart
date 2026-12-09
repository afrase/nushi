import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart' show SettingsFile;
import 'package:nushi/native/conventions.dart';
import 'package:nushi/native/native.dart';

/// Over the rows of each page the settings file keeps, while it doesn't
/// read (ADR 0166): why, that the rows can't change until it's fixed
/// (the daemon refuses a row's change, as VS Code refuses to write into
/// a file with errors), and where to fix it: Edit as JSON, the file in
/// Settings itself, or with a daemon before it your own editor; a file
/// that can't be read at all, Show in Finder. Nothing while it reads.
class SettingsBrokenNotice extends StatelessWidget {
  const new(this.daemon, {super.key});

  final Daemon daemon;

  @override
  Widget build(BuildContext context) {
    if (daemon.remote) return const SizedBox.shrink();
    final link = daemon.settingsFile;
    return ValueListenableBuilder<SettingsFile?>(
      valueListenable: link,
      builder: (context, file, _) {
        if (file == null || !file.broken || !link.live) {
          return const SizedBox.shrink();
        }
        final unreadable = file.problems
            .where((p) => p.kind == 'unreadable')
            .firstOrNull;
        final line = file.problems
            .where((p) => p.kind == 'syntax')
            .firstOrNull
            ?.line;
        final text = unreadable != null
            ? "settings.json can't be read (${unreadable.reason}). These "
                  "settings can't change until it can."
            : 'settings.json has an error on line ${line ?? 1}. These '
                  "settings can't change until it's fixed.";
        final (String action, VoidCallback onAction) = switch (unreadable) {
          _? => (
            conventions.reveal,
            () => native.desktop.reveal(file.path).ignore(),
          ),
          null when link.hasText => (
            'Edit as JSON',
            () => daemon.openSettings(json: true),
          ),
          null => (
            'Open file',
            () => native.desktop.openAsText(file.path).ignore(),
          ),
        };
        return Notice(
          text,
          key: const ValueKey('settings-broken-notice'),
          action: action,
          onAction: onAction,
          margin: const EdgeInsets.only(bottom: 20),
        );
      },
    );
  }
}
