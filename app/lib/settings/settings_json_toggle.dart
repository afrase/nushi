import 'package:nushi/controls/controls.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/daemon/app_install.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/daemon/restart_daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/native/native.dart';
import 'package:nushi/settings/settings_json.dart';
import 'package:nushi/theme/theme.dart';

/// Settings' one **Edit as JSON** (ADR 0166), at its top right beside
/// Close, the same on every page, as VS Code's Open Settings (JSON) sits
/// at the top right of its Settings editor: it shows the settings file
/// in place of the rows, and there reads **Show rows**, lit, back to the
/// page last shown. It keeps one width for both words, so it never moves
/// as it's pressed. While the file's view keeps unsaved edits and the
/// rows show (a move the user didn't make), **Unsaved** before it says
/// so. None on the phone.
///
/// With a daemon before the file's text calls (an update waiting for the
/// daemon's restart, which comes once the chats are idle), or one that
/// doesn't answer, it is there all the same, faded: a press says why, and
/// for an older daemon offers the update bar's Restart now, the same
/// restart that asks before it stops anything. Its icon spins while the
/// daemon restarts.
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

  /// Whether it shows for [daemon] now: on the Mac, once a daemon answered.
  static bool shows(Daemon daemon) => !daemon.remote && daemon.daemonApi > 0;

  /// Whether it works for [daemon] now: the file's text can be read.
  static bool works(Daemon daemon) => daemon.settingsFile.hasText;

  /// Whether [daemon] is too old for the file's view.
  static bool older(Daemon daemon) => daemon.daemonApi < settingsJsonApi;

  @override
  Widget build(BuildContext context) {
    // Settings builds it again as what it shows changes ([shows], [works],
    // Unsaved, a restart).
    if (!shows(daemon)) return const SizedBox.shrink();
    if (!works(daemon)) return _off(context);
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

  /// Faded, with why it can't open the file and the way out.
  Widget _off(BuildContext context) {
    final old = older(daemon);
    final why = old
        ? "Restart Nushi's daemon to edit settings as JSON"
        : "Nushi's daemon isn't answering, so settings.json can't open";
    Widget button(OpenMenu? open) => Opacity(
      opacity: 0.55,
      child: Button(
        key: ghost ? null : const ValueKey('settings-json-toggle'),
        label: 'Edit as JSON',
        icon: Icons.data_object,
        roomFor: const ['Edit as JSON', 'Show rows'],
        // Its icon spins while the daemon restarts: what Restart now did.
        runningLabel: 'Edit as JSON',
        running: daemon.restarting,
        tooltip: why,
        onPressed: open,
      ),
    );
    return Padding(
      padding: const EdgeInsets.only(right: gap),
      child: ghost
          ? button(null)
          : Menu(
              entries: [
                MenuEntry.row((_) => _Why('$why.')),
                if (old && daemon.updatesWhenIdle) const MenuEntry.row(_waits),
                if (old && native.install.restartsDaemon)
                  MenuEntry(
                    'Restart now',
                    icon: Icons.restart_alt,
                    running: '',
                    onPick: () => restartDaemonAsking(context, daemon),
                  ),
              ],
              builder: (context, open) => button(open),
            ),
    );
  }
}

/// The update bar's words: the daemon updates by itself.
Widget _waits(VoidCallback _) =>
    const _Why('Nushi will update its daemon when the chats are idle.');

/// A line in the menu saying why the file can't open here.
class _Why extends StatelessWidget {
  const new(this.text);

  final String text;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    return Padding(
      padding: const EdgeInsets.fromLTRB(10, 4, 10, 6),
      child: ConstrainedBox(
        constraints: const BoxConstraints(maxWidth: 260),
        child: Text(text, style: theme.ui(theme.t.textSecondary, size: 12)),
      ),
    );
  }
}
