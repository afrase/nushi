import 'package:nushi/connections/provider_help.dart';
import 'package:nushi/daemon/app_install.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/daemon/restart_daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/native/native.dart';
import 'package:nushi/settings/setting_info.dart';
import 'package:nushi/settings/settings_file.dart';
import 'package:nushi/settings/settings_rows.dart';
import 'package:nushi/theme/theme.dart';

/// What a daemon from before something takes [to] do it.
class OlderDaemonRow extends StatelessWidget {
  const new(this.daemon, {required this.to, super.key});

  final Daemon daemon;
  final String to;

  @override
  Widget build(BuildContext context) => SettingsRow(
    "Restart Nushi's daemon to $to.",
    description: daemon.updatesWhenIdle
        ? 'Nushi will update its daemon when the chats are idle.'
        : 'The one running is older than the app.',
    descriptionColor: NushiTheme.of(context).t.textMuted,
    control: native.install.restartsDaemon
        ? RestartDaemonButton(daemon, label: 'Restart now')
        : null,
  );
}

/// A switch in Model providers backed by the daemon's settings file.
class ProviderSwitchRow extends StatelessWidget {
  const new(this.daemon, this.setting, {super.key});

  final Daemon daemon;
  final String setting;

  Future<void> _set({required bool on}) async {
    try {
      await daemon.settingsFile.edit({setting: on});
    } on SettingsRefused {
      return; // said in a toast
    }
  }

  @override
  Widget build(BuildContext context) {
    final info = settingInfo(setting)!;
    return ValueListenableBuilder(
      valueListenable: daemon.settingsFile,
      builder: (context, file, _) => SettingsRow(
        info.row.split(' › ').last,
        labelEnd: ProviderHelp(info.description),
        setting: setting,
        control: SettingsSwitch(
          value: jsonOrNull(file?.values[setting] ?? info.defaultJson) == true,
          run: file == null ? null : _set,
        ),
      ),
    );
  }
}
