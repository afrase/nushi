import 'package:nushi/controls/controls.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';

/// Settings' one **Edit as JSON** (ADR 0166), at its top right beside
/// Close, the same on every page, as VS Code's Open Settings (JSON) sits
/// at the top right of its Settings editor: it shows the settings file
/// in place of the rows, and there reads **Show rows**, lit, back to the
/// page last shown. It keeps one width for both words, so it never moves
/// as it's pressed. While the file's view keeps unsaved edits and the
/// rows show (a move the user didn't make), **Unsaved** before it says
/// so. None with a daemon before the file's text calls, or on the phone.
///
/// With [ghost] it is a copy that only keeps its room in a page's title
/// (`SettingsCorner`): no keys, nothing pressed.
class SettingsJsonToggle extends StatelessWidget {
  const new(this.daemon, {required this.json, super.key, this.ghost = false});

  final Daemon daemon;

  /// Whether the file's view shows.
  final bool json;

  final bool ghost;

  /// The gap after it, before Close; part of its width while it shows.
  static const gap = 8.0;

  /// About its width with the gap, for a page deciding whether its title's
  /// actions fit beside it (`SettingsPage`); [unsaved] with Unsaved too.
  static double about({required bool unsaved}) => unsaved ? 230 : 140;

  /// Whether it shows for [daemon] now.
  static bool shows(Daemon daemon) =>
      !daemon.remote && daemon.settingsFile.hasText;

  @override
  Widget build(BuildContext context) {
    // Settings builds it again as what it shows changes ([shows], Unsaved).
    if (!shows(daemon)) return const SizedBox.shrink();
    return Padding(
      padding: const EdgeInsets.only(right: gap),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        spacing: 8,
        children: [
          // Unsaved edits kept while the rows show: said here, where the
          // button leads to them.
          if (!json && daemon.settingsFile.json.unsaved)
            NotePill(
              'Unsaved',
              key: ghost ? null : const ValueKey('settings-json-kept'),
              tone: NoteTone.needs,
              icon: Icons.circle,
              tip: 'settings.json has unsaved changes: Edit as JSON',
            ),
          Button(
            key: ghost ? null : const ValueKey('settings-json-toggle'),
            label: json ? 'Show rows' : 'Edit as JSON',
            icon: json ? Icons.view_agenda_outlined : Icons.data_object,
            roomFor: const ['Edit as JSON', 'Show rows'],
            // Lit while the file shows: a state, not only its words.
            kind: json ? ButtonKind.lit : ButtonKind.secondary,
            tooltip: json ? 'Settings as rows' : 'settings.json, in Settings',
            onPressed: ghost
                ? null
                : json
                ? () => daemon.leaveSettings(daemon.openSettings)
                : () => daemon.openSettings(json: true),
          ),
        ],
      ),
    );
  }
}
