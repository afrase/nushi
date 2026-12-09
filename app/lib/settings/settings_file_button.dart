import 'package:nushi/controls/controls.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/native/conventions.dart';
import 'package:nushi/native/native.dart';

/// The settings file's buttons at the title of each Settings page whose
/// rows are kept in it (ADR 0166), and of the file's own view ([json]):
/// **Open in…**, which opens the file in the user's own editor, where a
/// save applies at once, or shows it in Finder, to copy it to another
/// computer or link it from dotfiles (a file not made yet is made first,
/// empty); then **Edit as JSON**, the file in Settings itself, as VS
/// Code's Open Settings (JSON), which reads **Show rows** there. That one
/// is last and keeps one width for both words, so it stays where it is
/// as it's pressed, beside the title or under it in a narrow window.
/// None with a daemon before the settings file; Edit as JSON none with
/// one before its text calls. While the file's view keeps unsaved edits
/// and the rows show, Unsaved says so before them.
class SettingsFileButton extends StatelessWidget {
  const new(this.daemon, {super.key, this.json = false});

  final Daemon daemon;

  /// Whether the file's view shows.
  final bool json;

  @override
  Widget build(BuildContext context) {
    if (daemon.remote) return const SizedBox.shrink();
    final link = daemon.settingsFile;
    return ListenableBuilder(
      listenable: Listenable.merge([link, link.json]),
      builder: (context, _) => link.value == null
          ? const SizedBox.shrink()
          // Wrapping rather than running off a narrow page: the toggle
          // keeps one width for both its words, so it wraps alike in both.
          : Wrap(
              spacing: 8,
              runSpacing: 8,
              crossAxisAlignment: WrapCrossAlignment.center,
              children: [
                // Unsaved edits kept while the rows show (a move the user
                // didn't make): said here, where the button leads to them.
                if (!json && link.json.unsaved)
                  const NotePill(
                    'Unsaved',
                    key: ValueKey('settings-json-kept'),
                    tone: NoteTone.needs,
                    icon: Icons.circle,
                    tip: 'settings.json has unsaved changes: Edit as JSON',
                  ),
                MenuButton(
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
                if (link.hasText) _toggle(),
              ],
            ),
    );
  }

  Widget _toggle() => Button(
    key: const ValueKey('settings-json-toggle'),
    label: json ? 'Show rows' : 'Edit as JSON',
    icon: json ? Icons.view_agenda_outlined : Icons.data_object,
    roomFor: const ['Edit as JSON', 'Show rows'],
    tooltip: json ? 'Settings as rows' : 'settings.json, in Settings',
    onPressed: json
        ? () => daemon.leaveSettings(daemon.openSettings)
        : () => daemon.openSettings(json: true),
  );
}
