import 'package:nushi/controls/controls.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart' show SettingsFile;
import 'package:nushi/native/conventions.dart';
import 'package:nushi/native/native.dart';

/// **Open in…**, at the title of each Settings page whose rows are kept
/// in the settings file (ADR 0166): the file opens in the user's own
/// editor, where a save applies at once, or shows in Finder, to copy it
/// to another computer or link it from dotfiles. A file not made yet is
/// made first, empty. None with a daemon before the settings file.
class SettingsFileButton extends StatelessWidget {
  const new(this.daemon, {super.key});

  final Daemon daemon;

  @override
  Widget build(BuildContext context) {
    if (daemon.remote) return const SizedBox.shrink();
    final link = daemon.settingsFile;
    return ValueListenableBuilder<SettingsFile?>(
      valueListenable: link,
      builder: (context, file, _) => file == null
          ? const SizedBox.shrink()
          : MenuButton(
              key: const ValueKey('settings-file-open-in'),
              label: 'Open in…',
              entries: [
                MenuEntry(
                  'Your editor',
                  detail: 'settings.json',
                  icon: Icons.edit_note,
                  running: '',
                  onPick: () => link.made().then(native.desktop.openAsText),
                ),
                MenuEntry(
                  conventions.reveal,
                  icon: Icons.folder_open_outlined,
                  running: '',
                  onPick: () => link.made().then(native.desktop.reveal),
                ),
              ],
            ),
    );
  }
}
