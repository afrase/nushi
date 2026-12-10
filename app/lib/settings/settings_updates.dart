import 'package:fixnum/fixnum.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/app_install.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/daemon/restart_daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/native/native.dart';
import 'package:nushi/settings/daemon_settings.dart';
import 'package:nushi/settings/settings_rows.dart';
import 'package:nushi/settings/update_toast.dart';
import 'package:nushi/text/clock.dart';

/// "Last checked 12m ago", or "Not checked yet".
String lastChecked(Int64 ms, DateTime now) {
  if (ms == 0) return 'Not checked yet';
  return 'Last checked ${agoAt(ms.toInt(), now)}';
}

/// Settings › General's Updates: [login] first (Start at login's rows,
/// which make it "Startup and updates"), whether the daemon checks GitHub
/// for a newer release (on by default; at start and every 2 hours), then
/// the version running, when GitHub was last asked, and Check now. Shown
/// once [settings] came.
///
/// The version is the app's. While the daemon runs another one (an update
/// installed, the daemon restarting into it once the chats are idle, ADR
/// 0056), the row names both, says so in the update bar's words, and has
/// the bar's Restart now in Check now's place.
class UpdatesGroup extends StatefulWidget {
  const new({
    required this.daemon,
    required this.settings,
    super.key,
    this.login = const [],
  });

  final Daemon daemon;
  final DaemonSettings settings;
  final List<Widget> login;

  @override
  State<UpdatesGroup> createState() => _UpdatesGroupState();
}

class _UpdatesGroupState extends State<UpdatesGroup> {
  @override
  void initState() {
    super.initState();
    minuteClock.addListener(_aged); // "12m ago" moves on while it shows
  }

  void _aged() => setState(() {});

  @override
  void dispose() {
    minuteClock.removeListener(_aged);
    super.dispose();
  }

  /// The app's version, without its build number; the daemon's where the
  /// app can't say (a development run).
  String get _mine {
    final app = native.install.version.split('+').first;
    return app.isNotEmpty ? app : widget.daemon.daemonVersion;
  }

  /// What the version's row says under it: whether this is the latest
  /// release, and when GitHub was last asked. Check now's answer, where
  /// it was pressed: no toast says it over Settings. The daemon compares
  /// the release with its own version; the app is already on it once
  /// updated, before the daemon restarts.
  String _state() {
    final d = widget.daemon;
    final u = d.update;
    final mine = _mine;
    final checked = lastChecked(u.checkedMs, clock());
    if (u.checkedMs == 0) return checked;
    if (u.version.isNotEmpty) {
      return mine.isNotEmpty && compareVersions(mine, u.version) >= 0
          ? '$checked, up to date'
          : '$checked, ${u.version} is out';
    }
    if (u.latest.isEmpty) return '$checked, no release yet';
    if (u.latest == mine) return '$checked, up to date';
    return '$checked, the latest release is ${u.latest}';
  }

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: widget.daemon,
    builder: (context, _) {
      final d = widget.daemon;
      final version = _mine;
      final daemon = d.daemonVersion;
      // The app updated, its daemon not yet: both said, with the way out.
      final behind = daemon.isNotEmpty && daemon != version;
      final waits = behind && d.updatesWhenIdle;
      return SettingsGroup(
        title: widget.login.isEmpty ? 'Updates' : 'Startup and updates',
        children: [
          ...widget.login,
          SettingsRow(
            'Check for updates',
            setting: 'updates.checkForUpdates',
            description: 'At start and every 2 hours.',
            control: SettingsSwitch(
              value: widget.settings.value?.checkUpdates ?? false,
              run: ({required on}) =>
                  widget.settings.change((s) => s.checkUpdates = on),
            ),
          ),
          SettingsRow(
            behind
                ? 'App $version, daemon $daemon'
                : version.isEmpty
                ? 'Nushi'
                : 'Nushi $version',
            description: _state(),
            note: waits
                ? 'Nushi will update its daemon when the chats are idle.'
                : null,
            // An action, so a button, not a link (docs/design.md).
            // Busy while it checks: the spinner in its label's place, its
            // size kept (docs/design.md's Button), so the wait moves; the
            // answer is this row's, a failure a toast.
            control: waits && native.install.restartsDaemon
                ? RestartDaemonButton(d, label: 'Restart now')
                : Button(
                    key: const ValueKey('check-now'),
                    label: 'Check now',
                    onPressed: () => checkForUpdates(context, d, onRow: true),
                  ),
          ),
        ],
      );
    },
  );
}
