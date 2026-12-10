import 'package:nushi/controls/controls.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/daemon/app_install.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/daemon/restart_daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/native/native.dart';
import 'package:nushi/settings/settings_json.dart';
import 'package:nushi/theme/theme.dart';

/// Settings' **Settings** and **JSON** (ADR 0166), at its top right
/// beside Close, the same on every page, as VS Code's Open Settings (JSON)
/// sits at the top right of its Settings editor: two segments, the one
/// showing picked. JSON shows the settings file in place of the rows,
/// Settings goes back to the page last shown (asking about unsaved edits
/// first). Nothing renames and nothing moves as it's pressed. While the
/// file's view keeps unsaved edits and the rows show (a move the user
/// didn't make), **Unsaved** before it says so. None on the phone.
///
/// With a daemon before the file's text calls (an update waiting for the
/// daemon's restart, which comes once the chats are idle), or one that
/// doesn't answer, it is there all the same: Settings as ever, JSON
/// muted with a restart mark (or a warning one) after it. A press on JSON
/// says why, and for an older daemon offers the update bar's Restart now,
/// the same restart that asks before it stops anything. A spinner takes
/// the mark's place while the daemon restarts.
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
  /// actions fit beside it (`SettingsPage`); [unsaved] with Unsaved too,
  /// [off] while it doesn't work (JSON's mark after it). Measured: the
  /// segments 126 wide (145 with the mark) and Unsaved 85, each with an 8
  /// gap.
  static double about({required bool unsaved, bool off = false}) =>
      off ? 153 : (unsaved ? 227 : 134);

  /// Whether it shows for [daemon] now: on the Mac, once a daemon answered.
  static bool shows(Daemon daemon) => !daemon.remote && daemon.daemonApi > 0;

  /// Whether it works for [daemon] now: the file's text can be read.
  static bool works(Daemon daemon) => daemon.settingsFile.hasText;

  /// Whether [daemon] is too old for the file's view.
  static bool older(Daemon daemon) => daemon.daemonApi < settingsJsonApi;

  /// Its two segments: the rows (false) and the file (true).
  static const _segments = [(false, 'Settings'), (true, 'JSON')];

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
          // Unsaved edits kept while the rows show: said here, beside the
          // segment that leads to them.
          if (!json && daemon.settingsFile.json.unsaved)
            NotePill(
              'Unsaved',
              key: ghost ? null : const ValueKey('settings-json-kept'),
              tone: NoteTone.needs,
              icon: Icons.circle,
              tip: 'settings.json has unsaved changes: JSON shows them',
            ),
          Segmented<bool>(
            key: ghost ? null : const ValueKey('settings-json-toggle'),
            value: json,
            segments: _segments,
            tooltip: (file) =>
                file ? 'settings.json, in Settings' : 'Settings as rows',
            onChanged: (file) {
              if (ghost || file == json) return;
              file
                  ? daemon.openSettings(json: true)
                  : daemon.leaveSettings(daemon.openSettings);
            },
          ),
        ],
      ),
    );
  }

  /// Settings as ever, JSON muted with a mark of what it waits on (a
  /// restart, or the daemon's answer): a press on JSON opens the menu that
  /// says why, ending under the segments' right edge, inside Settings.
  Widget _off(BuildContext context) {
    final old = older(daemon);
    final why = old
        ? "Restart Nushi's daemon to edit settings as JSON"
        : "Nushi's daemon isn't answering, so settings.json can't open";
    Widget segments(OpenMenu? open) => Segmented<bool>(
      key: ghost ? null : const ValueKey('settings-json-toggle'),
      value: false,
      segments: _segments,
      tooltip: (file) => file ? why : 'Settings as rows',
      waits: {true: old ? Icons.restart_alt : Icons.error_outline},
      // The restart Restart now started: JSON's on its way.
      busy: daemon.restarting ? true : null,
      onChanged: (file) {
        if (file) open?.call();
      },
    );
    return Padding(
      padding: const EdgeInsets.only(right: gap),
      child: ghost
          ? segments(null)
          : TrailingMenus(
              child: Menu(
                entries: [
                  MenuEntry.row((_) => _Why('$why.')),
                  if (old && daemon.updatesWhenIdle)
                    const MenuEntry.row(_waits),
                  if (old && native.install.restartsDaemon)
                    MenuEntry(
                      'Restart now',
                      icon: Icons.restart_alt,
                      running: '',
                      onPick: () => restartDaemonAsking(context, daemon),
                    ),
                ],
                builder: (context, open) => segments(open),
              ),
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
